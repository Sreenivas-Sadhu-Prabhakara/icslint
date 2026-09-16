package api

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/Sreenivas-Sadhu-Prabhakara/icslint/backend/domain"
)

// fakeStore is an in-memory domain.Store.
//
// It exists because this package is only allowed to see the interface the domain
// declared, never the concrete SQLite type, so a handler test needs no database
// at all. That is the layering rule paying for itself: if api imported
// backend/store, every test in this file would need a file on disk and the gate
// would have one more way to be slow and flaky.
type fakeStore struct {
	rules    []domain.Rule
	settings []domain.Setting
	scans    []domain.Scan
	nextID   int64

	// failWith, when set, is returned by every method, so the handlers' 500 path
	// is exercised rather than assumed.
	failWith error
}

func newFakeStore() *fakeStore {
	f := &fakeStore{nextID: 1}
	for i, code := range domain.AllRuleCodes {
		f.rules = append(f.rules, domain.Rule{
			ID:          int64(i + 1),
			Code:        code,
			Title:       "requirement for " + code,
			Tier:        tierForCode(code),
			SpecSection: "3.1",
			SpecQuote:   "quoted sentence for " + code,
			Ambiguity:   "what " + code + " leaves undecided",
			Active:      true,
			Source:      domain.SourceSeed,
		})
	}
	f.settings = []domain.Setting{
		{ID: 1, Key: domain.SettingExcerptChars, Label: "Excerpt length", Unit: "characters",
			ValueInt: domain.DefaultExcerptChars, Source: domain.SourceSeed},
		{ID: 2, Key: domain.SettingMaxFileBytes, Label: "Largest file", Unit: "bytes",
			ValueInt: domain.DefaultMaxFileBytes, Source: domain.SourceSeed},
		{ID: 3, Key: domain.SettingMaxFindings, Label: "Most findings", Unit: "findings",
			ValueInt: domain.DefaultMaxFindings, Source: domain.SourceSeed},
	}
	f.nextID = 1
	return f
}

func tierForCode(code string) domain.Tier {
	switch {
	case strings.HasPrefix(code, "ICS-W-"):
		return domain.TierWellFormed
	case strings.HasPrefix(code, "ICS-M-"):
		return domain.TierMust
	case strings.HasPrefix(code, "ICS-T-"):
		return domain.TierTimeShift
	default:
		return domain.TierShould
	}
}

func (f *fakeStore) ListRules(_ context.Context, _ int64, includeRetired bool) ([]domain.Rule, error) {
	if f.failWith != nil {
		return nil, f.failWith
	}
	out := []domain.Rule{}
	for _, r := range f.rules {
		if r.Active || includeRetired {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Code < out[j].Code })
	return out, nil
}

func (f *fakeStore) GetRule(_ context.Context, _ int64, code string) (domain.Rule, error) {
	if f.failWith != nil {
		return domain.Rule{}, f.failWith
	}
	for _, r := range f.rules {
		if r.Code == code {
			return r, nil
		}
	}
	return domain.Rule{}, fmt.Errorf("get rule: %w", domain.ErrNotFound)
}

func (f *fakeStore) UpdateRule(_ context.Context, _ int64, code string, in domain.RuleUpdate) (domain.Rule, error) {
	if f.failWith != nil {
		return domain.Rule{}, f.failWith
	}
	for i, r := range f.rules {
		if r.Code != code {
			continue
		}
		f.rules[i].Title = in.Title
		f.rules[i].Tier = in.Tier
		f.rules[i].SpecSection = in.SpecSection
		f.rules[i].SpecQuote = in.SpecQuote
		f.rules[i].Ambiguity = in.Ambiguity
		f.rules[i].Source = domain.SourceUser
		return f.rules[i], nil
	}
	return domain.Rule{}, fmt.Errorf("update rule: %w", domain.ErrNotFound)
}

func (f *fakeStore) SetRuleActive(_ context.Context, _ int64, code string, active bool) (domain.Rule, error) {
	if f.failWith != nil {
		return domain.Rule{}, f.failWith
	}
	for i, r := range f.rules {
		if r.Code != code {
			continue
		}
		f.rules[i].Active = active
		f.rules[i].Source = domain.SourceUser
		return f.rules[i], nil
	}
	return domain.Rule{}, fmt.Errorf("set rule active: %w", domain.ErrNotFound)
}

func (f *fakeStore) ListSettings(_ context.Context, _ int64) ([]domain.Setting, error) {
	if f.failWith != nil {
		return nil, f.failWith
	}
	out := append([]domain.Setting(nil), f.settings...)
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out, nil
}

func (f *fakeStore) UpdateSetting(_ context.Context, _ int64, key string, valueInt int64) (domain.Setting, error) {
	if f.failWith != nil {
		return domain.Setting{}, f.failWith
	}
	for i, s := range f.settings {
		if s.Key != key {
			continue
		}
		f.settings[i].ValueInt = valueInt
		f.settings[i].Source = domain.SourceUser
		return f.settings[i], nil
	}
	return domain.Setting{}, fmt.Errorf("update setting: %w", domain.ErrNotFound)
}

func (f *fakeStore) ListScans(_ context.Context, _ int64, limit int) ([]domain.Scan, error) {
	if f.failWith != nil {
		return nil, f.failWith
	}
	out := append([]domain.Scan(nil), f.scans...)
	sort.Slice(out, func(i, j int) bool { return out[i].ID > out[j].ID })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (f *fakeStore) GetScan(_ context.Context, _ int64, id int64) (domain.Scan, error) {
	if f.failWith != nil {
		return domain.Scan{}, f.failWith
	}
	for _, s := range f.scans {
		if s.ID == id {
			return s, nil
		}
	}
	return domain.Scan{}, fmt.Errorf("get report: %w", domain.ErrNotFound)
}

func (f *fakeStore) CreateScan(_ context.Context, _ int64, in domain.ScanInput, report domain.Report) (domain.Scan, error) {
	if f.failWith != nil {
		return domain.Scan{}, f.failWith
	}
	for _, s := range f.scans {
		if s.Reference == in.Reference {
			return domain.Scan{}, fmt.Errorf("save report: %w", domain.ErrDuplicate)
		}
	}
	saved := domain.Scan{
		ID: f.nextID, Reference: in.Reference, Title: in.Title, Filename: in.Filename,
		ScanDate: in.ScanDate, Source: in.Source,
		LineCount: report.LineCount, FindingCount: report.Count(),
		Provenance: domain.SourceUser, Findings: report.Findings,
	}
	f.nextID++
	f.scans = append(f.scans, saved)
	return saved, nil
}

// The fake satisfies the same interface the SQLite store does, checked at
// compile time so a method added to the interface breaks here rather than in a
// confusing place.
var _ domain.Store = (*fakeStore)(nil)
