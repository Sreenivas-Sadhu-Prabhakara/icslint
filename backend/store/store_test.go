package store

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	"github.com/Sreenivas-Sadhu-Prabhakara/icslint/backend/domain"
	"github.com/Sreenivas-Sadhu-Prabhakara/icslint/db"
)

// Every test in this file runs against a real database, and none of them skips.
//
// That is the whole point of the SQLite edition: the database is a file this
// process creates in t.TempDir(), so there is no server to install, no container
// to wait for and no DATABASE_URL to set. A test that would have been skipped
// for want of a server is a test that was not run.
//
// backend/domain has no test in it that needs any of this, which is the point of
// the split: the parser and the rule evaluator are tested with no database at
// all.

const profileOne = domain.DefaultProfileID

// freshStore returns a store onto a brand-new, empty database file. Each test
// gets its own file, so the order tests run in cannot matter.
func freshStore(t *testing.T) *SQLite {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.db")
	st, err := Open(context.Background(), path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	t.Cleanup(func() {
		if err := st.Close(); err != nil {
			t.Errorf("close: %v", err)
		}
	})
	return st
}

// migrated returns a store with every migration applied and nothing seeded.
func migrated(t *testing.T) *SQLite {
	t.Helper()
	st := freshStore(t)
	if _, err := Migrate(context.Background(), st.DB()); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return st
}

// seeded returns a store with every migration applied and the reference seed
// applied once.
func seeded(t *testing.T) *SQLite {
	t.Helper()
	st := migrated(t)
	if err := Seed(context.Background(), st.DB(), SeedNone); err != nil {
		t.Fatalf("seed: %v", err)
	}
	return st
}

// demoSeeded returns a store carrying the reference seed and the sample reports.
func demoSeeded(t *testing.T) *SQLite {
	t.Helper()
	st := migrated(t)
	if err := Seed(context.Background(), st.DB(), SeedDemo); err != nil {
		t.Fatalf("seed demo: %v", err)
	}
	return st
}

func mustDate(t *testing.T, s string) domain.Date {
	t.Helper()
	d, err := domain.ParseDate(s)
	if err != nil {
		t.Fatalf("fixture date %q: %v", s, err)
	}
	return d
}

func countRows(t *testing.T, st *SQLite, query string, args ...any) int64 {
	t.Helper()
	var n int64
	if err := st.DB().QueryRowContext(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatalf("count (%s): %v", query, err)
	}
	return n
}

func tableExists(t *testing.T, st *SQLite, name string) bool {
	t.Helper()
	var n int64
	if err := st.DB().QueryRowContext(context.Background(),
		`SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, name).Scan(&n); err != nil {
		t.Fatalf("look up %s: %v", name, err)
	}
	return n == 1
}

// migrationFileCount is how many files db/migrations holds, read from the
// embedded filesystem rather than hard-coded, so adding a migration does not
// silently make the test assert the old number.
func migrationFileCount(t *testing.T) int {
	t.Helper()
	files, err := migrationFiles(db.Migrations, db.MigrationsDir)
	if err != nil {
		t.Fatalf("list migrations: %v", err)
	}
	if len(files) == 0 {
		t.Fatal("db/migrations is empty")
	}
	return len(files)
}

// validICS is a file that breaks nothing, for the tests here that need to save
// a report without caring what is in it.
func validICS() string {
	return strings.Join([]string{
		"BEGIN:VCALENDAR",
		"VERSION:2.0",
		"PRODID:-//example//store test//EN",
		"BEGIN:VEVENT",
		"UID:20260101T090000Z-store@example.com",
		"DTSTAMP:20260101T090000Z",
		"DTSTART:20260714T090000Z",
		"DTEND:20260714T100000Z",
		"END:VEVENT",
		"END:VCALENDAR",
	}, "\r\n") + "\r\n"
}

// corpusOf reads the whole corpus, retired rows included, and indexes it the way
// the API does.
func corpusOf(t *testing.T, st *SQLite) domain.RuleSet {
	t.Helper()
	rules, err := st.ListRules(context.Background(), profileOne, true)
	if err != nil {
		t.Fatalf("list rules: %v", err)
	}
	return domain.NewRuleSet(rules)
}

func settingsOf(t *testing.T, st *SQLite) domain.LintSettings {
	t.Helper()
	settings, err := st.ListSettings(context.Background(), profileOne)
	if err != nil {
		t.Fatalf("list settings: %v", err)
	}
	return domain.LintSettingsFrom(settings)
}

// --- the engine -------------------------------------------------------------

// The three things SQLite will not do unless asked, each of which silently
// changes what every other test in this file proves.
func TestOpen_SetsThePragmasTheSchemaDependsOn(t *testing.T) {
	st := migrated(t)
	ctx := context.Background()

	// Foreign keys are OFF by default in SQLite. Without this pragma the
	// composite tenancy keys in db/migrations are decoration, and
	// TestStore_CrossTenantInsertMustFail below would pass for no reason.
	var fk int
	if err := st.DB().QueryRowContext(ctx, `PRAGMA foreign_keys`).Scan(&fk); err != nil {
		t.Fatalf("read foreign_keys: %v", err)
	}
	if fk != 1 {
		t.Fatalf("foreign_keys is %d, want 1: no foreign key in this schema is being enforced", fk)
	}

	var mode string
	if err := st.DB().QueryRowContext(ctx, `PRAGMA journal_mode`).Scan(&mode); err != nil {
		t.Fatalf("read journal_mode: %v", err)
	}
	if mode != "wal" {
		t.Fatalf("journal_mode is %q, want \"wal\"", mode)
	}

	// One connection, so two writers cannot race for SQLite's database-wide
	// write lock and turn a save into SQLITE_BUSY.
	if got := st.DB().Stats().MaxOpenConnections; got != 1 {
		t.Fatalf("MaxOpenConnections is %d, want 1", got)
	}
}

// The reference seed's merge rule is written as ON CONFLICT ... DO UPDATE ...
// WHERE, which SQLite gained in 3.24.0, and this package uses RETURNING, which
// arrived in 3.35.0. The version is asserted rather than assumed, and printed,
// because on an older library the seed would fail to parse at run time.
func TestVersion_IsNewEnoughForTheSQLThisAppShips(t *testing.T) {
	st := seeded(t)
	ctx := context.Background()

	v, err := st.Version(ctx)
	if err != nil {
		t.Fatalf("version: %v", err)
	}
	t.Logf("bundled SQLite version: %s", v)

	var major, minor, patch int
	if _, err := fmt.Sscanf(v, "%d.%d.%d", &major, &minor, &patch); err != nil {
		t.Fatalf("cannot read the version %q: %v", v, err)
	}
	if major < 3 || (major == 3 && minor < 35) {
		t.Fatalf("SQLite %d.%d.%d is too old: ON CONFLICT ... DO UPDATE needs 3.24 "+
			"and RETURNING needs 3.35", major, minor, patch)
	}

	// And both features are exercised against the real schema, not just
	// version-checked. A version string is a claim; this is the thing itself.
	if _, err := st.DB().ExecContext(ctx, `
		INSERT INTO lint_setting (profile_id, setting_key, label, unit, value_int, source)
		VALUES (?, 'version_probe', 'Probe', 'count', 1, 'seed')
		ON CONFLICT (profile_id, setting_key) DO UPDATE
		   SET value_int = excluded.value_int
		 WHERE lint_setting.source = 'seed'`, profileOne); err != nil {
		t.Fatalf("ON CONFLICT ... DO UPDATE ... WHERE is not available: %v", err)
	}
	var got int64
	if err := st.DB().QueryRowContext(ctx,
		`UPDATE lint_setting SET value_int = 2
		  WHERE profile_id = ? AND setting_key = 'version_probe'
		 RETURNING value_int`, profileOne).Scan(&got); err != nil {
		t.Fatalf("RETURNING is not available: %v", err)
	}
	if got != 2 {
		t.Fatalf("RETURNING gave %d, want 2", got)
	}
}

// --- migrations -------------------------------------------------------------

// Every constraint test in this file rests on the migrations having applied, so
// this is the first thing asserted. A constraint test that runs against a
// database whose migration failed proves nothing.
func TestMigrate_AppliesToAnEmptyDatabase(t *testing.T) {
	st := freshStore(t)
	ctx := context.Background()

	applied, err := Migrate(ctx, st.DB())
	if err != nil {
		t.Fatalf("migrate: %v", err)
	}
	want := migrationFileCount(t)
	if len(applied) != want {
		t.Fatalf("applied %d migrations (%v), want %d", len(applied), applied, want)
	}
	if n := countRows(t, st, `SELECT count(*) FROM schema_migrations`); n != int64(want) {
		t.Fatalf("schema_migrations holds %d rows, want %d", n, want)
	}

	for _, table := range []string{"profiles", "lint_rule", "lint_setting", "scan_report", "scan_finding"} {
		if !tableExists(t, st, table) {
			t.Fatalf("table %s was not created", table)
		}
	}
	if n := countRows(t, st, `SELECT count(*) FROM profiles WHERE id = 1 AND name = 'default'`); n != 1 {
		t.Fatal("migration 0001 did not create the default profile")
	}

	// Schema only: the migration seeds nothing but that one profile.
	if n := countRows(t, st, `SELECT count(*) FROM lint_rule`); n != 0 {
		t.Fatalf("migrations inserted %d lint_rule rows; the corpus belongs in db/seed", n)
	}
}

func TestMigrate_IsIdempotent(t *testing.T) {
	st := migrated(t)
	ctx := context.Background()

	type ledgerRow struct{ version, appliedAt string }
	read := func() []ledgerRow {
		rows, err := st.DB().QueryContext(ctx, `SELECT version, applied_at FROM schema_migrations ORDER BY version`)
		if err != nil {
			t.Fatalf("read ledger: %v", err)
		}
		defer rows.Close()
		var out []ledgerRow
		for rows.Next() {
			var r ledgerRow
			if err := rows.Scan(&r.version, &r.appliedAt); err != nil {
				t.Fatalf("scan ledger: %v", err)
			}
			out = append(out, r)
		}
		if err := rows.Err(); err != nil {
			t.Fatalf("read ledger: %v", err)
		}
		return out
	}

	before := read()
	applied, err := Migrate(ctx, st.DB())
	if err != nil {
		t.Fatalf("second migrate: %v", err)
	}
	if len(applied) != 0 {
		t.Fatalf("second run applied %v, want nothing", applied)
	}
	after := read()
	if len(before) != len(after) {
		t.Fatalf("ledger went from %d rows to %d", len(before), len(after))
	}
	for i := range before {
		if before[i] != after[i] {
			t.Fatalf("ledger row %d changed: %+v -> %+v", i, before[i], after[i])
		}
	}
}

// A migration that fails must leave nothing behind: not a partial object, not a
// ledger row. One transaction per file is what guarantees it, and SQLite honours
// it for schema changes as well as for rows.
func TestMigrate_FailingFileLeavesNothingBehind(t *testing.T) {
	st := migrated(t)
	ctx := context.Background()

	// The object the first statement creates is a view rather than a table, so
	// this fixture does not put a stray DDL statement anywhere outside db/.
	broken := fstest.MapFS{
		"migrations/0002_broken.sql": &fstest.MapFile{Data: []byte(
			"CREATE VIEW half_applied_view AS SELECT 1 AS one;\n" +
				"THIS IS NOT SQL;\n")},
	}
	applied, err := MigrateFS(ctx, st.DB(), broken, db.MigrationsDir, db.SchemaMigrationsDDL)
	if err == nil {
		t.Fatal("a broken migration was accepted")
	}
	if len(applied) != 0 {
		t.Fatalf("applied %v before failing, want nothing", applied)
	}
	if n := countRows(t, st, `SELECT count(*) FROM schema_migrations WHERE version = '0002'`); n != 0 {
		t.Fatal("the failed migration was recorded in schema_migrations")
	}
	if n := countRows(t, st,
		`SELECT count(*) FROM sqlite_master WHERE type = 'view' AND name = 'half_applied_view'`); n != 0 {
		t.Fatal("the failed migration left an object behind; the file was not one transaction")
	}
}

func TestMigrate_RejectsMisnamedAndDuplicateFiles(t *testing.T) {
	st := migrated(t)
	ctx := context.Background()

	tests := []struct {
		name string
		fsys fstest.MapFS
	}{
		{"a file with no version prefix",
			fstest.MapFS{"migrations/add_index.sql": &fstest.MapFile{Data: []byte("SELECT 1;")}}},
		{"a version prefix that is not four digits",
			fstest.MapFS{"migrations/2_init.sql": &fstest.MapFile{Data: []byte("SELECT 1;")}}},
		{"two files sharing a version",
			fstest.MapFS{
				"migrations/0002_one.sql": &fstest.MapFile{Data: []byte("SELECT 1;")},
				"migrations/0002_two.sql": &fstest.MapFile{Data: []byte("SELECT 1;")},
			}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := MigrateFS(ctx, st.DB(), tc.fsys, db.MigrationsDir, db.SchemaMigrationsDDL); err == nil {
				t.Fatal("accepted, want an error")
			}
		})
	}
}

// --- the reference seed, which is the product -------------------------------

func TestReferenceSeed_IsIdempotent(t *testing.T) {
	st := seeded(t)
	ctx := context.Background()

	// Compare values row by row, not just counts: a seed that quietly rewrote a
	// value would keep the count identical.
	type snapshot struct{ key, text string }
	read := func(query string) []snapshot {
		rows, err := st.DB().QueryContext(ctx, query)
		if err != nil {
			t.Fatalf("snapshot: %v", err)
		}
		defer rows.Close()
		var out []snapshot
		for rows.Next() {
			var s snapshot
			if err := rows.Scan(&s.key, &s.text); err != nil {
				t.Fatalf("snapshot scan: %v", err)
			}
			out = append(out, s)
		}
		if err := rows.Err(); err != nil {
			t.Fatalf("snapshot: %v", err)
		}
		return out
	}

	const ruleSQL = `SELECT code,
	                        title || '|' || tier || '|' || spec_section || '|' || spec_quote || '|' ||
	                        ambiguity || '|' || active || '|' || source || '|' || updated_at
	                   FROM lint_rule ORDER BY code`
	const settingSQL = `SELECT setting_key,
	                           label || '|' || unit || '|' || value_int || '|' || source || '|' || updated_at
	                      FROM lint_setting ORDER BY setting_key`

	rulesBefore, settingsBefore := read(ruleSQL), read(settingSQL)
	if len(rulesBefore) == 0 || len(settingsBefore) == 0 {
		t.Fatal("the reference seed produced no rows; it is supposed to be the whole product")
	}

	if err := Seed(ctx, st.DB(), SeedNone); err != nil {
		t.Fatalf("second seed: %v", err)
	}

	rulesAfter, settingsAfter := read(ruleSQL), read(settingSQL)
	if len(rulesBefore) != len(rulesAfter) || len(settingsBefore) != len(settingsAfter) {
		t.Fatalf("row counts changed: rules %d->%d, settings %d->%d",
			len(rulesBefore), len(rulesAfter), len(settingsBefore), len(settingsAfter))
	}
	for i := range rulesBefore {
		if rulesBefore[i] != rulesAfter[i] {
			t.Errorf("rule %s changed on re-seed:\n before %s\n  after %s",
				rulesBefore[i].key, rulesBefore[i].text, rulesAfter[i].text)
		}
	}
	for i := range settingsBefore {
		if settingsBefore[i] != settingsAfter[i] {
			t.Errorf("setting %s changed on re-seed:\n before %s\n  after %s",
				settingsBefore[i].key, settingsBefore[i].text, settingsAfter[i].text)
		}
	}

	if n := countRows(t, st, `SELECT count(*) FROM lint_rule WHERE source <> 'seed'`); n != 0 {
		t.Fatalf("%d freshly seeded rules are not marked 'seed'", n)
	}
}

// The merge rule, in one test.
//
// A corrected rule must reach somebody who never touched that row, and must
// never overwrite somebody who deliberately changed it. Both halves are asserted
// in the same run: if only the first were checked, the test would pass just as
// well on a seed that does nothing at all.
func TestReferenceSeed_ProvenanceMerge(t *testing.T) {
	st := seeded(t)
	ctx := context.Background()

	rules, err := st.ListRules(ctx, profileOne, true)
	if err != nil {
		t.Fatalf("list rules: %v", err)
	}
	if len(rules) < 2 {
		t.Fatalf("the corpus carries %d rules; this test needs at least two", len(rules))
	}
	edited, untouched := rules[0], rules[1]

	// Somebody decides this rule is not worth tier 1 in their shop.
	mine := domain.RuleUpdate{
		Title:       "my own wording for " + edited.Code,
		Tier:        domain.TierShould,
		SpecSection: edited.SpecSection,
		SpecQuote:   edited.SpecQuote,
		Ambiguity:   edited.Ambiguity,
	}
	after, err := st.UpdateRule(ctx, profileOne, edited.Code, mine)
	if err != nil {
		t.Fatalf("update rule: %v", err)
	}
	if after.Source != domain.SourceUser {
		t.Fatalf("a write through the store left source at %q", after.Source)
	}

	// And the other row is pushed off the shipped value directly, leaving its
	// provenance at 'seed', so the second half of this test cannot pass on a
	// seed that is a no-op.
	if _, err := st.DB().ExecContext(ctx,
		`UPDATE lint_rule SET tier = tier + 9 WHERE profile_id = ? AND code = ?`,
		profileOne, untouched.Code); err != nil {
		t.Fatalf("move the untouched row off its shipped value: %v", err)
	}

	if err := Seed(ctx, st.DB(), SeedNone); err != nil {
		t.Fatalf("re-seed: %v", err)
	}

	reloadedEdited, err := st.GetRule(ctx, profileOne, edited.Code)
	if err != nil {
		t.Fatalf("get edited rule: %v", err)
	}
	if reloadedEdited.Tier != domain.TierShould || reloadedEdited.Title != mine.Title {
		t.Errorf("the reference seed overwrote somebody's own judgement: tier %d, title %q",
			reloadedEdited.Tier, reloadedEdited.Title)
	}
	if reloadedEdited.Source != domain.SourceUser {
		t.Errorf("the edited row's provenance went back to %q", reloadedEdited.Source)
	}

	reloadedUntouched, err := st.GetRule(ctx, profileOne, untouched.Code)
	if err != nil {
		t.Fatalf("get untouched rule: %v", err)
	}
	if reloadedUntouched.Tier != untouched.Tier {
		t.Errorf("an untouched row was not brought back to the shipped value: tier %d, want %d",
			reloadedUntouched.Tier, untouched.Tier)
	}
	if reloadedUntouched.Source != domain.SourceSeed {
		t.Errorf("an untouched row's provenance changed to %q", reloadedUntouched.Source)
	}
}

// A retired rule stays retired. The seed's DO UPDATE SET list does not touch
// `active`, so nothing this app ships can switch a rule back on that somebody
// switched off.
func TestReferenceSeed_DoesNotResurrectARetiredRule(t *testing.T) {
	st := seeded(t)
	ctx := context.Background()

	rules, err := st.ListRules(ctx, profileOne, false)
	if err != nil {
		t.Fatalf("list rules: %v", err)
	}
	target := rules[0].Code

	if _, err := st.SetRuleActive(ctx, profileOne, target, false); err != nil {
		t.Fatalf("retire: %v", err)
	}
	if err := Seed(ctx, st.DB(), SeedNone); err != nil {
		t.Fatalf("re-seed: %v", err)
	}
	back, err := st.GetRule(ctx, profileOne, target)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if back.Active {
		t.Error("the reference seed switched a retired rule back on")
	}

	active, err := st.ListRules(ctx, profileOne, false)
	if err != nil {
		t.Fatalf("list active: %v", err)
	}
	if len(active) != len(rules)-1 {
		t.Errorf("the active list has %d rules, want %d", len(active), len(rules)-1)
	}
}

// The corpus and the detectors must not drift apart. A corpus row with no
// detector is a promise nothing keeps; a detector with no corpus row produces a
// finding that cannot be explained, re-graded or switched off.
func TestReferenceSeed_EveryShippedRuleHasADetectorAndEveryDetectorHasARule(t *testing.T) {
	st := seeded(t)
	rules, err := st.ListRules(context.Background(), profileOne, true)
	if err != nil {
		t.Fatalf("list rules: %v", err)
	}

	seeded := map[string]bool{}
	for _, r := range rules {
		seeded[r.Code] = true
	}
	known := map[string]bool{}
	for _, code := range domain.AllRuleCodes {
		known[code] = true
	}
	for code := range seeded {
		if !known[code] {
			t.Errorf("db/seed/reference.sql carries %s and nothing in backend/domain produces it", code)
		}
	}
	for code := range known {
		if !seeded[code] {
			t.Errorf("backend/domain produces %s and db/seed/reference.sql carries no rule for it", code)
		}
	}
	if len(rules) != len(domain.AllRuleCodes) {
		t.Errorf("the corpus has %d rules and the checker has %d codes", len(rules), len(domain.AllRuleCodes))
	}
}

// Every shipped rule cites a section and quotes a sentence, and the tier it is
// shipped at follows the convention backend/domain/codes.go documents. Without
// this, a rule could ship with an empty citation and the explainer's provenance
// claim would be false.
func TestReferenceSeed_EveryShippedRuleCitesRFC5545(t *testing.T) {
	st := seeded(t)
	rules, err := st.ListRules(context.Background(), profileOne, true)
	if err != nil {
		t.Fatalf("list rules: %v", err)
	}
	for _, r := range rules {
		if strings.TrimSpace(r.SpecSection) == "" {
			t.Errorf("%s cites no section", r.Code)
		}
		if strings.TrimSpace(r.SpecQuote) == "" {
			t.Errorf("%s quotes nothing", r.Code)
		}
		if strings.TrimSpace(r.Ambiguity) == "" {
			t.Errorf("%s says nothing about what the violation leaves undecided", r.Code)
		}
		if !r.Tier.Known() {
			t.Errorf("%s ships at tier %d, which is outside the four-way scale", r.Code, r.Tier)
		}
		if want := tierForCode(r.Code); r.Tier != want {
			t.Errorf("%s ships at tier %d and its code says tier %d", r.Code, r.Tier, want)
		}
		if !strings.HasPrefix(r.SpecReference(), "RFC 5545 section ") {
			t.Errorf("%s renders its citation as %q", r.Code, r.SpecReference())
		}
	}
}

// The severity axis is the spec-grounded one, and nothing in the shipped corpus
// says anything about what any calendar program does with a file. A claim about
// third-party software cannot be tested offline and stops being true without
// anybody noticing.
func TestReferenceSeed_SaysNothingAboutAnyOtherProgram(t *testing.T) {
	st := seeded(t)
	rules, err := st.ListRules(context.Background(), profileOne, true)
	if err != nil {
		t.Fatalf("list rules: %v", err)
	}
	// Word boundaries, not substrings: "iCalendar" is the format's own name and
	// contains "ical", and a scan that failed on it would push this corpus
	// towards not naming the format it is about.
	banned := regexp.MustCompile(`(?i)\b(google|outlook|apple|thunderbird|fantastical|ical|` +
		`microsoft|exchange|gmail|silently|loudly|client|clients|app|apps)\b`)
	for _, r := range rules {
		if hit := banned.FindString(r.Title + " " + r.Ambiguity); hit != "" {
			t.Errorf("%s says %q, which is a claim about software this app cannot see", r.Code, hit)
		}
	}
}

func tierForCode(code string) domain.Tier {
	switch {
	case strings.HasPrefix(code, "ICS-W-"):
		return domain.TierWellFormed
	case strings.HasPrefix(code, "ICS-M-"):
		return domain.TierMust
	case strings.HasPrefix(code, "ICS-T-"):
		return domain.TierTimeShift
	case strings.HasPrefix(code, "ICS-S-"):
		return domain.TierShould
	default:
		return 0
	}
}

// --- the demo seed -----------------------------------------------------------

func TestDemoSeed_IsOptIn(t *testing.T) {
	st := seeded(t)
	if n := countRows(t, st, `SELECT count(*) FROM scan_report`); n != 0 {
		t.Fatalf("%d sample reports appeared without --seed=demo", n)
	}
	if n := countRows(t, st, `SELECT count(*) FROM scan_finding`); n != 0 {
		t.Fatalf("%d sample findings appeared without --seed=demo", n)
	}

	demo := demoSeeded(t)
	if n := countRows(t, demo, `SELECT count(*) FROM scan_report`); n == 0 {
		t.Fatal("--seed=demo left scan_report empty, so the default-empty result proves nothing")
	}
	if n := countRows(t, demo, `SELECT count(*) FROM scan_finding`); n == 0 {
		t.Fatal("--seed=demo left scan_finding empty")
	}
}

// Every sample report is marked as made up, in the data, not only in the
// interface. The interface keys its SAMPLE banner off this prefix, and a made-up
// report that did not carry it would be shown as somebody's own work.
func TestDemoSeed_EverySampleReportCarriesTheMarker(t *testing.T) {
	st := demoSeeded(t)
	scans, err := st.ListScans(context.Background(), profileOne, 0)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(scans) == 0 {
		t.Fatal("no sample reports")
	}
	for _, s := range scans {
		if !strings.HasPrefix(s.Reference, domain.SampleReferencePrefix) {
			t.Errorf("sample report %q does not carry %q", s.Reference, domain.SampleReferencePrefix)
		}
		if !s.IsSample() {
			t.Errorf("sample report %q does not report itself as one", s.Reference)
		}
	}
}

// The demo seed is not a story about what this app does: it is what this app
// does, recorded. Every stored finding is re-derived here from the stored bytes
// of the stored file, against the corpus in the same database. If the checker
// changes and db/seed/demo.sql does not, this goes red rather than the sample
// quietly becoming a fiction.
func TestDemoSeed_TheStoredFindingsAreWhatTheCheckerProduces(t *testing.T) {
	st := demoSeeded(t)
	ctx := context.Background()
	corpus := corpusOf(t, st)
	settings := settingsOf(t, st)

	scans, err := st.ListScans(ctx, profileOne, 0)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(scans) < 3 {
		t.Fatalf("%d sample reports; the demo seed is supposed to ship three", len(scans))
	}

	cleanSeen := false
	for _, summary := range scans {
		scan, err := st.GetScan(ctx, profileOne, summary.ID)
		if err != nil {
			t.Fatalf("get %s: %v", summary.Reference, err)
		}
		want := domain.Evaluate(scan.Source, scan.Filename, corpus, settings)

		if scan.LineCount != want.LineCount {
			t.Errorf("%s: stored line count %d, the checker counts %d",
				scan.Reference, scan.LineCount, want.LineCount)
		}
		if scan.FindingCount != want.Count() {
			t.Errorf("%s: stored finding count %d, the checker finds %d",
				scan.Reference, scan.FindingCount, want.Count())
		}
		if len(scan.Findings) != len(want.Findings) {
			t.Errorf("%s: %d stored findings, %d produced", scan.Reference, len(scan.Findings), len(want.Findings))
			continue
		}
		if want.Count() == 0 {
			cleanSeen = true
		}
		for i, got := range scan.Findings {
			w := want.Findings[i]
			if got.FindingNo != w.FindingNo || got.RuleCode != w.RuleCode || got.Line != w.Line {
				t.Errorf("%s finding %d: stored %s on line %d, produced %s on line %d",
					scan.Reference, i+1, got.RuleCode, got.Line, w.RuleCode, w.Line)
				continue
			}
			if got.Detail != w.Detail || got.Excerpt != w.Excerpt || got.Tier != w.Tier {
				t.Errorf("%s %s: stored (%q, %q, tier %d), produced (%q, %q, tier %d)",
					scan.Reference, got.RuleCode, got.Detail, got.Excerpt, got.Tier,
					w.Detail, w.Excerpt, w.Tier)
			}
			// The wording a report was produced under is copied into the
			// report, so it keeps its words when the corpus is edited later.
			if got.SpecQuote == "" || got.RuleTitle == "" || got.Ambiguity == "" {
				t.Errorf("%s %s: the saved finding lost the rule's wording", scan.Reference, got.RuleCode)
			}
		}
	}
	if !cleanSeen {
		t.Error("none of the sample reports is of a file that breaks nothing")
	}
}

// A saved report keeps the words it was produced under. Editing a rule changes
// what the next report says, never what an old one said: a report somebody has
// already acted on must not be rewritten under them.
func TestDemoSeed_EditingARuleDoesNotRewriteASavedReport(t *testing.T) {
	st := demoSeeded(t)
	ctx := context.Background()

	scans, err := st.ListScans(ctx, profileOne, 0)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	var target domain.Scan
	for _, s := range scans {
		full, err := st.GetScan(ctx, profileOne, s.ID)
		if err != nil {
			t.Fatalf("get: %v", err)
		}
		if len(full.Findings) > 0 {
			target = full
			break
		}
	}
	if target.ID == 0 {
		t.Fatal("no sample report carries a finding")
	}
	first := target.Findings[0]

	if _, err := st.UpdateRule(ctx, profileOne, first.RuleCode, domain.RuleUpdate{
		Title:       "rewritten after the report was saved",
		Tier:        domain.TierShould,
		SpecSection: "9.9",
		SpecQuote:   "something else entirely",
		Ambiguity:   "something else entirely",
	}); err != nil {
		t.Fatalf("update rule: %v", err)
	}

	again, err := st.GetScan(ctx, profileOne, target.ID)
	if err != nil {
		t.Fatalf("re-read: %v", err)
	}
	if again.Findings[0].RuleTitle != first.RuleTitle || again.Findings[0].Tier != first.Tier {
		t.Errorf("the saved report changed under the reader: %q tier %d -> %q tier %d",
			first.RuleTitle, first.Tier, again.Findings[0].RuleTitle, again.Findings[0].Tier)
	}
}

// Renaming a shipped rule code on an install that has already used it must work,
// and the saved findings must come with it. Without ON UPDATE CASCADE the rename
// fails, which means a later version that renames a rule aborts its migration on
// every install that has saved a report mentioning it, and the app never opens
// again.
func TestDemoSeed_ARuleCodeCanStillBeRenamedAfterAReportUsedIt(t *testing.T) {
	st := demoSeeded(t)
	ctx := context.Background()

	var code string
	if err := st.DB().QueryRowContext(ctx,
		`SELECT rule_code FROM scan_finding WHERE profile_id = ? ORDER BY rule_code LIMIT 1`,
		profileOne).Scan(&code); err != nil {
		t.Fatalf("find a rule a sample report points at: %v", err)
	}
	before := countRows(t, st, `SELECT count(*) FROM scan_finding WHERE profile_id = ? AND rule_code = ?`, profileOne, code)
	if before == 0 {
		t.Fatal("no findings point at the rule chosen")
	}

	if _, err := st.DB().ExecContext(ctx,
		`UPDATE lint_rule SET code = code || '-V2' WHERE profile_id = ? AND code = ?`,
		profileOne, code); err != nil {
		t.Fatalf("rename a shipped rule code on a used install: %v", err)
	}
	after := countRows(t, st, `SELECT count(*) FROM scan_finding WHERE profile_id = ? AND rule_code = ?`,
		profileOne, code+"-V2")
	if after != before {
		t.Errorf("%d of %d saved findings followed the rename", after, before)
	}
}

// A rule a saved report points at cannot be deleted out from under it. Retiring
// is the way a rule leaves use.
func TestDemoSeed_ARuleASavedReportUsesCannotBeDeleted(t *testing.T) {
	st := demoSeeded(t)
	ctx := context.Background()

	var code string
	if err := st.DB().QueryRowContext(ctx,
		`SELECT rule_code FROM scan_finding WHERE profile_id = ? LIMIT 1`, profileOne).Scan(&code); err != nil {
		t.Fatalf("find a used rule: %v", err)
	}
	if _, err := st.DB().ExecContext(ctx,
		`DELETE FROM lint_rule WHERE profile_id = ? AND code = ?`, profileOne, code); err == nil {
		t.Error("a rule a saved report was produced under was deleted")
	}
}

// --- the store's own behaviour ----------------------------------------------

func TestStore_AWriteFlipsProvenanceToUserAndNothingSetsItBack(t *testing.T) {
	st := seeded(t)
	ctx := context.Background()

	rules, err := st.ListRules(ctx, profileOne, false)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	code := rules[0].Code
	if !rules[0].Source.IsDefault() {
		t.Fatalf("a freshly seeded rule is marked %q", rules[0].Source)
	}

	updated, err := st.UpdateRule(ctx, profileOne, code, domain.RuleUpdate{
		Title: "mine", Tier: domain.TierMust, SpecSection: "3.1", SpecQuote: "q", Ambiguity: "a",
	})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if updated.Source != domain.SourceUser || updated.Source.IsDefault() {
		t.Fatalf("source is %q after a write", updated.Source)
	}

	// Retiring and restoring is also a write, and it does not put the row back
	// under the seed's control.
	restored, err := st.SetRuleActive(ctx, profileOne, code, true)
	if err != nil {
		t.Fatalf("set active: %v", err)
	}
	if restored.Source != domain.SourceUser {
		t.Errorf("source went to %q", restored.Source)
	}
}

func TestStore_UpdateSettingFlipsProvenance(t *testing.T) {
	st := seeded(t)
	ctx := context.Background()

	got, err := st.UpdateSetting(ctx, profileOne, domain.SettingExcerptChars, 60)
	if err != nil {
		t.Fatalf("update setting: %v", err)
	}
	if got.ValueInt != 60 || got.Source != domain.SourceUser {
		t.Fatalf("setting = %d, source %q", got.ValueInt, got.Source)
	}

	if err := Seed(ctx, st.DB(), SeedNone); err != nil {
		t.Fatalf("re-seed: %v", err)
	}
	settings, err := st.ListSettings(ctx, profileOne)
	if err != nil {
		t.Fatalf("list settings: %v", err)
	}
	for _, s := range settings {
		if s.Key == domain.SettingExcerptChars && s.ValueInt != 60 {
			t.Errorf("the reference seed overwrote a setting somebody changed: %d", s.ValueInt)
		}
	}
}

func TestStore_SaveAndReadBackAReport(t *testing.T) {
	st := seeded(t)
	ctx := context.Background()
	corpus := corpusOf(t, st)
	settings := settingsOf(t, st)

	src := strings.Join([]string{
		"BEGIN:VCALENDAR",
		"VERSION:2.0",
		"PRODID:-//example//store test//EN",
		"BEGIN:VEVENT",
		"UID:no-domain",
		"DTSTAMP:20260101T090000Z",
		"DTSTART:20260714T090000Z",
		"END:VEVENT",
		"END:VCALENDAR",
	}, "\r\n") + "\r\n"

	report := domain.Evaluate(src, "saved.ics", corpus, settings)
	if report.Count() == 0 {
		t.Fatal("the fixture produced no finding, so this test would prove nothing")
	}

	in := domain.ScanInput{
		Reference: "TEAM-2026-07", Title: "Team export", Filename: "saved.ics",
		ScanDate: mustDate(t, "2026-07-14"), Source: src,
	}
	saved, err := st.CreateScan(ctx, profileOne, in, report)
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	if saved.ID == 0 {
		t.Fatal("the saved report has no id")
	}
	if saved.IsSample() {
		t.Error("a real report reports itself as sample data")
	}

	back, err := st.GetScan(ctx, profileOne, saved.ID)
	if err != nil {
		t.Fatalf("read back: %v", err)
	}
	if back.Source != src {
		t.Error("the file the report was made from did not survive the round trip")
	}
	if len(back.Findings) != report.Count() {
		t.Fatalf("read back %d findings, saved %d", len(back.Findings), report.Count())
	}
	for i, f := range back.Findings {
		if f != report.Findings[i] {
			t.Errorf("finding %d changed in storage:\n stored %+v\n   made %+v", i+1, f, report.Findings[i])
		}
	}
}

func TestStore_ARefusalToSaveWhatIsNotAWholeReport(t *testing.T) {
	st := seeded(t)
	ctx := context.Background()
	corpus := corpusOf(t, st)

	in := domain.ScanInput{
		Reference: "R1", Title: "t", Filename: "f.ics",
		ScanDate: mustDate(t, "2026-07-14"), Source: validICS(),
	}

	tooBig := domain.Evaluate(validICS(), "f.ics", corpus,
		domain.LintSettings{MaxFindings: 500, MaxFileBytes: 10, ExcerptChars: 120})
	if _, err := st.CreateScan(ctx, profileOne, in, tooBig); err == nil {
		t.Error("a report of a file nothing read was saved")
	}

	lf := strings.ReplaceAll(validICS(), "\r\n", "\n")
	truncated := domain.Evaluate(lf, "f.ics", corpus,
		domain.LintSettings{MaxFindings: 2, MaxFileBytes: domain.DefaultMaxFileBytes, ExcerptChars: 120})
	if !truncated.Truncated {
		t.Fatal("the fixture was not truncated, so this half proves nothing")
	}
	if _, err := st.CreateScan(ctx, profileOne, in, truncated); err == nil {
		t.Error("a report that stops short of the whole list was saved as if it were all of it")
	}
}

func TestStore_ADuplicateReferenceIsReportedAsOne(t *testing.T) {
	st := seeded(t)
	ctx := context.Background()
	report := domain.Evaluate(validICS(), "f.ics", corpusOf(t, st), settingsOf(t, st))
	in := domain.ScanInput{
		Reference: "SAME", Title: "t", Filename: "f.ics",
		ScanDate: mustDate(t, "2026-07-14"), Source: validICS(),
	}
	if _, err := st.CreateScan(ctx, profileOne, in, report); err != nil {
		t.Fatalf("first save: %v", err)
	}
	_, err := st.CreateScan(ctx, profileOne, in, report)
	if !errors.Is(err, domain.ErrDuplicate) {
		t.Fatalf("second save gave %v, want ErrDuplicate", err)
	}
}

func TestStore_ARowFromAnotherProfileIsNotFoundRatherThanForbidden(t *testing.T) {
	st := seeded(t)
	ctx := context.Background()

	if _, err := st.DB().ExecContext(ctx, `INSERT INTO profiles (id, name) VALUES (2, 'second')`); err != nil {
		t.Fatalf("create the second profile: %v", err)
	}
	report := domain.Evaluate(validICS(), "f.ics", corpusOf(t, st), settingsOf(t, st))
	saved, err := st.CreateScan(ctx, profileOne, domain.ScanInput{
		Reference: "MINE", Title: "t", Filename: "f.ics",
		ScanDate: mustDate(t, "2026-07-14"), Source: validICS(),
	}, report)
	if err != nil {
		t.Fatalf("save: %v", err)
	}

	if _, err := st.GetScan(ctx, 2, saved.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("profile 2 read profile 1's report: %v", err)
	}
	others, err := st.ListScans(ctx, 2, 0)
	if err != nil {
		t.Fatalf("list for profile 2: %v", err)
	}
	if len(others) != 0 {
		t.Errorf("profile 2 sees %d of profile 1's reports", len(others))
	}
	if _, err := st.GetRule(ctx, 2, domain.RuleLineBreak); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("profile 2 read profile 1's corpus: %v", err)
	}
	if _, err := st.UpdateRule(ctx, 2, domain.RuleLineBreak, domain.RuleUpdate{
		Title: "x", Tier: domain.TierMust, SpecSection: "3.1", SpecQuote: "q", Ambiguity: "a",
	}); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("profile 2 wrote to profile 1's corpus: %v", err)
	}
}

// A single-column REFERENCES parent(id) does not enforce tenancy: it lets a row
// of profile 2 point at a row of profile 1. The composite keys in db/migrations
// are what stop it, and this is the must-fail case that proves they do. The
// read-side isolation test above does not catch it.
func TestStore_CrossTenantInsertMustFail(t *testing.T) {
	st := seeded(t)
	ctx := context.Background()

	if _, err := st.DB().ExecContext(ctx, `INSERT INTO profiles (id, name) VALUES (2, 'second')`); err != nil {
		t.Fatalf("create the second profile: %v", err)
	}
	// Profile 2 gets a corpus row and a report of its own, so the only thing
	// wrong with the insert below is which profile's report it points at.
	if _, err := st.DB().ExecContext(ctx, `
		INSERT INTO lint_rule (profile_id, code, title, tier, spec_section, spec_quote, ambiguity, source)
		VALUES (2, 'LOCAL-RULE', 'a rule of profile 2', 2, '3.1', 'q', 'a', 'user')`); err != nil {
		t.Fatalf("seed profile 2's corpus: %v", err)
	}

	report := domain.Evaluate(validICS(), "f.ics", corpusOf(t, st), settingsOf(t, st))
	mine, err := st.CreateScan(ctx, profileOne, domain.ScanInput{
		Reference: "P1", Title: "t", Filename: "f.ics",
		ScanDate: mustDate(t, "2026-07-14"), Source: validICS(),
	}, report)
	if err != nil {
		t.Fatalf("save profile 1's report: %v", err)
	}

	_, err = st.DB().ExecContext(ctx, `
		INSERT INTO scan_finding (profile_id, scan_id, finding_no, rule_code, line_no, tier)
		VALUES (2, ?, 1, 'LOCAL-RULE', 1, 2)`, mine.ID)
	if err == nil {
		t.Fatal("a finding of profile 2 was attached to profile 1's report; the foreign key is not composite")
	}

	// And the other half of the same shape: a finding of profile 2 pointing at
	// profile 1's rule.
	other, err := st.DB().ExecContext(ctx, `
		INSERT INTO scan_report (profile_id, reference, title, filename, scan_date, source_text,
		                         line_count, finding_count, source)
		VALUES (2, 'P2', 't', 'f.ics', '2026-07-14', 'x', 1, 0, 'user')`)
	if err != nil {
		t.Fatalf("save profile 2's report: %v", err)
	}
	otherID, err := other.LastInsertId()
	if err != nil {
		t.Fatalf("read the new id: %v", err)
	}
	if _, err := st.DB().ExecContext(ctx, `
		INSERT INTO scan_finding (profile_id, scan_id, finding_no, rule_code, line_no, tier)
		VALUES (2, ?, 1, ?, 1, 2)`, otherID, domain.RuleLineBreak); err == nil {
		t.Fatal("a finding of profile 2 cited profile 1's rule")
	}
}

// SQLite has no date type, so scan_date is TEXT with a GLOB shape check. A shape
// check is not a semantic rule: 2026-13-01 passes it. The read path must reject
// what the column let through, rather than handing back a date that does not
// exist.
func TestStore_AStoredDateThatIsNotADateIsAnError(t *testing.T) {
	st := seeded(t)
	ctx := context.Background()

	if _, err := st.DB().ExecContext(ctx, `
		INSERT INTO scan_report (profile_id, reference, title, filename, scan_date, source_text,
		                         line_count, finding_count, source)
		VALUES (?, 'BAD-DATE', 't', 'f.ics', '2026-13-01', 'x', 1, 0, 'user')`, profileOne); err != nil {
		t.Fatalf("the column accepted 2026-13-01, as expected, but the insert failed: %v", err)
	}

	scans, err := st.ListScans(ctx, profileOne, 0)
	if err == nil {
		t.Fatalf("a stored date of 2026-13-01 was read back as %v", scans)
	}
	if !strings.Contains(err.Error(), "month") {
		t.Errorf("the error does not say what was wrong with the date: %v", err)
	}
}

func TestStore_NotFound(t *testing.T) {
	st := seeded(t)
	ctx := context.Background()

	if _, err := st.GetRule(ctx, profileOne, "ICS-NO-SUCH-RULE"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("GetRule gave %v", err)
	}
	if _, err := st.GetScan(ctx, profileOne, 99999); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("GetScan gave %v", err)
	}
	if _, err := st.UpdateSetting(ctx, profileOne, "no_such_setting", 1); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("UpdateSetting gave %v", err)
	}
}

func TestStore_ListScansIsNewestFirstAndCapped(t *testing.T) {
	st := seeded(t)
	ctx := context.Background()
	report := domain.Evaluate(validICS(), "f.ics", corpusOf(t, st), settingsOf(t, st))

	for i, date := range []string{"2026-07-10", "2026-07-14", "2026-07-12"} {
		if _, err := st.CreateScan(ctx, profileOne, domain.ScanInput{
			Reference: fmt.Sprintf("R%d", i), Title: "t", Filename: "f.ics",
			ScanDate: mustDate(t, date), Source: validICS(),
		}, report); err != nil {
			t.Fatalf("save %d: %v", i, err)
		}
	}

	all, err := st.ListScans(ctx, profileOne, 0)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(all) != 3 {
		t.Fatalf("got %d reports", len(all))
	}
	if all[0].ScanDate.String() != "2026-07-14" || all[2].ScanDate.String() != "2026-07-10" {
		t.Errorf("not newest first: %s, %s, %s",
			all[0].ScanDate, all[1].ScanDate, all[2].ScanDate)
	}

	limited, err := st.ListScans(ctx, profileOne, 2)
	if err != nil {
		t.Fatalf("list with a limit: %v", err)
	}
	if len(limited) != 2 {
		t.Errorf("the limit was ignored: %d rows", len(limited))
	}
}

// The corpus in the database is what the checker uses. Retiring a rule through
// the store stops the findings, with no code change: this is the whole claim the
// reference-seed layer makes, exercised end to end through real storage.
func TestStore_RetiringARuleStopsTheFindingsItExplained(t *testing.T) {
	st := seeded(t)
	ctx := context.Background()

	lf := strings.ReplaceAll(validICS(), "\r\n", "\n")
	before := domain.Evaluate(lf, "lf.ics", corpusOf(t, st), settingsOf(t, st))
	if before.Count() == 0 {
		t.Fatal("the fixture produced no finding")
	}
	for _, f := range before.Findings {
		if f.RuleCode != domain.RuleLineBreak {
			t.Fatalf("the fixture also produced %s, so retiring one rule would not empty it", f.RuleCode)
		}
	}

	if _, err := st.SetRuleActive(ctx, profileOne, domain.RuleLineBreak, false); err != nil {
		t.Fatalf("retire: %v", err)
	}
	after := domain.Evaluate(lf, "lf.ics", corpusOf(t, st), settingsOf(t, st))
	if after.Count() != 0 {
		t.Errorf("retiring the rule left %d findings", after.Count())
	}
	if after.RulesConsidered != before.RulesConsidered-1 {
		t.Errorf("the active count went from %d to %d", before.RulesConsidered, after.RulesConsidered)
	}
}

// --- the citations the shipped corpus carries -------------------------------
//
// backend/domain's tests run against a synthetic corpus, so they can prove that
// a DETECTOR supplies the right citation but not what db/seed/reference.sql
// says. These read the real seeded rows, which is where the two rules whose
// citation comes from the corpus row rather than the detector are settled.

func ruleFromSeed(t *testing.T, code string) domain.Rule {
	t.Helper()
	st := seeded(t)
	rules, err := st.ListRules(context.Background(), profileOne, true)
	if err != nil {
		t.Fatalf("list rules: %v", err)
	}
	for _, r := range rules {
		if r.Code == code {
			return r
		}
	}
	t.Fatalf("the reference seed carries no rule %s", code)
	return domain.Rule{}
}

// ICS-T-TZID-ON-UTC asserts two prohibitions: TZID on a UTC value and TZID on a
// DATE value. Section 3.3.5 states only the first. The sentence that covers
// both is in section 3.2.19, the TZID parameter's own definition, so a finding
// about a DATE value quoted a citation that did not contain the requirement it
// was offered as proof of.
func TestReferenceSeed_TZIDOnUTCQuotesASentenceThatCoversBothHalves(t *testing.T) {
	r := ruleFromSeed(t, "ICS-T-TZID-ON-UTC")
	if r.SpecSection != "3.2.19" {
		t.Errorf("spec_section = %q, want 3.2.19", r.SpecSection)
	}
	if !strings.Contains(r.SpecQuote, "DATE properties") {
		t.Errorf("spec_quote = %q; the rule's title prohibits TZID on a DATE, so "+
			"the sentence quoted has to prohibit it", r.SpecQuote)
	}
	if !strings.Contains(r.SpecQuote, "specified in UTC") {
		t.Errorf("spec_quote = %q; the rule's title also prohibits TZID on a UTC "+
			"value", r.SpecQuote)
	}
}

// ICS-S-RRULE-REPEATED is applied to VEVENT, VTODO and VJOURNAL. It used to
// cite 3.6.1, the Event Component, which does not govern the other two.
// Section 3.8.5.3 states the requirement once for all of them.
func TestReferenceSeed_RRULERepeatedCitesTheRRULEDefinition(t *testing.T) {
	r := ruleFromSeed(t, "ICS-S-RRULE-REPEATED")
	if r.SpecSection != "3.8.5.3" {
		t.Errorf("spec_section = %q, want 3.8.5.3 (the RRULE property)", r.SpecSection)
	}
	for _, name := range []string{"VEVENT", "VTODO", "VJOURNAL"} {
		if !strings.Contains(r.SpecQuote, name) {
			t.Errorf("spec_quote = %q does not name %s, which this rule is "+
				"applied to", r.SpecQuote, name)
		}
	}
	if !strings.Contains(r.SpecQuote, "SHOULD NOT be specified more than once") {
		t.Errorf("spec_quote = %q does not state the requirement", r.SpecQuote)
	}
}

// The reference seed ships the read limit. It must not promise a size the save
// path cannot accept.
func TestReferenceSeed_TheSeededReadLimitIsOneTheSavePathCanHonour(t *testing.T) {
	st := seeded(t)
	settings, err := st.ListSettings(context.Background(), profileOne)
	if err != nil {
		t.Fatalf("list settings: %v", err)
	}
	resolved := domain.LintSettingsFrom(settings)
	if resolved.MaxFileBytes > domain.MaxSourceChars {
		t.Errorf("the seed ships max_file_bytes = %d, but a report on a file "+
			"longer than %d characters can never be saved",
			resolved.MaxFileBytes, domain.MaxSourceChars)
	}
}

// Two processes starting against the same brand-new file both migrate it. The
// check that decides whether a migration is needed and the act of applying it
// have to be one transaction, or both decide to apply 0001 and the loser dies
// on the ledger's UNIQUE constraint with a raw driver error on its first run.
func TestMigrate_TwoConnectionsAgainstOneFreshFileApplyItOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "race.db")
	const n = 6

	stores := make([]*SQLite, n)
	for i := range stores {
		st, err := Open(context.Background(), path)
		if err != nil {
			t.Fatalf("open %d: %v", i, err)
		}
		defer st.Close()
		stores[i] = st
	}

	var wg sync.WaitGroup
	applied := make([][]string, n)
	errs := make([]error, n)
	start := make(chan struct{})
	for i, st := range stores {
		wg.Add(1)
		go func(i int, st *SQLite) {
			defer wg.Done()
			<-start
			applied[i], errs[i] = Migrate(context.Background(), st.DB())
		}(i, st)
	}
	close(start)
	wg.Wait()

	ran := 0
	for i := range stores {
		if errs[i] != nil {
			t.Errorf("connection %d failed to migrate a fresh database: %v", i, errs[i])
		}
		ran += len(applied[i])
	}
	if t.Failed() {
		return
	}
	// Every migration ran exactly once across all of them.
	var rows int
	if err := stores[0].DB().QueryRowContext(context.Background(),
		`SELECT count(*) FROM schema_migrations`).Scan(&rows); err != nil {
		t.Fatalf("count schema_migrations: %v", err)
	}
	if ran != rows {
		t.Errorf("%d migration(s) reported as applied across %d connections, but "+
			"schema_migrations holds %d row(s)", ran, n, rows)
	}
}
