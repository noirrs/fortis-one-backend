// Package goals holds the Goals & Habits module: stored goals, recurring habits
// that materialize instances via the shared engine, and derived habit stats.
package goals

import (
	"math"
	"time"
)

const statsLayout = "2006-01-02"

// InstanceRef is the minimal shape HabitStats needs: a dated instance and
// whether it was done. Callers MUST pass these sorted by Date ascending.
type InstanceRef struct {
	Date string
	Done bool
}

// EffectiveToday applies the streak-cutoff grace: before the cutoff local hour,
// "today" counts as the prior day (a 1am check-in still covers yesterday).
func EffectiveToday(now time.Time, cutoffHour int) string {
	if now.Hour() < cutoffHour {
		now = now.AddDate(0, 0, -1)
	}
	return now.Format(statsLayout)
}

// HabitStats derives (current streak, best streak, completedToday) over a
// date-ascending instance sequence. Streak counts consecutive Done instances on
// the habit's own schedule (gaps between scheduled dates are irrelevant). An
// instance dated exactly effectiveToday that is not Done is excluded from the
// current streak (today isn't a miss until it's over); any earlier non-Done
// instance breaks the run.
//
// Note: "not Done" for effectiveToday covers both pending and an explicit
// skipped — a habit skipped *today* is intentionally not a break (it drops out
// of the current streak the same way a not-yet-done today does), only a
// skipped/pending instance in the *past* breaks the run.
func HabitStats(instances []InstanceRef, effectiveToday string) (streak, bestStreak int, completedToday bool) {
	cur := 0
	for _, it := range instances {
		if it.Done {
			cur++
			if cur > bestStreak {
				bestStreak = cur
			}
		} else {
			cur = 0
		}
		if it.Date == effectiveToday {
			completedToday = it.Done
		}
	}
	// current streak: last index with Date <= effectiveToday
	i := -1
	for idx, it := range instances {
		if it.Date <= effectiveToday {
			i = idx
		} else {
			break
		}
	}
	if i >= 0 && instances[i].Date == effectiveToday && !instances[i].Done {
		i-- // skip a not-yet-done "today"
	}
	for ; i >= 0; i-- {
		if instances[i].Done {
			streak++
		} else {
			break
		}
	}
	return
}

// Adherence is done/total as a 0..100 int over the given instances (0 if empty).
func Adherence(instances []InstanceRef) int {
	if len(instances) == 0 {
		return 0
	}
	done := 0
	for _, it := range instances {
		if it.Done {
			done++
		}
	}
	return int(math.Round(float64(done) / float64(len(instances)) * 100))
}

// AdherenceAsOf is done/due as a 0..100 int, counting only instances that have
// actually come due as of effectiveToday. Future-dated instances are excluded,
// and an instance dated exactly effectiveToday is excluded while still pending
// (today isn't a miss until it's over) — mirroring HabitStats's streak rule.
// Without this, the always-present future `pending` instances materialized
// ahead would drag adherence toward zero on any window whose upper bound
// reaches today. Returns 0 when nothing has come due yet.
func AdherenceAsOf(instances []InstanceRef, effectiveToday string) int {
	due, done := 0, 0
	for _, it := range instances {
		if it.Date > effectiveToday {
			continue // future: not yet arrived
		}
		if it.Date == effectiveToday && !it.Done {
			continue // today, still pending: not a miss yet
		}
		due++
		if it.Done {
			done++
		}
	}
	if due == 0 {
		return 0
	}
	return int(math.Round(float64(done) / float64(due) * 100))
}
