package goals

import (
	"testing"
	"time"
)

func refs(pairs ...any) []InstanceRef {
	var out []InstanceRef
	for i := 0; i < len(pairs); i += 2 {
		out = append(out, InstanceRef{Date: pairs[i].(string), Done: pairs[i+1].(bool)})
	}
	return out
}

func TestHabitStats_WeeklyGapsCountInstancesNotDays(t *testing.T) {
	in := refs("2026-06-08", true, "2026-06-15", true, "2026-06-22", true)
	s, best, today := HabitStats(in, "2026-06-22")
	if s != 3 || best != 3 || !today {
		t.Fatalf("got streak=%d best=%d today=%v want 3,3,true", s, best, today)
	}
}

func TestHabitStats_TodayPendingDoesNotBreak(t *testing.T) {
	in := refs("2026-06-21", true, "2026-06-22", false)
	s, _, today := HabitStats(in, "2026-06-22")
	if s != 1 || today {
		t.Fatalf("today-pending must not break: streak=%d today=%v want 1,false", s, today)
	}
}

func TestHabitStats_MissedPastBreaks(t *testing.T) {
	in := refs("2026-06-20", true, "2026-06-21", false, "2026-06-22", true)
	s, best, _ := HabitStats(in, "2026-06-22")
	if s != 1 || best != 1 {
		t.Fatalf("missed past must break: streak=%d best=%d want 1,1", s, best)
	}
}

func TestHabitStats_BestExceedsCurrent(t *testing.T) {
	in := refs("2026-06-01", true, "2026-06-02", true, "2026-06-03", true, "2026-06-04", false, "2026-06-05", true)
	s, best, _ := HabitStats(in, "2026-06-05")
	if s != 1 || best != 3 {
		t.Fatalf("got streak=%d best=%d want 1,3", s, best)
	}
}

func TestEffectiveToday_CutoffGrace(t *testing.T) {
	before := time.Date(2026, 6, 22, 1, 0, 0, 0, time.UTC)
	after := time.Date(2026, 6, 22, 3, 0, 0, 0, time.UTC)
	if got := EffectiveToday(before, 2); got != "2026-06-21" {
		t.Fatalf("before cutoff: got %s want 2026-06-21", got)
	}
	if got := EffectiveToday(after, 2); got != "2026-06-22" {
		t.Fatalf("after cutoff: got %s want 2026-06-22", got)
	}
}

func TestAdherence(t *testing.T) {
	if got := Adherence(refs("a", true, "b", false, "c", true, "d", true)); got != 75 {
		t.Fatalf("3/4 -> want 75 got %d", got)
	}
	if Adherence(nil) != 0 {
		t.Fatal("empty -> 0")
	}
}

func TestAdherenceAsOf_ExcludesFuturePendingAndTodayPending(t *testing.T) {
	// A daily habit done today, with 29 not-yet-arrived future pending
	// instances materialized ahead. "This month" adherence must be 100%
	// (1 done / 1 due), NOT 1/30 = 3%.
	in := []InstanceRef{{Date: "2026-06-01", Done: true}}
	for d := 2; d <= 30; d++ {
		in = append(in, InstanceRef{Date: "2026-06-" + twoDigit(d), Done: false})
	}
	if got := AdherenceAsOf(in, "2026-06-01"); got != 100 {
		t.Fatalf("future pending must be excluded: got %d want 100", got)
	}

	// Past miss counts; a still-pending "today" does not; future excluded.
	in2 := refs(
		"2026-06-01", true, // past done
		"2026-06-02", false, // past miss
		"2026-06-03", false, // today, pending -> excluded (not yet a miss)
		"2026-06-04", false, // future -> excluded
	)
	if got := AdherenceAsOf(in2, "2026-06-03"); got != 50 {
		t.Fatalf("1 done / 2 due -> want 50 got %d", got)
	}

	if AdherenceAsOf(nil, "2026-06-01") != 0 {
		t.Fatal("empty -> 0")
	}
}

func twoDigit(n int) string {
	if n < 10 {
		return "0" + string(rune('0'+n))
	}
	return string(rune('0'+n/10)) + string(rune('0'+n%10))
}
