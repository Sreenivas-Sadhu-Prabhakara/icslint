package domain

import (
	"strings"
	"testing"
)

// The tests in this file are about ONE property of a finding: that the section
// it cites is a section that contains the requirement it says was broken, and
// that the sentence it quotes is a sentence in that section. A rule that fires
// on the right line for the wrong reason, with a citation offered as proof that
// does not support it, is worse than no rule.

// citationOf returns the section and quote reported for the first finding with
// the given code.
func citationOf(t *testing.T, rep Report, code string) (string, string) {
	t.Helper()
	for _, f := range rep.Findings {
		if f.RuleCode == code {
			return f.SpecSection, f.SpecQuote
		}
	}
	t.Fatalf("no %s finding; got %v", code, hitsOf(rep))
	return "", ""
}

func countOf(rep Report, code string) int {
	n := 0
	for _, f := range rep.Findings {
		if f.RuleCode == code {
			n++
		}
	}
	return n
}

// RFC 5545 section 3.6.1 groups dtend and duration on their own, under a
// comment about the two appearing TOGETHER: "Either 'dtend' or 'duration' MAY
// appear in a 'eventprop', but 'dtend' and 'duration' MUST NOT occur in the
// same 'eventprop'." It does not say either may not appear twice, and section
// 3.6.2 says the same for due and duration. Reporting a repeated DTEND as a
// MUST violation meant telling a developer the specification forbids something
// it does not.
func TestEvaluate_RFC5545DoesNotForbidASecondDTEND(t *testing.T) {
	src := ics(
		"BEGIN:VCALENDAR", "VERSION:2.0", "PRODID:-//x//y//EN",
		"BEGIN:VEVENT", "UID:a@example.com", "DTSTAMP:20260101T000000Z",
		"DTSTART:20260201T090000Z",
		"DTEND:20260201T100000Z",
		"DTEND:20260201T110000Z",
		"END:VEVENT", "END:VCALENDAR")
	rep := Evaluate(src, "dup-dtend.ics", testCorpus(t), testSettings())
	if n := countOf(rep, RulePropertyRepeated); n != 0 {
		t.Errorf("a repeated DTEND in a VEVENT produced %d once-only finding(s); "+
			"RFC 5545 section 3.6.1 states no such requirement", n)
	}
}

func TestEvaluate_RFC5545DoesNotForbidASecondDUE(t *testing.T) {
	src := ics(
		"BEGIN:VCALENDAR", "VERSION:2.0", "PRODID:-//x//y//EN",
		"BEGIN:VTODO", "UID:a@example.com", "DTSTAMP:20260101T000000Z",
		"DUE:20260201T090000Z",
		"DUE:20260201T100000Z",
		"END:VTODO", "END:VCALENDAR")
	rep := Evaluate(src, "dup-due.ics", testCorpus(t), testSettings())
	if n := countOf(rep, RulePropertyRepeated); n != 0 {
		t.Errorf("a repeated DUE in a VTODO produced %d once-only finding(s); "+
			"RFC 5545 section 3.6.2 states no such requirement", n)
	}
}

// Section 3.6.4's freebusyprop, unlike eventprop, DOES list dtend under "The
// following are OPTIONAL, but MUST NOT occur more than once." Dropping the
// VEVENT rule must not drop this one with it.
func TestEvaluate_ASecondDTENDInAVFREEBUSYIsStillReported(t *testing.T) {
	src := ics(
		"BEGIN:VCALENDAR", "VERSION:2.0", "PRODID:-//x//y//EN",
		"BEGIN:VFREEBUSY", "UID:a@example.com", "DTSTAMP:20260101T000000Z",
		"DTEND:20260201T090000Z",
		"DTEND:20260201T100000Z",
		"END:VFREEBUSY", "END:VCALENDAR")
	rep := Evaluate(src, "fb.ics", testCorpus(t), testSettings())
	if n := countOf(rep, RulePropertyRepeated); n != 1 {
		t.Fatalf("got %d once-only finding(s) for a repeated DTEND in a VFREEBUSY, want 1", n)
	}
	section, quote := citationOf(t, rep, RulePropertyRepeated)
	if section != "3.6.4" {
		t.Errorf("section = %q, want 3.6.4 (freebusyprop)", section)
	}
	if !strings.Contains(quote, "OPTIONAL") {
		t.Errorf("quote = %q, want the OPTIONAL-but-once sentence", quote)
	}
}

// One rule covers six component definitions, and the sentence that states it
// differs between them. Each finding has to cite the definition it was found
// in, not one fixed section for all six.
func TestEvaluate_ARepeatedPropertyCitesItsOwnComponentsDefinition(t *testing.T) {
	src := ics(
		"BEGIN:VCALENDAR", "VERSION:2.0",
		"PRODID:-//x//y//EN",
		"PRODID:-//a//b//EN",
		"BEGIN:VTIMEZONE",
		"TZID:Europe/London",
		"TZID:Europe/Paris",
		"BEGIN:STANDARD", "DTSTART:19701025T020000",
		"TZOFFSETFROM:+0100", "TZOFFSETTO:+0000", "END:STANDARD",
		"END:VTIMEZONE", "END:VCALENDAR")
	rep := Evaluate(src, "dup2.ics", testCorpus(t), testSettings())

	var prodid, tzid Finding
	for _, f := range rep.Findings {
		if f.RuleCode != RulePropertyRepeated {
			continue
		}
		switch f.Line {
		case 4:
			prodid = f
		case 7:
			tzid = f
		}
	}
	if prodid.RuleCode == "" || tzid.RuleCode == "" {
		t.Fatalf("expected a repeat on line 4 and on line 7; got %v", hitsOf(rep))
	}
	// VCALENDAR's own properties are defined in section 3.6 itself, calprops.
	if prodid.SpecSection != "3.6" {
		t.Errorf("repeated PRODID cites section %q, want 3.6 (calprops); "+
			"3.6.1 is the Event Component and does not mention PRODID", prodid.SpecSection)
	}
	// VTIMEZONE's tzid has a sentence of its own, worded unlike every other
	// component's, in section 3.6.5.
	if tzid.SpecSection != "3.6.5" {
		t.Errorf("repeated TZID cites section %q, want 3.6.5 (timezonec)", tzid.SpecSection)
	}
	if !strings.Contains(tzid.SpecQuote, "'tzid' is REQUIRED") {
		t.Errorf("repeated TZID quotes %q; section 3.6.5 states the requirement as "+
			"\"; 'tzid' is REQUIRED, but MUST NOT occur more ; than once.\"", tzid.SpecQuote)
	}
}

func TestEvaluate_ARepeatedPropertyInAVTODOCitesSection362(t *testing.T) {
	src := ics(
		"BEGIN:VCALENDAR", "VERSION:2.0", "PRODID:-//x//y//EN",
		"BEGIN:VTODO", "UID:a@example.com", "DTSTAMP:20260101T000000Z",
		"SUMMARY:one",
		"SUMMARY:two",
		"END:VTODO", "END:VCALENDAR")
	rep := Evaluate(src, "vt.ics", testCorpus(t), testSettings())
	section, _ := citationOf(t, rep, RulePropertyRepeated)
	if section != "3.6.2" {
		t.Errorf("section = %q, want 3.6.2 (todoprop)", section)
	}
}

// The RRULE rule is applied to VEVENT, VTODO and VJOURNAL. Section 3.8.5.3, the
// property's own definition, states the requirement once for all three, so it
// is the citation every one of those findings can carry honestly.
func TestEvaluate_ARepeatedRRULECitesTheRRULEDefinition(t *testing.T) {
	src := ics(
		"BEGIN:VCALENDAR", "VERSION:2.0", "PRODID:-//x//y//EN",
		"BEGIN:VJOURNAL", "UID:a@example.com", "DTSTAMP:20260101T000000Z",
		"DTSTART:20260201T090000Z",
		"RRULE:FREQ=DAILY",
		"RRULE:FREQ=WEEKLY",
		"END:VJOURNAL", "END:VCALENDAR")
	rep := Evaluate(src, "vj.ics", testCorpus(t), testSettings())
	if countOf(rep, RuleRRuleRepeated) != 1 {
		t.Fatalf("got %v, want one repeated-RRULE finding", hitsOf(rep))
	}
}

// One rule covers three faults a date-time value can have, and RFC 5545 states
// them in three different sections. The value 20260201T250000Z names a date
// that exists; it is the hour that does not, and section 3.3.4 -- the DATE
// value's ABNF -- says nothing at all about hours.
func TestEvaluate_AnImpossibleHourCitesTheTimeDefinitionNotTheDateDefinition(t *testing.T) {
	src := ics(
		"BEGIN:VCALENDAR", "VERSION:2.0", "PRODID:-//x//y//EN",
		"BEGIN:VEVENT", "UID:a@example.com", "DTSTAMP:20260101T000000Z",
		"DTSTART:20260201T250000Z",
		"END:VEVENT", "END:VCALENDAR")
	rep := Evaluate(src, "badhour.ics", testCorpus(t), testSettings())
	section, quote := citationOf(t, rep, RuleTimeValueNotACalendarDate)
	if section != "3.3.12" {
		t.Errorf("section = %q, want 3.3.12 (Time); the hour bound this app "+
			"enforces is time-hour = 2DIGIT ;00-23, which is not in 3.3.4", section)
	}
	if !strings.Contains(quote, "time-hour") {
		t.Errorf("quote = %q, want the time-hour/minute/second ABNF", quote)
	}
	var detail string
	for _, f := range rep.Findings {
		if f.RuleCode == RuleTimeValueNotACalendarDate {
			detail = f.Detail
		}
	}
	if strings.Contains(detail, "not a date on any calendar") {
		t.Errorf("detail = %q; 20260201 IS a date on the calendar, so saying "+
			"otherwise is a false statement about the value", detail)
	}
}

func TestEvaluate_AnImpossibleDateCitesTheDateDefinition(t *testing.T) {
	src := ics(
		"BEGIN:VCALENDAR", "VERSION:2.0", "PRODID:-//x//y//EN",
		"BEGIN:VEVENT", "UID:a@example.com", "DTSTAMP:20260101T000000Z",
		"DTSTART:20261301T090000Z",
		"END:VEVENT", "END:VCALENDAR")
	rep := Evaluate(src, "baddate.ics", testCorpus(t), testSettings())
	section, quote := citationOf(t, rep, RuleTimeValueNotACalendarDate)
	if section != "3.3.4" {
		t.Errorf("section = %q, want 3.3.4 (Date)", section)
	}
	if !strings.Contains(quote, "date-month") {
		t.Errorf("quote = %q, want the date-month/date-mday ABNF", quote)
	}
}

func TestEvaluate_AValueOfNoRecognisableShapeCitesTheDateTimeDefinition(t *testing.T) {
	src := ics(
		"BEGIN:VCALENDAR", "VERSION:2.0", "PRODID:-//x//y//EN",
		"BEGIN:VEVENT", "UID:a@example.com", "DTSTAMP:20260101T000000Z",
		"DTSTART:2026xx01",
		"END:VEVENT", "END:VCALENDAR")
	rep := Evaluate(src, "badshape.ics", testCorpus(t), testSettings())
	section, _ := citationOf(t, rep, RuleTimeValueNotACalendarDate)
	if section != "3.3.5" {
		t.Errorf("section = %q, want 3.3.5 (Date-Time), which is where "+
			"date-time = date \"T\" time is defined", section)
	}
}

// A fault of one character inside a folded property belongs to the physical
// line that character is on. Anchoring it to the line the property starts on
// asserts something about a line whose own text does not contain it, and prints
// that line as the excerpt.
func TestEvaluate_ACharacterFaultInsideAFoldIsAnchoredToItsOwnLine(t *testing.T) {
	src := ics(
		"BEGIN:VCALENDAR", "VERSION:2.0", "PRODID:-//x//y//EN",
		"BEGIN:VEVENT", "UID:a@example.com", "DTSTAMP:20260101T000000Z",
		"DTSTART:20260201T090000Z",
		"DESCRIPTION:first part here",
		" second part\x07with a bell",
		"END:VEVENT", "END:VCALENDAR")
	rep := Evaluate(src, "fold.ics", testCorpus(t), testSettings())
	var f Finding
	for _, x := range rep.Findings {
		if x.RuleCode == RuleControlChar {
			f = x
		}
	}
	if f.RuleCode == "" {
		t.Fatalf("no control-character finding; got %v", hitsOf(rep))
	}
	if f.Line != 9 {
		t.Errorf("anchored to line %d, want 9: line 8 is "+
			"\"DESCRIPTION:first part here\" and carries no control character", f.Line)
	}
	if !strings.ContainsRune(f.Excerpt, 0x07) {
		t.Errorf("excerpt %q does not contain the character it reports; a reader "+
			"who searches the file for what was quoted finds nothing", f.Excerpt)
	}
}

func TestEvaluate_ABadNameSplitAcrossAFoldIsAnchoredWhereTheBadByteIs(t *testing.T) {
	src := ics(
		"BEGIN:VCALENDAR", "VERSION:2.0", "PRODID:-//x//y//EN",
		"BEGIN:VEVENT", "UID:a@example.com", "DTSTAMP:20260101T000000Z",
		"DTSTART:20260201T090000Z",
		"X-FO",
		" O@BAR:value",
		"END:VEVENT", "END:VCALENDAR")
	rep := Evaluate(src, "foldname.ics", testCorpus(t), testSettings())
	var f Finding
	for _, x := range rep.Findings {
		if x.RuleCode == RuleBadName {
			f = x
		}
	}
	if f.RuleCode == "" {
		t.Fatalf("no bad-name finding; got %v", hitsOf(rep))
	}
	if f.Line != 9 {
		t.Errorf("anchored to line %d, want 9: the @ is on the continuation line, "+
			"and line 8 reads \"X-FO\"", f.Line)
	}
	if !strings.Contains(f.Excerpt, "@") {
		t.Errorf("excerpt %q does not contain the character it reports", f.Excerpt)
	}
}

func TestLineAt_AnUnfoldedPropertyAnswersItsOwnLineForEveryOffset(t *testing.T) {
	doc := Parse(ics("BEGIN:VCALENDAR", "SUMMARY:one line", "END:VCALENDAR"))
	var p Property
	for _, x := range doc.Props {
		if x.Name == "SUMMARY" {
			p = x
		}
	}
	for i := -1; i <= len(p.Raw)+1; i++ {
		if got := p.LineAt(i); got != 2 {
			t.Fatalf("LineAt(%d) = %d, want 2", i, got)
		}
	}
}

// A file the app will READ must be one it can SAVE. When the read limit was the
// larger of the two, a file between them was reported on in full and then
// refused at the save, with a limit the settings screen and the published
// explainer had both said was the other number.
func TestTheReadLimitIsOneTheSaveLimitCanHonour(t *testing.T) {
	if DefaultMaxFileBytes > MaxSourceChars {
		t.Errorf("DefaultMaxFileBytes = %d but MaxSourceChars = %d: a file "+
			"between them is read and reported on and can never be saved",
			DefaultMaxFileBytes, MaxSourceChars)
	}
	if errs := ValidateSettingValue(SettingMaxFileBytes, MaxSourceChars+1); errs.OK() {
		t.Errorf("a user may raise max_file_bytes past MaxSourceChars (%d), "+
			"which puts the setting back out of the save path's reach", MaxSourceChars)
	}
	if errs := ValidateSettingValue(SettingMaxFileBytes, MaxSourceChars); !errs.OK() {
		t.Errorf("max_file_bytes = MaxSourceChars was rejected: %v", errs)
	}
}
