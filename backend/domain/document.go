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

// onceOnly lists, per component, the properties RFC 5545 says MUST NOT occur
// more than once. It is deliberately not "every property": a property that may
// legitimately repeat (ATTENDEE, EXDATE, CATEGORIES) is absent, so a file that
// repeats one of those is not reported.
var onceOnly = map[string][]string{
	"VCALENDAR": {"PRODID", "VERSION", "CALSCALE", "METHOD"},
	"VEVENT": {
		"DTSTAMP", "UID", "DTSTART", "CLASS", "CREATED", "DESCRIPTION", "GEO",
		"LAST-MODIFIED", "LOCATION", "ORGANIZER", "PRIORITY", "SEQUENCE",
		"STATUS", "SUMMARY", "TRANSP", "URL", "RECURRENCE-ID", "DTEND", "DURATION",
	},
	"VTODO": {
		"DTSTAMP", "UID", "CLASS", "COMPLETED", "CREATED", "DESCRIPTION", "DTSTART",
		"GEO", "LAST-MODIFIED", "LOCATION", "ORGANIZER", "PERCENT-COMPLETE",
		"PRIORITY", "RECURRENCE-ID", "SEQUENCE", "STATUS", "SUMMARY", "URL",
		"DUE", "DURATION",
	},
	"VJOURNAL": {
		"DTSTAMP", "UID", "CLASS", "CREATED", "DTSTART", "LAST-MODIFIED",
		"ORGANIZER", "RECURRENCE-ID", "SEQUENCE", "STATUS", "SUMMARY", "URL",
	},
	"VFREEBUSY": {
		"DTSTAMP", "UID", "CONTACT", "DTSTART", "DTEND", "ORGANIZER", "URL",
	},
	"VTIMEZONE": {"TZID", "LAST-MODIFIED", "TZURL"},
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
