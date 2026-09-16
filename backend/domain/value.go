package domain

import "strings"

// TimeForm is which of RFC 5545 section 3.3.5's three DATE-TIME forms a value
// is written in, plus the two forms that are not valid there.
//
// The distinction is the whole of this app's first severity tier: a value in the
// wrong form still parses, still looks like a time, and denotes a different
// instant from the one the author meant.
type TimeForm int

const (
	// FormUnknown is a value that is neither a DATE nor a DATE-TIME.
	FormUnknown TimeForm = iota
	// FormDate is "19970714": section 3.3.4.
	FormDate
	// FormFloating is "19970714T133000": section 3.3.5 FORM #1, date with
	// local time, not bound to any time zone.
	FormFloating
	// FormUTC is "19970714T133000Z": section 3.3.5 FORM #2, date with UTC time.
	FormUTC
	// FormOffset is "19980119T230000-0800". Section 3.3.5: "The form of date
	// and time with UTC offset MUST NOT be used."
	FormOffset
)

// String names the form for a finding's detail text.
func (f TimeForm) String() string {
	switch f {
	case FormDate:
		return "DATE"
	case FormFloating:
		return "DATE-TIME, local time with no time zone"
	case FormUTC:
		return "DATE-TIME in UTC"
	case FormOffset:
		return "DATE-TIME with a UTC offset"
	default:
		return "not a date or date-time"
	}
}

// IsDateTime reports whether the form is one of the DATE-TIME forms, valid or
// not.
func (f TimeForm) IsDateTime() bool {
	return f == FormFloating || f == FormUTC || f == FormOffset
}

// ClassifyTime reads one property value and says which form it is written in.
//
// It reads the shape only. Whether 20261301 is a real date is DateValid's
// question, kept separate because the two produce different findings: a value
// in the wrong form is a rule violation, and a value that is not a date at all
// is a well-formedness error.
func ClassifyTime(value string) TimeForm {
	v := strings.TrimSpace(value)
	if !allDigits(v[:minInt(len(v), 8)]) || len(v) < 8 {
		return FormUnknown
	}
	if len(v) == 8 {
		return FormDate
	}
	if v[8] != 'T' || len(v) < 15 || !allDigits(v[9:15]) {
		return FormUnknown
	}
	switch {
	case len(v) == 15:
		return FormFloating
	case len(v) == 16 && v[15] == 'Z':
		return FormUTC
	case len(v) == 20 && (v[15] == '+' || v[15] == '-') && allDigits(v[16:20]):
		return FormOffset
	default:
		return FormUnknown
	}
}

// DateValid reports whether the leading date part of a DATE or DATE-TIME value
// names a real calendar date, and the time part a real time of day.
//
// This is the semantic check the shape check above cannot make: 20261301 has
// exactly the right shape and there is no thirteenth month.
//
// It is the conjunction of the two halves below, which are separate because the
// two halves are separate in RFC 5545 as well: the date part is section 3.3.4's
// and the time part is section 3.3.12's, and a finding has to say which of them
// the value broke and quote that one.
func DateValid(value string) bool {
	return dateValidDatePart(value) && dateValidTimePart(value)
}

// dateValidDatePart reports whether the leading eight digits name a real
// calendar date. Section 3.3.4: "date-month = 2DIGIT ;01-12", "date-mday =
// 2DIGIT ;01-28, 01-29, 01-30, 01-31 ;based on month/year".
func dateValidDatePart(value string) bool {
	v := strings.TrimSpace(value)
	if ClassifyTime(v) == FormUnknown {
		return false
	}
	_, err := NewDate(atoi(v[0:4]), atoi(v[4:6]), atoi(v[6:8]))
	return err == nil
}

// dateValidTimePart reports whether the time of day is a real one. A DATE has
// no time part, so it passes. Section 3.3.12: "time-hour = 2DIGIT ;00-23",
// "time-minute = 2DIGIT ;00-59", "time-second = 2DIGIT ;00-60".
func dateValidTimePart(value string) bool {
	v := strings.TrimSpace(value)
	form := ClassifyTime(v)
	if form == FormUnknown {
		return false
	}
	if !form.IsDateTime() {
		return true
	}
	hour, minute, second := atoi(v[9:11]), atoi(v[11:13]), atoi(v[13:15])
	// Second 60 is a leap second and is a real value in this format.
	return hour <= 23 && minute <= 59 && second <= 60
}

// SortKey renders a DATE or DATE-TIME value as a string that sorts in calendar
// order within one form. Two values are only comparable when they are in the
// same form and, for local times, under the same time zone reference; the
// caller checks that before using this.
func SortKey(value string) string {
	v := strings.TrimSpace(value)
	if ClassifyTime(v) == FormDate {
		// A DATE compared against a DATE-TIME would sort before every time of
		// day on the same date, which is the right answer for a start and the
		// wrong one for an end, so the two are never compared. Padding here
		// only makes the within-form comparison total.
		return v + "T000000"
	}
	if len(v) >= 15 {
		return v[:15]
	}
	return v
}

// Comparable reports whether two time-bearing properties can be ordered offline.
//
// Two UTC values always can. Two floating values can, on the assumption that the
// author meant the same wall clock for both. Two values under the same TZID can.
// Two values under DIFFERENT time zone references cannot: ordering them needs the
// offset rules for both zones on those dates, and this app has no time zone
// database and makes no network call, so it says nothing rather than guessing.
func Comparable(aForm, bForm TimeForm, aTZID, bTZID string) bool {
	if aForm != bForm {
		return false
	}
	switch aForm {
	case FormUTC:
		return true
	case FormFloating:
		return strings.EqualFold(aTZID, bTZID)
	case FormDate:
		return true
	default:
		return false
	}
}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func atoi(s string) int {
	n := 0
	for i := 0; i < len(s); i++ {
		n = n*10 + int(s[i]-'0')
	}
	return n
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// RecurParts splits an RRULE value into its rule parts, upper-casing the part
// names. Section 3.3.10: "recur = recur-rule-part *(";" recur-rule-part)".
func RecurParts(value string) map[string]string {
	out := map[string]string{}
	for _, part := range strings.Split(value, ";") {
		if part == "" {
			continue
		}
		name, val, found := strings.Cut(part, "=")
		if !found {
			continue
		}
		out[strings.ToUpper(strings.TrimSpace(name))] = strings.TrimSpace(val)
	}
	return out
}
