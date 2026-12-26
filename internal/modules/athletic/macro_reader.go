package athletic

import "context"

// SupplementTick is one supplement's taken/not-taken state for a day.
type SupplementTick struct {
	Taken bool
}

// MacroDay is the athletic module's view of one day's macro log — a DTO owned
// by this package so it does not depend on the macros module's own models.
type MacroDay struct {
	Date            string
	TargetCalories  int
	CurrentCalories int
	TargetProtein   int
	CurrentProtein  int
	TargetCarbs     int
	CurrentCarbs    int
	TargetFat       int
	CurrentFat      int
	Supplements     []SupplementTick
}

// MacroReader supplies a day's macro log to the discipline computation. The
// adapter over the macros module is wired in bootstrap (no import cycle).
// DayFor returns nil (not an error) when there is no log for that date.
type MacroReader interface {
	DayFor(ctx context.Context, date string) (*MacroDay, error)
}
