package domain

import (
	"fmt"
	"sort"
	"strings"
)

// Evaluate checks one file against one corpus and returns the report.
//
// Two halves, deliberately separate:
//
//   - the detectors below notice things about the file. Each one is pure, reads
//     only the parsed document, and produces a raw finding carrying a rule code
//     and a line number;
//   - the corpus decides what, if anything, is said about them. A raw finding
//     whose code is not in the corpus, or whose rule has been retired, is
//     dropped. A raw finding whose rule is present takes that rule's wording,
//     tier, section and quoted sentence.
//
// That is why the corpus is the product rather than a table of documentation:
// switching a rule off in the interface stops the findings, and changing a
// rule's severity changes how the report is sorted and counted, with no code
// change and no new version of this app.
func Evaluate(src string, filename string, corpus RuleSet, settings LintSettings) Report {
	rep := Report{
		Filename:   filename,
		SizeBytes:  len(src),
		LimitBytes: settings.MaxFileBytes,
	}
	for _, code := range corpus.Codes() {
		if _, ok := corpus.Lookup(code); ok {
			rep.RulesConsidered++
		}
	}

	// A file bigger than the limit is not read at all, and the report says so.
	// Reporting "no findings" for a file nothing looked at would be the worst
	// answer available.
	if settings.MaxFileBytes > 0 && len(src) > settings.MaxFileBytes {
		rep.TooLarge = true
		return rep
	}

	doc := Parse(src)
	rep.LineCount = len(doc.Lines)
	rep.ContentLineCount = len(doc.Content)

	raw := []Finding{}
	raw = append(raw, checkLineBreaks(doc)...)
	raw = append(raw, checkLineLengths(doc)...)
	raw = append(raw, checkContentLines(doc)...)
	raw = append(raw, checkStructure(doc)...)
	raw = append(raw, checkDelimiters(doc)...)
	raw = append(raw, checkCalendarProperties(doc)...)
	raw = append(raw, checkComponents(doc)...)
	raw = append(raw, checkTimeZones(doc)...)

	// The corpus has the last word.
	kept := make([]Finding, 0, len(raw))
	for _, f := range raw {
		rule, ok := corpus.Lookup(f.RuleCode)
		if !ok {
			continue
		}
		f.Tier = rule.Tier
		f.RuleTitle = rule.Title
		f.Ambiguity = rule.Ambiguity
		// The corpus row supplies the citation unless the detector already
		// did. A handful of rules cover several component definitions or
		// several value types at once, and for those no single sentence in
		// RFC 5545 states the requirement: the row carries the section that
		// contains them all, and the detector -- which knows which component
		// or which value type it is looking at -- narrows it to the sentence
		// that actually applies. Where the detector says nothing, which is
		// every other rule, the row governs as before.
		if f.SpecSection == "" {
			f.SpecSection = rule.SpecSection
			f.SpecQuote = rule.SpecQuote
		}
		f.Excerpt = excerptOf(f.Excerpt, settings.ExcerptChars)
		kept = append(kept, f)
	}

	kept = sortFindings(kept)
	if settings.MaxFindings > 0 && len(kept) > settings.MaxFindings {
		kept = kept[:settings.MaxFindings]
		rep.Truncated = true
		rep.TruncatedAt = settings.MaxFindings
	}
	for _, f := range kept {
		if f.Tier.Known() {
			rep.TierCounts[f.Tier]++
		} else {
			rep.TierCounts[0]++
		}
	}
	rep.Findings = kept
	return rep
}

// lineText is the raw text of a physical line, or "" when the number is outside
// the file. Every detector quotes the line it anchors to, so the reader can see
// what was read without leaving the report.
func lineText(doc *Document, number int) string {
	if number < 1 || number > len(doc.Lines) {
		return ""
	}
	return doc.Lines[number-1].Text
}

func finding(doc *Document, code string, line int, detail string) Finding {
	return Finding{RuleCode: code, Line: line, Excerpt: lineText(doc, line), Detail: detail}
}

// findingCited is finding for a rule whose corpus row cannot carry one citation
// that is true of every finding it explains. The section and the quote given
// here are the ones the reader will see, and the corpus row supplies only the
// tier, the title and the ambiguity.
//
// It is used where one rule spans several definitions in the specification: a
// property repeated in any of six component types, and a date-time value that
// can fail on its date part, on its time part, or by not being either.
func findingCited(doc *Document, code string, line int, detail, section, quote string) Finding {
	f := finding(doc, code, line, detail)
	f.SpecSection = section
	f.SpecQuote = quote
	return f
}

// --- well-formedness -------------------------------------------------------

// checkLineBreaks reports a line break that is not CRLF.
//
// Section 3.1: "Content lines are delimited by a line break, which is a CRLF
// sequence (CR character followed by LF character)."
//
// The end of the file with no terminator at all is deliberately NOT reported;
// the honest-limits block says so.
func checkLineBreaks(doc *Document) []Finding {
	out := []Finding{}
	for _, ln := range doc.Lines {
		if ln.Break == BreakCRLF || ln.Break == BreakNone {
			continue
		}
		out = append(out, finding(doc, RuleLineBreak, ln.Number,
			fmt.Sprintf("the line ends with %s, not CRLF", ln.Break)))
	}
	return out
}

// checkLineLengths reports a physical line longer than 75 octets.
//
// Section 3.1: "Lines of text SHOULD NOT be longer than 75 octets, excluding the
// line break." Octets, not characters: the length measured is the byte length,
// so a line of 40 Devanagari characters can be over the limit.
func checkLineLengths(doc *Document) []Finding {
	out := []Finding{}
	for _, ln := range doc.Lines {
		if ln.Octets <= MaxLineOctets {
			continue
		}
		out = append(out, finding(doc, RuleLineTooLong, ln.Number,
			fmt.Sprintf("the line is %d octets long, %d over the limit, and is not folded",
				ln.Octets, ln.Octets-MaxLineOctets)))
	}
	return out
}

// checkContentLines reports the three ways one content line can fail to be one:
// no name/value separator, a name outside the allowed character set, and a
// control character in the text.
func checkContentLines(doc *Document) []Finding {
	out := []Finding{}
	for _, p := range doc.Props {
		if p.NoSeparator {
			out = append(out, finding(doc, RuleNoNameSeparator, p.Line,
				"the line carries no colon, so it has no property value"))
			// A line with no separator has no readable name either, and saying
			// so twice about the same line helps nobody.
			continue
		}
		// The three faults below are faults of ONE CHARACTER, so each is
		// anchored to the physical line that character is on, not to the line
		// the property starts on. For an unfolded property those are the same
		// line. For a folded one they are not, and reporting the first line
		// meant the finding named a line whose text does not contain what was
		// reported, and printed that line as the excerpt.
		if bad := FirstInvalidNameByte(p.RawName); bad >= 0 {
			out = append(out, finding(doc, RuleBadName, p.LineAt(bad),
				fmt.Sprintf("the property name %q is not made only of letters, digits and hyphens", p.RawName)))
		}
		for i := 0; i < len(p.Raw); i++ {
			if IsControlChar(p.Raw[i]) {
				out = append(out, finding(doc, RuleControlChar, p.LineAt(i),
					fmt.Sprintf("the line carries the control character 0x%02X", p.Raw[i])))
				break
			}
		}
	}
	return out
}

// checkStructure reports BEGIN and END that do not pair up, and a file whose
// first and last content lines are not the iCalendar object delimiters.
//
// Section 3.4: "The first line and last line of the iCalendar object MUST
// contain a pair of iCalendar object delimiter strings."
func checkStructure(doc *Document) []Finding {
	out := []Finding{}
	for _, s := range doc.Structure {
		switch s.Kind {
		case StructureUnclosed:
			out = append(out, finding(doc, RuleUnclosedComponent, s.Line,
				fmt.Sprintf("BEGIN:%s is never closed by a matching END:%s", s.Name, s.Name)))
		case StructureUnopened:
			out = append(out, finding(doc, RuleUnclosedComponent, s.Line,
				fmt.Sprintf("END:%s closes a component that was never begun", s.Name)))
		case StructureMismatched:
			out = append(out, finding(doc, RuleUnclosedComponent, s.Line,
				fmt.Sprintf("END:%s closes the wrong component: BEGIN:%s is the one still open", s.Name, s.Expected)))
		}
	}

	first, haveFirst := doc.firstContentLine()
	last, haveLast := doc.lastContentLine()
	if !haveFirst || !haveLast {
		out = append(out, Finding{
			RuleCode: RuleNotVCalendar, Line: 1,
			Detail: "the file carries no content line at all",
		})
		return out
	}
	if strings.ToUpper(strings.TrimSpace(first.Text)) != "BEGIN:VCALENDAR" {
		out = append(out, finding(doc, RuleNotVCalendar, first.Line,
			"the first content line is not BEGIN:VCALENDAR"))
	}
	if strings.ToUpper(strings.TrimSpace(last.Text)) != "END:VCALENDAR" {
		out = append(out, finding(doc, RuleNotVCalendar, last.Line,
			"the last content line is not END:VCALENDAR"))
	}
	return out
}

// checkDelimiters reports a parameter value carrying a DQUOTE where a value
// character belongs, and a quoted-string the line ends inside.
//
// Section 3.2: "Property parameter values MUST NOT contain the DQUOTE
// character. The DQUOTE character is used as a delimiter for parameter values
// that contain restricted characters or URI text."
func checkDelimiters(doc *Document) []Finding {
	out := []Finding{}
	for _, p := range doc.Props {
		for _, param := range p.Params {
			for _, v := range param.Values {
				switch {
				case v.UnterminatedQuote:
					out = append(out, finding(doc, RuleParamDQuote, p.LineAt(v.Offset),
						fmt.Sprintf("the %s parameter opens a quoted value that the line never closes", param.Name)))
				case v.InnerQuote:
					out = append(out, finding(doc, RuleParamDQuote, p.LineAt(v.Offset),
						fmt.Sprintf("the %s parameter's value carries a double-quote character", param.Name)))
				}
			}
		}
	}
	return out
}

// --- the calendar object ---------------------------------------------------

// checkCalendarProperties reports the requirements RFC 5545 section 3.6 puts on
// the iCalendar object as a whole.
func checkCalendarProperties(doc *Document) []Finding {
	out := []Finding{}
	for _, cal := range doc.Calendars() {
		if _, ok := cal.Prop("PRODID"); !ok {
			out = append(out, finding(doc, RuleProdIDMissing, cal.BeginLine,
				"this VCALENDAR carries no PRODID property"))
		}
		if _, ok := cal.Prop("VERSION"); !ok {
			out = append(out, finding(doc, RuleVersionMissing, cal.BeginLine,
				"this VCALENDAR carries no VERSION property"))
		}
		if len(cal.Children) == 0 {
			out = append(out, finding(doc, RuleNoComponent, cal.BeginLine,
				"this VCALENDAR carries no calendar component"))
		}
	}
	return out
}

// checkComponents reports the per-component requirements: the properties that
// must be there, the properties that must not be there twice, and the
// event-level rules about DTSTART, DTEND, DURATION and RRULE.
func checkComponents(doc *Document) []Finding {
	out := []Finding{}
	for _, root := range doc.Roots {
		hasMethod := false
		if root.Name == "VCALENDAR" {
			_, hasMethod = root.Prop("METHOD")
		}
		root.Walk(func(c *Component) {
			out = append(out, checkRequiredProperties(doc, c, hasMethod)...)
			out = append(out, checkRepeatedProperties(doc, c)...)
			out = append(out, checkEventTimes(doc, c)...)
			out = append(out, checkRecurrence(doc, c)...)
		})
	}
	return out
}

// checkRequiredProperties reports UID, DTSTAMP and DTSTART where the
// specification requires them.
func checkRequiredProperties(doc *Document, c *Component, calendarHasMethod bool) []Finding {
	out := []Finding{}
	if !timedComponentNames[c.Name] {
		return out
	}
	uid, hasUID := c.Prop("UID")
	switch {
	case !hasUID:
		out = append(out, finding(doc, RuleUIDMissing, c.BeginLine,
			fmt.Sprintf("this %s carries no UID property", c.Name)))
	case !strings.Contains(uid.Value, "@"):
		out = append(out, finding(doc, RuleUIDNoDomain, uid.Line,
			"the UID carries no @ and so no domain identifier on its right-hand side"))
	}
	if _, ok := c.Prop("DTSTAMP"); !ok {
		out = append(out, finding(doc, RuleDTStampMissing, c.BeginLine,
			fmt.Sprintf("this %s carries no DTSTAMP property", c.Name)))
	}
	if c.Name == "VEVENT" && !calendarHasMethod {
		if _, ok := c.Prop("DTSTART"); !ok {
			out = append(out, finding(doc, RuleDTStartMissing, c.BeginLine,
				"this VEVENT carries no DTSTART, and the calendar specifies no METHOD that would make it optional"))
		}
	}
	return out
}

// checkRepeatedProperties reports a property that occurs more than once where
// the component's definition says it MUST NOT.
func checkRepeatedProperties(doc *Document, c *Component) []Finding {
	out := []Finding{}
	groups, known := onceOnly[c.Name]
	if !known {
		return out
	}
	counts := map[string][]Property{}
	for _, p := range c.Props {
		counts[p.Name] = append(counts[p.Name], p)
	}
	// Each finding cites the section that defines THIS component and quotes the
	// sentence in it that governs THIS property, because one rule row cannot
	// say something true about all six component definitions at once.
	type repeat struct {
		name  string
		group onceOnlyGroup
	}
	repeats := []repeat{}
	for _, g := range groups {
		for _, name := range g.Names {
			if len(counts[name]) > 1 {
				repeats = append(repeats, repeat{name: name, group: g})
			}
		}
	}
	// Sorted by property name, so two runs over the same file report the
	// repeats in the same order even though a map was used to collect them.
	sort.Slice(repeats, func(i, j int) bool { return repeats[i].name < repeats[j].name })
	for _, r := range repeats {
		props := counts[r.name]
		for _, p := range props[1:] {
			out = append(out, findingCited(doc, RulePropertyRepeated, p.Line,
				fmt.Sprintf("%s appears %d times in this %s; the first is on line %d",
					r.name, len(props), c.Name, props[0].Line),
				r.group.Section, r.group.Quote))
		}
	}
	// RRULE is not in the once-only list because repeating it is a SHOULD NOT,
	// not a MUST NOT, so it is counted separately and reported under its own
	// rule.
	if rr := c.PropsNamed("RRULE"); len(rr) > 1 && (c.Name == "VEVENT" || c.Name == "VTODO" || c.Name == "VJOURNAL") {
		for _, p := range rr[1:] {
			out = append(out, finding(doc, RuleRRuleRepeated, p.Line,
				fmt.Sprintf("RRULE appears %d times in this %s; the first is on line %d",
					len(rr), c.Name, rr[0].Line)))
		}
	}
	return out
}

// The value-type citations. ICS-T-VALUE-NOT-A-DATE covers three different
// faults, and RFC 5545 states them in three different sections, so the rule row
// cannot carry one citation that is true of all of them. It used to cite
// section 3.3.4 for every one, which meant an hour of 25 was reported against
// the ABNF for date-month and date-mday -- a passage with nothing at all to say
// about hours -- and described in the finding as "not a date on any calendar",
// which was false about the value: the date part was fine.
const (
	// Section 3.3.4 defines DATE, and only the date part.
	secDate   = "3.3.4"
	quoteDate = "date-month = 2DIGIT ;01-12 date-mday = 2DIGIT " +
		";01-28, 01-29, 01-30, 01-31 ;based on month/year"
	// Section 3.3.12 defines TIME, and is where the hour, minute and second
	// bounds this app enforces actually come from.
	secTime   = "3.3.12"
	quoteTime = "time-hour = 2DIGIT ;00-23 time-minute = 2DIGIT ;00-59 " +
		"time-second = 2DIGIT ;00-60"
	// Section 3.3.5 defines DATE-TIME as the two joined, which is the
	// requirement a value of no recognisable shape breaks.
	secDateTime   = "3.3.5"
	quoteDateTime = "date-time = date \"T\" time ;As specified in the DATE and TIME " +
		";value definitions"
)

// checkEventTimes reports the DTSTART/DTEND/DURATION rules of sections 3.6.1
// and 3.8.2.2.
func checkEventTimes(doc *Document, c *Component) []Finding {
	out := []Finding{}
	if c.Name != "VEVENT" {
		return out
	}
	start, hasStart := c.Prop("DTSTART")
	end, hasEnd := c.Prop("DTEND")
	dur, hasDur := c.Prop("DURATION")

	if hasEnd && hasDur {
		line := end.Line
		if dur.Line > line {
			line = dur.Line
		}
		out = append(out, finding(doc, RuleDTEndAndDuration, line,
			fmt.Sprintf("this VEVENT carries both DTEND (line %d) and DURATION (line %d)", end.Line, dur.Line)))
	}
	if !hasStart || !hasEnd {
		return out
	}

	startForm := ClassifyTime(start.Value)
	endForm := ClassifyTime(end.Value)
	if startForm == FormUnknown || endForm == FormUnknown {
		// A value that is not a date at all is reported by checkTimeZones as a
		// value problem. Ordering two values when one of them is unreadable
		// would be inventing an answer.
		return out
	}
	if (startForm == FormDate) != (endForm == FormDate) {
		out = append(out, finding(doc, RuleDTEndTypeMismatch, end.Line,
			fmt.Sprintf("DTSTART on line %d is a %s and DTEND here is a %s",
				start.Line, startForm, endForm)))
		return out
	}

	startTZ := start.ParamValue("TZID")
	endTZ := end.ParamValue("TZID")
	if !Comparable(startForm, endForm, startTZ, endTZ) {
		// Two local times under different time zone references cannot be
		// ordered without a time zone database, and this app has none and makes
		// no network call. Saying nothing is the only honest answer.
		return out
	}
	if SortKey(end.Value) > SortKey(start.Value) {
		return out
	}
	relation := "is before"
	if SortKey(end.Value) == SortKey(start.Value) {
		relation = "is the same instant as"
	}
	out = append(out, finding(doc, RuleDTEndBeforeStart, end.Line,
		fmt.Sprintf("DTEND %s %s DTSTART %s on line %d",
			end.Value, relation, start.Value, start.Line)))
	return out
}

// checkRecurrence reports the RRULE rules of section 3.3.10.
func checkRecurrence(doc *Document, c *Component) []Finding {
	out := []Finding{}
	start, hasStart := c.Prop("DTSTART")
	for _, rr := range c.PropsNamed("RRULE") {
		parts := RecurParts(rr.Value)
		until, hasUntil := parts["UNTIL"]
		_, hasCount := parts["COUNT"]
		if hasUntil && hasCount {
			out = append(out, finding(doc, RuleUntilAndCount, rr.Line,
				"this RRULE carries both UNTIL and COUNT"))
		}
		if !hasUntil || !hasStart {
			continue
		}
		untilForm := ClassifyTime(until)
		startForm := ClassifyTime(start.Value)
		if untilForm == FormUnknown || startForm == FormUnknown {
			continue
		}
		if (untilForm == FormDate) != (startForm == FormDate) {
			out = append(out, finding(doc, RuleUntilTypeMismatch, rr.Line,
				fmt.Sprintf("UNTIL is a %s and DTSTART on line %d is a %s",
					untilForm, start.Line, startForm)))
			continue
		}
		if untilForm == FormDate {
			continue
		}
		startTZ := start.ParamValue("TZID")
		needsUTC := startForm == FormUTC || startTZ != ""
		if needsUTC && untilForm != FormUTC {
			out = append(out, finding(doc, RuleUntilNotUTC, rr.Line,
				fmt.Sprintf("DTSTART on line %d is %s, so UNTIL must be a UTC time, and it is %s",
					start.Line, startDescription(startForm, startTZ), untilForm)))
		}
	}
	return out
}

func startDescription(form TimeForm, tzid string) string {
	if tzid != "" {
		return "a local time under TZID=" + tzid
	}
	return form.String()
}

// --- time zones and value forms --------------------------------------------

// checkTimeZones reports everything about a time-bearing property's value and
// its TZID parameter: the form the value is written in, whether that form is one
// section 3.3.5 allows, and whether a TZID is applied where it must not be or
// names a VTIMEZONE the file does not carry.
func checkTimeZones(doc *Document) []Finding {
	out := []Finding{}
	for _, root := range doc.Roots {
		known := vtimezoneIDs(root)
		root.Walk(func(c *Component) {
			// STANDARD and DAYLIGHT are where a time zone is DEFINED, so their
			// DTSTART is required to be a local time with no zone reference
			// (section 3.6.5). Reporting floating time there would be reporting
			// the specification for following itself.
			inZoneDefinition := c.Name == "STANDARD" || c.Name == "DAYLIGHT"
			for _, p := range c.Props {
				if !timeBearingProperties[p.Name] && p.Name != "DTSTAMP" {
					continue
				}
				out = append(out, checkTimeValue(doc, p, known, inZoneDefinition)...)
			}
		})
	}
	return out
}

// vtimezoneIDs collects the TZID property values of every VTIMEZONE in the
// object, upper-cased for comparison.
func vtimezoneIDs(root *Component) map[string]bool {
	out := map[string]bool{}
	root.Walk(func(c *Component) {
		if c.Name != "VTIMEZONE" {
			return
		}
		if tz, ok := c.Prop("TZID"); ok {
			out[strings.ToUpper(strings.TrimSpace(tz.Value))] = true
		}
	})
	return out
}

func checkTimeValue(doc *Document, p Property, knownZones map[string]bool, inZoneDefinition bool) []Finding {
	out := []Finding{}
	// A multi-valued property (EXDATE, RDATE) carries a comma-separated list;
	// the first value is enough to settle the form, and reporting the same
	// finding once per value would bury the reader.
	value := p.Value
	if i := strings.IndexByte(value, ','); i >= 0 {
		value = value[:i]
	}
	form := ClassifyTime(value)
	tzid := p.ParamValue("TZID")
	hasTZID := false
	if _, ok := p.Param("TZID"); ok {
		hasTZID = true
	}

	switch form {
	case FormOffset:
		out = append(out, finding(doc, RuleUTCOffset, p.Line,
			fmt.Sprintf("%s is written with a UTC offset: %s", p.Name, value)))
	case FormUnknown:
		// Only reported for the properties whose value type is always a date or
		// a date-time. A DTSTART with VALUE=DURATION or a PERIOD in an RDATE is
		// a different value type and is not this rule's business.
		if p.ParamValue("VALUE") == "" && (p.Name == "DTSTART" || p.Name == "DTEND" || p.Name == "DUE" || p.Name == "DTSTAMP") {
			out = append(out, findingCited(doc, RuleTimeValueNotACalendarDate, p.Line,
				fmt.Sprintf("%s is %q, which is not a DATE or a DATE-TIME", p.Name, value),
				secDateTime, quoteDateTime))
		}
		return out
	default:
		// Which half is wrong decides both the wording and the citation. A
		// value of 20260201T250000Z names a date that exists; it is the hour
		// that does not, and the hour is section 3.3.12's business.
		if !dateValidDatePart(value) {
			out = append(out, findingCited(doc, RuleTimeValueNotACalendarDate, p.Line,
				fmt.Sprintf("%s is %q, whose date part %s is not a date on any calendar",
					p.Name, value, value[0:8]),
				secDate, quoteDate))
		} else if !dateValidTimePart(value) {
			out = append(out, findingCited(doc, RuleTimeValueNotACalendarDate, p.Line,
				fmt.Sprintf("%s is %q, whose time of day %s is not a time on any clock",
					p.Name, value, value[9:15]),
				secTime, quoteTime))
		}
	}

	if p.Name == "DTSTAMP" {
		if form != FormUTC && form != FormUnknown {
			out = append(out, finding(doc, RuleDTStampNotUTC, p.Line,
				fmt.Sprintf("DTSTAMP is %s; section 3.8.7.2 requires the UTC form", form)))
		}
		return out
	}

	if hasTZID {
		if form == FormUTC || form == FormDate {
			out = append(out, finding(doc, RuleTZIDOnUTC, p.Line,
				fmt.Sprintf("%s carries TZID=%s and its value is a %s", p.Name, tzid, form)))
		}
		// A TZID beginning with a solidus names a globally defined registry
		// rather than a VTIMEZONE in this file, so it is not looked up here.
		// Section 3.2.19: "The presence of the SOLIDUS character as a prefix,
		// indicates that this TZID represents a unique ID in a globally defined
		// time zone registry".
		if !strings.HasPrefix(tzid, "/") && !knownZones[strings.ToUpper(strings.TrimSpace(tzid))] {
			out = append(out, finding(doc, RuleTZIDNoVTimezone, p.Line,
				fmt.Sprintf("TZID=%s, and this file carries no VTIMEZONE with that TZID", tzid)))
		}
		return out
	}

	if form == FormFloating && !inZoneDefinition &&
		(p.Name == "DTSTART" || p.Name == "DTEND" || p.Name == "DUE" ||
			p.Name == "RECURRENCE-ID" || p.Name == "EXDATE" || p.Name == "RDATE") {
		out = append(out, finding(doc, RuleFloatingTime, p.Line,
			fmt.Sprintf("%s is %s with no TZID, so it is floating time", p.Name, value)))
	}
	return out
}
