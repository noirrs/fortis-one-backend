package athletic

import (
	"context"

	macrosmodels "github.com/noirrs/fortis-one-backend/internal/modules/macros/models"
)

// macroInstanceReader is the narrow read the adapter needs from the macros
// module (satisfied by macros.MacroRepository). Defined here so athletic
// depends only on the macros models package, not its service — no import cycle.
type macroInstanceReader interface {
	GetInstanceByDate(ctx context.Context, date string) (*macrosmodels.MacroInstance, error)
}

type macroAdapter struct{ r macroInstanceReader }

// NewMacroAdapter adapts the macros repository to the discipline MacroReader.
func NewMacroAdapter(r macroInstanceReader) MacroReader { return &macroAdapter{r: r} }

func (a *macroAdapter) DayFor(ctx context.Context, date string) (*MacroDay, error) {
	inst, err := a.r.GetInstanceByDate(ctx, date)
	if err != nil {
		return nil, err
	}
	if inst == nil {
		return nil, nil
	}
	day := &MacroDay{
		Date:            date,
		TargetCalories:  inst.TargetCalories,
		CurrentCalories: inst.CurrentCalories,
		TargetProtein:   inst.TargetProtein,
		CurrentProtein:  inst.CurrentProtein,
		TargetCarbs:     inst.TargetCarbs,
		CurrentCarbs:    inst.CurrentCarbs,
		TargetFat:       inst.TargetFat,
		CurrentFat:      inst.CurrentFat,
	}
	for _, s := range inst.Supplements {
		day.Supplements = append(day.Supplements, SupplementTick{Taken: s.Taken})
	}
	return day, nil
}
