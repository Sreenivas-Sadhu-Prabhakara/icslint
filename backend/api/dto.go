// Package api is the HTTP boundary: request and response shapes, validation of
// everything that arrives from a client, and the mapping from domain errors to
// status codes.
//
// It depends on domain.Store, never on the concrete SQLite type in
// backend/store.
package api

import (
	"strconv"

	"github.com/Sreenivas-Sadhu-Prabhakara/icslint/backend/domain"
)

// ruleDTO is one corpus row on the wire.
//
// Source is on it deliberately. A screen that shows a rule has to show whether
// its severity is still the shipped one or a judgement somebody made, and it can
// only do that if the API says which.
type ruleDTO struct {
	Code          string `json:"code"`
	Title         string `json:"title"`
	Tier          int    `json:"tier"`
	TierLabel     string `json:"tierLabel"`
	TierShort     string `json:"tierShort"`
	TierKnown     bool   `json:"tierKnown"`
	SpecSection   string `json:"specSection"`
	SpecReference string `json:"specReference"`
	SpecQuote     string `json:"specQuote"`
	Ambiguity     string `json:"ambiguity"`
	Active        bool   `json:"active"`
	Source        string `json:"source"`
	IsDefault     bool   `json:"isDefault"`
}

func ruleToDTO(r domain.Rule) ruleDTO {
	return ruleDTO{
		Code: r.Code, Title: r.Title,
		Tier: int(r.Tier), TierLabel: r.Tier.Label(), TierShort: r.Tier.Short(), TierKnown: r.Tier.Known(),
		SpecSection: r.SpecSection, SpecReference: r.SpecReference(), SpecQuote: r.SpecQuote,
		Ambiguity: r.Ambiguity, Active: r.Active,
		Source: string(r.Source), IsDefault: r.Source.IsDefault(),
	}
}

func rulesToDTO(rules []domain.Rule) []ruleDTO {
	out := make([]ruleDTO, 0, len(rules))
	for _, r := range rules {
		out = append(out, ruleToDTO(r))
	}
	return out
}

// ruleUpdateRequest is the body of PUT /api/rules/{code}. Every field is
// required: the whole row is replaced, so there is no partial update whose
// omitted fields have to be guessed at.
type ruleUpdateRequest struct {
	Title       *string `json:"title"`
	Tier        *int    `json:"tier"`
	SpecSection *string `json:"specSection"`
	SpecQuote   *string `json:"specQuote"`
	Ambiguity   *string `json:"ambiguity"`
}

// toDomain reports every missing field by name before any of them is read.
func (r ruleUpdateRequest) toDomain() (domain.RuleUpdate, domain.FieldErrors) {
	errs := domain.FieldErrors{}
	required := map[string]bool{
		"title":       r.Title != nil,
		"tier":        r.Tier != nil,
		"specSection": r.SpecSection != nil,
		"specQuote":   r.SpecQuote != nil,
		"ambiguity":   r.Ambiguity != nil,
	}
	for field, present := range required {
		if !present {
			errs.Add(field, "this field is required")
		}
	}
	if !errs.OK() {
		return domain.RuleUpdate{}, errs
	}
	return domain.RuleUpdate{
		Title:       *r.Title,
		Tier:        domain.Tier(*r.Tier),
		SpecSection: *r.SpecSection,
		SpecQuote:   *r.SpecQuote,
		Ambiguity:   *r.Ambiguity,
	}, errs
}

// ruleActiveRequest is the body of PUT /api/rules/{code}/active. Retiring a rule
// is how a corpus row is taken out of use; there is no delete, because the next
// reference seed would put a deleted row back.
type ruleActiveRequest struct {
	Active *bool `json:"active"`
}

type settingDTO struct {
	Key       string `json:"key"`
	Label     string `json:"label"`
	Unit      string `json:"unit"`
	ValueInt  int64  `json:"valueInt"`
	Source    string `json:"source"`
	IsDefault bool   `json:"isDefault"`
}

func settingToDTO(s domain.Setting) settingDTO {
	return settingDTO{
		Key: s.Key, Label: s.Label, Unit: s.Unit, ValueInt: s.ValueInt,
		Source: string(s.Source), IsDefault: s.Source.IsDefault(),
	}
}

func settingsToDTO(settings []domain.Setting) []settingDTO {
	out := make([]settingDTO, 0, len(settings))
	for _, s := range settings {
		out = append(out, settingToDTO(s))
	}
	return out
}

type settingUpdateRequest struct {
	ValueInt *int64 `json:"valueInt"`
}

// findingDTO is one finding on the wire.
//
// LineDisplay is the line number rendered the way every screen and the command
// line print it, so a figure a reader compares across the two is formatted in
// exactly one place.
type findingDTO struct {
	FindingNo     int    `json:"findingNo"`
	RuleCode      string `json:"ruleCode"`
	Line          int    `json:"line"`
	LineDisplay   string `json:"lineDisplay"`
	Tier          int    `json:"tier"`
	TierLabel     string `json:"tierLabel"`
	TierShort     string `json:"tierShort"`
	Excerpt       string `json:"excerpt"`
	Detail        string `json:"detail"`
	RuleTitle     string `json:"ruleTitle"`
	SpecSection   string `json:"specSection"`
	SpecReference string `json:"specReference"`
	SpecQuote     string `json:"specQuote"`
	Ambiguity     string `json:"ambiguity"`
}

func findingToDTO(f domain.Finding) findingDTO {
	return findingDTO{
		FindingNo: f.FindingNo, RuleCode: f.RuleCode,
		Line: f.Line, LineDisplay: strconv.Itoa(f.Line),
		Tier: int(f.Tier), TierLabel: f.Tier.Label(), TierShort: f.Tier.Short(),
		Excerpt: f.Excerpt, Detail: f.Detail, RuleTitle: f.RuleTitle,
		SpecSection: f.SpecSection, SpecReference: f.SpecReference(), SpecQuote: f.SpecQuote,
		Ambiguity: f.Ambiguity,
	}
}

func findingsToDTO(findings []domain.Finding) []findingDTO {
	out := make([]findingDTO, 0, len(findings))
	for _, f := range findings {
		out = append(out, findingToDTO(f))
	}
	return out
}

// tierCountDTO is how many findings landed in one tier.
type tierCountDTO struct {
	Tier  int    `json:"tier"`
	Label string `json:"label"`
	Count int    `json:"count"`
}

// reportDTO is a whole report.
//
// tooLarge and truncated are on the wire because a short list and a whole list
// look identical once they are rendered, and a report of a file nothing read
// must never be shown as a clean one.
type reportDTO struct {
	Filename        string         `json:"filename"`
	LineCount       int            `json:"lineCount"`
	LineDisplay     string         `json:"lineDisplay"`
	FindingCount    int            `json:"findingCount"`
	CountDisplay    string         `json:"countDisplay"`
	Findings        []findingDTO   `json:"findings"`
	TierCounts      []tierCountDTO `json:"tierCounts"`
	TierSummary     string         `json:"tierSummary"`
	Clean           bool           `json:"clean"`
	Truncated       bool           `json:"truncated"`
	TruncatedAt     int            `json:"truncatedAt"`
	TooLarge        bool           `json:"tooLarge"`
	SizeBytes       int            `json:"sizeBytes"`
	LimitBytes      int            `json:"limitBytes"`
	RulesConsidered int            `json:"rulesConsidered"`
	Text            string         `json:"text"`
}

func reportToDTO(r domain.Report) reportDTO {
	counts := make([]tierCountDTO, 0, 5)
	for t := domain.TierLowest; t <= domain.TierHighest; t++ {
		counts = append(counts, tierCountDTO{
			Tier: t, Label: domain.Tier(t).Label(), Count: r.TierCounts[t],
		})
	}
	if r.TierCounts[0] > 0 {
		counts = append(counts, tierCountDTO{Tier: 0, Label: domain.Tier(0).Label(), Count: r.TierCounts[0]})
	}
	return reportDTO{
		Filename:     r.Filename,
		LineCount:    r.LineCount,
		LineDisplay:  strconv.Itoa(r.LineCount),
		FindingCount: r.Count(),
		CountDisplay: strconv.Itoa(r.Count()),
		Findings:     findingsToDTO(r.Findings),
		TierCounts:   counts,
		TierSummary:  r.TierSummary(),
		Clean:        r.Clean(),
		Truncated:    r.Truncated, TruncatedAt: r.TruncatedAt,
		TooLarge: r.TooLarge, SizeBytes: r.SizeBytes, LimitBytes: r.LimitBytes,
		RulesConsidered: r.RulesConsidered,
		Text:            r.Text(domain.TextOptions{}),
	}
}

// checkRequest is the body of POST /api/checks: check a file without saving
// anything.
type checkRequest struct {
	Filename string `json:"filename"`
	Source   string `json:"source"`
}

// saveScanRequest is the body of POST /api/scans.
type saveScanRequest struct {
	Reference string `json:"reference"`
	Title     string `json:"title"`
	Filename  string `json:"filename"`
	ScanDate  string `json:"scanDate"`
	Source    string `json:"source"`
}

// scanDTO is one saved report on the wire.
type scanDTO struct {
	ID           int64        `json:"id"`
	Reference    string       `json:"reference"`
	Title        string       `json:"title"`
	Filename     string       `json:"filename"`
	ScanDate     string       `json:"scanDate"`
	LineCount    int          `json:"lineCount"`
	FindingCount int          `json:"findingCount"`
	CountDisplay string       `json:"countDisplay"`
	IsSample     bool         `json:"isSample"`
	Source       string       `json:"sourceText"`
	Findings     []findingDTO `json:"findings"`
}

func scanToDTO(s domain.Scan) scanDTO {
	return scanDTO{
		ID: s.ID, Reference: s.Reference, Title: s.Title, Filename: s.Filename,
		ScanDate: s.ScanDate.String(), LineCount: s.LineCount,
		FindingCount: s.FindingCount, CountDisplay: strconv.Itoa(s.FindingCount),
		IsSample: s.IsSample(), Source: s.Source,
		Findings: findingsToDTO(s.Findings),
	}
}

func scansToDTO(scans []domain.Scan) []scanDTO {
	out := make([]scanDTO, 0, len(scans))
	for _, s := range scans {
		out = append(out, scanToDTO(s))
	}
	return out
}

// The response envelopes. Every list is wrapped in an object rather than
// returned as a bare array, so a field can be added later without changing the
// shape a client already parses.
type (
	rulesResponse struct {
		Rules []ruleDTO `json:"rules"`
	}
	ruleResponse struct {
		Rule ruleDTO `json:"rule"`
	}
	settingsResponse struct {
		Settings []settingDTO `json:"settings"`
	}
	settingResponse struct {
		Setting settingDTO `json:"setting"`
	}
	scansResponse struct {
		Scans []scanDTO `json:"scans"`
	}
	reportResponse struct {
		Report reportDTO `json:"report"`
	}
	healthResponse struct {
		Status string `json:"status"`
		Rules  int    `json:"rules"`
	}
)
