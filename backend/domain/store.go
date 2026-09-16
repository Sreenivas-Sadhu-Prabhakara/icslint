package domain

import "context"

// Store is everything this app needs from persistence, declared here and
// implemented in backend/store. The dependency points inward: this package
// never sees the implementation, so the parser and the rule evaluator above can
// be tested with no database at all.
//
// Every method takes a context and a profile id first. The profile id is always
// passed, even though one person runs this on one machine, because every query
// filters on it and every foreign key is composite on it -- a single-column
// reference to a parent row does not enforce tenancy, and a schema that can be
// wrong about whose data it returned is a schema worth not having.
//
// A row belonging to another profile comes back as ErrNotFound, never as a
// permission error: the caller must not be able to tell the two apart.
//
// Any write through this interface sets the row's source to 'user' and leaves
// it there. There is no method that sets a row back to 'seed'.
type Store interface {
	// ListRules returns the rule corpus, ordered by code. Retired rules are
	// included only when includeRetired is true.
	ListRules(ctx context.Context, profileID int64, includeRetired bool) ([]Rule, error)

	// GetRule returns one rule by its code, retired or not.
	GetRule(ctx context.Context, profileID int64, code string) (Rule, error)

	// UpdateRule replaces the editable fields of one rule and marks the row as
	// the user's, permanently.
	UpdateRule(ctx context.Context, profileID int64, code string, in RuleUpdate) (Rule, error)

	// SetRuleActive retires or restores one rule and marks the row as the
	// user's. Retiring is how a rule is taken out of use: deleting it would
	// only invite the next reference seed to put it back.
	SetRuleActive(ctx context.Context, profileID int64, code string, active bool) (Rule, error)

	// ListSettings returns the checker's operational settings, ordered by key.
	ListSettings(ctx context.Context, profileID int64) ([]Setting, error)

	// UpdateSetting replaces one setting's value and marks the row as the
	// user's.
	UpdateSetting(ctx context.Context, profileID int64, key string, valueInt int64) (Setting, error)

	// ListScans returns saved reports, newest first, without their findings.
	ListScans(ctx context.Context, profileID int64, limit int) ([]Scan, error)

	// GetScan returns one saved report with its findings.
	GetScan(ctx context.Context, profileID int64, id int64) (Scan, error)

	// CreateScan saves a report together with the findings it was produced
	// with. The findings are passed in rather than recomputed here: a saved
	// report is a snapshot of what the corpus said on the day, and recomputing
	// it on read would let an edit to a rule silently rewrite a report somebody
	// has already acted on.
	CreateScan(ctx context.Context, profileID int64, in ScanInput, report Report) (Scan, error)
}

// DefaultProfileID is the profile a single-machine install uses. Migration 0001
// creates it.
const DefaultProfileID int64 = 1
