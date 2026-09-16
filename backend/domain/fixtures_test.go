package domain

import (
	"strings"
	"testing"
)

// The fixtures.
//
// Every one of them is a small .ics file written by hand, with the physical
// line numbers counted by hand beside it, so that a test can assert the exact
// rule code AND the exact line every finding lands on. A checker that finds the
// right problem on the wrong line is telling the reader something false, and a
// line number is the one thing in a report nobody can sanity-check by eye.
//
// ics() joins the lines with CRLF and terminates the last one, which is what
// section 3.1 asks for, so a fixture reports a line-break problem only when it
// is written to.

func ics(lines ...string) string {
	return strings.Join(lines, "\r\n") + "\r\n"
}

// A file that breaks nothing. It exists so that "no findings" is a result this
// suite has actually seen, rather than a state nothing ever reaches.
func validFile() string {
	return ics(
		/* 1 */ "BEGIN:VCALENDAR",
		/* 2 */ "VERSION:2.0",
		/* 3 */ "PRODID:-//example//icslint fixture//EN",
		/* 4 */ "BEGIN:VEVENT",
		/* 5 */ "UID:20260101T090000Z-1@example.com",
		/* 6 */ "DTSTAMP:20260101T090000Z",
		/* 7 */ "DTSTART:20260714T090000Z",
		/* 8 */ "DTEND:20260714T100000Z",
		/* 9 */ "SUMMARY:Quarterly review",
		/* 10 */ "END:VEVENT",
		/* 11 */ "END:VCALENDAR",
	)
}

// Two local times under a zone this file never defines, with the end before the
// start.
func timeZoneFile() string {
	return ics(
		/* 1 */ "BEGIN:VCALENDAR",
		/* 2 */ "VERSION:2.0",
		/* 3 */ "PRODID:-//example//icslint fixture//EN",
		/* 4 */ "BEGIN:VEVENT",
		/* 5 */ "UID:20260101T090000Z-2@example.com",
		/* 6 */ "DTSTAMP:20260101T090000Z",
		/* 7 */ "DTSTART;TZID=Asia/Kolkata:20260714T090000",
		/* 8 */ "DTEND;TZID=Asia/Kolkata:20260714T083000",
		/* 9 */ "END:VEVENT",
		/* 10 */ "END:VCALENDAR",
	)
}

// A TZID applied to a value that is already in UTC, in a file that does carry
// the VTIMEZONE. Only the first half is a violation.
func tzidOnUTCFile() string {
	return ics(
		/* 1 */ "BEGIN:VCALENDAR",
		/* 2 */ "VERSION:2.0",
		/* 3 */ "PRODID:-//example//icslint fixture//EN",
		/* 4 */ "BEGIN:VTIMEZONE",
		/* 5 */ "TZID:Asia/Kolkata",
		/* 6 */ "BEGIN:STANDARD",
		/* 7 */ "DTSTART:19700101T000000",
		/* 8 */ "TZOFFSETFROM:+0530",
		/* 9 */ "TZOFFSETTO:+0530",
		/* 10 */ "TZNAME:IST",
		/* 11 */ "END:STANDARD",
		/* 12 */ "END:VTIMEZONE",
		/* 13 */ "BEGIN:VEVENT",
		/* 14 */ "UID:20260101T090000Z-3@example.com",
		/* 15 */ "DTSTAMP:20260101T090000Z",
		/* 16 */ "DTSTART;TZID=Asia/Kolkata:20260714T090000Z",
		/* 17 */ "DURATION:PT1H",
		/* 18 */ "END:VEVENT",
		/* 19 */ "END:VCALENDAR",
	)
}

// A TZID beginning with a solidus names a globally defined registry rather than
// a VTIMEZONE in this file, so the missing-VTIMEZONE rule must not fire.
func globalTZIDFile() string {
	return ics(
		/* 1 */ "BEGIN:VCALENDAR",
		/* 2 */ "VERSION:2.0",
		/* 3 */ "PRODID:-//example//icslint fixture//EN",
		/* 4 */ "BEGIN:VEVENT",
		/* 5 */ "UID:20260101T090000Z-4@example.com",
		/* 6 */ "DTSTAMP:20260101T090000Z",
		/* 7 */ "DTSTART;TZID=/example.com/Asia-Kolkata:20260714T090000",
		/* 8 */ "END:VEVENT",
		/* 9 */ "END:VCALENDAR",
	)
}

// Several faults at once, including an END that closes the wrong component.
func brokenFile() string {
	return ics(
		/* 1 */ "BEGIN:VCALENDAR",
		/* 2 */ "VERSION:2.0",
		/* 3 */ "BEGIN:VEVENT",
		/* 4 */ "UID:no-domain-here",
		/* 5 */ "DTSTAMP:20260101T090000",
		/* 6 */ "DTSTART;TZID=Europe/Paris:20260714",
		/* 7 */ "DTEND:20260714T100000",
		/* 8 */ "RRULE:FREQ=WEEKLY;COUNT=5;UNTIL=20260801T000000",
		/* 9 */ "END:VCALENDAR",
	)
}

// A property folded across three physical lines, followed by two more
// properties. The anchors for those two are what this fixture is for.
func foldedFile() string {
	return ics(
		/* 1 */ "BEGIN:VCALENDAR",
		/* 2 */ "VERSION:2.0",
		/* 3 */ "PRODID:-//example//icslint fixture//EN",
		/* 4 */ "BEGIN:VEVENT",
		/* 5 */ "UID:20260101T090000Z-6@example.com",
		/* 6 */ "DTSTAMP:20260101T090000Z",
		/* 7 */ "DESCRIPTION:This description is folded across three lines so that",
		/* 8 */ " the anchor for the property after it is still counted from the",
		/* 9 */ " physical line it is written on.",
		/* 10 */ "DTSTART:20260714T090000",
		/* 11 */ "DTEND:20260714T100000",
		/* 12 */ "END:VEVENT",
		/* 13 */ "END:VCALENDAR",
	)
}

// The same content with a bare LF after every line.
func lfFile() string {
	return strings.Join([]string{
		"BEGIN:VCALENDAR",
		"VERSION:2.0",
		"PRODID:-//example//icslint fixture//EN",
		"BEGIN:VEVENT",
		"UID:20260101T090000Z-7@example.com",
		"DTSTAMP:20260101T090000Z",
		"DTSTART:20260714T090000Z",
		"END:VEVENT",
		"END:VCALENDAR",
	}, "\n") + "\n"
}

// Four ways one content line can fail to be one.
func malformedLinesFile() string {
	return ics(
		/* 1 */ "BEGIN:VCALENDAR",
		/* 2 */ "VERSION:2.0",
		/* 3 */ "PRODID:-//example//icslint fixture//EN",
		/* 4 */ "BEGIN:VEVENT",
		/* 5 */ "UID:20260101T090000Z-8@example.com",
		/* 6 */ "DTSTAMP:20260101T090000Z",
		/* 7 */ "DTSTART:20260714T090000Z",
		/* 8 */ "X BAD NAME:a value",
		/* 9 */ "THISLINEHASNOCOLON",
		/* 10 */ "ORGANIZER;CN=Ja\"ne Doe:mailto:jane@example.com",
		/* 11 */ "SUMMARY:a bellhere",
		/* 12 */ "END:VEVENT",
		/* 13 */ "END:VCALENDAR",
	)
}

// Required properties missing, and one that may appear only once appearing
// twice.
func missingPropertiesFile() string {
	return ics(
		/* 1 */ "BEGIN:VCALENDAR",
		/* 2 */ "PRODID:-//example//icslint fixture//EN",
		/* 3 */ "BEGIN:VEVENT",
		/* 4 */ "SUMMARY:First summary",
		/* 5 */ "SUMMARY:Second summary",
		/* 6 */ "END:VEVENT",
		/* 7 */ "END:VCALENDAR",
	)
}

// A component with no calendar object around it.
func noCalendarFile() string {
	return ics(
		/* 1 */ "BEGIN:VEVENT",
		/* 2 */ "UID:20260101T090000Z-9@example.com",
		/* 3 */ "DTSTAMP:20260101T090000Z",
		/* 4 */ "DTSTART:20260714T090000Z",
		/* 5 */ "END:VEVENT",
	)
}

// A calendar object with nothing in it.
func emptyCalendarFile() string {
	return ics(
		/* 1 */ "BEGIN:VCALENDAR",
		/* 2 */ "VERSION:2.0",
		/* 3 */ "PRODID:-//example//icslint fixture//EN",
		/* 4 */ "END:VCALENDAR",
	)
}

// A value in the form the specification forbids, and a value that has the right
// shape and names no day on any calendar.
func badValueFile() string {
	return ics(
		/* 1 */ "BEGIN:VCALENDAR",
		/* 2 */ "VERSION:2.0",
		/* 3 */ "PRODID:-//example//icslint fixture//EN",
		/* 4 */ "BEGIN:VEVENT",
		/* 5 */ "UID:20260101T090000Z-a@example.com",
		/* 6 */ "DTSTAMP:20260101T090000Z",
		/* 7 */ "DTSTART:20260714T090000-0500",
		/* 8 */ "DTEND:20261301T100000Z",
		/* 9 */ "END:VEVENT",
		/* 10 */ "END:VCALENDAR",
	)
}

// Two recurrence rules, the first of them bounded by a local time where the
// specification requires UTC.
func recurrenceFile() string {
	return ics(
		/* 1 */ "BEGIN:VCALENDAR",
		/* 2 */ "VERSION:2.0",
		/* 3 */ "PRODID:-//example//icslint fixture//EN",
		/* 4 */ "BEGIN:VEVENT",
		/* 5 */ "UID:20260101T090000Z-b@example.com",
		/* 6 */ "DTSTAMP:20260101T090000Z",
		/* 7 */ "DTSTART:20260714T090000Z",
		/* 8 */ "RRULE:FREQ=WEEKLY;UNTIL=20261231T235900",
		/* 9 */ "RRULE:FREQ=MONTHLY;COUNT=3",
		/* 10 */ "END:VEVENT",
		/* 11 */ "END:VCALENDAR",
	)
}

// One line over 75 octets, and one of exactly 75, so both sides of the boundary
// are exercised rather than only the wrong one.
func longLineFile() string {
	// 12 octets of name and colon, then enough characters to reach the length
	// named in the comment beside each line.
	exactly75 := "SUMMARY:" + strings.Repeat("x", 75-len("SUMMARY:"))
	tooLong := "LOCATION:" + strings.Repeat("y", 76-len("LOCATION:"))
	return ics(
		/* 1 */ "BEGIN:VCALENDAR",
		/* 2 */ "VERSION:2.0",
		/* 3 */ "PRODID:-//example//icslint fixture//EN",
		/* 4 */ "BEGIN:VEVENT",
		/* 5 */ "UID:20260101T090000Z-c@example.com",
		/* 6 */ "DTSTAMP:20260101T090000Z",
		/* 7 */ "DTSTART:20260714T090000Z",
		/* 8 */ exactly75,
		/* 9 */ tooLong,
		/* 10 */ "END:VEVENT",
		/* 11 */ "END:VCALENDAR",
	)
}

// --- the corpus a domain test evaluates against -----------------------------

// tierForCode is the convention codes.go documents: the letter after ICS- says
// which tier the shipped corpus puts the rule in. A store test asserts that the
// rows in db/seed/reference.sql agree with it, so the corpus this package is
// tested against and the corpus that ships cannot drift apart silently.
func tierForCode(code string) Tier {
	switch {
	case strings.HasPrefix(code, "ICS-W-"):
		return TierWellFormed
	case strings.HasPrefix(code, "ICS-M-"):
		return TierMust
	case strings.HasPrefix(code, "ICS-T-"):
		return TierTimeShift
	case strings.HasPrefix(code, "ICS-S-"):
		return TierShould
	default:
		return 0
	}
}

// testCorpus is every rule this package can produce a finding for, active, with
// the tiers the convention gives them.
func testCorpus(t *testing.T) RuleSet {
	t.Helper()
	rules := make([]Rule, 0, len(AllRuleCodes))
	for i, code := range AllRuleCodes {
		tier := tierForCode(code)
		if tier == 0 {
			t.Fatalf("rule code %q does not follow the tier-prefix convention", code)
		}
		rules = append(rules, Rule{
			ID:          int64(i + 1),
			Code:        code,
			Title:       "requirement for " + code,
			Tier:        tier,
			SpecSection: "3.1",
			SpecQuote:   "quoted sentence for " + code,
			Ambiguity:   "what is left undecided by " + code,
			Active:      true,
			Source:      SourceSeed,
		})
	}
	return NewRuleSet(rules)
}

func testSettings() LintSettings {
	return LintSettings{
		MaxFindings:  DefaultMaxFindings,
		MaxFileBytes: DefaultMaxFileBytes,
		ExcerptChars: DefaultExcerptChars,
	}
}

// hit is one expected finding: a rule code on a line.
type hit struct {
	line int
	code string
}

func hitsOf(rep Report) []hit {
	out := make([]hit, 0, len(rep.Findings))
	for _, f := range rep.Findings {
		out = append(out, hit{line: f.Line, code: f.RuleCode})
	}
	return out
}

func assertHits(t *testing.T, rep Report, want []hit) {
	t.Helper()
	got := hitsOf(rep)
	if len(got) != len(want) {
		t.Errorf("got %d finding(s), want %d", len(got), len(want))
		for i, g := range got {
			t.Logf("  got[%d]  line %d  %s  -- %s", i, g.line, g.code, rep.Findings[i].Detail)
		}
		for i, w := range want {
			t.Logf("  want[%d] line %d  %s", i, w.line, w.code)
		}
		return
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("finding %d: got line %d %s, want line %d %s (detail: %s)",
				i+1, got[i].line, got[i].code, want[i].line, want[i].code, rep.Findings[i].Detail)
		}
	}
}
