package domain

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Report.Text renders a report the way the command line prints it.
//
// It returns a string and opens nothing: the domain does no I/O, so the caller
// decides where the text goes. Keeping the rendering here rather than in the
// command means the exact output a person reads in a terminal is covered by the
// tests in this package.
//
// The first line of every finding is deliberately in the shape editors and
// scripts already understand:
//
//	file.ics:14: time  ICS-T-TZID-ON-UTC  DTSTART carries TZID=... and its value is a DATE-TIME in UTC
//
// so that a line can be clicked, grepped or cut on a colon without this app
// inventing a format of its own.
type TextOptions struct {
	// Verbose adds the quoted specification sentence, the ambiguity the
	// violation leaves behind, and the offending line, under each finding.
	Verbose bool
	// NoColour is accepted and ignored: this renderer emits no escape codes at
	// all, so piping it into a file produces the same bytes as reading it.
	NoColour bool
}

// Text renders the whole report.
func (r Report) Text(opts TextOptions) string {
	var b strings.Builder
	name := r.Filename
	if name == "" {
		name = "(unnamed)"
	}

	if r.TooLarge {
		fmt.Fprintf(&b, "%s: not read: %d bytes, and the limit is %d\n", name, r.SizeBytes, r.LimitBytes)
		b.WriteString("nothing was checked, so nothing here says the file is clean\n")
		return b.String()
	}

	for _, f := range r.Findings {
		fmt.Fprintf(&b, "%s:%d: %s  %s  %s\n", name, f.Line, pad(f.Tier.Short(), 6), f.RuleCode, f.Detail)
		if !opts.Verbose {
			continue
		}
		if f.Excerpt != "" {
			fmt.Fprintf(&b, "        | %s\n", f.Excerpt)
		}
		if f.RuleTitle != "" {
			fmt.Fprintf(&b, "        rule:      %s\n", f.RuleTitle)
		}
		if ref := f.SpecReference(); ref != "" {
			fmt.Fprintf(&b, "        %s: %s\n", ref, f.SpecQuote)
		}
		if f.Ambiguity != "" {
			fmt.Fprintf(&b, "        leaves open: %s\n", f.Ambiguity)
		}
		b.WriteString("\n")
	}

	fmt.Fprintf(&b, "%s: %s over %s, from %s\n",
		name,
		plural(r.Count(), "finding", "findings"),
		plural(r.LineCount, "line", "lines"),
		plural(r.RulesConsidered, "active rule", "active rules"))
	if r.Count() > 0 {
		b.WriteString("  " + r.TierSummary() + "\n")
	}
	if r.Truncated {
		fmt.Fprintf(&b, "  the list stops at %d findings, which is where the setting is; there are more\n", r.TruncatedAt)
	}
	return b.String()
}

// TierSummary names how many findings landed in each tier that has any.
func (r Report) TierSummary() string {
	parts := []string{}
	for t := TierLowest; t <= TierHighest; t++ {
		if n := r.TierCounts[t]; n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", n, Tier(t).Label()))
		}
	}
	if n := r.TierCounts[0]; n > 0 {
		parts = append(parts, fmt.Sprintf("%d %s", n, Tier(0).Label()))
	}
	if len(parts) == 0 {
		return "nothing"
	}
	return strings.Join(parts, "; ")
}

// ByRule counts the findings per rule code, most first, then by code. It is what
// the interface's summary column shows.
func (r Report) ByRule() []RuleCount {
	counts := map[string]int{}
	for _, f := range r.Findings {
		counts[f.RuleCode]++
	}
	out := make([]RuleCount, 0, len(counts))
	for code, n := range counts {
		out = append(out, RuleCount{Code: code, Count: n})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Code < out[j].Code
	})
	return out
}

// RuleCount is one row of Report.ByRule.
type RuleCount struct {
	Code  string
	Count int
}

func pad(s string, width int) string {
	for len(s) < width {
		s += " "
	}
	return s
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}
