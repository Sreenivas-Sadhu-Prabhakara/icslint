package domain

import (
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

// Source records where a row's current values came from. It is the whole of the
// reference-seed merge rule: the seed updates rows that are still 'seed' and
// never touches rows that are 'user', and any write through the app flips a row
// to 'user' permanently.
type Source string

const (
	// SourceSeed marks a row whose values are still the shipped ones. The
	// reference seed may update it.
	SourceSeed Source = "seed"
	// SourceUser marks a row somebody has written to. The reference seed must
	// never touch it again.
	SourceUser Source = "user"
)

// Valid reports whether s is one of the two permitted values.
func (s Source) Valid() bool { return s == SourceSeed || s == SourceUser }

// IsDefault reports whether the row still carries the shipped values. Every
// screen that shows a rule has to show this, so a reader can tell a severity
// they set from one that arrived in the box.
func (s Source) IsDefault() bool { return s == SourceSeed }

// Tier is how much a violation costs the reader, on a four-way axis that the
// specification itself can settle.
//
// The axis is deliberately NOT "how loudly some calendar program fails". That
// would be a claim about software this app cannot see, cannot test offline, and
// which changes under it without notice. What RFC 5545 requires, on the other
// hand, is written down, quotable, and the same next year.
type Tier int

const (
	// TierTimeShift is a MUST-violation that changes the meaning of a date or a
	// time. The file still parses and still shows a time; it is a different
	// instant from the one the author wrote down.
	TierTimeShift Tier = 1
	// TierMust is a MUST-violation that leaves every date and time meaning what
	// it says.
	TierMust Tier = 2
	// TierShould is a SHOULD-violation.
	TierShould Tier = 3
	// TierWellFormed is a well-formedness error: the bytes do not make an
	// iCalendar content line at all, so nothing downstream can read the part of
	// the file that carries them.
	TierWellFormed Tier = 4
)

// TierLowest and TierHighest bound the axis. The database column is not
// constrained to this range on purpose: the range is a semantic rule, and a
// semantic rule belongs where it can be answered with a message naming the
// field rather than as a driver error. Tier.Known is that answer.
const (
	TierLowest  = 1
	TierHighest = 4
)

// Known reports whether t is one of the four tiers this app defines.
func (t Tier) Known() bool { return t >= TierLowest && t <= TierHighest }

// Label is the tier in words. A tier outside the four says so rather than
// rendering as a number the reader has no way to interpret.
func (t Tier) Label() string {
	switch t {
	case TierTimeShift:
		return "MUST, and it moves a date or a time"
	case TierMust:
		return "MUST, and no date or time moves"
	case TierShould:
		return "SHOULD"
	case TierWellFormed:
		return "not a well-formed content line"
	default:
		return "outside the four-way scale"
	}
}

// Short is the one-word form used in the CLI's left column.
func (t Tier) Short() string {
	switch t {
	case TierTimeShift:
		return "time"
	case TierMust:
		return "must"
	case TierShould:
		return "should"
	case TierWellFormed:
		return "syntax"
	default:
		return "other"
	}
}

// Rule is one row of the corpus: what RFC 5545 requires, in plain words, with
// the section it is drawn from and the sentence that says it.
//
// Every field except Code is editable. A reader who disagrees that a rule is
// worth tier 1 in their shop changes it, the row flips to source 'user', and no
// later version of this app overwrites that judgement.
type Rule struct {
	ID int64
	// Code is the stable identifier a finding reports and a script greps for.
	// It never changes meaning between versions.
	Code string
	// Title is the requirement in plain words.
	Title string
	// Tier is the severity on the four-way axis.
	Tier Tier
	// SpecSection is the RFC 5545 section the rule is drawn from, e.g. "3.3.5".
	SpecSection string
	// SpecQuote is the sentence in that section that says it, quoted exactly.
	SpecQuote string
	// Ambiguity is what a reader is left not knowing when a file breaks the
	// rule: the thing the violation makes unanswerable from the file alone.
	Ambiguity string
	// Active is false for a rule that has been retired. A retired rule produces
	// no findings. Retiring is how a rule is taken out of use; deleting the row
	// would only invite the next reference seed to put it back.
	Active    bool
	Source    Source
	UpdatedAt time.Time
}

// SpecReference renders the citation the way every screen and the CLI print it.
func (r Rule) SpecReference() string {
	if strings.TrimSpace(r.SpecSection) == "" {
		return ""
	}
	return "RFC 5545 section " + r.SpecSection
}

// RuleUpdate is an edit to one rule. Every editable field is replaced, so the
// caller sends the whole row back and there is no partial update to reason
// about. Code is not here: a rule's code is its identity.
type RuleUpdate struct {
	Title       string
	Tier        Tier
	SpecSection string
	SpecQuote   string
	Ambiguity   string
}

// Field length limits. They are the same numbers db/migrations spells as column
// CHECKs, so a rejection arrives as a 400 naming the field rather than as a
// driver error.
const (
	MaxRuleTitleChars       = 200
	MaxRuleSpecSectionChars = 20
	MaxRuleSpecQuoteChars   = 1000
	MaxRuleAmbiguityChars   = 500
)

// Validate checks a rule edit.
func (u RuleUpdate) Validate() FieldErrors {
	errs := FieldErrors{}
	// Rune counts, not byte counts: the column constraints use SQL length(),
	// which counts characters.
	if n := utf8.RuneCountInString(u.Title); n < 1 || n > MaxRuleTitleChars {
		errs.Add("title", "the requirement must be between 1 and 200 characters")
	}
	if !u.Tier.Known() {
		errs.Add("tier", "severity must be 1 (MUST, moves a time), 2 (MUST), 3 (SHOULD) or 4 (not well formed)")
	}
	if n := utf8.RuneCountInString(u.SpecSection); n < 1 || n > MaxRuleSpecSectionChars {
		errs.Add("specSection", "the RFC 5545 section must be between 1 and 20 characters")
	}
	if n := utf8.RuneCountInString(u.SpecQuote); n < 1 || n > MaxRuleSpecQuoteChars {
		errs.Add("specQuote", "the quoted sentence must be between 1 and 1000 characters")
	}
	if n := utf8.RuneCountInString(u.Ambiguity); n < 1 || n > MaxRuleAmbiguityChars {
		errs.Add("ambiguity", "the ambiguity left behind must be between 1 and 500 characters")
	}
	return errs
}

// RuleSet is the corpus as the evaluator uses it: rules by code.
//
// The corpus is the product. A detector in this package can notice something
// about a file, but it cannot report it unless the corpus carries a rule with
// that code and that rule is active. That is what makes the seeded rows
// load-bearing rather than documentation: retire a rule in the interface and the
// findings for it stop, on the next scan, with no code change.
type RuleSet struct {
	byCode map[string]Rule
}

// NewRuleSet indexes the corpus.
func NewRuleSet(rules []Rule) RuleSet {
	byCode := make(map[string]Rule, len(rules))
	for _, r := range rules {
		byCode[r.Code] = r
	}
	return RuleSet{byCode: byCode}
}

// Lookup returns the rule with this code and whether it is there and active.
func (s RuleSet) Lookup(code string) (Rule, bool) {
	r, ok := s.byCode[code]
	if !ok || !r.Active {
		return Rule{}, false
	}
	return r, true
}

// Len is how many rules the set carries, retired ones included.
func (s RuleSet) Len() int { return len(s.byCode) }

// Codes lists every code in the set, sorted, retired ones included.
func (s RuleSet) Codes() []string {
	out := make([]string, 0, len(s.byCode))
	for c := range s.byCode {
		out = append(out, c)
	}
	sort.Strings(out)
	return out
}

// Setting keys used by the checker. A setting missing from the database is not
// an error: LintSettingsFrom falls back to the figure named beside each key
// below, and the interface says the figure is a default.
const (
	// SettingMaxFindings caps how many findings one report carries.
	SettingMaxFindings = "max_findings_per_report"
	// SettingMaxFileBytes caps the size of a file this app will read.
	SettingMaxFileBytes = "max_file_bytes"
	// SettingExcerptChars caps how much of an offending line is quoted back.
	SettingExcerptChars = "excerpt_chars"
)

// Fallback values for the three settings, used only when the row is missing.
// They are round numbers chosen so a report stays readable, not measurements of
// anything; the interface labels them as editable defaults with no source.
const (
	DefaultMaxFindings = 500
	// DefaultMaxFileBytes is MaxSourceChars, deliberately, and the two must
	// stay equal. This is the size of a file the app will READ; MaxSourceChars
	// is the length of one it will SAVE, restated from the scan_report
	// source_text column's CHECK. When this was the larger of the two, a file
	// between the two figures was read, reported on in full, and then refused
	// at the save with a limit the Settings screen and the published explainer
	// had both said was 4000000. A limit a user is shown has to be one the app
	// can honour. A file is UTF-8, so a cap in bytes can never admit more
	// characters than itself.
	DefaultMaxFileBytes = MaxSourceChars
	DefaultExcerptChars = 120
)

// Setting is one operational default. Like Rule it is reference-seeded, so it
// carries provenance.
type Setting struct {
	ID        int64
	Key       string
	Label     string
	Unit      string
	ValueInt  int64
	Source    Source
	UpdatedAt time.Time
}

// LintSettings is the three figures the checker actually uses, resolved from the
// stored rows.
type LintSettings struct {
	MaxFindings  int
	MaxFileBytes int
	ExcerptChars int
}

// LintSettingsFrom resolves stored rows into the values the checker needs.
// Unknown keys are ignored and a missing or non-positive value falls back to the
// constant above, so a database that has not been seeded yet still produces a
// report rather than an error.
func LintSettingsFrom(settings []Setting) LintSettings {
	out := LintSettings{
		MaxFindings:  DefaultMaxFindings,
		MaxFileBytes: DefaultMaxFileBytes,
		ExcerptChars: DefaultExcerptChars,
	}
	for _, s := range settings {
		if s.ValueInt <= 0 {
			continue
		}
		switch s.Key {
		case SettingMaxFindings:
			out.MaxFindings = int(s.ValueInt)
		case SettingMaxFileBytes:
			out.MaxFileBytes = int(s.ValueInt)
		case SettingExcerptChars:
			out.ExcerptChars = int(s.ValueInt)
		}
	}
	return out
}

// Validate checks a setting edit. The upper bounds are the column CHECKs
// restated, so the rejection names the field.
func ValidateSettingValue(key string, value int64) FieldErrors {
	errs := FieldErrors{}
	if value <= 0 {
		errs.Add("valueInt", "the value must be greater than zero")
		return errs
	}
	switch key {
	case SettingMaxFindings:
		if value > 100000 {
			errs.Add("valueInt", "a report cannot carry more than 100000 findings")
		}
	case SettingMaxFileBytes:
		// The comment above says the upper bounds are the column CHECKs
		// restated. For this key that was not true: the bound was 100000000
		// and no column carries it, so a user could raise the read limit to
		// fifty times the length the save path accepts. MaxSourceChars is the
		// figure scan_report.source_text is actually CHECKed against.
		if value > MaxSourceChars {
			errs.Add("valueInt", fmt.Sprintf(
				"this app does not read files larger than %d bytes", MaxSourceChars))
		}
	case SettingExcerptChars:
		if value > 2000 {
			errs.Add("valueInt", "an excerpt cannot be longer than 2000 characters")
		}
	}
	return errs
}
