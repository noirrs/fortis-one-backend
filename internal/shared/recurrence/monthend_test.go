package recurrence

import (
	"errors"
	"testing"

	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
)

// Negative monthdays express month-relative days — -1 = last day of the month
// (varies 28–31), -2 = second-to-last, etc. rrule supports them; only the
// validation range blocked them. 0 is still invalid.
func TestRule_Validate_NegativeMonthday(t *testing.T) {
	ok := Rule{Freq: FreqMonthly, Interval: 1, StartDate: "2026-01-01", ByMonthday: []int{-1}}
	if err := ok.Validate(); err != nil {
		t.Fatalf("byMonthday -1 (last day) should be valid, got %v", err)
	}
	for _, bad := range []int{0, -32, 32} {
		r := Rule{Freq: FreqMonthly, Interval: 1, StartDate: "2026-01-01", ByMonthday: []int{bad}}
		if err := r.Validate(); !errors.Is(err, errs.ErrInvalidInput) {
			t.Errorf("byMonthday %d should be invalid", bad)
		}
	}
}

// "Last day of each month" must land on 31/28/31/30 across months of different
// lengths — the whole point of month-end over a fixed "31".
func TestRule_Expand_LastDayOfMonth(t *testing.T) {
	r := Rule{Freq: FreqMonthly, Interval: 1, StartDate: "2026-01-01", ByMonthday: []int{-1}}
	got := r.Expand("2026-01-01", "2026-04-30")
	want := []string{"2026-01-31", "2026-02-28", "2026-03-31", "2026-04-30"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("date[%d]: got %q want %q", i, got[i], want[i])
		}
	}
}
