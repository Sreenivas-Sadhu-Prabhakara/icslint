package domain

import (
	"strings"
	"testing"
)

func TestScanInput_AReferenceReservedForTheSampleReportsIsRefused(t *testing.T) {
	// The interface labels a report whose reference starts with the marker as
	// sample data. If a real report could wear that label, the marker would
	// stop meaning anything in either direction.
	in := ScanInput{
		Reference: SampleReferencePrefix + "9999",
		Title:     "My own file",
		Filename:  "mine.ics",
		ScanDate:  Date{Year: 2026, Month: 7, Day: 14},
		Source:    validFile(),
	}
	errs := in.Validate()
	if _, ok := errs["reference"]; !ok {
		t.Fatalf("a %s reference was accepted for a real report: %v", SampleReferencePrefix, errs)
	}
	lower := ScanInput{
		Reference: strings.ToLower(SampleReferencePrefix) + "1",
		Title:     "t", Filename: "f.ics",
		ScanDate: Date{Year: 2026, Month: 7, Day: 14}, Source: "x",
	}
	if _, ok := lower.Validate()["reference"]; !ok {
		t.Error("the marker was matched case-sensitively, so a lower-case one slips through")
	}
}

func TestScanInput_EveryFieldIsChecked(t *testing.T) {
	cases := []struct {
		name  string
		in    ScanInput
		field string
	}{
		{"no reference", ScanInput{Title: "t", Filename: "f", ScanDate: Date{2026, 7, 14}, Source: "x"}, "reference"},
		{"reference too long", ScanInput{Reference: strings.Repeat("r", 41), Title: "t", Filename: "f", ScanDate: Date{2026, 7, 14}, Source: "x"}, "reference"},
		{"no title", ScanInput{Reference: "R1", Filename: "f", ScanDate: Date{2026, 7, 14}, Source: "x"}, "title"},
		{"no filename", ScanInput{Reference: "R1", Title: "t", ScanDate: Date{2026, 7, 14}, Source: "x"}, "filename"},
		{"no date", ScanInput{Reference: "R1", Title: "t", Filename: "f", Source: "x"}, "scanDate"},
		{"no content", ScanInput{Reference: "R1", Title: "t", Filename: "f", ScanDate: Date{2026, 7, 14}}, "source"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			errs := c.in.Validate()
			if _, ok := errs[c.field]; !ok {
				t.Errorf("no error on %q; got %v", c.field, errs)
			}
		})
	}
}

func TestScanInput_AGoodOneIsAccepted(t *testing.T) {
	in := ScanInput{
		Reference: "TEAM-2026-07", Title: "Team calendar export", Filename: "team.ics",
		ScanDate: Date{Year: 2026, Month: 7, Day: 14}, Source: validFile(),
	}
	if errs := in.Validate(); !errs.OK() {
		t.Errorf("a good input was refused: %v", errs)
	}
}

func TestRuleUpdate_ATierOutsideTheScaleIsRefusedByName(t *testing.T) {
	// The column CHECK only says tier >= 1, deliberately: the upper bound is a
	// rule about a scale this app defines, and it belongs where it can be
	// answered with a message naming the field instead of a driver error.
	u := RuleUpdate{Title: "t", Tier: Tier(9), SpecSection: "3.1", SpecQuote: "q", Ambiguity: "a"}
	errs := u.Validate()
	if _, ok := errs["tier"]; !ok {
		t.Errorf("tier 9 was accepted: %v", errs)
	}
	u.Tier = Tier(0)
	if _, ok := u.Validate()["tier"]; !ok {
		t.Error("tier 0 was accepted")
	}
	for tier := TierLowest; tier <= TierHighest; tier++ {
		u.Tier = Tier(tier)
		if errs := u.Validate(); !errs.OK() {
			t.Errorf("tier %d was refused: %v", tier, errs)
		}
	}
}

func TestRuleUpdate_LengthsAreCountedInCharactersNotBytes(t *testing.T) {
	// The column constraint uses SQL length(), which counts characters. A
	// validator counting bytes would refuse a title the column would accept,
	// for any language that is not ASCII.
	u := RuleUpdate{
		Title:       strings.Repeat("क", MaxRuleTitleChars),
		Tier:        TierMust,
		SpecSection: "3.1",
		SpecQuote:   "q",
		Ambiguity:   "a",
	}
	if errs := u.Validate(); !errs.OK() {
		t.Errorf("a title of exactly the limit in characters was refused: %v", errs)
	}
	u.Title = strings.Repeat("क", MaxRuleTitleChars+1)
	if _, ok := u.Validate()["title"]; !ok {
		t.Error("a title one character over the limit was accepted")
	}
}

func TestValidateSettingValue(t *testing.T) {
	if errs := ValidateSettingValue(SettingMaxFindings, 0); errs.OK() {
		t.Error("zero was accepted")
	}
	if errs := ValidateSettingValue(SettingExcerptChars, 5000); errs.OK() {
		t.Error("an excerpt limit of 5000 was accepted")
	}
	if errs := ValidateSettingValue(SettingMaxFindings, 200); !errs.OK() {
		t.Errorf("a sensible value was refused: %v", errs)
	}
}

func TestLintSettingsFrom_AMissingOrZeroRowFallsBackRatherThanDisablingTheLimit(t *testing.T) {
	got := LintSettingsFrom(nil)
	if got.MaxFindings != DefaultMaxFindings || got.MaxFileBytes != DefaultMaxFileBytes || got.ExcerptChars != DefaultExcerptChars {
		t.Errorf("an unseeded database produced %+v", got)
	}
	got = LintSettingsFrom([]Setting{
		{Key: SettingMaxFindings, ValueInt: 0},
		{Key: SettingExcerptChars, ValueInt: 40},
		{Key: "something_else", ValueInt: 7},
	})
	if got.MaxFindings != DefaultMaxFindings {
		t.Errorf("a zero row turned the cap off: %d", got.MaxFindings)
	}
	if got.ExcerptChars != 40 {
		t.Errorf("a real row was ignored: %d", got.ExcerptChars)
	}
}

func TestRuleSet_LookupSkipsARetiredRule(t *testing.T) {
	set := NewRuleSet([]Rule{
		{Code: "A", Active: true},
		{Code: "B", Active: false},
	})
	if _, ok := set.Lookup("A"); !ok {
		t.Error("an active rule was not found")
	}
	if _, ok := set.Lookup("B"); ok {
		t.Error("a retired rule was found")
	}
	if set.Len() != 2 {
		t.Errorf("Len = %d, want 2: a retired rule is still in the corpus", set.Len())
	}
}

func TestSource_IsDefault(t *testing.T) {
	if !SourceSeed.IsDefault() || SourceUser.IsDefault() {
		t.Error("provenance is the wrong way round")
	}
	if SourceSeed.Valid() != true || Source("other").Valid() {
		t.Error("Valid accepted something other than seed or user")
	}
}

func TestReportText_ShapeAndTierColumn(t *testing.T) {
	rep := Evaluate(timeZoneFile(), "zones.ics", testCorpus(t), testSettings())
	out := rep.Text(TextOptions{})
	first := strings.SplitN(out, "\n", 2)[0]
	if !strings.HasPrefix(first, "zones.ics:7: ") {
		t.Errorf("the first line does not start with file and line: %q", first)
	}
	if !strings.Contains(first, RuleTZIDNoVTimezone) {
		t.Errorf("the rule code is not on the line: %q", first)
	}
	if !strings.Contains(out, "3 findings over 10 lines") {
		t.Errorf("no summary line:\n%s", out)
	}
	if strings.Contains(out, "[") {
		t.Error("the renderer emitted an escape code")
	}
}

func TestReportText_VerboseCarriesTheCitationAndTheAmbiguity(t *testing.T) {
	rep := Evaluate(timeZoneFile(), "zones.ics", testCorpus(t), testSettings())
	out := rep.Text(TextOptions{Verbose: true})
	if !strings.Contains(out, "RFC 5545 section 3.1: quoted sentence for") {
		t.Errorf("no citation in the verbose output:\n%s", out)
	}
	if !strings.Contains(out, "leaves open: what is left undecided by") {
		t.Errorf("no ambiguity in the verbose output:\n%s", out)
	}
}

func TestReportText_AFileThatWasNotReadDoesNotLookClean(t *testing.T) {
	settings := testSettings()
	settings.MaxFileBytes = 10
	rep := Evaluate(validFile(), "big.ics", testCorpus(t), settings)
	out := rep.Text(TextOptions{})
	if !strings.Contains(out, "nothing was checked") {
		t.Errorf("the output of an unread file does not say so:\n%s", out)
	}
	if strings.Contains(out, "0 findings") {
		t.Errorf("the output of an unread file reads like a clean report:\n%s", out)
	}
}

func TestReportByRule_MostFirstThenByCode(t *testing.T) {
	rep := Evaluate(brokenFile(), "broken.ics", testCorpus(t), testSettings())
	counts := rep.ByRule()
	if len(counts) == 0 {
		t.Fatal("no counts")
	}
	if counts[0].Code != RuleUnclosedComponent || counts[0].Count != 3 {
		t.Errorf("first row = %+v, want 3 of %s", counts[0], RuleUnclosedComponent)
	}
	for i := 1; i < len(counts); i++ {
		if counts[i-1].Count < counts[i].Count {
			t.Errorf("rows are not in descending order at %d: %+v", i, counts)
		}
	}
}
