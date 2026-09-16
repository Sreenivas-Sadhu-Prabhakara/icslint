package domain

import "testing"

func TestSplitLines_KeepsTheTerminatorEachLineActuallyUsed(t *testing.T) {
	lines := SplitLines("a\r\nb\nc\rd")
	want := []struct {
		number int
		text   string
		brk    LineBreak
	}{
		{1, "a", BreakCRLF},
		{2, "b", BreakLF},
		{3, "c", BreakCR},
		{4, "d", BreakNone},
	}
	if len(lines) != len(want) {
		t.Fatalf("got %d lines, want %d", len(lines), len(want))
	}
	for i, w := range want {
		if lines[i].Number != w.number || lines[i].Text != w.text || lines[i].Break != w.brk {
			t.Errorf("line %d = {%d %q %v}, want {%d %q %v}",
				i, lines[i].Number, lines[i].Text, lines[i].Break, w.number, w.text, w.brk)
		}
	}
}

func TestSplitLines_AnEmptyFileHasNoLines(t *testing.T) {
	if got := SplitLines(""); len(got) != 0 {
		t.Errorf("got %d lines from an empty file", len(got))
	}
}

func TestSplitLines_CountsOctetsNotCharacters(t *testing.T) {
	lines := SplitLines("कख\r\n")
	if len(lines) != 1 {
		t.Fatalf("got %d lines", len(lines))
	}
	if lines[0].Octets != 6 {
		t.Errorf("Octets = %d, want 6 for two three-byte characters", lines[0].Octets)
	}
}

func TestUnfold_RemovesExactlyOneLeadingWhitespaceCharacter(t *testing.T) {
	// The specification's own example: the third continuation line begins with
	// two spaces and one of them is part of the value.
	src := "DESCRIPTION:This is a lo\r\n ng description\r\n  that exists on a long line.\r\n"
	content := Unfold(SplitLines(src))
	if len(content) != 1 {
		t.Fatalf("got %d content lines, want 1", len(content))
	}
	want := "DESCRIPTION:This is a long description that exists on a long line."
	if content[0].Text != want {
		t.Errorf("unfolded to %q, want %q", content[0].Text, want)
	}
	if content[0].Line != 1 || content[0].LastLine != 3 {
		t.Errorf("anchored at %d..%d, want 1..3", content[0].Line, content[0].LastLine)
	}
	if !content[0].Folded {
		t.Error("Folded = false for a line folded across three physical lines")
	}
}

func TestUnfold_AContinuationWithNothingAboveItIsKeptNotDropped(t *testing.T) {
	content := Unfold(SplitLines(" orphaned continuation\r\nUID:a@b\r\n"))
	if len(content) != 2 {
		t.Fatalf("got %d content lines, want 2", len(content))
	}
	if content[0].Line != 1 {
		t.Errorf("the orphan lost its line number: %d", content[0].Line)
	}
}

func TestParseProperty_NameParametersAndValue(t *testing.T) {
	p := ParseProperty(ContentLine{Line: 4, LastLine: 4, Text: `DTSTART;TZID=Asia/Kolkata;VALUE=DATE-TIME:20260714T090000`})
	if p.Name != "DTSTART" {
		t.Errorf("Name = %q", p.Name)
	}
	if len(p.Params) != 2 {
		t.Fatalf("got %d parameters, want 2", len(p.Params))
	}
	if p.ParamValue("tzid") != "Asia/Kolkata" {
		t.Errorf("TZID = %q; parameter names are case-insensitive", p.ParamValue("tzid"))
	}
	if p.Value != "20260714T090000" {
		t.Errorf("Value = %q", p.Value)
	}
	if p.NoSeparator {
		t.Error("NoSeparator = true for a line that has one")
	}
}

func TestParseProperty_AColonInsideAQuotedParameterDoesNotEndTheParameters(t *testing.T) {
	// This is the case a split-on-the-first-colon parser gets wrong, and it
	// gets it wrong silently: the property value comes out as the rest of the
	// URI and the real value is lost.
	p := ParseProperty(ContentLine{Line: 1, LastLine: 1,
		Text: `DESCRIPTION;ALTREP="cid:part1.0001@example.org":The Fall 98 Wild Wizards Conference`})
	if got := p.ParamValue("ALTREP"); got != "cid:part1.0001@example.org" {
		t.Errorf("ALTREP = %q", got)
	}
	if p.Value != "The Fall 98 Wild Wizards Conference" {
		t.Errorf("Value = %q", p.Value)
	}
}

func TestParseProperty_ALineWithNoColonSaysSoRatherThanGuessing(t *testing.T) {
	p := ParseProperty(ContentLine{Line: 9, LastLine: 9, Text: "THISLINEHASNOCOLON"})
	if !p.NoSeparator {
		t.Error("NoSeparator = false")
	}
	if p.Value != "" {
		t.Errorf("Value = %q, want empty", p.Value)
	}
	if p.Line != 9 {
		t.Errorf("Line = %d, want 9", p.Line)
	}
}

func TestParseProperty_ADoubleQuoteInsideAParameterValueIsNoticed(t *testing.T) {
	p := ParseProperty(ContentLine{Line: 1, LastLine: 1, Text: `ORGANIZER;CN=Ja"ne:mailto:a@b`})
	param, ok := p.Param("CN")
	if !ok {
		t.Fatal("no CN parameter")
	}
	if !param.Values[0].InnerQuote {
		t.Error("InnerQuote = false for a value carrying a double quote")
	}
}

func TestParseProperty_AQuotedValueTheLineNeverClosesIsNoticed(t *testing.T) {
	p := ParseProperty(ContentLine{Line: 1, LastLine: 1, Text: `ORGANIZER;CN="never closed`})
	param, ok := p.Param("CN")
	if !ok {
		t.Fatal("no CN parameter")
	}
	if !param.Values[0].UnterminatedQuote {
		t.Error("UnterminatedQuote = false")
	}
}

func TestParseProperty_MultipleParameterValues(t *testing.T) {
	p := ParseProperty(ContentLine{Line: 1, LastLine: 1, Text: `ATTENDEE;MEMBER="a@x.com","b@x.com":mailto:c@x.com`})
	param, ok := p.Param("MEMBER")
	if !ok {
		t.Fatal("no MEMBER parameter")
	}
	if len(param.Values) != 2 {
		t.Fatalf("got %d values, want 2", len(param.Values))
	}
	if param.Values[1].Text != "b@x.com" {
		t.Errorf("second value = %q", param.Values[1].Text)
	}
}

func TestValidName(t *testing.T) {
	cases := map[string]bool{
		"DTSTART":          true,
		"X-WR-CALNAME":     true,
		"LAST-MODIFIED":    true,
		"X-MS-OLK-APPTSEQ": true,
		"":                 false,
		"X BAD NAME":       false,
		"DT_START":         false,
		"DTSTART.":         false,
	}
	for name, want := range cases {
		if got := ValidName(name); got != want {
			t.Errorf("ValidName(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestIsControlChar_HTABIsNotOne(t *testing.T) {
	if IsControlChar('\t') {
		t.Error("HTAB was reported as a control character; section 3.1 excludes it")
	}
	for _, b := range []byte{0x00, 0x07, 0x0A, 0x1F, 0x7F} {
		if !IsControlChar(b) {
			t.Errorf("0x%02X was not reported as a control character", b)
		}
	}
	for _, b := range []byte{' ', 'A', '~'} {
		if IsControlChar(b) {
			t.Errorf("%q was reported as a control character", b)
		}
	}
}

func TestParse_BuildsTheComponentTreeWithLineNumbers(t *testing.T) {
	doc := Parse(tzidOnUTCFile())
	if len(doc.Roots) != 1 {
		t.Fatalf("got %d roots", len(doc.Roots))
	}
	cal := doc.Roots[0]
	if cal.Name != "VCALENDAR" || cal.BeginLine != 1 || cal.EndLine != 19 {
		t.Errorf("VCALENDAR = %s %d..%d", cal.Name, cal.BeginLine, cal.EndLine)
	}
	if len(cal.Children) != 2 {
		t.Fatalf("got %d children, want VTIMEZONE and VEVENT", len(cal.Children))
	}
	tz, ok := cal.Child("VTIMEZONE")
	if !ok || tz.BeginLine != 4 || tz.EndLine != 12 {
		t.Errorf("VTIMEZONE = %v", tz)
	}
	std, ok := tz.Child("STANDARD")
	if !ok || std.BeginLine != 6 || std.EndLine != 11 {
		t.Errorf("STANDARD = %v", std)
	}
	if std.Parent != tz {
		t.Error("STANDARD is not nested inside VTIMEZONE")
	}
	ev, ok := cal.Child("VEVENT")
	if !ok {
		t.Fatal("no VEVENT")
	}
	start, ok := ev.Prop("DTSTART")
	if !ok || start.Line != 16 {
		t.Errorf("DTSTART is on line %d, want 16", start.Line)
	}
}

func TestParse_AnEndThatClosesTheWrongComponentIsRecorded(t *testing.T) {
	doc := Parse(brokenFile())
	kinds := map[StructureKind]int{}
	for _, s := range doc.Structure {
		kinds[s.Kind]++
	}
	if kinds[StructureMismatched] != 1 {
		t.Errorf("mismatched ENDs = %d, want 1", kinds[StructureMismatched])
	}
	if kinds[StructureUnclosed] != 2 {
		t.Errorf("unclosed BEGINs = %d, want 2", kinds[StructureUnclosed])
	}
}

func TestParse_AnEndWithNoBeginIsRecorded(t *testing.T) {
	doc := Parse(ics("END:VEVENT"))
	if len(doc.Structure) != 1 || doc.Structure[0].Kind != StructureUnopened {
		t.Fatalf("structure = %+v", doc.Structure)
	}
	if doc.Structure[0].Line != 1 {
		t.Errorf("line = %d, want 1", doc.Structure[0].Line)
	}
}

func TestClassifyTime(t *testing.T) {
	cases := map[string]TimeForm{
		"20260714":             FormDate,
		"20260714T090000":      FormFloating,
		"20260714T090000Z":     FormUTC,
		"19980119T230000-0800": FormOffset,
		"19980119T230000+0530": FormOffset,
		"":                     FormUnknown,
		"2026-07-14":           FormUnknown,
		"20260714T0900":        FormUnknown,
		"PT1H":                 FormUnknown,
		"20260714T090000ZZ":    FormUnknown,
	}
	for value, want := range cases {
		if got := ClassifyTime(value); got != want {
			t.Errorf("ClassifyTime(%q) = %v, want %v", value, got, want)
		}
	}
}

func TestDateValid_TheShapeCheckIsNotTheSemanticRule(t *testing.T) {
	// 20261301 has exactly the right shape and there is no thirteenth month.
	// This is the reason the column's GLOB check is a backstop and not the rule.
	cases := map[string]bool{
		"20260714":         true,
		"20240229":         true,
		"20260229":         false,
		"20261301":         false,
		"20260732":         false,
		"20260714T090000Z": true,
		"20260714T250000Z": false,
		"20260714T236000Z": false,
		"20260714T235960Z": true,
	}
	for value, want := range cases {
		if got := DateValid(value); got != want {
			t.Errorf("DateValid(%q) = %v, want %v", value, got, want)
		}
	}
}

func TestComparable_TwoZonesThisAppHasNoTableForAreNotComparable(t *testing.T) {
	if Comparable(FormFloating, FormFloating, "Asia/Kolkata", "Europe/Paris") {
		t.Error("two different time zone references were called comparable")
	}
	if !Comparable(FormFloating, FormFloating, "Asia/Kolkata", "asia/kolkata") {
		t.Error("the same zone written in two cases was called incomparable")
	}
	if !Comparable(FormUTC, FormUTC, "", "") {
		t.Error("two UTC values were called incomparable")
	}
	if Comparable(FormDate, FormUTC, "", "") {
		t.Error("a DATE and a DATE-TIME were called comparable")
	}
}

func TestRecurParts(t *testing.T) {
	parts := RecurParts("FREQ=WEEKLY;COUNT=5;until=20260801T000000Z")
	if parts["FREQ"] != "WEEKLY" || parts["COUNT"] != "5" {
		t.Errorf("parts = %v", parts)
	}
	if parts["UNTIL"] != "20260801T000000Z" {
		t.Errorf("rule part names are case-insensitive: %v", parts)
	}
}
