package domain

import "strings"

// This file is the first half of reading an iCalendar file: turning a stream of
// bytes into physical lines, and then physical lines into the logical content
// lines RFC 5545 section 3.1 describes.
//
// The whole point of doing it in two steps, and of carrying a line number
// through both, is that every finding this app reports is anchored to a line in
// the file the reader is looking at. A folded property can begin on line 14 and
// end on line 16; the anchor is 14, because that is where the reader has to put
// their cursor. An anchor that points at the wrong line is a false claim, so the
// numbers below are carried explicitly rather than recomputed.

// LineBreak records how one physical line was terminated.
//
// RFC 5545 section 3.1: "Content lines are delimited by a line break, which is
// a CRLF sequence (CR character followed by LF character)." A file that uses a
// bare LF is extremely common and is still not what the specification says, so
// the terminator is kept rather than normalised away.
type LineBreak int

const (
	// BreakCRLF is the terminator the specification defines.
	BreakCRLF LineBreak = iota
	// BreakLF is a bare line feed.
	BreakLF
	// BreakCR is a bare carriage return.
	BreakCR
	// BreakNone is the end of the file with no terminator at all. icslint does
	// not report this on its own; see the honest-limits block.
	BreakNone
)

// String names the terminator for a finding's detail text.
func (b LineBreak) String() string {
	switch b {
	case BreakCRLF:
		return "CRLF"
	case BreakLF:
		return "LF"
	case BreakCR:
		return "CR"
	default:
		return "none"
	}
}

// SourceLine is one physical line exactly as it appears in the file, with the
// 1-based number a text editor would show for it.
type SourceLine struct {
	// Number is the 1-based line number in the original file.
	Number int
	// Text is the line without its terminator.
	Text string
	// Break is how the line was terminated.
	Break LineBreak
	// Octets is the length of Text in bytes, which is what section 3.1's
	// 75-octet limit counts. It is not the rune count: a file of Devanagari
	// summaries reaches 75 octets in 25 characters.
	Octets int
}

// SplitLines breaks src into physical lines, keeping the terminator each one
// actually used.
//
// It accepts CRLF, LF and CR so that a file with the wrong terminator is still
// read and reported on, rather than being rejected as one enormous line. A file
// that ends without a terminator produces a final line marked BreakNone.
func SplitLines(src string) []SourceLine {
	lines := []SourceLine{}
	start := 0
	num := 0
	for i := 0; i < len(src); i++ {
		switch src[i] {
		case '\r':
			num++
			brk := BreakCR
			text := src[start:i]
			if i+1 < len(src) && src[i+1] == '\n' {
				brk = BreakCRLF
				i++
			}
			lines = append(lines, SourceLine{Number: num, Text: text, Break: brk, Octets: len(text)})
			start = i + 1
		case '\n':
			num++
			text := src[start:i]
			lines = append(lines, SourceLine{Number: num, Text: text, Break: BreakLF, Octets: len(text)})
			start = i + 1
		}
	}
	if start < len(src) {
		num++
		text := src[start:]
		lines = append(lines, SourceLine{Number: num, Text: text, Break: BreakNone, Octets: len(text)})
	}
	return lines
}

// ContentLine is one logical line: a physical line plus every continuation line
// that was folded onto it.
//
// RFC 5545 section 3.1: "Any sequence of CRLF followed immediately by a single
// linear white-space character is ignored (i.e., removed) when processing the
// content type." So exactly one leading SPACE or HTAB is removed from each
// continuation line -- not all of the leading whitespace. A line folded as
//
//	DESCRIPTION:This is a lo
//	 ng description
//	  that exists on a long line.
//
// unfolds to "...a long description that exists..." with one space kept from the
// third line, which is what the specification's own example shows.
type ContentLine struct {
	// Line is the 1-based number of the FIRST physical line. This is the
	// anchor a finding about the property AS A WHOLE reports.
	Line int
	// LastLine is the number of the last physical line folded into it, equal to
	// Line when the property was not folded.
	LastLine int
	// Text is the unfolded text, with no terminator.
	Text string
	// Folded is true when at least one continuation line was joined on.
	Folded bool
	// Segments maps offsets in Text back to the physical lines they were read
	// from, so a finding about ONE CHARACTER can be anchored to the line that
	// character is actually on. See LineAt.
	Segments []FoldSegment
}

// FoldSegment records that the text from Start onwards came from physical line
// Line, up to the next segment's Start.
//
// Without this, every finding about a folded property was reported against the
// line the property STARTS on, and the excerpt printed beside it was that first
// physical line -- so a control character on a continuation line was reported
// at a line whose text does not contain it, quoting an excerpt with no trace of
// it. A reader who jumped to the line and searched for what the report quoted
// found nothing.
type FoldSegment struct {
	// Start is the byte offset in ContentLine.Text where this physical line's
	// contribution begins.
	Start int
	// Line is the 1-based physical line number.
	Line int
}

// LineAt returns the physical line number the byte at offset off in Text was
// read from. An offset outside the text answers with the first line, which is
// the anchor for the property as a whole.
func (c ContentLine) LineAt(off int) int {
	line := c.Line
	for _, seg := range c.Segments {
		if off < seg.Start {
			break
		}
		line = seg.Line
	}
	return line
}

// isContinuation reports whether a physical line is a folded continuation of
// the one before it.
func isContinuation(text string) bool {
	return len(text) > 0 && (text[0] == ' ' || text[0] == '\t')
}

// Unfold joins folded lines, keeping the first physical line's number as the
// anchor for the whole content line.
//
// A continuation line that appears before any content line has nothing to fold
// onto. It is kept as a content line of its own rather than dropped, so that the
// parser reports it as a line it could not read instead of the file quietly
// losing it.
func Unfold(lines []SourceLine) []ContentLine {
	out := []ContentLine{}
	for _, ln := range lines {
		if isContinuation(ln.Text) && len(out) > 0 {
			last := &out[len(out)-1]
			// The offset the continuation's text lands at is the length of
			// what has been joined so far, recorded before it is appended.
			last.Segments = append(last.Segments,
				FoldSegment{Start: len(last.Text), Line: ln.Number})
			last.Text += ln.Text[1:]
			last.LastLine = ln.Number
			last.Folded = true
			continue
		}
		out = append(out, ContentLine{
			Line:     ln.Number,
			LastLine: ln.Number,
			Text:     ln.Text,
			Segments: []FoldSegment{{Start: 0, Line: ln.Number}},
		})
	}
	return out
}

// Blank reports whether a content line carries nothing but whitespace. Blank
// lines are not properties and are not reported as malformed ones.
func (c ContentLine) Blank() bool { return strings.TrimSpace(c.Text) == "" }
