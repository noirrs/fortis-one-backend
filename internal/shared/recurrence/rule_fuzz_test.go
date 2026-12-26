package recurrence

import "testing"

// FuzzRuleExpand throws unvalidated numeric/string params at Expand and asserts
// it never panics and never returns dates outside the requested window.
func FuzzRuleExpand(f *testing.F) {
	f.Add("DAILY", 1, "2026-01-01", "2026-01-01", "2026-12-31", 0)
	f.Add("WEEKLY", 0, "2026-02-29", "2026-01-01", "2026-03-01", 5) // 2026 has no Feb 29
	f.Add("MONTHLY", -3, "bad-date", "2026-01-01", "2026-12-31", 999999)

	f.Fuzz(func(t *testing.T, freq string, interval int, start, from, to string, count int) {
		r := Rule{Freq: Freq(freq), Interval: interval, StartDate: start, Count: count}
		got := r.Expand(from, to) // must not panic
		for _, d := range got {
			if d < from || d > to {
				t.Fatalf("Expand returned %q outside window [%s,%s]", d, from, to)
			}
		}
	})
}
