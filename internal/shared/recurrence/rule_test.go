package recurrence

import (
	"reflect"
	"testing"
)

func TestExpandDailyInterval(t *testing.T) {
	r := Rule{Freq: FreqDaily, Interval: 2, StartDate: "2026-01-01"}
	got := r.Expand("2026-01-01", "2026-01-07")
	want := []string{"2026-01-01", "2026-01-03", "2026-01-05", "2026-01-07"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("daily/2: got %v want %v", got, want)
	}
}

func TestExpandWeeklyByWeekday(t *testing.T) {
	// Jan 2026: 5th=Mon, 7th=Wed, 9th=Fri, 12th=Mon...
	r := Rule{Freq: FreqWeekly, Interval: 1, ByWeekday: []string{"MON", "WED", "FRI"}, StartDate: "2026-01-05"}
	got := r.Expand("2026-01-05", "2026-01-12")
	want := []string{"2026-01-05", "2026-01-07", "2026-01-09", "2026-01-12"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("weekly MWF: got %v want %v", got, want)
	}
}

func TestExpandMonthlyByMonthday_LeapYearFeb(t *testing.T) {
	// day 29 monthly; 2028 is a leap year so 2028-02-29 exists, non-leap years skip Feb.
	r := Rule{Freq: FreqMonthly, Interval: 1, ByMonthday: []int{29}, StartDate: "2028-01-29"}
	got := r.Expand("2028-02-01", "2028-02-29")
	want := []string{"2028-02-29"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("monthly day29 leap: got %v want %v", got, want)
	}
}

func TestExpandRespectsCount(t *testing.T) {
	r := Rule{Freq: FreqDaily, Interval: 1, StartDate: "2026-01-01", Count: 3}
	got := r.Expand("2026-01-01", "2026-12-31")
	want := []string{"2026-01-01", "2026-01-02", "2026-01-03"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("count=3: got %v want %v", got, want)
	}
}

func TestExpandRespectsEndDate(t *testing.T) {
	r := Rule{Freq: FreqDaily, Interval: 1, StartDate: "2026-01-01", EndDate: "2026-01-03"}
	got := r.Expand("2026-01-01", "2026-12-31")
	want := []string{"2026-01-01", "2026-01-02", "2026-01-03"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("until: got %v want %v", got, want)
	}
}

func TestExpandWindowClipsBeforeStart(t *testing.T) {
	r := Rule{Freq: FreqDaily, Interval: 1, StartDate: "2026-06-01"}
	got := r.Expand("2026-01-01", "2026-06-02")
	want := []string{"2026-06-01", "2026-06-02"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("clip: got %v want %v", got, want)
	}
}

func TestValidateRejects(t *testing.T) {
	cases := map[string]Rule{
		"bad freq":           {Freq: "HOURLY", StartDate: "2026-01-01"},
		"bad interval":       {Freq: FreqDaily, Interval: -1, StartDate: "2026-01-01"},
		"bad weekday":        {Freq: FreqWeekly, ByWeekday: []string{"FUN"}, StartDate: "2026-01-01"},
		"bad monthday":       {Freq: FreqMonthly, ByMonthday: []int{32}, StartDate: "2026-01-01"},
		"bad month":          {Freq: FreqYearly, ByMonth: []int{13}, StartDate: "2026-01-01"},
		"no start":           {Freq: FreqDaily},
		"end and count":      {Freq: FreqDaily, StartDate: "2026-01-01", EndDate: "2026-02-01", Count: 5},
		"end before start":   {Freq: FreqDaily, StartDate: "2026-02-01", EndDate: "2026-01-01"},
		"start year below 1": {Freq: FreqDaily, StartDate: "0000-01-01"},
		"end year below 1":   {Freq: FreqDaily, StartDate: "2026-01-01", EndDate: "0000-01-01"},
	}
	for name, r := range cases {
		if err := r.Validate(); err == nil {
			t.Errorf("%s: expected Validate error, got nil", name)
		}
	}
}

func TestValidateAccepts(t *testing.T) {
	r := Rule{Freq: FreqWeekly, Interval: 1, ByWeekday: []string{"MON", "WED"}, StartDate: "2026-01-01", Count: 10}
	if err := r.Validate(); err != nil {
		t.Errorf("expected valid, got %v", err)
	}
}

func TestExpand_OutOfBoundsYear_ReturnsNil(t *testing.T) {
	// EndDate year 0 is outside rrule's safe range; Expand must defensively return nil (never panic).
	r := Rule{Freq: FreqDaily, Interval: 1, StartDate: "2026-01-01", EndDate: "0000-01-01"}
	if got := r.Expand("2026-01-01", "2026-12-31"); got != nil {
		t.Errorf("expected nil for out-of-bounds EndDate year, got %v", got)
	}
}

func TestEqual(t *testing.T) {
	a := Rule{Freq: FreqWeekly, Interval: 1, ByWeekday: []string{"MON", "WED"}, StartDate: "2026-01-01"}
	b := Rule{Freq: FreqWeekly, Interval: 1, ByWeekday: []string{"WED", "MON"}, StartDate: "2026-01-01"} // reordered
	if !a.Equal(b) {
		t.Error("Equal must be order-insensitive for weekday slices")
	}
	c := a
	c.Interval = 2
	if a.Equal(c) {
		t.Error("different interval must not be Equal")
	}
}
