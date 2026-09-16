package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Sreenivas-Sadhu-Prabhakara/icslint/backend/domain"
)

// A logger that goes nowhere, so a deliberately failing store does not print a
// stack of noise into the test output.
func quietLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func newTestServer(t *testing.T) (http.Handler, *fakeStore) {
	t.Helper()
	store := newFakeStore()
	return NewServer(store, WithLogger(quietLogger())), store
}

func do(t *testing.T, h http.Handler, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var reader io.Reader
	if body != nil {
		switch b := body.(type) {
		case string:
			reader = strings.NewReader(b)
		default:
			raw, err := json.Marshal(b)
			if err != nil {
				t.Fatalf("marshal request: %v", err)
			}
			reader = bytes.NewReader(raw)
		}
	}
	req := httptest.NewRequest(method, path, reader)
	if reader != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var out T
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode %s: %v", rec.Body.String(), err)
	}
	return out
}

func fieldErrors(t *testing.T, rec *httptest.ResponseRecorder) map[string]string {
	t.Helper()
	var body struct {
		Errors map[string]string `json:"errors"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode error body %s: %v", rec.Body.String(), err)
	}
	if len(body.Errors) == 0 {
		t.Fatalf("a %d carried no field errors: %s", rec.Code, rec.Body.String())
	}
	return body.Errors
}

// A file with a bare line feed after every line: nine content lines, nine
// findings, and nothing else wrong with it.
func lfSource() string {
	return strings.Join([]string{
		"BEGIN:VCALENDAR",
		"VERSION:2.0",
		"PRODID:-//example//api test//EN",
		"BEGIN:VEVENT",
		"UID:20260101T090000Z-api@example.com",
		"DTSTAMP:20260101T090000Z",
		"DTSTART:20260714T090000Z",
		"END:VEVENT",
		"END:VCALENDAR",
	}, "\n") + "\n"
}

func crlfSource() string {
	return strings.ReplaceAll(lfSource(), "\n", "\r\n")
}

// --- health and routing ------------------------------------------------------

func TestHealth_CountsTheCorpusRatherThanEchoingAConstant(t *testing.T) {
	h, _ := newTestServer(t)
	rec := do(t, h, http.MethodGet, "/api/health", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	body := decode[healthResponse](t, rec)
	if body.Status != "ok" || body.Rules != len(domain.AllRuleCodes) {
		t.Errorf("health = %+v, want ok with %d rules", body, len(domain.AllRuleCodes))
	}
}

func TestRouting_EveryFailureUnderAPIIsJSON(t *testing.T) {
	h, _ := newTestServer(t)

	rec := do(t, h, http.MethodGet, "/api/no-such-thing", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status %d", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "application/json") {
		t.Errorf("Content-Type %q; a client that parses every response as JSON gets plain text", got)
	}
	fieldErrors(t, rec)

	rec = do(t, h, http.MethodDelete, "/api/rules", nil)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status %d", rec.Code)
	}
	fieldErrors(t, rec)
}

// --- the corpus --------------------------------------------------------------

func TestListRules_CarriesProvenanceAndTheCitation(t *testing.T) {
	h, _ := newTestServer(t)
	rec := do(t, h, http.MethodGet, "/api/rules", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	body := decode[rulesResponse](t, rec)
	if len(body.Rules) != len(domain.AllRuleCodes) {
		t.Fatalf("got %d rules, want %d", len(body.Rules), len(domain.AllRuleCodes))
	}
	first := body.Rules[0]
	if !first.IsDefault || first.Source != string(domain.SourceSeed) {
		t.Errorf("a shipped rule does not say so on the wire: %+v", first)
	}
	if first.SpecReference == "" || first.SpecQuote == "" || first.Ambiguity == "" {
		t.Errorf("a rule reached the wire without its citation: %+v", first)
	}
	if first.TierLabel == "" || !first.TierKnown {
		t.Errorf("the tier reached the wire as a bare number: %+v", first)
	}
}

func TestListRules_RetiredRulesAreOnlyIncludedWhenAsked(t *testing.T) {
	h, store := newTestServer(t)
	if _, err := store.SetRuleActive(t.Context(), 1, domain.RuleLineBreak, false); err != nil {
		t.Fatalf("retire: %v", err)
	}

	active := decode[rulesResponse](t, do(t, h, http.MethodGet, "/api/rules", nil))
	all := decode[rulesResponse](t, do(t, h, http.MethodGet, "/api/rules?includeRetired=true", nil))
	if len(all.Rules) == 0 {
		t.Fatal("no rules at all")
	}
	if len(active.Rules) != len(all.Rules)-1 {
		t.Errorf("active %d, all %d", len(active.Rules), len(all.Rules))
	}
}

func TestUpdateRule_HappyPathFlipsProvenance(t *testing.T) {
	h, _ := newTestServer(t)
	rec := do(t, h, http.MethodPut, "/api/rules/"+domain.RuleLineBreak, map[string]any{
		"title":       "line breaks are CRLF",
		"tier":        3,
		"specSection": "3.1",
		"specQuote":   "Content lines are delimited by a line break",
		"ambiguity":   "where one line stops is the reader's guess",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	body := decode[ruleResponse](t, rec)
	if body.Rule.Tier != 3 || body.Rule.TierLabel != domain.TierShould.Label() {
		t.Errorf("tier = %d %q", body.Rule.Tier, body.Rule.TierLabel)
	}
	if body.Rule.IsDefault || body.Rule.Source != string(domain.SourceUser) {
		t.Errorf("a written row still says it is a shipped default: %+v", body.Rule)
	}
}

func TestUpdateRule_BadInputIsA400KeyedByField(t *testing.T) {
	h, _ := newTestServer(t)

	cases := []struct {
		name  string
		body  any
		field string
	}{
		{"a tier outside the scale", map[string]any{
			"title": "t", "tier": 9, "specSection": "3.1", "specQuote": "q", "ambiguity": "a"}, "tier"},
		{"an empty title", map[string]any{
			"title": "", "tier": 2, "specSection": "3.1", "specQuote": "q", "ambiguity": "a"}, "title"},
		{"a missing field", map[string]any{
			"title": "t", "specSection": "3.1", "specQuote": "q", "ambiguity": "a"}, "tier"},
		{"an over-long section", map[string]any{
			"title": "t", "tier": 2, "specSection": strings.Repeat("9", 40), "specQuote": "q", "ambiguity": "a"}, "specSection"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := do(t, h, http.MethodPut, "/api/rules/"+domain.RuleLineBreak, c.body)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
			}
			if _, ok := fieldErrors(t, rec)[c.field]; !ok {
				t.Errorf("no message on %q: %s", c.field, rec.Body.String())
			}
		})
	}
}

func TestUpdateRule_UnknownFieldsAreRejected(t *testing.T) {
	// A client sending "section" instead of "specSection" should be told it was
	// misspelled, not have the citation silently blanked.
	h, _ := newTestServer(t)
	rec := do(t, h, http.MethodPut, "/api/rules/"+domain.RuleLineBreak,
		`{"title":"t","tier":2,"specSection":"3.1","specQuote":"q","ambiguity":"a","section":"3.1"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if _, ok := fieldErrors(t, rec)["body"]; !ok {
		t.Errorf("no message on the body: %s", rec.Body.String())
	}
}

func TestUpdateRule_AnUnknownCodeIsA404(t *testing.T) {
	h, _ := newTestServer(t)
	rec := do(t, h, http.MethodPut, "/api/rules/ICS-NO-SUCH-RULE", map[string]any{
		"title": "t", "tier": 2, "specSection": "3.1", "specQuote": "q", "ambiguity": "a"})
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
}

func TestSetRuleActive(t *testing.T) {
	h, _ := newTestServer(t)
	rec := do(t, h, http.MethodPut, "/api/rules/"+domain.RuleLineBreak+"/active",
		map[string]any{"active": false})
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if body := decode[ruleResponse](t, rec); body.Rule.Active {
		t.Error("the rule is still active")
	}

	rec = do(t, h, http.MethodPut, "/api/rules/"+domain.RuleLineBreak+"/active", map[string]any{})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("a missing active flag gave %d", rec.Code)
	}
	if _, ok := fieldErrors(t, rec)["active"]; !ok {
		t.Errorf("no message on active: %s", rec.Body.String())
	}
}

// --- settings ----------------------------------------------------------------

func TestUpdateSetting_RangeIsCheckedAtTheBoundary(t *testing.T) {
	h, _ := newTestServer(t)

	rec := do(t, h, http.MethodPut, "/api/settings/"+domain.SettingExcerptChars,
		map[string]any{"valueInt": 0})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("zero was accepted: %d", rec.Code)
	}
	rec = do(t, h, http.MethodPut, "/api/settings/"+domain.SettingExcerptChars,
		map[string]any{"valueInt": 5000})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("5000 characters of excerpt was accepted: %d", rec.Code)
	}
	rec = do(t, h, http.MethodPut, "/api/settings/"+domain.SettingExcerptChars,
		map[string]any{"valueInt": 60})
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	body := decode[settingResponse](t, rec)
	if body.Setting.ValueInt != 60 || body.Setting.IsDefault {
		t.Errorf("setting = %+v", body.Setting)
	}
}

// --- checking ----------------------------------------------------------------

func TestCheck_ReportsTheFindingsWithTheirLines(t *testing.T) {
	h, _ := newTestServer(t)
	rec := do(t, h, http.MethodPost, "/api/checks", map[string]any{
		"filename": "team.ics", "source": lfSource(),
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	body := decode[reportResponse](t, rec).Report
	if body.FindingCount != 9 {
		t.Fatalf("got %d findings, want 9", body.FindingCount)
	}
	if body.Clean {
		t.Error("a file with nine findings was reported as clean")
	}
	for i, f := range body.Findings {
		if f.Line != i+1 {
			t.Errorf("finding %d anchors at line %d, want %d", i+1, f.Line, i+1)
		}
		if f.RuleCode != domain.RuleLineBreak {
			t.Errorf("finding %d is %s", i+1, f.RuleCode)
		}
		if f.SpecReference == "" || f.Ambiguity == "" {
			t.Errorf("finding %d reached the wire without its citation: %+v", i+1, f)
		}
	}
	if body.Text == "" || !strings.Contains(body.Text, "team.ics:1:") {
		t.Errorf("the report's text form is missing or unanchored: %q", body.Text)
	}
}

func TestCheck_AFileThatBreaksNothingIsReportedAsClean(t *testing.T) {
	h, _ := newTestServer(t)
	rec := do(t, h, http.MethodPost, "/api/checks", map[string]any{
		"filename": "clean.ics", "source": crlfSource(),
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	body := decode[reportResponse](t, rec).Report
	if body.FindingCount != 0 || !body.Clean {
		t.Errorf("report = %+v", body)
	}
	if body.RulesConsidered != len(domain.AllRuleCodes) {
		t.Errorf("checked against %d rules, want %d", body.RulesConsidered, len(domain.AllRuleCodes))
	}
}

func TestCheck_AnEmptyRequestIsA400KeyedByField(t *testing.T) {
	h, _ := newTestServer(t)
	rec := do(t, h, http.MethodPost, "/api/checks", map[string]any{"filename": "x.ics", "source": ""})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status %d", rec.Code)
	}
	if _, ok := fieldErrors(t, rec)["source"]; !ok {
		t.Errorf("no message on source: %s", rec.Body.String())
	}
}

// A file larger than the setting is not checked, and the response says so rather
// than reporting a clean file.
func TestCheck_AFileOverTheLimitIsNotReportedAsClean(t *testing.T) {
	h, store := newTestServer(t)
	if _, err := store.UpdateSetting(t.Context(), 1, domain.SettingMaxFileBytes, 20); err != nil {
		t.Fatalf("set the limit: %v", err)
	}
	rec := do(t, h, http.MethodPost, "/api/checks", map[string]any{
		"filename": "big.ics", "source": crlfSource(),
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	body := decode[reportResponse](t, rec).Report
	if !body.TooLarge {
		t.Fatal("tooLarge = false")
	}
	if body.Clean {
		t.Error("a file nothing read was reported as clean")
	}
	if body.LimitBytes != 20 {
		t.Errorf("the response does not say what it was measured against: %d", body.LimitBytes)
	}
}

// A retired rule stops the findings it explained, through the API, with no code
// change. This is the claim the whole reference-seed layer makes.
func TestCheck_ARetiredRuleStopsAppearing(t *testing.T) {
	h, _ := newTestServer(t)
	before := decode[reportResponse](t, do(t, h, http.MethodPost, "/api/checks",
		map[string]any{"filename": "lf.ics", "source": lfSource()})).Report
	if before.FindingCount == 0 {
		t.Fatal("the fixture produced no finding")
	}

	if rec := do(t, h, http.MethodPut, "/api/rules/"+domain.RuleLineBreak+"/active",
		map[string]any{"active": false}); rec.Code != http.StatusOK {
		t.Fatalf("retire: %d %s", rec.Code, rec.Body.String())
	}

	after := decode[reportResponse](t, do(t, h, http.MethodPost, "/api/checks",
		map[string]any{"filename": "lf.ics", "source": lfSource()})).Report
	if after.FindingCount != 0 {
		t.Errorf("retiring the rule left %d findings", after.FindingCount)
	}
	if after.RulesConsidered != before.RulesConsidered-1 {
		t.Errorf("active rules went from %d to %d", before.RulesConsidered, after.RulesConsidered)
	}
}

// Re-grading a rule changes how the next report is counted, and it takes the
// rule's new wording with it.
func TestCheck_ReGradingARuleChangesTheNextReport(t *testing.T) {
	h, _ := newTestServer(t)
	if rec := do(t, h, http.MethodPut, "/api/rules/"+domain.RuleLineBreak, map[string]any{
		"title": "a line break is CRLF", "tier": 3,
		"specSection": "3.1", "specQuote": "q", "ambiguity": "a",
	}); rec.Code != http.StatusOK {
		t.Fatalf("re-grade: %d %s", rec.Code, rec.Body.String())
	}

	body := decode[reportResponse](t, do(t, h, http.MethodPost, "/api/checks",
		map[string]any{"filename": "lf.ics", "source": lfSource()})).Report
	for _, c := range body.TierCounts {
		switch c.Tier {
		case 3:
			if c.Count != 9 {
				t.Errorf("tier 3 count = %d, want 9", c.Count)
			}
		case 4:
			if c.Count != 0 {
				t.Errorf("tier 4 count = %d, want 0", c.Count)
			}
		}
	}
	if body.Findings[0].RuleTitle != "a line break is CRLF" {
		t.Errorf("the finding carries %q", body.Findings[0].RuleTitle)
	}
}

// --- saving ------------------------------------------------------------------

func TestCreateScan_HappyPath(t *testing.T) {
	h, _ := newTestServer(t)
	rec := do(t, h, http.MethodPost, "/api/scans", map[string]any{
		"reference": "TEAM-2026-07", "title": "Team export", "filename": "team.ics",
		"scanDate": "2026-07-14", "source": lfSource(),
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	body := decode[scanDTO](t, rec)
	if body.ID == 0 || body.FindingCount != 9 || body.IsSample {
		t.Errorf("saved = %+v", body)
	}

	got := decode[scanDTO](t, do(t, h, http.MethodGet, "/api/scans/1", nil))
	if len(got.Findings) != 9 {
		t.Errorf("read back %d findings", len(got.Findings))
	}
	list := decode[scansResponse](t, do(t, h, http.MethodGet, "/api/scans?limit=10", nil))
	if len(list.Scans) != 1 {
		t.Errorf("listed %d reports", len(list.Scans))
	}
}

func TestCreateScan_TheSampleMarkerIsReservedForSampleData(t *testing.T) {
	h, _ := newTestServer(t)
	rec := do(t, h, http.MethodPost, "/api/scans", map[string]any{
		"reference": domain.SampleReferencePrefix + "0009", "title": "Mine", "filename": "mine.ics",
		"scanDate": "2026-07-14", "source": crlfSource(),
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if _, ok := fieldErrors(t, rec)["reference"]; !ok {
		t.Errorf("no message on reference: %s", rec.Body.String())
	}
}

func TestCreateScan_BadInput(t *testing.T) {
	h, _ := newTestServer(t)
	cases := []struct {
		name  string
		body  map[string]any
		field string
	}{
		{"a date that is not one", map[string]any{
			"reference": "R", "title": "t", "filename": "f.ics", "scanDate": "2026-13-01", "source": "x"}, "scanDate"},
		{"no reference", map[string]any{
			"reference": "", "title": "t", "filename": "f.ics", "scanDate": "2026-07-14", "source": "x"}, "reference"},
		{"no content", map[string]any{
			"reference": "R", "title": "t", "filename": "f.ics", "scanDate": "2026-07-14", "source": ""}, "source"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := do(t, h, http.MethodPost, "/api/scans", c.body)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
			}
			if _, ok := fieldErrors(t, rec)[c.field]; !ok {
				t.Errorf("no message on %q: %s", c.field, rec.Body.String())
			}
		})
	}
}

func TestCreateScan_ADuplicateReferenceIsA409(t *testing.T) {
	h, _ := newTestServer(t)
	body := map[string]any{
		"reference": "SAME", "title": "t", "filename": "f.ics",
		"scanDate": "2026-07-14", "source": crlfSource(),
	}
	if rec := do(t, h, http.MethodPost, "/api/scans", body); rec.Code != http.StatusCreated {
		t.Fatalf("first save: %d %s", rec.Code, rec.Body.String())
	}
	rec := do(t, h, http.MethodPost, "/api/scans", body)
	if rec.Code != http.StatusConflict {
		t.Fatalf("second save gave %d: %s", rec.Code, rec.Body.String())
	}
}

func TestCreateScan_ARefusalToSaveWhatIsNotAWholeReport(t *testing.T) {
	h, store := newTestServer(t)

	if _, err := store.UpdateSetting(t.Context(), 1, domain.SettingMaxFileBytes, 20); err != nil {
		t.Fatalf("set the limit: %v", err)
	}
	rec := do(t, h, http.MethodPost, "/api/scans", map[string]any{
		"reference": "R1", "title": "t", "filename": "f.ics",
		"scanDate": "2026-07-14", "source": crlfSource(),
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("a report of a file nothing read was saved: %d", rec.Code)
	}

	if _, err := store.UpdateSetting(t.Context(), 1, domain.SettingMaxFileBytes, domain.DefaultMaxFileBytes); err != nil {
		t.Fatalf("restore the limit: %v", err)
	}
	if _, err := store.UpdateSetting(t.Context(), 1, domain.SettingMaxFindings, 2); err != nil {
		t.Fatalf("set the findings cap: %v", err)
	}
	rec = do(t, h, http.MethodPost, "/api/scans", map[string]any{
		"reference": "R2", "title": "t", "filename": "f.ics",
		"scanDate": "2026-07-14", "source": lfSource(),
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("a report that stops short of the whole list was saved: %d", rec.Code)
	}
	if _, ok := fieldErrors(t, rec)["source"]; !ok {
		t.Errorf("no message on source: %s", rec.Body.String())
	}
}

func TestGetScan_ABadIdIsA400AndAMissingOneIsA404(t *testing.T) {
	h, _ := newTestServer(t)
	if rec := do(t, h, http.MethodGet, "/api/scans/not-a-number", nil); rec.Code != http.StatusBadRequest {
		t.Errorf("status %d", rec.Code)
	}
	if rec := do(t, h, http.MethodGet, "/api/scans/404", nil); rec.Code != http.StatusNotFound {
		t.Errorf("status %d", rec.Code)
	}
}

func TestListScans_ABadLimitIsA400(t *testing.T) {
	h, _ := newTestServer(t)
	if rec := do(t, h, http.MethodGet, "/api/scans?limit=0", nil); rec.Code != http.StatusBadRequest {
		t.Errorf("status %d", rec.Code)
	}
	if rec := do(t, h, http.MethodGet, "/api/scans?limit=abc", nil); rec.Code != http.StatusBadRequest {
		t.Errorf("status %d", rec.Code)
	}
}

// --- failures ----------------------------------------------------------------

// A store failure is a 500 with a JSON body that says nothing about the driver.
// A handler that passed the underlying error through would leak the schema to
// whoever asked.
func TestStoreFailure_IsA500ThatLeaksNothing(t *testing.T) {
	store := newFakeStore()
	store.failWith = errors.New("no such column: lint_rule.secret_column")
	h := NewServer(store, WithLogger(quietLogger()))

	rec := do(t, h, http.MethodGet, "/api/rules", nil)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "secret_column") {
		t.Errorf("the driver error reached the client: %s", rec.Body.String())
	}
	fieldErrors(t, rec)
}

func TestProfileHeader_IsCheckedRatherThanTrusted(t *testing.T) {
	h, _ := newTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "/api/rules", nil)
	req.Header.Set("X-Profile-Id", "not-a-number")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status %d", rec.Code)
	}
	if _, ok := fieldErrors(t, rec)["X-Profile-Id"]; !ok {
		t.Errorf("no message on the header: %s", rec.Body.String())
	}
}

func TestWebUI_IsServedOutsideAPIAndNeverShadowsIt(t *testing.T) {
	store := newFakeStore()
	web := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if _, err := io.WriteString(w, "the interface"); err != nil {
			return
		}
	})
	h := NewServer(store, WithLogger(quietLogger()), WithWebUI(web))

	rec := do(t, h, http.MethodGet, "/", nil)
	if rec.Body.String() != "the interface" {
		t.Errorf("the interface is not served at the root: %q", rec.Body.String())
	}
	rec = do(t, h, http.MethodGet, "/api/health", nil)
	if strings.Contains(rec.Body.String(), "the interface") {
		t.Error("the interface shadowed the API")
	}
}
