package domain

import "strings"

// This file is the second half of reading an iCalendar file: turning one
// unfolded content line into a property name, its parameters and its value.
//
// RFC 5545 section 3.1 defines the shape:
//
//	contentline   = name *(";" param ) ":" value CRLF
//	param         = param-name "=" param-value *("," param-value)
//	param-value   = paramtext / quoted-string
//
// The parser below follows that literally, and records what it could not read
// rather than guessing. A property whose name is unreadable still keeps its line
// number, because the finding has to point somewhere.

// ParamValue is one value of one parameter, with whether it arrived inside a
// quoted-string.
type ParamValue struct {
	Text   string
	Quoted bool
	// UnterminatedQuote is true when a quoted-string was opened and the line
	// ended before it was closed.
	UnterminatedQuote bool
	// InnerQuote is true when a DQUOTE appeared inside the value rather than as
	// one of its delimiters. Section 3.2: "Property parameter values MUST NOT
	// contain the DQUOTE character."
	InnerQuote bool
	// Offset is where the value begins in the unfolded content line, which is
	// what anchors a finding about it to the physical line it is written on.
	Offset int
}

// Param is one property parameter: a name and one or more values.
type Param struct {
	Name   string
	Values []ParamValue
}

// First returns the parameter's first value, or the empty string when it has
// none. Every parameter this app inspects is single-valued.
func (p Param) First() string {
	if len(p.Values) == 0 {
		return ""
	}
	return p.Values[0].Text
}

// Property is one parsed content line.
type Property struct {
	// Line is the 1-based physical line the property starts on: the anchor for
	// every finding about it.
	Line int
	// LastLine is the last physical line folded into it.
	LastLine int
	// Name is the property name, upper-cased. Section 3.5: "Property names,
	// parameter names, and enumerated parameter values are case-insensitive."
	Name string
	// RawName is the name exactly as written, for quoting back at the reader.
	RawName string
	// Params are the parameters in the order they appeared.
	Params []Param
	// Value is everything after the first unquoted colon.
	Value string
	// Raw is the whole unfolded content line.
	Raw string
	// NoSeparator is true when the line carried no unquoted colon at all, so it
	// has no value and its name is whatever came before the end of the line.
	NoSeparator bool
	// Folded is true when the property was written across more than one
	// physical line.
	Folded bool
	// Segments maps offsets in Raw back to physical lines. See LineAt.
	Segments []FoldSegment
}

// LineAt returns the physical line the byte at offset off in Raw was read from.
//
// For a property written on one line this is always Line. For a folded one it
// is the continuation line the byte is actually on, which is what a finding
// about a single character has to report: the line the property starts on does
// not contain that character, and quoting it as if it did is a report a reader
// cannot check against the file.
func (p Property) LineAt(off int) int {
	line := p.Line
	for _, seg := range p.Segments {
		if off < seg.Start {
			break
		}
		line = seg.Line
	}
	return line
}

// Param returns the named parameter, upper-cased comparison, and whether it was
// present.
func (p Property) Param(name string) (Param, bool) {
	want := strings.ToUpper(name)
	for _, pa := range p.Params {
		if pa.Name == want {
			return pa, true
		}
	}
	return Param{}, false
}

// ParamValue returns the first value of the named parameter, or "" when the
// parameter is absent.
func (p Property) ParamValue(name string) string {
	pa, ok := p.Param(name)
	if !ok {
		return ""
	}
	return pa.First()
}

// ParseProperty reads one unfolded content line.
//
// The scan is a single left-to-right pass, because the delimiters are
// context-sensitive: a colon inside a quoted parameter value does not end the
// parameter list, which is exactly the case that a split-on-the-first-colon
// parser gets wrong.
func ParseProperty(c ContentLine) Property {
	p := Property{
		Line:     c.Line,
		LastLine: c.LastLine,
		Raw:      c.Text,
		Folded:   c.Folded,
		Segments: c.Segments,
	}

	s := c.Text
	i := 0
	// The name runs until the first ';' or ':'.
	for i < len(s) && s[i] != ';' && s[i] != ':' {
		i++
	}
	p.RawName = s[:i]
	p.Name = strings.ToUpper(p.RawName)

	for i < len(s) && s[i] == ';' {
		i++
		var pa Param
		start := i
		for i < len(s) && s[i] != '=' && s[i] != ';' && s[i] != ':' {
			i++
		}
		pa.Name = strings.ToUpper(s[start:i])
		if i < len(s) && s[i] == '=' {
			i++
			for {
				var pv ParamValue
				pv, i = parseParamValue(s, i)
				pa.Values = append(pa.Values, pv)
				if i < len(s) && s[i] == ',' {
					i++
					continue
				}
				break
			}
		}
		p.Params = append(p.Params, pa)
	}

	if i < len(s) && s[i] == ':' {
		p.Value = s[i+1:]
		return p
	}
	p.NoSeparator = true
	return p
}

// parseParamValue reads one param-value starting at i and returns it with the
// index of the character that ended it.
func parseParamValue(s string, i int) (ParamValue, int) {
	var pv ParamValue
	pv.Offset = i
	if i < len(s) && s[i] == '"' {
		pv.Quoted = true
		i++
		var b strings.Builder
		closed := false
		for i < len(s) {
			if s[i] == '"' {
				i++
				closed = true
				break
			}
			b.WriteByte(s[i])
			i++
		}
		pv.Text = b.String()
		pv.UnterminatedQuote = !closed
		// A quoted value that is followed by anything other than a delimiter
		// carries a DQUOTE where a value character belongs.
		if closed && i < len(s) && s[i] != ',' && s[i] != ';' && s[i] != ':' {
			pv.InnerQuote = true
			start := i
			for i < len(s) && s[i] != ',' && s[i] != ';' && s[i] != ':' {
				i++
			}
			pv.Text += `"` + s[start:i]
		}
		return pv, i
	}
	start := i
	for i < len(s) && s[i] != ',' && s[i] != ';' && s[i] != ':' {
		if s[i] == '"' {
			pv.InnerQuote = true
		}
		i++
	}
	pv.Text = s[start:i]
	return pv, i
}

// ValidName reports whether a property name is made only of the characters
// section 3.1 allows: "iana-token = 1*(ALPHA / DIGIT / "-")". An x-name is a
// name that begins "X-", which is the same character set.
func ValidName(name string) bool {
	return FirstInvalidNameByte(name) < 0
}

// FirstInvalidNameByte returns the index of the first byte of name that a
// property name may not carry, or -1 when every byte is allowed. An empty name
// answers 0: the fault is at the start of it.
//
// The index is what lets a finding about a name be anchored to the physical
// line the offending character is on, which for a folded property is not
// necessarily the line the name starts on.
func FirstInvalidNameByte(name string) int {
	if name == "" {
		return 0
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		switch {
		case c >= 'A' && c <= 'Z':
		case c >= 'a' && c <= 'z':
		case c >= '0' && c <= '9':
		case c == '-':
		default:
			return i
		}
	}
	return -1
}

// IsControlChar reports whether b is one of the characters section 3.1 excludes
// from every value:
//
//	CONTROL = %x00-08 / %x0A-1F / %x7F  ; All the controls except HTAB
//
// HTAB (%x09) is deliberately not a control character here, because WSP is
// allowed in a value.
func IsControlChar(b byte) bool {
	return b <= 0x08 || (b >= 0x0A && b <= 0x1F) || b == 0x7F
}
