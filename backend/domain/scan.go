package domain

import (
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"
)

// SampleReferencePrefix marks a report as made up.
//
// db/seed/demo.sql gives every report it inserts this prefix, and the interface
// shows a SAMPLE marker on any report whose reference carries it. That only
// means anything while both directions hold: a made-up report must always carry
// it, and a real one must never be able to. ScanInput.Validate enforces the
// second half, so nobody can save a report of their own file that the interface
// would then label as fiction. The first half is checked against the live demo
// seed by scripts/verify.sh.
//
// The Flutter side declares the same string in app/lib/domain/models.dart, and
// the gate fails if the two disagree.
const SampleReferencePrefix = "DEMO-"

// Finding is one rule broken at one place in the file.
//
// Line is the 1-based physical line number in the file the reader opened, not a
// position in some unfolded intermediate form. A property folded across lines
// 14 to 16 anchors at 14. An anchor that points at the wrong line is a false
// claim, so the number is carried from SplitLines all the way here rather than
// being recomputed at the end.
type Finding struct {
	// FindingNo is the finding's 1-based position in the report, in report
	// order. It is what a saved report's rows are keyed by.
	FindingNo int
	// RuleCode is the corpus row this finding is explained by.
	RuleCode string
	// Line is the physical line in the original file.
	Line int
	// Excerpt is the offending line as it was written, truncated to the
	// excerpt-length setting.
	Excerpt string
	// Detail says what was actually found, in this file, in this place. The
	// rule's Title says what the specification requires; Detail says what this
	// file did instead.
	Detail string

	// The next five are copied from the corpus row at evaluation time, so a
	// saved report keeps the wording it was produced under even if the corpus
	// is edited afterwards.
	Tier        Tier
	RuleTitle   string
	SpecSection string
	SpecQuote   string
	Ambiguity   string
}

// SpecReference renders the citation the way every screen and the CLI print it.
func (f Finding) SpecReference() string {
	if strings.TrimSpace(f.SpecSection) == "" {
		return ""
	}
	return "RFC 5545 section " + f.SpecSection
}

// Report is everything one run of the checker found.
type Report struct {
	// Filename is what the caller called the file. It is a label, not a path
	// this app opens: the domain does no file I/O.
	Filename string
	// LineCount is the number of physical lines in the file.
	LineCount int
	// ContentLineCount is the number of logical content lines after unfolding.
	ContentLineCount int
	// Findings are in report order: by line, then by rule code, so two runs over
	// the same bytes produce the same list in the same order.
	Findings []Finding
	// TierCounts holds how many findings landed in each tier, indexed by tier
	// number 1 to 4. Index 0 counts findings whose rule carries a tier outside
	// the four-way scale.
	TierCounts [5]int
	// Truncated is true when the findings list was cut at the max-findings
	// setting, so a reader is never shown a short list as if it were the whole
	// one.
	Truncated bool
	// TruncatedAt is the setting the list was cut at, when Truncated.
	TruncatedAt int
	// RulesConsidered is how many active rules the corpus offered.
	RulesConsidered int
	// TooLarge is true when the file was longer than the max-file-bytes setting
	// and was not read at all. The report is then empty and says so rather than
	// reporting a clean file.
	TooLarge bool
	// SizeBytes is the size of the input.
	SizeBytes int
	// LimitBytes is the max-file-bytes setting the input was measured against.
	LimitBytes int
}

// Clean reports whether the file broke no active rule. It is false for a file
// that was too large to read: nothing was checked, so nothing is clean.
func (r Report) Clean() bool { return !r.TooLarge && len(r.Findings) == 0 }

// Count is how many findings the report carries.
func (r Report) Count() int { return len(r.Findings) }

// CountAtTier is how many findings landed in one tier.
func (r Report) CountAtTier(t Tier) int {
	if t < 0 || int(t) >= len(r.TierCounts) {
		return 0
	}
	return r.TierCounts[t]
}

// Worst is the most serious tier present, taking tier 1 as most serious, and
// false when the report carries no finding at all.
func (r Report) Worst() (Tier, bool) {
	for t := TierLowest; t <= TierHighest; t++ {
		if r.TierCounts[t] > 0 {
			return Tier(t), true
		}
	}
	if r.TierCounts[0] > 0 {
		return Tier(0), true
	}
	return 0, false
}

// sortFindings puts the list in report order and numbers it. Sorting by line
// then code then detail makes the order total, so the same bytes always produce
// the same report -- which is what lets a saved report be compared against a
// fresh run in a test.
func sortFindings(findings []Finding) []Finding {
	sort.SliceStable(findings, func(i, j int) bool {
		if findings[i].Line != findings[j].Line {
			return findings[i].Line < findings[j].Line
		}
		if findings[i].RuleCode != findings[j].RuleCode {
			return findings[i].RuleCode < findings[j].RuleCode
		}
		return findings[i].Detail < findings[j].Detail
	})
	for i := range findings {
		findings[i].FindingNo = i + 1
	}
	return findings
}

// excerptOf truncates a line for display, counting characters rather than bytes
// so a multi-byte character is never cut in half.
func excerptOf(text string, limit int) string {
	if limit <= 0 {
		limit = DefaultExcerptChars
	}
	text = strings.TrimRight(text, " \t")
	if utf8.RuneCountInString(text) <= limit {
		return text
	}
	runes := []rune(text)
	return string(runes[:limit]) + "…"
}

// MaxReferenceChars and the other input limits restate the column CHECKs, so a
// rejection names the field instead of arriving as a driver error.
const (
	MaxReferenceChars = 40
	MaxTitleChars     = 120
	MaxFilenameChars  = 200
	MaxSourceChars    = 2000000
)

// ScanInput is a report somebody asked to save: which file, under what
// reference, checked on what date.
type ScanInput struct {
	Reference string
	Title     string
	Filename  string
	ScanDate  Date
	Source    string
}

// Validate checks a save request against the same rules the column constraints
// enforce, plus the two cross-field rules no column constraint can express.
func (in ScanInput) Validate() FieldErrors {
	errs := FieldErrors{}

	ref := strings.TrimSpace(in.Reference)
	switch {
	case ref == "":
		errs.Add("reference", "a reference is needed so the report can be found again")
	case utf8.RuneCountInString(ref) > MaxReferenceChars:
		errs.Add("reference", "the reference must be 40 characters or fewer")
	case strings.HasPrefix(strings.ToUpper(ref), SampleReferencePrefix):
		// The interface labels a report whose reference starts with the marker
		// as sample data. A real report must not be able to wear that label,
		// or the marker stops meaning anything in either direction.
		errs.Add("reference", "a reference starting with "+SampleReferencePrefix+
			" is reserved for the sample reports, which are made up")
	}

	if n := utf8.RuneCountInString(strings.TrimSpace(in.Title)); n < 1 || n > MaxTitleChars {
		errs.Add("title", "the title must be between 1 and 120 characters")
	}
	if n := utf8.RuneCountInString(strings.TrimSpace(in.Filename)); n < 1 || n > MaxFilenameChars {
		errs.Add("filename", "the file name must be between 1 and 200 characters")
	}
	if in.ScanDate.IsZero() {
		errs.Add("scanDate", "the date the file was checked is needed")
	}
	if in.Source == "" {
		errs.Add("source", "there is no file content to check")
	} else if utf8.RuneCountInString(in.Source) > MaxSourceChars {
		errs.Add("source", fmt.Sprintf(
			"this app does not save a file longer than %d characters", MaxSourceChars))
	}
	return errs
}

// Scan is a saved report: the input it was produced from, and the findings that
// were produced.
type Scan struct {
	ID           int64
	Reference    string
	Title        string
	Filename     string
	ScanDate     Date
	Source       string
	LineCount    int
	FindingCount int
	Provenance   Source
	Findings     []Finding
}

// IsSample reports whether this report is one of the made-up ones.
func (s Scan) IsSample() bool {
	return strings.HasPrefix(strings.ToUpper(s.Reference), SampleReferencePrefix)
}
