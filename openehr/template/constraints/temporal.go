package constraints

import (
	"cmp"
	"fmt"
	"strconv"
	"strings"

	"github.com/cadasto/openehr-sdk-go/internal/iso8601"
)

// CDate constrains an RM ISO_DATE value (C_DATE). With no Pattern and no
// Range, Validate accepts exactly the strings rm.DVDate.ValidISO8601
// accepts: a full date, a year and month, or a year alone, in the extended
// layout ("2026-05-24", "2026-05", "2026") or the basic one ("20260524",
// "202605"), with the month and day checked against the calendar.
//
// Pattern is the ADL 1.4 date pattern, kept verbatim ("yyyy-mm-dd",
// "yyyy-??-XX"). Validate reads its letters in either case: a field written
// in its letters, or as a literal number ("1995-??-XX"), is mandatory, a
// field written ?? is optional, and one written XX is not allowed. A value
// the pattern does not admit is a CodePatternMismatch. A pattern outside
// that grammar, or one that breaks the ADL rule that only ?? or XX follow a
// ?? field and only XX an XX field, is a CodeInvalidValue on every value.
//
// Range is the AOM 1.4 range. A date is compared with each bound at the
// precision the two share: field by field from the year down, over the
// fields both carry, the first that differs deciding, and a date equal to
// the bound on every shared field equal to it. A bound so covers the whole
// period it names: "2021-05" lies within the range from 1900 to 2021, both
// included, and outside the one that excludes 2021. That is not the order of
// rm.DVDate.Compare, which reads "2021-05" as its first day. A value outside
// the range is a CodeOutOfRange.
//
// TimezoneValidity is the timezone_validity the ITS-XML C_DATE carries. A
// date has no zone, so ValidityOptional and ValidityDisallowed admit every
// date, and ValidityMandatory, which no date can meet, is a CodeInvalidValue
// on every value; the compile step refuses it in strict mode and reads it
// as optional otherwise.
type CDate struct {
	Pattern          string
	Range            TemporalRange
	TimezoneValidity ValidityKind
}

func (CDate) isPrimitive() {}

// ExampleValue returns a date written to Pattern and inside Range: the
// sentinel "2020-01-01", else the range's lower bound, else its upper
// bound, the first that Validate accepts. The sentinel takes the fields
// the pattern allows; a bound is tried as written, then with those fields,
// which equal it at the precision the two share, and where the range
// excludes it, moved: a lower bound up by one unit of the last field they
// share, to the start of the next period, and an upper bound down by one
// unit of its own last field, to the end of the period before. Under
// "yyyy-mm-dd" the range above 2021 gives "2022-01-01". When none passes, it returns "2020-01-01",
// which Validate then refuses. That happens when no date
// meets both the pattern and the range, or the pattern or a bound is
// malformed, and also, though a date meets both, when the pattern writes
// the month or the day as a literal number beside a range: written to the
// pattern, a bound takes the literal, which can move it out of the range.
// "yyyy-06-dd" with the range up to 2004-05-20 gives "2020-01-01", though
// "2003-06-01" is valid. Only an OPT that breaks the ITS-XML pattern
// grammar, which admits no literal, reaches that case.
func (c CDate) ExampleValue() any {
	return clockExample(clockDate, c.Pattern, c.Range, c.TimezoneValidity, "2020-01-01")
}

// Validate accepts a Go string that rm.DVDate.ValidISO8601 accepts as a
// date value, partial dates included, that Pattern admits and that lies in
// Range. It reports any other string as not a valid ISO 8601 date, and
// each clause the date fails with its own violation.
func (c CDate) Validate(value any) []Violation {
	return validateClock(clockDate, c.Pattern, c.Range, c.TimezoneValidity, value)
}

// CTime constrains an RM ISO_TIME value (C_TIME). With no Pattern and no
// Range, Validate accepts exactly the strings rm.DVTime.ValidISO8601
// accepts: the extended layouts hh:mm:ss and hh:mm, the basic layouts
// hhmmss and hhmm, or hh alone, with a comma or dot fraction on the seconds
// and a zone of Z, ±hh, ±hhmm or ±hh:mm. The hour runs from 00 to 23, and
// the second may be 60 for a leap second.
//
// Pattern is the ADL 1.4 time pattern, kept verbatim ("hh:mm:ss",
// "hh:??:XX"), read as [CDate] reads a date pattern. A fraction is allowed
// wherever seconds are. A trailing timezone pattern makes a zone
// mandatory: "Z" admits Z only, and ±hh, ±hh:mm or ±hhmm, signed +, - or ±,
// admits any zone, Z included, whatever shape the suffix writes. Without
// one, a zone is optional.
//
// Range is the AOM 1.4 range. A time and a bound written with one zone
// designator, or both with none, are compared on their clocks at the
// precision they share, as [CDate] compares a date, from the hour down, the
// seconds with their fraction as one field: "10:30" lies within the range
// up to 10, included. When both carry a zone and the designators differ,
// they are ordered as instants, each clock read in UTC, a minute or a second
// left out counting as 0. When one carries a zone and the other does not,
// they are ordered as XML Schema 1.0 Part 2 orders a dateTime: the one with
// no zone is read at +14:00 and at -14:00, a reduced time covering the whole
// hour or minute it names, and the two are ordered only where both readings
// agree. Within 14 hours of each other they are not ordered, so that bound
// does not refuse the time. "08:00:00Z" is after "09:30:00+02:00",
// "09:00:00" is not ordered against it, and "20:00:00" is after
// "02:00:00Z". A value outside the range is a CodeOutOfRange.
//
// TimezoneValidity is the AOM 1.4 timezone_validity: ValidityMandatory
// refuses a time with no zone, and ValidityDisallowed one with a zone, as a
// CodePatternMismatch. Where Pattern writes a zone suffix too, both rules
// apply.
type CTime struct {
	Pattern          string
	Range            TemporalRange
	TimezoneValidity ValidityKind
}

func (CTime) isPrimitive() {}

// ExampleValue returns a time written to Pattern and inside Range, chosen
// as [CDate.ExampleValue] chooses a date, where a literal minute or second
// can move a bound out of the range. Written to the pattern, a time keeps
// its zone, takes Z where the pattern or TimezoneValidity requires a zone it
// lacks, is read in UTC where the pattern requires Z and it carries another
// zone, and drops its zone where TimezoneValidity disallows one. A bound
// that keeps its zone moves as a date does, and a lower bound that loses a
// fraction of a second moves up by a second. A bound read in UTC is ordered
// as an instant, so a lower one also moves up by one unit of its last field
// where writing it drops a part of it. Its sentinel is "12:00:00".
//
// Where none of these is accepted, it tries the time halfway between the
// bounds, with its fraction of a second where the pattern writes seconds: a
// range open above takes the lower bound one second on, no later than the
// end of the day, and one open below the upper bound one second back, no
// earlier than its start. The range above 23:59:59 gives "23:59:59.5". A
// time halfway that leaves its day, and then each bound that carries a
// zone, are written with the clock and the zone an hour or more across,
// which names the same instant, so the time is compared with the bound as
// an instant: under "hh:mm:XX±hh:mm" the range above 23:59Z gives
// "23:00-01:00". A range that only a time its bounds do not order meets, a
// time with a zone within 14 hours of bounds that carry none, gives the
// sentinel, which Validate refuses: the range below 00:00:00 gives
// "12:00:00", though "00:00:00Z" is valid.
func (c CTime) ExampleValue() any {
	return clockExample(clockTime, c.Pattern, c.Range, c.TimezoneValidity, "12:00:00")
}

// Validate accepts a Go string that rm.DVTime.ValidISO8601 accepts as a
// time value, partial times included, that Pattern admits and that lies in
// Range. It reports any other string as not a valid ISO 8601 time, and
// each clause the time fails with its own violation.
func (c CTime) Validate(value any) []Violation {
	return validateClock(clockTime, c.Pattern, c.Range, c.TimezoneValidity, value)
}

// CDateTime constrains an RM ISO_DATE_TIME value (C_DATE_TIME). With no
// Pattern and no Range, Validate accepts exactly the strings
// rm.DVDateTime.ValidISO8601 accepts: a date as [CDate] accepts it,
// optionally followed by "T" and a time as [CTime] accepts it. A time needs
// a full date before it, and the date and the time use the same layout,
// both extended ("2026-05-24T10:30:00Z") or both basic
// ("20260524T103000Z"); the zone may be written in either layout.
//
// Pattern is the ADL 1.4 date/time pattern, kept verbatim
// ("yyyy-mm-ddTHH:MM:SS", "yyyy-mm-ddThh:??:??"), read as [CDate] and
// [CTime] read theirs; "T" or a space separates its date from its time.
//
// Range is the AOM 1.4 range, compared as [CTime] compares a time, from the
// year down: at the precision a date-time and a bound share when they carry
// one zone designator or none, so "2021-12-31T23:59:30" lies within the
// range up to 2021-12-31T23:59, included; as instants, a reduced value
// standing for the start of the period it names, when both carry a zone and
// the designators differ; and, when one carries a zone and the other does
// not, a reduced value covering its whole period, as before or after where
// they lie more than 14 hours apart, and as equal where the one with a zone
// lies inside the other's period at both readings, 14 hours in from either
// end of it. A date with no time carries none. So the range from
// 2020-01-01T00:00 to 2021-12-31T23:59 refuses "2022-11-02T19:32:40Z", and
// the range up to 2030 admits "2030-06-01T10:00Z", as it admits
// "2030-06-01T10:00", while the range below 2030 refuses both. A value
// outside the range is a CodeOutOfRange.
//
// TimezoneValidity is read as [CTime] reads it; a date-time with no time has
// no zone, so ValidityMandatory refuses it.
type CDateTime struct {
	Pattern          string
	Range            TemporalRange
	TimezoneValidity ValidityKind
}

func (CDateTime) isPrimitive() {}

// ExampleValue returns a date-time written to Pattern and inside Range,
// chosen as [CDate.ExampleValue] chooses a date, with the zone written and a
// bound moved as [CTime.ExampleValue] says; a literal field after the year
// can move a bound out of the range. Its sentinel is "2020-01-01T12:00:00Z".
// Where none of these is accepted, it tries the date-time halfway between
// the bounds, and each bound in a zone an hour across, as
// [CTime.ExampleValue] does: the range between 2021-05-15T10:00:00Z and
// 2021-05-15T10:00:01Z, both excluded, gives "2021-05-15T10:00:00.5Z". A
// range that only a date-time its bounds do not order meets, one with no
// zone within 14 hours of bounds that carry one, gives the sentinel, which
// Validate refuses: under "yyyy-mm-ddThh:mm:XX" that range gives it, though
// "2021-05-15T10:00" is valid. Where the bounds carry no zone, the
// sentinel, which carries one, is ordered against them as any value is, so
// Validate refuses it for the range only where it lies more than 14 hours
// outside them.
func (c CDateTime) ExampleValue() any {
	return clockExample(clockDateTime, c.Pattern, c.Range, c.TimezoneValidity, "2020-01-01T12:00:00Z")
}

// Validate accepts a Go string that rm.DVDateTime.ValidISO8601 accepts as
// a date-time value, a date alone and other partial forms included, that
// Pattern admits and that lies in Range. It reports any other string as
// not a valid ISO 8601 date-time, and each clause the date-time fails with
// its own violation.
func (c CDateTime) Validate(value any) []Violation {
	return validateClock(clockDateTime, c.Pattern, c.Range, c.TimezoneValidity, value)
}

// CDuration constrains an RM ISO_DURATION value (C_DURATION). With no
// Pattern and no Range, Validate accepts exactly the strings
// rm.DVDuration.ValidISO8601 accepts: P[nY][nM][nW][nD][T[nH][nM][nS]],
// with each designator at most once and in that order, at least one
// component in all and at least one after a T, and a comma or dot fraction
// on the seconds only. Two openEHR additions to ISO 8601 are accepted too:
// a leading minus sign ("-P1D") and W mixed with the other designators
// ("P1Y2W").
//
// Pattern is the ADL 1.4 duration pattern, kept verbatim ("PYMWD", "PTM"):
// the designators a value may carry, Y, M, W and D before T and H, M and S
// after it, in either case. A value of either sign is admitted, and a
// fraction wherever S is. A value that carries another designator is a
// CodePatternMismatch. A pattern outside that grammar, or one that names no
// designator, is a CodeInvalidValue on every value. The AOM 1.4
// per-designator flags (years_allowed and the rest) are not read: the
// ITS-XML C_DURATION carries the pattern in their place.
//
// Range is the AOM 1.4 range, in the order of rm.DVDuration.Compare, by
// BASE Iso8601_duration.to_seconds: a year and a month count at the
// Time_definitions averages of 365.24 and 30.42 days, so P1D equals PT24H
// and P1Y is longer than P12M. A value outside it is a CodeOutOfRange.
type CDuration struct {
	Pattern string
	Range   TemporalRange
}

func (CDuration) isPrimitive() {}

// ExampleValue returns a duration written to Pattern and inside Range, the
// first that Validate accepts of: zero in days, or in the pattern's first
// designator when it names no days ("P0D", "P0Y", "PT0M"); the range's
// lower bound as written, then that length counted in each designator the
// pattern names, rounded up and moved past an excluded end; the upper bound
// likewise, rounded down; and the length halfway between the two bounds,
// in seconds with its fraction to the microsecond, where the pattern names
// seconds, so the range between PT0S and PT0.5S, both excluded, gives
// "PT0.25S". When none passes, as when no duration meets both the pattern
// and the range, or the pattern or a bound is malformed, it returns "P0D",
// which Validate then refuses.
func (c CDuration) ExampleValue() any {
	allowed := allDesignators
	if c.Pattern != "" {
		set, ok := parseDurationPattern(c.Pattern)
		if !ok {
			return "P0D"
		}
		allowed = set
	}
	for _, s := range c.exampleCandidates(allowed) {
		if len(c.Validate(s)) == 0 {
			return s
		}
	}
	return "P0D"
}

// exampleCandidates returns the durations ExampleValue tries, in order,
// for a pattern that admits the designators allowed.
func (c CDuration) exampleCandidates(allowed uint8) []string {
	zero := "P0D"
	if allowed&designatorDays == 0 {
		for _, u := range durationUnits {
			if allowed&u.bit != 0 {
				zero = formatCount(0, u)
				break
			}
		}
	}
	out := []string{zero}
	r := c.Range
	if r.IsBounded() {
		if !r.LowerUnbounded {
			out = append(out, r.Lower)
			if lo, ok := durationSeconds(r.Lower); ok {
				out = appendCounts(out, lo, allowed, true, !r.LowerInclusive)
			}
		}
		if !r.UpperUnbounded {
			out = append(out, r.Upper)
			if hi, ok := durationSeconds(r.Upper); ok {
				out = appendCounts(out, hi, allowed, false, !r.UpperInclusive)
			}
		}
		out = append(out, durationMidway(r, allowed))
	}
	return out
}

// durationMidway returns the duration halfway between the two bounds of r,
// in seconds with its fraction to the microsecond, such as "PT0.25S"
// between PT0S and PT0.5S and "PT0.15S" between PT0.1S and PT0.2S, or to
// the digit it needs where that rounding would reach a bound; and "" where
// r lacks a bound, a bound is malformed, the bounds leave no room between
// them, or allowed does not hold the seconds, the one designator that
// takes a fraction.
func durationMidway(r TemporalRange, allowed uint8) string {
	if r.LowerUnbounded || r.UpperUnbounded || allowed&designatorSeconds == 0 {
		return ""
	}
	lo, loOK := durationSeconds(r.Lower)
	hi, hiOK := durationSeconds(r.Upper)
	if !loOK || !hiOK || hi <= lo {
		return ""
	}
	mid := lo + (hi-lo)/2
	// The fraction to the microsecond, as midway writes a clock's, so that
	// the float64 sum writes no digits past it.
	text := strings.TrimRight(strings.TrimRight(strconv.FormatFloat(mid, 'f', 6, 64), "0"), ".")
	if v, err := strconv.ParseFloat(text, 64); err != nil || v <= lo || v >= hi {
		text = strconv.FormatFloat(mid, 'f', -1, 64)
	}
	if abs, negative := strings.CutPrefix(text, "-"); negative {
		return "-PT" + abs + "S"
	}
	return "PT" + text + "S"
}

// Validate accepts a Go string that rm.DVDuration.ValidISO8601 accepts as
// a duration value, that carries only the designators Pattern names and
// that lies in Range. It reports any other string, such as "", "P", "PT" or
// "P1DT", as not a valid ISO 8601 duration, and each clause the duration
// fails with its own violation.
func (c CDuration) Validate(value any) []Violation {
	s, ok := value.(string)
	if !ok {
		return []Violation{{Code: CodeWrongType, Detail: fmt.Sprintf("expected string duration, got %T", value)}}
	}
	d, err := iso8601.ParseDuration(s)
	if err != nil {
		return []Violation{{Code: CodeInvalidValue, Detail: "value is not a valid ISO 8601 duration", Value: Redact(value)}}
	}
	var out []Violation
	if c.Pattern != "" {
		if allowed, ok := parseDurationPattern(c.Pattern); !ok {
			out = append(out, malformedPattern(c.Pattern, "duration"))
		} else if designatorsOf(s)&^allowed != 0 {
			out = append(out, patternMismatch(c.Pattern, value))
		}
	}
	secs := d.ToSeconds()
	order := func(bound string) (sign int, ordered, ok bool) {
		b, ok := durationSeconds(bound)
		return cmp.Compare(secs, b), true, ok
	}
	return appendRangeViolation(out, c.Range, order, "duration", value)
}

// ValidityKind is the AOM 1.4 VALIDITY_KIND of the timezone_validity of a
// C_DATE, C_TIME or C_DATE_TIME: whether a value must, may or must not carry
// a time zone. An OPT writes it as a word, mandatory, optional or
// prohibited (disallowed in AOM 1.4), or, in the older XML schemas, as the
// code 1001, 1002 or 1003. The zero value is ValidityOptional, so a
// constraint that sets none leaves the zone open.
type ValidityKind uint8

const (
	// ValidityOptional admits a value with or without a zone: optional or
	// 1002, or no timezone_validity.
	ValidityOptional ValidityKind = iota
	// ValidityMandatory requires a zone: mandatory or 1001.
	ValidityMandatory
	// ValidityDisallowed refuses a zone: prohibited, disallowed or 1003.
	ValidityDisallowed
)

// TemporalRange is the AOM 1.4 range of a C_DATE, C_TIME, C_DATE_TIME or
// C_DURATION: an interval whose bounds are ISO 8601 text of the
// constrained type ("2004-05-20", "09:30:00", "PT0S"). Its flags read as
// those of [NumericRange]: LowerInclusive and UpperInclusive close a side,
// and LowerUnbounded and UpperUnbounded open it, its bound then ignored.
//
// The zero value constrains nothing, as if both sides were unbounded:
// [TemporalRange.IsBounded] reports false for it. A side that is not
// unbounded needs a bound the ISO 8601 parse of the constrained type
// accepts; the constraint's Validate reports a bound it refuses as a
// CodeInvalidValue on every value.
type TemporalRange struct {
	// Lower and Upper are the bounds, as ISO 8601 text of the constrained
	// type.
	Lower, Upper string

	// LowerInclusive and UpperInclusive close the bounds. The zero value
	// is exclusive on both sides; the compile step reads a flag the OPT
	// omits as true on a bounded side and false on an unbounded one.
	LowerInclusive, UpperInclusive bool

	// LowerUnbounded and UpperUnbounded leave a side open; Lower or Upper
	// is then ignored.
	LowerUnbounded, UpperUnbounded bool
}

// IsBounded reports whether the range constrains anything. It returns
// false for the zero value and for a range with both sides unbounded.
func (r TemporalRange) IsBounded() bool {
	if r == (TemporalRange{}) {
		return false
	}
	return !r.LowerUnbounded || !r.UpperUnbounded
}

// String renders the range in interval notation, as [NumericRange.String]
// does: "[P0Y..P150Y]" for a closed range, "[PT0S..*)" for one open above.
// The zero value renders as "(*..*)".
func (r TemporalRange) String() string {
	unbounded := !r.IsBounded()
	var sb strings.Builder
	if r.LowerInclusive {
		sb.WriteByte('[')
	} else {
		sb.WriteByte('(')
	}
	if r.LowerUnbounded || unbounded {
		sb.WriteByte('*')
	} else {
		sb.WriteString(r.Lower)
	}
	sb.WriteString("..")
	if r.UpperUnbounded || unbounded {
		sb.WriteByte('*')
	} else {
		sb.WriteString(r.Upper)
	}
	if r.UpperInclusive {
		sb.WriteByte(']')
	} else {
		sb.WriteByte(')')
	}
	return sb.String()
}

// boundOrder compares a value with a bound written as ISO 8601 text: sign
// is the sign of the value less the bound, ordered is false for a pair the
// order leaves unordered, and ok is false for a bound that is not ISO 8601
// text of the constrained type.
type boundOrder func(bound string) (sign int, ordered, ok bool)

// contains reports whether a value lies in the range, order comparing it
// with each bound. A bound the value is not ordered against does not
// exclude it. ok is false when a side that is not unbounded has a bound
// order cannot read.
func (r TemporalRange) contains(order boundOrder) (in, ok bool) {
	if !r.IsBounded() {
		return true, true
	}
	in = true
	if !r.LowerUnbounded {
		c, ordered, ok := order(r.Lower)
		if !ok {
			return false, false
		}
		if ordered {
			in = c > 0 || (r.LowerInclusive && c == 0)
		}
	}
	if !r.UpperUnbounded {
		c, ordered, ok := order(r.Upper)
		if !ok {
			return false, false
		}
		if ordered {
			in = in && (c < 0 || (r.UpperInclusive && c == 0))
		}
	}
	return in, true
}

// appendRangeViolation appends to out the violation of the range clause
// for a value that order compares with each bound, if any: a
// CodeInvalidValue for a bound order cannot read, or a CodeOutOfRange for a
// value outside r. kind names the constrained type for the Detail.
func appendRangeViolation(out []Violation, r TemporalRange, order boundOrder, kind string, value any) []Violation {
	in, ok := r.contains(order)
	switch {
	case !ok:
		return append(out, Violation{Code: CodeInvalidValue, Detail: fmt.Sprintf("constraint range %s has a bound that is not a valid ISO 8601 %s", r, kind)})
	case !in:
		return append(out, Violation{Code: CodeOutOfRange, Detail: fmt.Sprintf("value outside %s", r), Value: Redact(value)})
	}
	return out
}

// malformedPattern is the violation for a pattern outside the ADL 1.4
// grammar of kind. It holds no Value: the constraint is at fault, not the
// value.
func malformedPattern(pattern, kind string) Violation {
	return Violation{Code: CodeInvalidValue, Detail: fmt.Sprintf("constraint pattern %q is not a valid ADL 1.4 %s pattern", pattern, kind)}
}

// patternMismatch is the violation for a value pattern does not admit.
func patternMismatch(pattern string, value any) Violation {
	return Violation{Code: CodePatternMismatch, Detail: fmt.Sprintf("value does not match pattern %q", pattern), Value: Redact(value)}
}

// clockKind says which fields the values of a date, time or date-time
// constraint carry.
type clockKind uint8

const (
	clockDate clockKind = iota
	clockTime
	clockDateTime
)

// The fields of a date/time pattern and value, in their written order.
const (
	fieldYear = iota
	fieldMonth
	fieldDay
	fieldHour
	fieldMinute
	fieldSecond
	fieldCount
)

// span returns the fields a value of the kind carries, from lo up to hi.
func (k clockKind) span() (lo, hi int) {
	switch k {
	case clockDate:
		return fieldYear, fieldHour
	case clockTime:
		return fieldHour, fieldCount
	case clockDateTime:
	}
	return fieldYear, fieldCount
}

// String names the kind as a Detail does.
func (k clockKind) String() string {
	switch k {
	case clockDate:
		return "date"
	case clockTime:
		return "time"
	case clockDateTime:
	}
	return "date-time"
}

// fieldLayouts give, for each field, the letter a pattern writes it in,
// its width, and the separator written before it; the first field of a
// kind has none.
var fieldLayouts = [fieldCount]struct {
	letter byte
	width  int
	before byte
}{
	fieldYear:   {'y', 4, 0},
	fieldMonth:  {'m', 2, '-'},
	fieldDay:    {'d', 2, '-'},
	fieldHour:   {'h', 2, 'T'},
	fieldMinute: {'m', 2, ':'},
	fieldSecond: {'s', 2, ':'},
}

// fieldMinimum is the value a field the value leaves out is written with,
// and stands for where the value is ordered as an instant.
var fieldMinimum = [fieldCount]int{fieldMonth: 1, fieldDay: 1}

// validity is what a pattern field asks of the value's field, the AOM 1.4
// VALIDITY_KIND. Its order matters: in a valid pattern it never decreases
// from left to right.
type validity uint8

const (
	fieldMandatory validity = iota
	fieldOptional
	fieldDisallowed
)

// patternField is one field of a date/time pattern.
type patternField struct {
	validity validity
	// literal is the value a field written as a number requires, or -1.
	literal int
}

// zoneRule is what the timezone pattern of a time or date/time pattern
// asks of the value.
type zoneRule uint8

const (
	zoneOptional zoneRule = iota // no timezone pattern
	zoneRequired                 // ±hh, ±hh:mm or ±hhmm: a zone, Z included
	zoneUTC                      // Z: the zone Z
)

// clockPattern is an ADL 1.4 date, time or date/time pattern, read.
type clockPattern struct {
	fields [fieldCount]patternField
	zone   zoneRule
}

// anyClock is the pattern of a constraint that gives none: each field is
// optional, and so is the zone.
func anyClock() clockPattern {
	var p clockPattern
	for i := range p.fields {
		p.fields[i] = patternField{validity: fieldOptional, literal: -1}
	}
	return p
}

// parseClockPattern reads s as an ADL 1.4 pattern of kind k: yyyy-mm-dd,
// hh:mm:ss, or the two joined by T or a space, each field in its letters,
// ?? or XX (the year, and the hour of a time, only in letters) or a
// literal number, in either case, and a time followed by an optional
// timezone pattern. It reports false for other text, for a pattern that
// breaks the ADL rule that only ?? or XX follow a ?? field and only XX an
// XX field, and for a timezone pattern with no time to follow.
func parseClockPattern(k clockKind, s string) (clockPattern, bool) {
	var p clockPattern
	lo, hi := k.span()
	rest := s
	for i := lo; i < hi; i++ {
		l := fieldLayouts[i]
		if i > lo {
			if rest == "" || !separates(rest[0], l.before) {
				return p, false
			}
			rest = rest[1:]
		}
		if len(rest) < l.width {
			return p, false
		}
		f, ok := readPatternField(rest[:l.width], l.letter, i > lo)
		if !ok {
			return p, false
		}
		p.fields[i] = f
		rest = rest[l.width:]
	}
	zone, ok := readZonePattern(rest)
	if !ok || (k == clockDate && zone != zoneOptional) {
		return p, false
	}
	p.zone = zone
	prev := fieldMandatory
	for i := lo; i < hi; i++ {
		if p.fields[i].validity < prev {
			return p, false
		}
		prev = p.fields[i].validity
	}
	if zone != zoneOptional && p.fields[fieldHour].validity == fieldDisallowed {
		return p, false
	}
	return p, true
}

// separates reports whether c is the separator want of a pattern: the
// letter T, in either case, or a space, before the time of a date/time.
func separates(c, want byte) bool {
	if want == 'T' {
		return c == 'T' || c == 't' || c == ' '
	}
	return c == want
}

// readPatternField reads one field of a date/time pattern: the letter
// repeated, ?? or XX where the field may vary, or a literal number.
func readPatternField(s string, letter byte, canVary bool) (patternField, bool) {
	switch {
	case repeats(s, letter):
		return patternField{validity: fieldMandatory, literal: -1}, true
	case canVary && repeats(s, '?'):
		return patternField{validity: fieldOptional, literal: -1}, true
	case canVary && repeats(s, 'x'):
		return patternField{validity: fieldDisallowed, literal: -1}, true
	}
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return patternField{}, false
		}
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return patternField{}, false
	}
	return patternField{validity: fieldMandatory, literal: n}, true
}

// readZonePattern reads the timezone pattern that may follow a time: none,
// Z, or a sign (+, - or ±) with hh, hh:mm or hhmm, in either case.
func readZonePattern(s string) (zoneRule, bool) {
	switch s {
	case "":
		return zoneOptional, true
	case "Z", "z":
		return zoneUTC, true
	}
	body, ok := strings.CutPrefix(s, "±")
	if !ok {
		if s[0] != '+' && s[0] != '-' {
			return 0, false
		}
		body = s[1:]
	}
	hh, mm, colon := strings.Cut(body, ":")
	switch {
	case colon && len(hh) == 2 && len(mm) == 2:
	case !colon && len(body) == 4:
		hh, mm = body[:2], body[2:]
	case !colon && len(body) == 2:
	default:
		return 0, false
	}
	if !repeats(hh, 'h') || (mm != "" && !repeats(mm, 'm')) {
		return 0, false
	}
	return zoneRequired, true
}

// repeats reports whether s is the lower-case ASCII c repeated, each byte
// in either case.
func repeats(s string, c byte) bool {
	if s == "" {
		return false
	}
	for i := range len(s) {
		b := s[i]
		if 'A' <= b && b <= 'Z' {
			b += 'a' - 'A'
		}
		if b != c {
			return false
		}
	}
	return true
}

// clockValue is a date, time or date-time value, read by the RM's ISO 8601
// parse.
type clockValue struct {
	date    iso8601.Date
	time    iso8601.Time
	hasTime bool
}

// parseClock reads s as a value of kind k, or reports false when the RM's
// ISO 8601 parse refuses it.
func parseClock(k clockKind, s string) (clockValue, bool) {
	var v clockValue
	var err error
	switch k {
	case clockDate:
		v.date, err = iso8601.ParseDate(s)
	case clockTime:
		v.time, err = iso8601.ParseTime(s)
		v.hasTime = true
	case clockDateTime:
		v.date, v.time, err = iso8601.ParseDateTime(s)
		// A date carries no T, so a date-time that parses has a time
		// exactly when it has one.
		v.hasTime = strings.Contains(s, "T")
	}
	return v, err == nil
}

// field returns the value of field i and whether the value carries it.
func (v clockValue) field(i int) (int, bool) {
	switch i {
	case fieldYear:
		return v.date.Year, true
	case fieldMonth:
		return v.date.Month, v.date.MonthKnown
	case fieldDay:
		return v.date.Day, v.date.DayKnown
	case fieldHour:
		return v.time.Hour, v.hasTime
	case fieldMinute:
		return v.time.Minute, v.time.MinuteKnown
	}
	return v.time.Second, v.time.SecondKnown
}

// magnitude is the value's clock-local place in time, before its zone is
// applied: days for a date, seconds for a time or a date-time.
// clockOrder.compare applies the zones itself, where the RM's Compare reads
// a zoned date-time in UTC.
func (v clockValue) magnitude(k clockKind) float64 {
	switch k {
	case clockDate:
		return float64(v.date.Magnitude())
	case clockTime:
		return v.time.Magnitude()
	case clockDateTime:
	}
	return iso8601.DateTimeMagnitude(v.date, v.time)
}

// fields returns the value's fields as written, clock-local, for the order
// at the precision two values share.
func (v clockValue) fields(k clockKind) iso8601.Fields {
	switch k {
	case clockDate:
		return iso8601.DateFields(v.date)
	case clockTime:
		return iso8601.TimeFields(v.time)
	case clockDateTime:
	}
	return iso8601.DateTimeFields(v.date, v.time, v.hasTime)
}

// extent returns the stretch of time the value covers, clock-local, a
// reduced value up to the start of the next period it names, for the order
// of a value with a zone against one with none.
func (v clockValue) extent(k clockKind) iso8601.Span {
	if k == clockTime {
		return iso8601.TimeSpan(v.time)
	}
	return iso8601.DateTimeSpan(v.date, v.time, v.hasTime)
}

// zone returns the zone designator the value carries, as written, or ""
// for a date, a time with no zone, or a date-time with no time.
func (v clockValue) zone() string {
	return v.time.Zone
}

// clockOrder orders the value v of kind k against a bound; its compare
// method is the range's boundOrder. It is a value, not a closure, so the
// order of a value in a bounded range is built without allocation.
type clockOrder struct {
	k clockKind
	v clockValue
}

// compare returns the order of the value against bound (REQ-103 § Validate
// contract): at the precision the two share (iso8601.Fields.Compare) when
// they carry one zone designator or none, so a bound covers the whole
// period it names; as instants (iso8601.UTCMagnitude), a partial value
// standing for the start of its period, when both carry a zone and the
// designators differ; and when one carries a zone and the other does not, as
// XML Schema 1.0 Part 2 §3.2.7.4 orders a dateTime (iso8601.OrderAcrossZone):
// the one with no zone read at +14:00 and at -14:00, a partial value
// covering its whole period, and not ordered where the two readings
// disagree. A date carries none, so dates are ordered at their shared
// precision.
func (o clockOrder) compare(bound string) (sign int, ordered, ok bool) {
	k, v := o.k, o.v
	b, ok := parseClock(k, bound)
	if !ok {
		return 0, false, false
	}
	zone, bzone := v.zone(), b.zone()
	switch {
	case zone == bzone:
		return v.fields(k).Compare(b.fields(k)), true, true
	case bzone == "":
		sign, ordered := iso8601.OrderAcrossZone(v.extent(k), zone, b.extent(k))
		return sign, ordered, true
	case zone == "":
		sign, ordered := iso8601.OrderAcrossZone(b.extent(k), bzone, v.extent(k))
		return -sign, ordered, true
	}
	utc, zoned := iso8601.UTCMagnitude(v.magnitude(k), zone)
	butc, bzoned := iso8601.UTCMagnitude(b.magnitude(k), bzone)
	if !zoned || !bzoned {
		return 0, false, true
	}
	return cmp.Compare(utc, butc), true, true
}

// admits reports whether the pattern admits the value v of kind k.
func (p clockPattern) admits(k clockKind, v clockValue) bool {
	lo, hi := k.span()
	for i := lo; i < hi; i++ {
		n, known := v.field(i)
		switch f := p.fields[i]; f.validity {
		case fieldMandatory:
			if !known || (f.literal >= 0 && n != f.literal) {
				return false
			}
		case fieldOptional:
		case fieldDisallowed:
			if known {
				return false
			}
		}
	}
	switch p.zone {
	case zoneRequired:
		return v.time.ZoneKnown
	case zoneUTC:
		return v.time.Zone == "Z"
	case zoneOptional:
	}
	return true
}

// validateClock is the Validate of CDate, CTime and CDateTime, kind k
// naming which.
func validateClock(k clockKind, pattern string, r TemporalRange, tz ValidityKind, value any) []Violation {
	s, ok := value.(string)
	if !ok {
		return []Violation{{Code: CodeWrongType, Detail: fmt.Sprintf("expected string %s, got %T", k, value)}}
	}
	v, ok := parseClock(k, s)
	if !ok {
		return []Violation{{Code: CodeInvalidValue, Detail: "value is not a valid ISO 8601 " + k.String(), Value: Redact(value)}}
	}
	var out []Violation
	if pattern != "" {
		if p, ok := parseClockPattern(k, pattern); !ok {
			out = append(out, malformedPattern(pattern, k.String()))
		} else if !p.admits(k, v) {
			out = append(out, patternMismatch(pattern, value))
		}
	}
	out = appendZoneViolation(out, k, tz, v, value)
	if !r.IsBounded() {
		return out
	}
	return appendRangeViolation(out, r, clockOrder{k: k, v: v}.compare, k.String(), value)
}

// appendZoneViolation appends to out the violation of the timezone_validity
// clause tz for the value v of kind k, if any: a CodePatternMismatch for a
// value with no zone where tz makes one mandatory, or with one where tz
// disallows it, and a CodeInvalidValue, which holds no Value, for a tz no
// value can meet: mandatory on a date, which carries no zone, or a value
// outside the three kinds.
func appendZoneViolation(out []Violation, k clockKind, tz ValidityKind, v clockValue, value any) []Violation {
	switch tz {
	case ValidityOptional:
	case ValidityMandatory:
		switch {
		case k == clockDate:
			return append(out, Violation{Code: CodeInvalidValue, Detail: "constraint timezone_validity mandatory cannot hold for a date, which carries no time zone"})
		case v.zone() == "":
			return append(out, Violation{Code: CodePatternMismatch, Detail: "value carries no time zone, which timezone_validity makes mandatory", Value: Redact(value)})
		}
	case ValidityDisallowed:
		if v.zone() != "" {
			return append(out, Violation{Code: CodePatternMismatch, Detail: "value carries a time zone, which timezone_validity disallows", Value: Redact(value)})
		}
	default:
		return append(out, Violation{Code: CodeInvalidValue, Detail: fmt.Sprintf("constraint timezone_validity %d is not a VALIDITY_KIND", tz)})
	}
	return out
}

// clockExample is the ExampleValue of CDate, CTime and CDateTime, kind k
// naming which; see [CDate.ExampleValue] and [CTime.ExampleValue].
func clockExample(k clockKind, pattern string, r TemporalRange, tz ValidityKind, sentinel string) string {
	p := anyClock()
	if pattern != "" {
		var ok bool
		if p, ok = parseClockPattern(k, pattern); !ok {
			return sentinel
		}
	}
	var candidates []string
	if v, ok := parseClock(k, sentinel); ok {
		candidates = append(candidates, p.fit(k, v, tz, 0, false))
	}
	if r.IsBounded() {
		if !r.LowerUnbounded {
			candidates = append(candidates, r.Lower)
			if v, ok := parseClock(k, r.Lower); ok {
				candidates = append(candidates, p.fit(k, v, tz, 1, !r.LowerInclusive))
			}
		}
		if !r.UpperUnbounded {
			candidates = append(candidates, r.Upper)
			if v, ok := parseClock(k, r.Upper); ok {
				candidates = append(candidates, p.fit(k, v, tz, -1, !r.UpperInclusive))
			}
		}
		candidates = append(candidates, p.midway(k, r, tz))
		candidates = append(candidates, p.inAnotherZone(k, r, tz)...)
	}
	for _, s := range candidates {
		if s != "" && len(validateClock(k, pattern, r, tz, s)) == 0 {
			return s
		}
	}
	return sentinel
}

// secondsPerDay is the length of a day, which a time of day stays inside.
const secondsPerDay = 86400

// midway returns the value of kind k halfway between the edges of the
// range r, with the fraction of a second it has, written to the pattern in
// the zone [clockPattern.zoneOf] gives the lower bound, or the upper where r
// has no lower. An edge is a bound; a range with no upper bound takes the
// lower one second on, and a time no later than the end of its day, and one
// with no lower bound the upper one second back, and a time no earlier than
// the start of its day. An upper bound in another zone than the lower is
// read in the lower's zone. A time halfway that leaves its day is written
// with its clock and its zone moved by whole hours, so that it names the
// same instant inside the day (zoneAcross). midway returns "" for a date,
// for a pattern that leaves out the seconds, for a bound that carries no
// seconds, so that it stands for a whole period, for bounds one of which
// carries a zone and the other none, for edges that leave no room between
// them, and for a time that cannot be so written.
func (p clockPattern) midway(k clockKind, r TemporalRange, tz ValidityKind) string {
	if k == clockDate || p.fields[fieldSecond].validity == fieldDisallowed {
		return ""
	}
	var bounds []clockValue
	for _, b := range []struct {
		text      string
		unbounded bool
	}{{r.Lower, r.LowerUnbounded}, {r.Upper, r.UpperUnbounded}} {
		if b.unbounded {
			bounds = append(bounds, clockValue{})
			continue
		}
		v, ok := parseClock(k, b.text)
		if !ok || !v.hasTime || !v.time.SecondKnown {
			return ""
		}
		bounds = append(bounds, v)
	}
	lower, upper := bounds[0], bounds[1]
	ref := lower
	if r.LowerUnbounded {
		ref = upper
	}
	lo, hi := lower.magnitude(k), upper.magnitude(k)
	switch {
	case r.LowerUnbounded:
		lo = hi - 1
		if k == clockTime && hi > 0 {
			lo = max(lo, 0)
		}
	case r.UpperUnbounded:
		hi = lo + 1
		if k == clockTime && lo < secondsPerDay {
			hi = min(hi, secondsPerDay)
		}
	case lower.zone() != upper.zone():
		lowerOffset, lowerZoned := zoneOffset(lower.zone())
		upperOffset, upperZoned := zoneOffset(upper.zone())
		if !lowerZoned || !upperZoned {
			return ""
		}
		hi += float64(lowerOffset - upperOffset)
	}
	if hi <= lo {
		return ""
	}
	zone, shift := p.zoneOf(ref, tz)
	mid := lo + (hi-lo)/2 + float64(shift)
	if k == clockTime && (mid < 0 || mid >= secondsPerDay) {
		var hours int
		if zone, hours = p.zoneAcross(zone, tz, mid); hours == 0 {
			return ""
		}
		mid -= float64(hours) * 3600
	}
	whole := floor(mid)
	// The fraction to the microsecond, so that a sum of float64 seconds
	// writes no digits past it.
	micros := int64((mid-float64(whole))*1e6 + 0.5)
	if micros >= 1e6 {
		whole, micros = whole+1, 0
	}
	var f [fieldCount]int
	secs := whole
	if k == clockDateTime {
		days := floorDiv(whole, secondsPerDay)
		setDate(&f, int(days))
		secs -= days * secondsPerDay
	}
	f[fieldHour], f[fieldMinute], f[fieldSecond] = int(secs/3600), int(secs%3600/60), int(secs%60)
	lo2, hi2 := k.span()
	for i := lo2; i < hi2; i++ {
		if lit := p.fields[i].literal; lit >= 0 {
			f[i] = lit
		}
	}
	digits := ""
	if micros > 0 {
		digits = strings.TrimRight(fmt.Sprintf(".%06d", micros), "0")
	}
	return formatClock(k, f, hi2, digits, zone)
}

// floor returns the largest whole number not above x, which lies inside
// the range of an int64.
func floor(x float64) int64 {
	n := int64(x)
	if float64(n) > x {
		n--
	}
	return n
}

// floorDiv returns a divided by b, which is above 0, rounded down.
func floorDiv(a, b int64) int64 {
	q := a / b
	if a%b != 0 && a < 0 {
		q--
	}
	return q
}

// inAnotherZone returns the candidates of kind k in the range r written in
// another zone than their bound: each bound that carries a zone, with its
// clock and its zone moved an hour, back for the lower bound and on for the
// upper, so that it names the same instant, then moved past the bound as
// [clockPattern.fit] moves it. Such a value is compared with the bound as an
// instant, not at the precision the two share, so it can lie past a bound
// the pattern cannot write to its precision, and a time can lie past the
// end of its bound's day, or before its start. It returns none for a date,
// or where tz disallows a zone or the pattern requires Z, and leaves out a
// time whose moved clock leaves the day.
func (p clockPattern) inAnotherZone(k clockKind, r TemporalRange, tz ValidityKind) []string {
	if k == clockDate || tz == ValidityDisallowed || p.zone == zoneUTC {
		return nil
	}
	var out []string
	for _, b := range []struct {
		text      string
		unbounded bool
		included  bool
		toward    int
	}{{r.Lower, r.LowerUnbounded, r.LowerInclusive, 1}, {r.Upper, r.UpperUnbounded, r.UpperInclusive, -1}} {
		if b.unbounded {
			continue
		}
		v, ok := parseClock(k, b.text)
		offset, zoned := zoneOffset(v.zone())
		if !ok || !zoned || !v.hasTime {
			continue
		}
		zone, ok := formatZone(offset - b.toward*3600)
		if !ok {
			continue
		}
		hour := v.time.Hour - b.toward
		switch {
		case hour >= 0 && hour <= 23:
		case k == clockTime:
			continue
		default:
			v.date = iso8601.DateOfMagnitude(v.date.Magnitude() - b.toward)
			hour = (hour + 24) % 24
		}
		v.time.Hour, v.time.Zone = hour, zone
		out = append(out, p.fit(k, v, tz, b.toward, !b.included))
	}
	return out
}

// zoneAcross returns the zone a time whose clock in zone, mid seconds from
// the start of its day, leaves the day is written in instead, and the hours
// its clock moves by to come back inside the day: zone moved by those hours,
// back for a time after the day and on for one before it, so the time names
// the same instant. hours is 0 where zone is none, tz disallows a zone, the
// pattern requires Z, or the moved zone is out of the range of a zone
// designator.
func (p clockPattern) zoneAcross(zone string, tz ValidityKind, mid float64) (string, int) {
	offset, zoned := zoneOffset(zone)
	if !zoned || tz == ValidityDisallowed || p.zone == zoneUTC {
		return zone, 0
	}
	var hours int
	if mid >= secondsPerDay {
		hours = int(floor((mid-secondsPerDay)/3600)) + 1
	} else {
		hours = -int(floor(-mid/3600)) - 1
	}
	moved, ok := formatZone(offset - hours*3600)
	if !ok {
		return zone, 0
	}
	return moved, hours
}

// zoneOffset returns the offset from UTC, in seconds, of the zone
// designator zone, and false for none or one ParseZone refuses.
func zoneOffset(zone string) (int, bool) {
	if zone == "" {
		return 0, false
	}
	offset, err := iso8601.ParseZone(zone)
	return offset, err == nil
}

// formatZone writes an offset from UTC, in seconds, as ±hh:mm, and reports
// false for one ParseZone would refuse.
func formatZone(offset int) (string, bool) {
	sign := '+'
	if offset < 0 {
		sign, offset = '-', -offset
	}
	zone := fmt.Sprintf("%c%02d:%02d", sign, offset/3600, offset%3600/60)
	_, err := iso8601.ParseZone(zone)
	return zone, err == nil
}

// fit writes the value v of kind k with the fields the pattern allows,
// fractions left out, and with the zone [clockPattern.zoneOf] gives it
// under the constraint's timezone_validity tz. Toward 1 it moves the result
// up to lie after v, as a value past a lower bound v must; toward -1 down
// to lie before v, as a value below an upper bound must, by one unit of a
// field where the order against v asks it. Written with the zone designator
// v carries, the result is compared with v at the precision the two share,
// where it equals v but for a fraction of a second it leaves out: it moves
// up by one unit of the last field the two share when excluded or when it
// left out a fraction, and down by one unit of its own last field when
// excluded and it left out none. Written with
// another zone, or none, it is compared with v as an instant, where a part
// it drops puts it before v: it moves by one unit of its last field, up when
// it dropped a part of v or excluded, down when excluded and it dropped
// nothing. A field the pattern writes as a literal takes that literal. It
// returns "" when a move leaves the day of a time.
func (p clockPattern) fit(k clockKind, v clockValue, tz ValidityKind, toward int, excluded bool) string {
	lo, hi := k.span()
	var f [fieldCount]int
	carried := lo // one past the last field v carries
	for i := lo; i < hi; i++ {
		n, known := v.field(i)
		if known {
			carried = i + 1
		} else {
			n = fieldMinimum[i]
		}
		f[i] = n
	}
	zone, shift := p.zoneOf(v, tz)
	if shift != 0 && !moveField(k, &f, fieldSecond, shift) {
		return ""
	}
	cut := hi
	for i := lo; i < hi; i++ {
		if p.fields[i].validity == fieldDisallowed {
			cut = i
			break
		}
	}
	// at is the field a move steps, and before reports whether the result
	// lies before v before any move.
	at, before := cut-1, v.time.Fraction > 0
	if zone == v.zone() {
		// A lower bound moves past the whole period v names, its start the
		// first value after it. An upper bound written at the start of that
		// period lies before it after one unit of its last field, the latest
		// value it can take, so it stays clear of a lower bound in another
		// zone that the period's start would meet.
		if toward > 0 {
			at = min(cut, carried) - 1
		}
		before = before && cut == hi
	} else {
		for i := cut; i < hi; i++ {
			before = before || f[i] != fieldMinimum[i]
		}
	}
	for i := cut; i < hi; i++ {
		f[i] = fieldMinimum[i]
	}
	var step int
	switch {
	case toward > 0 && (before || excluded):
		step = 1
	case toward < 0 && excluded && !before:
		step = -1
	}
	if step != 0 && !moveField(k, &f, at, step) {
		return ""
	}
	for i := lo; i < cut; i++ {
		if lit := p.fields[i].literal; lit >= 0 {
			f[i] = lit
		}
	}
	return formatClock(k, f, cut, "", zone)
}

// zoneOf returns the zone a value written to the pattern carries under the
// timezone_validity tz: none where tz disallows one; else the zone of v, Z
// where the pattern or tz asks for a zone that v lacks, and Z where the
// pattern asks for Z and v carries another zone. In that last case shift is
// the seconds that read the clock of v in UTC, its zone's offset from UTC
// negated; it is 0 otherwise.
func (p clockPattern) zoneOf(v clockValue, tz ValidityKind) (zone string, shift int) {
	if tz == ValidityDisallowed {
		return "", 0
	}
	zone = v.zone()
	if tz == ValidityMandatory && zone == "" {
		zone = "Z"
	}
	switch p.zone {
	case zoneUTC:
		if zone != "" && zone != "Z" {
			// v parsed, so its zone does.
			offset, _ := iso8601.ParseZone(zone)
			shift = -offset
		}
		zone = "Z"
	case zoneRequired:
		if zone == "" {
			zone = "Z"
		}
	case zoneOptional:
	}
	return zone, shift
}

// moveField adds step units of field i to the fields f of a value of kind
// k, carrying into the fields before it. It reports false when a time
// would leave its day.
func moveField(k clockKind, f *[fieldCount]int, i, step int) bool {
	switch i {
	case fieldYear:
		f[fieldYear] += step
	case fieldMonth:
		months := f[fieldYear]*12 + f[fieldMonth] - 1 + step
		f[fieldYear], f[fieldMonth] = months/12, months%12+1
	case fieldDay:
		setDate(f, dateOf(f).Magnitude()+step)
	default:
		units := [fieldCount]int{fieldHour: 3600, fieldMinute: 60, fieldSecond: 1}
		secs := f[fieldHour]*3600 + f[fieldMinute]*60 + f[fieldSecond] + step*units[i]
		const day = 86400
		switch {
		case secs >= day && k == clockDateTime:
			setDate(f, dateOf(f).Magnitude()+1)
			secs -= day
		case secs < 0 && k == clockDateTime:
			setDate(f, dateOf(f).Magnitude()-1)
			secs += day
		case secs < 0 || secs >= day:
			return false
		}
		f[fieldHour], f[fieldMinute], f[fieldSecond] = secs/3600, secs%3600/60, secs%60
	}
	return true
}

// dateOf returns the full date of the fields f.
func dateOf(f *[fieldCount]int) iso8601.Date {
	return iso8601.Date{Year: f[fieldYear], Month: f[fieldMonth], Day: f[fieldDay], MonthKnown: true, DayKnown: true}
}

// setDate sets the date fields of f to the date of magnitude days.
func setDate(f *[fieldCount]int, days int) {
	d := iso8601.DateOfMagnitude(days)
	f[fieldYear], f[fieldMonth], f[fieldDay] = d.Year, d.Month, d.Day
}

// formatClock writes the fields of f before cut in the extended layout of
// kind k, then fraction, the fraction of a second with its point or "",
// where they reach the second, and zone where they reach the hour.
func formatClock(k clockKind, f [fieldCount]int, cut int, fraction, zone string) string {
	lo, _ := k.span()
	var sb strings.Builder
	for i := lo; i < cut; i++ {
		if i > lo {
			sb.WriteByte(fieldLayouts[i].before)
		}
		if i == fieldYear {
			fmt.Fprintf(&sb, "%04d", f[i])
		} else {
			fmt.Fprintf(&sb, "%02d", f[i])
		}
	}
	if cut > fieldSecond {
		sb.WriteString(fraction)
	}
	if cut > fieldHour {
		sb.WriteString(zone)
	}
	return sb.String()
}

// The designators of a duration, as bits of a set.
const (
	designatorYears uint8 = 1 << iota
	designatorMonths
	designatorWeeks
	designatorDays
	designatorHours
	designatorMinutes
	designatorSeconds

	allDesignators = designatorSeconds<<1 - 1
)

// durationUnit is one designator of a duration: its bit, its letter,
// whether it follows T, and one of it, whose BASE to_seconds is its
// length.
type durationUnit struct {
	bit    uint8
	letter byte
	inTime bool
	one    iso8601.Duration
}

// durationUnits are the designators in their written order.
var durationUnits = [...]durationUnit{
	{designatorYears, 'Y', false, iso8601.Duration{Years: 1}},
	{designatorMonths, 'M', false, iso8601.Duration{Months: 1}},
	{designatorWeeks, 'W', false, iso8601.Duration{Weeks: 1}},
	{designatorDays, 'D', false, iso8601.Duration{Days: 1}},
	{designatorHours, 'H', true, iso8601.Duration{Hours: 1}},
	{designatorMinutes, 'M', true, iso8601.Duration{Minutes: 1}},
	{designatorSeconds, 'S', true, iso8601.Duration{Seconds: 1}},
}

// parseDurationPattern reads s as an ADL 1.4 duration pattern,
// P[Y][M][W][D][T[H][M][S]] in either case (the ITS-XML
// DurationConstraintPattern), into the set of designators it names. It
// reports false for other text and for a pattern that names none.
func parseDurationPattern(s string) (uint8, bool) {
	if s == "" || (s[0] != 'P' && s[0] != 'p') {
		return 0, false
	}
	var set uint8
	next, inTime := 0, false
	for i := 1; i < len(s); i++ {
		c := s[i]
		if 'a' <= c && c <= 'z' {
			c -= 'a' - 'A'
		}
		if c == 'T' && !inTime {
			inTime = true
			continue
		}
		j := next
		for j < len(durationUnits) && (durationUnits[j].inTime != inTime || durationUnits[j].letter != c) {
			if durationUnits[j].inTime && !inTime {
				return 0, false
			}
			j++
		}
		if j == len(durationUnits) {
			return 0, false
		}
		set |= durationUnits[j].bit
		next = j + 1
	}
	return set, set != 0
}

// designatorsOf returns the designators a duration the RM's parse accepts
// carries.
func designatorsOf(s string) uint8 {
	var set uint8
	inTime := false
	for i := range len(s) {
		c := s[i]
		if c == 'T' {
			inTime = true
			continue
		}
		for _, u := range durationUnits {
			if u.letter == c && u.inTime == inTime {
				set |= u.bit
				break
			}
		}
	}
	return set
}

// durationSeconds reads s as a duration's BASE to_seconds, or reports false
// when the RM's parse refuses it.
func durationSeconds(s string) (float64, bool) {
	d, err := iso8601.ParseDuration(s)
	return d.ToSeconds(), err == nil
}

// appendCounts appends to out the length secs counted in each designator
// allowed: rounded up when up, else down, and moved one unit further when
// excluded and the count lands on secs.
func appendCounts(out []string, secs float64, allowed uint8, up, excluded bool) []string {
	for _, u := range durationUnits {
		if allowed&u.bit == 0 {
			continue
		}
		unit := u.one.ToSeconds()
		q := secs / unit
		if q > 1e15 || q < -1e15 {
			continue
		}
		n := int64(q)
		switch {
		case up && float64(n) < q:
			n++
		case !up && float64(n) > q:
			n--
		}
		if excluded && float64(n)*unit == secs {
			if up {
				n++
			} else {
				n--
			}
		}
		out = append(out, formatCount(n, u))
	}
	return out
}

// formatCount writes n of the designator u as a duration, with a leading
// minus sign when n is negative.
func formatCount(n int64, u durationUnit) string {
	sign := ""
	if n < 0 {
		sign, n = "-", -n
	}
	t := ""
	if u.inTime {
		t = "T"
	}
	return fmt.Sprintf("%sP%s%d%c", sign, t, n, u.letter)
}
