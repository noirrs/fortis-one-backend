// Package recurrence is the single RFC-5545 recurrence engine, wrapping
// teambition/rrule-go behind one adapter. All dates in/out are plain
// timezone-less "YYYY-MM-DD" strings. Written once; reused by every recurring
// entity across the codebase.
package recurrence

import (
	"fmt"
	"sort"
	"time"

	"github.com/teambition/rrule-go"

	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
)

const DateLayout = "2006-01-02"

type Freq string

const (
	FreqDaily   Freq = "DAILY"
	FreqWeekly  Freq = "WEEKLY"
	FreqMonthly Freq = "MONTHLY"
	FreqYearly  Freq = "YEARLY"
)

// Rule is a decomposed recurrence specification.
type Rule struct {
	Freq       Freq     `bson:"freq" json:"freq"`
	Interval   int      `bson:"interval" json:"interval"`
	ByWeekday  []string `bson:"byWeekday,omitempty" json:"byWeekday,omitempty"`
	ByMonthday []int    `bson:"byMonthday,omitempty" json:"byMonthday,omitempty"`
	ByMonth    []int    `bson:"byMonth,omitempty" json:"byMonth,omitempty"`
	StartDate  string   `bson:"startDate" json:"startDate"`
	EndDate    string   `bson:"endDate,omitempty" json:"endDate,omitempty"` // mutually exclusive with Count
	Count      int      `bson:"count,omitempty" json:"count,omitempty"`
}

var freqMap = map[Freq]rrule.Frequency{
	FreqDaily: rrule.DAILY, FreqWeekly: rrule.WEEKLY,
	FreqMonthly: rrule.MONTHLY, FreqYearly: rrule.YEARLY,
}

var weekdayMap = map[string]rrule.Weekday{
	"MON": rrule.MO, "TUE": rrule.TU, "WED": rrule.WE, "THU": rrule.TH,
	"FRI": rrule.FR, "SAT": rrule.SA, "SUN": rrule.SU,
}

// yearInRRuleBounds reports whether t's year is within the range rrule-go can
// safely iterate. The library exports an upper bound (rrule.MAXYEAR = 9999)
// but enforces no lower bound: a Dtstart with year <= 0 (which time.Parse
// happily accepts for input like "0000-01-01", proleptic Gregorian year 0)
// crashes the library's internal iterator with an "index out of range" panic
// (observed via fuzzing FuzzRuleExpand). We reject such years ourselves so
// Expand can keep its panic-free guarantee on fully unvalidated input.
func yearInRRuleBounds(t time.Time) bool {
	y := t.Year()
	return y >= 1 && y <= rrule.MAXYEAR
}

// Validate checks the rule is well-formed. Callers should Validate before persisting.
func (r Rule) Validate() error {
	if _, ok := freqMap[r.Freq]; !ok {
		return fmt.Errorf("recurrence: invalid freq %q: %w", r.Freq, errs.ErrInvalidInput)
	}
	if r.Interval < 0 {
		return fmt.Errorf("recurrence: interval must be >= 0: %w", errs.ErrInvalidInput)
	}
	for _, wd := range r.ByWeekday {
		if _, ok := weekdayMap[wd]; !ok {
			return fmt.Errorf("recurrence: invalid weekday %q: %w", wd, errs.ErrInvalidInput)
		}
	}
	for _, md := range r.ByMonthday {
		// 1..31 = day-of-month; -1..-31 = month-relative (-1 = last day, varies
		// 28–31). 0 is meaningless. rrule handles the negatives natively.
		//
		// NOTE: a monthday that doesn't exist in a given month yields NO
		// occurrence that month (rrule skips it; it does not clamp). So md=31
		// produces nothing in Feb/Apr/Jun/Sep/Nov, and md=-30 produces nothing
		// in Feb. Only -1 ("last day of month") is month-length-safe. Callers
		// wanting "end of month" should use -1, not 29/30/31.
		if md == 0 || md < -31 || md > 31 {
			return fmt.Errorf("recurrence: monthday %d out of range (1..31 or -1..-31): %w", md, errs.ErrInvalidInput)
		}
	}
	for _, mo := range r.ByMonth {
		if mo < 1 || mo > 12 {
			return fmt.Errorf("recurrence: month %d out of range: %w", mo, errs.ErrInvalidInput)
		}
	}
	start, err := time.Parse(DateLayout, r.StartDate)
	if err != nil {
		return fmt.Errorf("recurrence: invalid startDate: %w", errs.ErrInvalidInput)
	}
	if !yearInRRuleBounds(start) {
		return fmt.Errorf("recurrence: startDate year out of range: %w", errs.ErrInvalidInput)
	}
	if r.EndDate != "" && r.Count != 0 {
		return fmt.Errorf("recurrence: endDate and count are mutually exclusive: %w", errs.ErrInvalidInput)
	}
	if r.EndDate != "" {
		end, err := time.Parse(DateLayout, r.EndDate)
		if err != nil {
			return fmt.Errorf("recurrence: invalid endDate: %w", errs.ErrInvalidInput)
		}
		if !yearInRRuleBounds(end) {
			return fmt.Errorf("recurrence: endDate year out of range: %w", errs.ErrInvalidInput)
		}
		if end.Before(start) {
			return fmt.Errorf("recurrence: endDate before startDate: %w", errs.ErrInvalidInput)
		}
	}
	if r.Count < 0 {
		return fmt.Errorf("recurrence: count must be >= 0: %w", errs.ErrInvalidInput)
	}
	return nil
}

// toRRule builds the underlying rrule; returns (nil, false) on any parse/build
// problem so Expand can stay panic-free even on unvalidated input (fuzzing).
func (r Rule) toRRule() (*rrule.RRule, bool) {
	freq, ok := freqMap[r.Freq]
	if !ok {
		return nil, false
	}
	start, err := time.Parse(DateLayout, r.StartDate)
	if err != nil {
		return nil, false
	}
	if !yearInRRuleBounds(start) {
		return nil, false
	}
	interval := r.Interval
	if interval < 1 {
		interval = 1
	}
	opt := rrule.ROption{Freq: freq, Interval: interval, Dtstart: start.UTC()}
	for _, wd := range r.ByWeekday {
		w, ok := weekdayMap[wd]
		if !ok {
			return nil, false
		}
		opt.Byweekday = append(opt.Byweekday, w)
	}
	opt.Bymonthday = append(opt.Bymonthday, r.ByMonthday...)
	opt.Bymonth = append(opt.Bymonth, r.ByMonth...)
	if r.Count > 0 {
		opt.Count = r.Count
	}
	if r.EndDate != "" {
		end, err := time.Parse(DateLayout, r.EndDate)
		if err != nil {
			return nil, false
		}
		if !yearInRRuleBounds(end) {
			return nil, false
		}
		opt.Until = end.UTC()
	}
	rr, err := rrule.NewRRule(opt)
	if err != nil {
		return nil, false
	}
	return rr, true
}

// Expand returns the inclusive calendar dates the rule produces within [from, to].
// It never panics; on any malformed input it returns nil.
func (r Rule) Expand(from, to string) []string {
	fromT, err := time.Parse(DateLayout, from)
	if err != nil {
		return nil
	}
	toT, err := time.Parse(DateLayout, to)
	if err != nil {
		return nil
	}
	rr, ok := r.toRRule()
	if !ok {
		return nil
	}
	// Between with inclusive bounds; add a day of slack on the high end so a
	// same-day match at midnight UTC is not lost, then filter by string compare.
	occ := rr.Between(fromT.UTC(), toT.UTC().Add(24*time.Hour), true)
	out := make([]string, 0, len(occ))
	for _, o := range occ {
		s := o.UTC().Format(DateLayout)
		if s >= from && s <= to {
			out = append(out, s)
		}
	}
	return out
}

// Equal reports whether two rules describe the same schedule (slice order ignored).
func (r Rule) Equal(o Rule) bool {
	if r.Freq != o.Freq || norm(r.Interval) != norm(o.Interval) ||
		r.StartDate != o.StartDate || r.EndDate != o.EndDate || r.Count != o.Count {
		return false
	}
	return sameStrings(r.ByWeekday, o.ByWeekday) &&
		sameInts(r.ByMonthday, o.ByMonthday) && sameInts(r.ByMonth, o.ByMonth)
}

func norm(interval int) int {
	if interval < 1 {
		return 1
	}
	return interval
}

func sameStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	ac, bc := append([]string(nil), a...), append([]string(nil), b...)
	sort.Strings(ac)
	sort.Strings(bc)
	for i := range ac {
		if ac[i] != bc[i] {
			return false
		}
	}
	return true
}

func sameInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	ac, bc := append([]int(nil), a...), append([]int(nil), b...)
	sort.Ints(ac)
	sort.Ints(bc)
	for i := range ac {
		if ac[i] != bc[i] {
			return false
		}
	}
	return true
}
