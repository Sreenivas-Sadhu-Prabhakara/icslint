package domain

import (
	"strings"
	"testing"
)

func TestEvaluate_AFileThatBreaksNothingProducesNoFinding(t *testing.T) {
	rep := Evaluate(validFile(), "clean.ics", testCorpus(t), testSettings())
	assertHits(t, rep, nil)
	if !rep.Clean() {
		t.Errorf("Clean() = false for a file with %d finding(s)", rep.Count())
	}
	if rep.LineCount != 11 {
		t.Errorf("LineCount = %d, want 11", rep.LineCount)
	}
	if rep.RulesConsidered != len(AllRuleCodes) {
		t.Errorf("RulesConsidered = %d, want %d", rep.RulesConsidered, len(AllRuleCodes))
	}
}

func TestEvaluate_LocalTimesUnderAZoneTheFileNeverDefines(t *testing.T) {
	rep := Evaluate(timeZoneFile(), "zones.ics", testCorpus(t), testSettings())
	assertHits(t, rep, []hit{
		{7, RuleTZIDNoVTimezone},
		{8, RuleDTEndBeforeStart},
		{8, RuleTZIDNoVTimezone},
	})
}

func TestEvaluate_TZIDOnAValueAlreadyInUTC(t *testing.T) {
	rep := Evaluate(tzidOnUTCFile(), "utc.ics", testCorpus(t), testSettings())
	assertHits(t, rep, []hit{{16, RuleTZIDOnUTC}})
}

func TestEvaluate_TheDTSTARTInsideASTANDARDBlockIsNotFloatingTime(t *testing.T) {
	// The zone-definition sub-components are where a zone is defined, so their
	// DTSTART is required to be a local time with no reference. Reporting it
	// would be reporting the specification for obeying itself, and it would
	// bury the one real finding this file has.
	rep := Evaluate(tzidOnUTCFile(), "utc.ics", testCorpus(t), testSettings())
	for _, f := range rep.Findings {
		if f.RuleCode == RuleFloatingTime {
			t.Errorf("line %d reported as floating time inside a zone definition", f.Line)
		}
	}
}

func TestEvaluate_ATZIDFromAGlobalRegistryIsNotLookedUpInTheFile(t *testing.T) {
	rep := Evaluate(globalTZIDFile(), "global.ics", testCorpus(t), testSettings())
	assertHits(t, rep, nil)
}

func TestEvaluate_ManyFaultsAtOnce(t *testing.T) {
	rep := Evaluate(brokenFile(), "broken.ics", testCorpus(t), testSettings())
	assertHits(t, rep, []hit{
		{1, RuleProdIDMissing},
		{1, RuleUnclosedComponent},
		{3, RuleUnclosedComponent},
		{4, RuleUIDNoDomain},
		{5, RuleDTStampNotUTC},
		{6, RuleTZIDNoVTimezone},
		{6, RuleTZIDOnUTC},
		{7, RuleFloatingTime},
		{7, RuleDTEndTypeMismatch},
		{8, RuleUntilAndCount},
		{8, RuleUntilTypeMismatch},
		{9, RuleUnclosedComponent},
	})
}

func TestEvaluate_AFoldedPropertyDoesNotShiftTheLinesBelowIt(t *testing.T) {
	// This is the anchoring test. DTSTART is on physical line 10 and DTEND on
	// 11, three lines after a property that was folded across 7, 8 and 9. An
	// unfolding pass that renumbered as it went would report 8 and 9 here, and
	// nothing else in the report would look wrong.
	rep := Evaluate(foldedFile(), "folded.ics", testCorpus(t), testSettings())
	assertHits(t, rep, []hit{
		{10, RuleFloatingTime},
		{11, RuleFloatingTime},
	})
}

func TestEvaluate_EveryBareLineFeedIsReported(t *testing.T) {
	rep := Evaluate(lfFile(), "lf.ics", testCorpus(t), testSettings())
	want := []hit{}
	for line := 1; line <= 9; line++ {
		want = append(want, hit{line, RuleLineBreak})
	}
	assertHits(t, rep, want)
}

func TestEvaluate_FourWaysOneContentLineFailsToBeOne(t *testing.T) {
	rep := Evaluate(malformedLinesFile(), "malformed.ics", testCorpus(t), testSettings())
	assertHits(t, rep, []hit{
		{8, RuleBadName},
		{9, RuleNoNameSeparator},
		{10, RuleParamDQuote},
		{11, RuleControlChar},
	})
}

func TestEvaluate_RequiredAndRepeatedProperties(t *testing.T) {
	rep := Evaluate(missingPropertiesFile(), "missing.ics", testCorpus(t), testSettings())
	assertHits(t, rep, []hit{
		{1, RuleVersionMissing},
		{3, RuleDTStampMissing},
		{3, RuleUIDMissing},
		{3, RuleDTStartMissing},
		{5, RulePropertyRepeated},
	})
}

func TestEvaluate_AComponentWithNoCalendarAroundIt(t *testing.T) {
	rep := Evaluate(noCalendarFile(), "fragment.ics", testCorpus(t), testSettings())
	assertHits(t, rep, []hit{
		{1, RuleNotVCalendar},
		{5, RuleNotVCalendar},
	})
}

func TestEvaluate_ACalendarWithNothingInIt(t *testing.T) {
	rep := Evaluate(emptyCalendarFile(), "empty-calendar.ics", testCorpus(t), testSettings())
	assertHits(t, rep, []hit{{1, RuleNoComponent}})
}

func TestEvaluate_ValuesInAFormTheSpecificationDoesNotDefine(t *testing.T) {
	rep := Evaluate(badValueFile(), "values.ics", testCorpus(t), testSettings())
	assertHits(t, rep, []hit{
		{7, RuleUTCOffset},
		{8, RuleTimeValueNotACalendarDate},
	})
}

func TestEvaluate_TwoValuesThatCannotBeOrderedOfflineAreNotOrdered(t *testing.T) {
	// DTSTART is written with an offset and DTEND in UTC. Putting them in order
	// needs a reading of the offset form the specification does not define, so
	// the checker says nothing about their order rather than guessing.
	rep := Evaluate(badValueFile(), "values.ics", testCorpus(t), testSettings())
	for _, f := range rep.Findings {
		if f.RuleCode == RuleDTEndBeforeStart {
			t.Errorf("two values in different forms were ordered anyway, on line %d", f.Line)
		}
	}
}

func TestEvaluate_RecurrenceBounds(t *testing.T) {
	rep := Evaluate(recurrenceFile(), "recurrence.ics", testCorpus(t), testSettings())
	assertHits(t, rep, []hit{
		{8, RuleUntilNotUTC},
		{9, RuleRRuleRepeated},
	})
}

func TestEvaluate_BothSidesOfTheLineLengthBoundary(t *testing.T) {
	// A line of exactly 75 octets is inside the limit and a line of 76 is not.
	// Only asserting the second would leave an off-by-one that reports every
	// long-ish line unnoticed.
	rep := Evaluate(longLineFile(), "long.ics", testCorpus(t), testSettings())
	assertHits(t, rep, []hit{{9, RuleLineTooLong}})
}

func TestEvaluate_TheOctetCountIsBytesNotCharacters(t *testing.T) {
	// 40 Devanagari characters are 120 octets. A checker counting runes would
	// call this line short.
	line := "SUMMARY:" + strings.Repeat("क", 40)
	src := ics(
		"BEGIN:VCALENDAR",
		"VERSION:2.0",
		"PRODID:-//example//icslint fixture//EN",
		"BEGIN:VEVENT",
		"UID:20260101T090000Z-d@example.com",
		"DTSTAMP:20260101T090000Z",
		"DTSTART:20260714T090000Z",
		line,
		"END:VEVENT",
		"END:VCALENDAR",
	)
	rep := Evaluate(src, "devanagari.ics", testCorpus(t), testSettings())
	assertHits(t, rep, []hit{{8, RuleLineTooLong}})
}

// --- the corpus is what decides ---------------------------------------------

func TestEvaluate_ARetiredRuleProducesNoFinding(t *testing.T) {
	rules := []Rule{}
	for i, code := range AllRuleCodes {
		rules = append(rules, Rule{
			ID: int64(i + 1), Code: code, Title: code, Tier: tierForCode(code),
			SpecSection: "3.1", SpecQuote: "q", Ambiguity: "a",
			Active: code != RuleLineBreak, Source: SourceSeed,
		})
	}
	rep := Evaluate(lfFile(), "lf.ics", NewRuleSet(rules), testSettings())
	assertHits(t, rep, nil)
	if rep.RulesConsidered != len(AllRuleCodes)-1 {
		t.Errorf("RulesConsidered = %d, want %d", rep.RulesConsidered, len(AllRuleCodes)-1)
	}
}

func TestEvaluate_AnEmptyCorpusProducesNoFinding(t *testing.T) {
	// Not a curiosity: it is the proof that the corpus is load-bearing rather
	// than documentation beside the code. With no rules there is nothing to
	// report, however broken the file is.
	rep := Evaluate(brokenFile(), "broken.ics", NewRuleSet(nil), testSettings())
	assertHits(t, rep, nil)
	if rep.RulesConsidered != 0 {
		t.Errorf("RulesConsidered = %d, want 0", rep.RulesConsidered)
	}
}

func TestEvaluate_TheTierComesFromTheCorpusRowNotFromTheCode(t *testing.T) {
	// Somebody decides a bare line feed is not worth reporting as a
	// well-formedness error and moves it to the SHOULD tier. The report has to
	// follow them.
	rules := []Rule{{
		ID: 1, Code: RuleLineBreak, Title: "line breaks are CRLF", Tier: TierShould,
		SpecSection: "3.1", SpecQuote: "q", Ambiguity: "a", Active: true, Source: SourceUser,
	}}
	rep := Evaluate(lfFile(), "lf.ics", NewRuleSet(rules), testSettings())
	if rep.CountAtTier(TierShould) != 9 {
		t.Errorf("tier 3 count = %d, want 9", rep.CountAtTier(TierShould))
	}
	if rep.CountAtTier(TierWellFormed) != 0 {
		t.Errorf("tier 4 count = %d, want 0", rep.CountAtTier(TierWellFormed))
	}
	worst, any := rep.Worst()
	if !any || worst != TierShould {
		t.Errorf("Worst() = %v, %v; want %v, true", worst, any, TierShould)
	}
	if got := rep.Findings[0].RuleTitle; got != "line breaks are CRLF" {
		t.Errorf("the finding took the title %q, not the corpus row's", got)
	}
}

func TestEvaluate_ATierOutsideTheScaleIsCountedApartAndNotRenderedAsANumber(t *testing.T) {
	rules := []Rule{{
		ID: 1, Code: RuleLineBreak, Title: "t", Tier: Tier(9),
		SpecSection: "3.1", SpecQuote: "q", Ambiguity: "a", Active: true, Source: SourceUser,
	}}
	rep := Evaluate(lfFile(), "lf.ics", NewRuleSet(rules), testSettings())
	if rep.TierCounts[0] != 9 {
		t.Errorf("findings outside the scale = %d, want 9", rep.TierCounts[0])
	}
	if got := Tier(9).Label(); got != "outside the four-way scale" {
		t.Errorf("Tier(9).Label() = %q", got)
	}
}

// --- degenerate inputs -------------------------------------------------------

func TestEvaluate_AnEmptyFileIsReportedAsEmptyNotAsClean(t *testing.T) {
	rep := Evaluate("", "empty.ics", testCorpus(t), testSettings())
	assertHits(t, rep, []hit{{1, RuleNotVCalendar}})
	if rep.Clean() {
		t.Error("an empty file was reported as clean")
	}
	if !strings.Contains(rep.Findings[0].Detail, "no content line") {
		t.Errorf("detail = %q", rep.Findings[0].Detail)
	}
}

func TestEvaluate_AFileOverTheSizeLimitIsNotReportedAsClean(t *testing.T) {
	settings := testSettings()
	settings.MaxFileBytes = 20
	rep := Evaluate(validFile(), "big.ics", testCorpus(t), settings)
	if !rep.TooLarge {
		t.Fatal("TooLarge = false for a file over the limit")
	}
	if rep.Clean() {
		t.Error("a file nothing looked at was reported as clean")
	}
	if rep.Count() != 0 || rep.LineCount != 0 {
		t.Errorf("a file that was not read produced %d finding(s) over %d line(s)", rep.Count(), rep.LineCount)
	}
	if rep.LimitBytes != 20 || rep.SizeBytes != len(validFile()) {
		t.Errorf("the report does not say what was measured against what: %d vs %d", rep.SizeBytes, rep.LimitBytes)
	}
}

func TestEvaluate_BothSidesOfTheFindingsCap(t *testing.T) {
	settings := testSettings()
	settings.MaxFindings = 9
	rep := Evaluate(lfFile(), "lf.ics", testCorpus(t), settings)
	if rep.Truncated {
		t.Error("a report of exactly the cap was marked truncated")
	}
	if rep.Count() != 9 {
		t.Errorf("count = %d, want 9", rep.Count())
	}

	settings.MaxFindings = 4
	rep = Evaluate(lfFile(), "lf.ics", testCorpus(t), settings)
	if !rep.Truncated || rep.TruncatedAt != 4 {
		t.Errorf("Truncated = %v at %d, want true at 4", rep.Truncated, rep.TruncatedAt)
	}
	if rep.Count() != 4 {
		t.Errorf("count = %d, want 4", rep.Count())
	}
	if rep.CountAtTier(TierWellFormed) != 4 {
		t.Errorf("the tier counts were not recounted after truncation: %d", rep.CountAtTier(TierWellFormed))
	}
}

func TestEvaluate_TheReportIsTheSameEveryTime(t *testing.T) {
	// The detectors collect into maps in two places. A report that came out in
	// a different order on a second run could not be compared against a saved
	// one, and the demo seed's own check rests on it.
	first := Evaluate(brokenFile(), "broken.ics", testCorpus(t), testSettings())
	for i := 0; i < 20; i++ {
		again := Evaluate(brokenFile(), "broken.ics", testCorpus(t), testSettings())
		got, want := hitsOf(again), hitsOf(first)
		for j := range want {
			if got[j] != want[j] {
				t.Fatalf("run %d differs at finding %d: %v vs %v", i, j, got[j], want[j])
			}
		}
	}
}

func TestEvaluate_TheExcerptIsTheLineTheFindingPointsAt(t *testing.T) {
	rep := Evaluate(malformedLinesFile(), "malformed.ics", testCorpus(t), testSettings())
	for _, f := range rep.Findings {
		if f.Line < 1 {
			t.Errorf("%s has no line", f.RuleCode)
			continue
		}
		lines := SplitLines(malformedLinesFile())
		want := lines[f.Line-1].Text
		if f.Excerpt != want {
			t.Errorf("%s on line %d quotes %q, and the line reads %q", f.RuleCode, f.Line, f.Excerpt, want)
		}
	}
}

func TestEvaluate_ALongExcerptIsCutAtTheSettingAndSaysSo(t *testing.T) {
	settings := testSettings()
	settings.ExcerptChars = 20
	rep := Evaluate(longLineFile(), "long.ics", testCorpus(t), settings)
	if len(rep.Findings) != 1 {
		t.Fatalf("got %d findings", len(rep.Findings))
	}
	got := rep.Findings[0].Excerpt
	if !strings.HasSuffix(got, "…") {
		t.Errorf("a truncated excerpt does not say it was truncated: %q", got)
	}
	if n := len([]rune(got)); n != 21 {
		t.Errorf("excerpt is %d runes, want 20 plus the ellipsis", n)
	}
}
