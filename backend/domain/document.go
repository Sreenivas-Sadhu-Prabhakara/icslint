package domain

import "strings"

// Component is one BEGIN/END block: a VCALENDAR, a VEVENT, a VTIMEZONE and so
// on, with the properties written directly inside it and the components nested
// inside it.
type Component struct {
	// Name is the component name, upper-cased.
	Name string
	// BeginLine is the line the BEGIN property is on.
	BeginLine int
	// EndLine is the line the matching END is on, or 0 when there is none.
	EndLine int
	// Props are the properties written directly inside this component, in file
	// order. BEGIN and END are not among them.
	Props []Property
	// Children are the components nested directly inside it.
	Children []*Component
	// Parent is the component this one is nested in, nil for a root.
	Parent *Component
}

// Closed reports whether the component has a matching END.
func (c *Component) Closed() bool { return c.EndLine > 0 }

// Prop returns the first property with the given name, and whether there was
// one.
func (c *Component) Prop(name string) (Property, bool) {
	want := strings.ToUpper(name)
	for _, p := range c.Props {
		if p.Name == want {
			return p, true
		}
	}
	return Property{}, false
}

// PropsNamed returns every property with the given name, in file order.
func (c *Component) PropsNamed(name string) []Property {
	want := strings.ToUpper(name)
	out := []Property{}
	for _, p := range c.Props {
		if p.Name == want {
			out = append(out, p)
		}
	}
	return out
}

// Child returns the first nested component with the given name.
func (c *Component) Child(name string) (*Component, bool) {
	want := strings.ToUpper(name)
	for _, ch := range c.Children {
		if ch.Name == want {
			return ch, true
		}
	}
	return nil, false
}

// Walk calls fn for this component and every component beneath it, parents
// first.
func (c *Component) Walk(fn func(*Component)) {
	fn(c)
	for _, ch := range c.Children {
		ch.Walk(fn)
	}
}

// StructureProblem is a BEGIN/END fault found while building the tree. It is
// kept separate from a finding because the finding needs a rule from the
// corpus, and the corpus lives in the store; the parser is pure.
type StructureProblem struct {
	Kind StructureKind
	Line int
	// Name is the component name involved.
	Name string
	// Expected is the component name an END should have carried.
	Expected string
}

// StructureKind names the three ways BEGIN and END can fail to pair up.
type StructureKind int

const (
	// StructureUnclosed is a BEGIN that the file never ends.
	StructureUnclosed StructureKind = iota
	// StructureUnopened is an END with no BEGIN above it.
	StructureUnopened
	// StructureMismatched is an END naming a different component from the one
	// that is open.
	StructureMismatched
)

// Document is a whole .ics file after parsing: the physical lines, the unfolded
// content lines, every property in file order, the component tree, and the
// BEGIN/END faults found while building it.
//
// Nothing here has consulted the rule corpus yet. Parsing is separate from
// evaluation on purpose: the parser's answer is the same for every install, and
// the rule corpus is the thing a user edits.
type Document struct {
	Lines     []SourceLine
	Content   []ContentLine
	Props     []Property
	Roots     []*Component
	Structure []StructureProblem
	// Stray holds properties that appeared outside any BEGIN/END block.
	Stray []Property
}

// Parse reads a whole .ics file.
func Parse(src string) *Document {
	lines := SplitLines(src)
	content := Unfold(lines)

	doc := &Document{
		Lines:     lines,
		Content:   content,
		Props:     []Property{},
		Roots:     []*Component{},
		Structure: []StructureProblem{},
		Stray:     []Property{},
	}

	var stack []*Component
	for _, c := range content {
		if c.Blank() {
			continue
		}
		p := ParseProperty(c)
		doc.Props = append(doc.Props, p)

		switch {
		case p.Name == "BEGIN" && !p.NoSeparator:
			comp := &Component{
				Name:      strings.ToUpper(strings.TrimSpace(p.Value)),
				BeginLine: p.Line,
				Props:     []Property{},
				Children:  []*Component{},
			}
			if len(stack) > 0 {
				parent := stack[len(stack)-1]
				comp.Parent = parent
				parent.Children = append(parent.Children, comp)
			} else {
				doc.Roots = append(doc.Roots, comp)
			}
			stack = append(stack, comp)

		case p.Name == "END" && !p.NoSeparator:
			name := strings.ToUpper(strings.TrimSpace(p.Value))
			if len(stack) == 0 {
				doc.Structure = append(doc.Structure, StructureProblem{
					Kind: StructureUnopened, Line: p.Line, Name: name,
				})
				continue
			}
			open := stack[len(stack)-1]
			if open.Name != name {
				doc.Structure = append(doc.Structure, StructureProblem{
					Kind: StructureMismatched, Line: p.Line, Name: name, Expected: open.Name,
				})
				continue
			}
			open.EndLine = p.Line
			stack = stack[:len(stack)-1]

		default:
			if len(stack) == 0 {
				doc.Stray = append(doc.Stray, p)
				continue
			}
			open := stack[len(stack)-1]
			open.Props = append(open.Props, p)
		}
	}

	// Anything still open at the end of the file was never closed. They are
	// reported innermost first, which is the order a reader fixes them in.
	for i := len(stack) - 1; i >= 0; i-- {
		doc.Structure = append(doc.Structure, StructureProblem{
			Kind: StructureUnclosed, Line: stack[i].BeginLine, Name: stack[i].Name,
		})
	}
	return doc
}

// Calendars returns the root VCALENDAR components.
func (d *Document) Calendars() []*Component {
	out := []*Component{}
	for _, r := range d.Roots {
		if r.Name == "VCALENDAR" {
			out = append(out, r)
		}
	}
	return out
}

// firstContentLine and lastContentLine return the first and last non-blank
// content lines, and whether there were any. Section 3.4 puts a requirement on
// both of them, so both have to be found the same way.
func (d *Document) firstContentLine() (ContentLine, bool) {
	for _, c := range d.Content {
		if !c.Blank() {
			return c, true
		}
	}
	return ContentLine{}, false
}

func (d *Document) lastContentLine() (ContentLine, bool) {
	for i := len(d.Content) - 1; i >= 0; i-- {
		if !d.Content[i].Blank() {
			return d.Content[i], true
		}
	}
	return ContentLine{}, false
}

// timedComponentNames are the components that RFC 5545 requires UID and DTSTAMP
// on: section 3.8.4.7 and section 3.8.7.2 both name the same four.
var timedComponentNames = map[string]bool{
	"VEVENT":    true,
	"VTODO":     true,
	"VJOURNAL":  true,
	"VFREEBUSY": true,
}

// onceOnlyGroup is one group of properties from one component definition,
// together with the sentence in that definition that says they may appear only
// once, and the section that sentence is in.
//
// The citation belongs on the group and not on the rule row because ONE rule
// covers six component definitions, and no single sentence in RFC 5545 states
// the requirement for all of them. The rule row's own citation used to say
// section 3.6.1 for every finding, so a repeated PRODID in a VCALENDAR or a
// repeated TZID in a VTIMEZONE was reported against the Event Component's
// definition, which says nothing about either, and quoted a sentence from it as
// proof. A reader who opened the section found no rule the file had broken.
type onceOnlyGroup struct {
	// Section is the RFC 5545 section that defines this component.
	Section string
	// Quote is the sentence in that section, verbatim, that puts the
	// once-only requirement on the names below. The ABNF comments are
	// reproduced as they are written, with the leading ";" of each line kept
	// and the line breaks squeezed to single spaces.
	Quote string
	// Names are the properties that sentence governs.
	Names []string
}

// The four sentences the component definitions use. Each one is quoted from the
// section named on the group that carries it, and governs only the names in
// that group.
const (
	onceRequired = "; The following are REQUIRED, ; but MUST NOT occur more than once."
	onceOptional = "; The following are OPTIONAL, ; but MUST NOT occur more than once."
	onceDTStart  = "; The following is REQUIRED if the component ; appears in an " +
		"iCalendar object that doesn't ; specify the \"METHOD\" property; otherwise, it " +
		"; is OPTIONAL; in any case, it MUST NOT occur ; more than once."
	onceTZID   = "; 'tzid' is REQUIRED, but MUST NOT occur more ; than once."
	onceTZMeta = "; 'last-mod' and 'tzurl' are OPTIONAL, ; but MUST NOT occur more than once."
)

// onceOnly lists, per component, the properties RFC 5545 says MUST NOT occur
// more than once, grouped by the sentence that says so. It is deliberately not
// "every property": a property that may legitimately repeat (ATTENDEE, EXDATE,
// CATEGORIES) is absent, so a file that repeats one of those is not reported.
//
// DTEND and DURATION are absent from VEVENT, and DUE and DURATION from VTODO,
// although an earlier version of this table listed them. RFC 5545 does not put
// them under a once-only sentence: section 3.6.1 groups dtend and duration on
// their own, under the comment "; Either 'dtend' or 'duration' MAY appear in ;
// a 'eventprop', but 'dtend' and 'duration' ; MUST NOT occur in the same
// 'eventprop'." -- a rule about the two appearing together, not about either
// appearing twice. Section 3.6.2 says the same for due and duration. Reporting
// a second DTEND as a MUST violation meant telling a developer the RFC forbids
// something it does not, and handing them a quotation about other properties as
// proof. The co-occurrence rule that IS stated is checked, with its own
// citation, as ICS-T-DTEND-AND-DURATION.
var onceOnly = map[string][]onceOnlyGroup{
	// Section 3.6, calprops. The iCalendar object's own properties are defined
	// in section 3.6 itself, not in any of its subsections.
	"VCALENDAR": {
		{Section: "3.6", Quote: onceRequired, Names: []string{"PRODID", "VERSION"}},
		{Section: "3.6", Quote: onceOptional, Names: []string{"CALSCALE", "METHOD"}},
	},
	// Section 3.6.1, eventprop.
	"VEVENT": {
		{Section: "3.6.1", Quote: onceRequired, Names: []string{"DTSTAMP", "UID"}},
		{Section: "3.6.1", Quote: onceDTStart, Names: []string{"DTSTART"}},
		{Section: "3.6.1", Quote: onceOptional, Names: []string{
			"CLASS", "CREATED", "DESCRIPTION", "GEO", "LAST-MODIFIED", "LOCATION",
			"ORGANIZER", "PRIORITY", "SEQUENCE", "STATUS", "SUMMARY", "TRANSP",
			"URL", "RECURRENCE-ID",
		}},
	},
	// Section 3.6.2, todoprop.
	"VTODO": {
		{Section: "3.6.2", Quote: onceRequired, Names: []string{"DTSTAMP", "UID"}},
		{Section: "3.6.2", Quote: onceOptional, Names: []string{
			"CLASS", "COMPLETED", "CREATED", "DESCRIPTION", "DTSTART", "GEO",
			"LAST-MODIFIED", "LOCATION", "ORGANIZER", "PERCENT-COMPLETE",
			"PRIORITY", "RECURRENCE-ID", "SEQUENCE", "STATUS", "SUMMARY", "URL",
		}},
	},
	// Section 3.6.3, jourprop.
	"VJOURNAL": {
		{Section: "3.6.3", Quote: onceRequired, Names: []string{"DTSTAMP", "UID"}},
		{Section: "3.6.3", Quote: onceOptional, Names: []string{
			"CLASS", "CREATED", "DTSTART", "LAST-MODIFIED", "ORGANIZER",
			"RECURRENCE-ID", "SEQUENCE", "STATUS", "SUMMARY", "URL",
		}},
	},
	// Section 3.6.4, freebusyprop. DTEND IS once-only here: unlike eventprop,
	// freebusyprop lists it under the OPTIONAL-but-once sentence.
	"VFREEBUSY": {
		{Section: "3.6.4", Quote: onceRequired, Names: []string{"DTSTAMP", "UID"}},
		{Section: "3.6.4", Quote: onceOptional, Names: []string{
			"CONTACT", "DTSTART", "DTEND", "ORGANIZER", "URL",
		}},
	},
	// Section 3.6.5, timezonec. TZID has a sentence of its own, worded
	// differently from every other component's.
	"VTIMEZONE": {
		{Section: "3.6.5", Quote: onceTZID, Names: []string{"TZID"}},
		{Section: "3.6.5", Quote: onceTZMeta, Names: []string{"LAST-MODIFIED", "TZURL"}},
	},
}

// timeBearingProperties are the properties whose value is a date or a date-time,
// which is what makes them the ones a timezone rule can apply to.
var timeBearingProperties = map[string]bool{
	"DTSTART":       true,
	"DTEND":         true,
	"DUE":           true,
	"RECURRENCE-ID": true,
	"EXDATE":        true,
	"RDATE":         true,
}
