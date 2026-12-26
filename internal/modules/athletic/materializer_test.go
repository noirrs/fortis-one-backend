package athletic

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/modules/athletic/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/scheduling"
)

type fakeUpserter struct{ keys map[string]bool }

func (f *fakeUpserter) UpsertOccurrence(_ context.Context, k scheduling.OccurrenceKey, m *models.TrainingInstance) error {
	f.keys[k.TemplateID.String()+"|"+m.Date] = true
	return nil
}

func TestMaterialize_TwoSessionsSameDay(t *testing.T) {
	s1, s2 := uuid.New(), uuid.New()
	p := &models.TrainingProgram{Name: "P"}
	p.UUID = uuid.New()
	p.HorizonDate = "2026-05-31" // nextDay = 2026-06-01 (a Monday)
	p.Sessions = []models.SessionDef{
		{SessionID: s1, Type: "GYM", Title: "A", Time: "AM", Intensity: "HIGH"},
		{SessionID: s2, Type: "TRACK", Title: "B", Time: "PM", Intensity: "MED"},
	}
	p.Week = []models.DayPlan{{Day: "MON", Load: "HIGH", SessionIDs: []uuid.UUID{s1, s2}}}

	f := &fakeUpserter{keys: map[string]bool{}}
	newHorizon, err := Materialize(context.Background(), f, p, "2026-06-01", 0)
	if err != nil {
		t.Fatalf("materialize: %v", err)
	}
	if !f.keys[s1.String()+"|2026-06-01"] || !f.keys[s2.String()+"|2026-06-01"] {
		t.Fatalf("both sessions must materialize on 2026-06-01, got %v", f.keys)
	}
	if newHorizon != "2026-06-01" {
		t.Errorf("new horizon: got %q want 2026-06-01", newHorizon)
	}
}

func TestMaterialize_SkipsNonScheduledWeekdays(t *testing.T) {
	s1 := uuid.New()
	p := &models.TrainingProgram{Name: "P"}
	p.UUID = uuid.New()
	p.HorizonDate = "2026-05-31"
	p.Sessions = []models.SessionDef{{SessionID: s1, Type: "GYM", Title: "A", Time: "AM", Intensity: "HIGH"}}
	p.Week = []models.DayPlan{{Day: "TUE", Load: "LOW", SessionIDs: []uuid.UUID{s1}}}

	f := &fakeUpserter{keys: map[string]bool{}}
	// 2026-06-01 is Monday; a TUE-only session should NOT materialize on it.
	if _, err := Materialize(context.Background(), f, p, "2026-06-01", 0); err != nil {
		t.Fatalf("materialize: %v", err)
	}
	if f.keys[s1.String()+"|2026-06-01"] {
		t.Fatalf("TUE session must not materialize on a Monday")
	}
}
