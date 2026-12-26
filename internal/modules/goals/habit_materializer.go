package goals

import (
	"context"
	"time"

	"github.com/noirrs/fortis-one-backend/internal/modules/goals/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/scheduling"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
)

// defaultHabitHorizonDays is how far ahead an active habit materializes.
const defaultHabitHorizonDays = 30

// HabitInstanceUpserter is the subset of HabitInstanceRepository the materializer needs.
type HabitInstanceUpserter interface {
	UpsertOccurrence(ctx context.Context, key scheduling.OccurrenceKey, doc *models.HabitInstance) error
}

func habitNextDay(d string) string {
	t, err := time.Parse(statsLayout, d)
	if err != nil {
		return d
	}
	return t.AddDate(0, 0, 1).Format(statsLayout)
}

// MaterializeHabit expands the habit's own recurrence into habit_instances over
// (HorizonDate, today+horizonDays]. $setOnInsert upsert (via the store) never
// clobbers a logged/done instance. Returns the new horizon to persist.
func MaterializeHabit(ctx context.Context, store HabitInstanceUpserter, h *models.Habit, today string, horizonDays int) (string, error) {
	tt, err := time.Parse(statsLayout, today)
	if err != nil {
		return h.HorizonDate, err
	}
	target := tt.AddDate(0, 0, horizonDays).Format(statsLayout)
	from := habitNextDay(h.HorizonDate)

	for _, date := range h.Recurrence.Expand(from, target) {
		inst := &models.HabitInstance{HabitID: h.UUID, Name: h.Name, Category: h.Category}
		inst.Date = date
		inst.Status = domain.StatusPending
		hid := h.UUID
		inst.TemplateID = &hid
		inst.BeforeCreate()
		if err := store.UpsertOccurrence(ctx, scheduling.OccurrenceKey{TemplateID: h.UUID, Date: date}, inst); err != nil {
			return h.HorizonDate, err
		}
	}
	return target, nil
}
