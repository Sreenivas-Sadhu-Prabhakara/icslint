package domain

// The rule codes.
//
// A code is a promise: it identifies the same requirement in every version of
// this app, so a script that greps for one keeps working and a rule somebody
// edited keeps its identity. A code is never reused for a different requirement
// and never renamed to mean something else.
//
// The prefix after ICS- says which tier the shipped corpus puts the rule in --
// T for a MUST that moves a time, M for a MUST that does not, S for a SHOULD,
// W for a well-formedness error. The prefix is a mnemonic only: the tier that
// counts is the one in the corpus row, which a reader may have changed.
const (
	// Well-formedness.
	RuleLineBreak         = "ICS-W-LINE-BREAK"
	RuleNoNameSeparator   = "ICS-W-NO-SEPARATOR"
	RuleBadName           = "ICS-W-BAD-NAME"
	RuleControlChar       = "ICS-W-CONTROL-CHAR"
	RuleUnclosedComponent = "ICS-W-UNCLOSED"
	RuleNotVCalendar      = "ICS-W-NOT-VCALENDAR"

	// MUST, with no date or time moved.
	RuleProdIDMissing    = "ICS-M-PRODID-MISSING"
	RuleVersionMissing   = "ICS-M-VERSION-MISSING"
	RuleNoComponent      = "ICS-M-NO-COMPONENT"
	RuleUIDMissing       = "ICS-M-UID-MISSING"
	RuleDTStampMissing   = "ICS-M-DTSTAMP-MISSING"
	RulePropertyRepeated = "ICS-M-PROPERTY-REPEATED"
	RuleParamDQuote      = "ICS-M-PARAM-DQUOTE"

	// MUST, and a date or a time means something else than it says.
	RuleTZIDOnUTC                 = "ICS-T-TZID-ON-UTC"
	RuleTZIDNoVTimezone           = "ICS-T-TZID-NO-VTIMEZONE"
	RuleUTCOffset                 = "ICS-T-UTC-OFFSET"
	RuleDTEndBeforeStart          = "ICS-T-DTEND-BEFORE-DTSTART"
	RuleDTEndTypeMismatch         = "ICS-T-DTEND-TYPE-MISMATCH"
	RuleDTEndAndDuration          = "ICS-T-DTEND-AND-DURATION"
	RuleDTStampNotUTC             = "ICS-T-DTSTAMP-NOT-UTC"
	RuleUntilAndCount             = "ICS-T-UNTIL-AND-COUNT"
	RuleUntilNotUTC               = "ICS-T-UNTIL-NOT-UTC"
	RuleUntilTypeMismatch         = "ICS-T-UNTIL-TYPE-MISMATCH"
	RuleDTStartMissing            = "ICS-T-DTSTART-MISSING"
	RuleTimeValueNotACalendarDate = "ICS-T-VALUE-NOT-A-DATE"

	// SHOULD.
	RuleLineTooLong   = "ICS-S-LINE-TOO-LONG"
	RuleFloatingTime  = "ICS-S-FLOATING-TIME"
	RuleRRuleRepeated = "ICS-S-RRULE-REPEATED"
	RuleUIDNoDomain   = "ICS-S-UID-NO-DOMAIN"
)

// AllRuleCodes is every code a detector in this package can produce, in the
// order the corpus ships them. It exists so that a test can assert the corpus
// and the detectors have not drifted apart: a corpus row with no detector is a
// promise nothing keeps, and a detector with no corpus row produces a finding
// that cannot be explained or switched off.
var AllRuleCodes = []string{
	RuleLineBreak,
	RuleNoNameSeparator,
	RuleBadName,
	RuleControlChar,
	RuleUnclosedComponent,
	RuleNotVCalendar,

	RuleProdIDMissing,
	RuleVersionMissing,
	RuleNoComponent,
	RuleUIDMissing,
	RuleDTStampMissing,
	RulePropertyRepeated,
	RuleParamDQuote,

	RuleTZIDOnUTC,
	RuleTZIDNoVTimezone,
	RuleUTCOffset,
	RuleDTEndBeforeStart,
	RuleDTEndTypeMismatch,
	RuleDTEndAndDuration,
	RuleDTStampNotUTC,
	RuleUntilAndCount,
	RuleUntilNotUTC,
	RuleUntilTypeMismatch,
	RuleDTStartMissing,
	RuleTimeValueNotACalendarDate,

	RuleLineTooLong,
	RuleFloatingTime,
	RuleRRuleRepeated,
	RuleUIDNoDomain,
}

// MaxLineOctets is the length RFC 5545 section 3.1 asks a content line to stay
// under: "Lines of text SHOULD NOT be longer than 75 octets, excluding the line
// break." It counts octets, not characters, which is why SourceLine carries a
// byte length rather than a rune count.
const MaxLineOctets = 75
