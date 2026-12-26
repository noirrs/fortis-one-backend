package goals

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/modules/goals/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/recurrence"
	"github.com/noirrs/fortis-one-backend/internal/shared/scheduling"
)

type fakeHabitUpserter struct{ keys map[string]int }

func (f *fakeHabitUpserter) UpsertOccurrence(_ context.Context, k scheduling.OccurrenceKey, m *models.HabitInstance) error {
	f.keys[k.TemplateID.String()+"|"+m.Date]++
	return nil
}

func TestMaterializeHabit_ExpandsOwnRule_Idempotent(t *testing.T) {
	h := &models.Habit{Name: "Meditate", Category: "wellbeing"}
	h.UUID = uuid.New()
	h.HorizonDate = "2026-05-31" // nextDay = 2026-06-01
	h.Recurrence = recurrence.Rule{Freq: recurrence.FreqDaily, Interval: 1, StartDate: "2026-06-01"}

	f := &fakeHabitUpserter{keys: map[string]int{}}
	// horizon 0 -> just 2026-06-01
	newH, err := MaterializeHabit(context.Background(), f, h, "2026-06-01", 0)
	if err != nil {
		t.Fatalf("materialize: %v", err)
	}
	if newH != "2026-06-01" {
		t.Fatalf("new horizon: got %q want 2026-06-01", newH)
	}
	if f.keys[h.UUID.String()+"|2026-06-01"] != 1 {
		t.Fatalf("want one instance on 2026-06-01, got %v", f.keys)
	}
}
