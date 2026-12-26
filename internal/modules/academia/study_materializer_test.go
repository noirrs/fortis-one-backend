package academia

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/modules/academia/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/recurrence"
	"github.com/noirrs/fortis-one-backend/internal/shared/scheduling"
)

type fakeStudyUpserter struct{ keys map[string]int }

func (f *fakeStudyUpserter) UpsertOccurrence(_ context.Context, k scheduling.OccurrenceKey, m *models.StudySession) error {
	f.keys[k.TemplateID.String()+"|"+m.Date]++
	return nil
}

func TestMaterializeBlock_ExpandsOwnRule_Idempotent(t *testing.T) {
	b := &models.StudyBlock{Title: "Calc", DurationMin: 90}
	b.UUID = uuid.New()
	b.HorizonDate = "2026-05-31" // nextDay = 2026-06-01 (Monday)
	b.Recurrence = recurrence.Rule{Freq: recurrence.FreqWeekly, Interval: 1, ByWeekday: []string{"MON"}, StartDate: "2026-06-01"}

	f := &fakeStudyUpserter{keys: map[string]int{}}
	h, err := MaterializeBlock(context.Background(), f, b, "2026-06-01", 0)
	if err != nil {
		t.Fatalf("materialize: %v", err)
	}
	if h != "2026-06-01" {
		t.Fatalf("new horizon: got %q want 2026-06-01", h)
	}
	if f.keys[b.UUID.String()+"|2026-06-01"] != 1 {
		t.Fatalf("want one session on 2026-06-01, got %v", f.keys)
	}
}

func TestMaterializeBlock_SkipsNonMatchingWeekday(t *testing.T) {
	b := &models.StudyBlock{Title: "Calc", DurationMin: 90}
	b.UUID = uuid.New()
	b.HorizonDate = "2026-05-31"
	b.Recurrence = recurrence.Rule{Freq: recurrence.FreqWeekly, Interval: 1, ByWeekday: []string{"TUE"}, StartDate: "2026-06-01"}

	f := &fakeStudyUpserter{keys: map[string]int{}}
	if _, err := MaterializeBlock(context.Background(), f, b, "2026-06-01", 0); err != nil {
		t.Fatalf("materialize: %v", err)
	}
	if f.keys[b.UUID.String()+"|2026-06-01"] != 0 {
		t.Fatalf("TUE block must not materialize on a Monday")
	}
}
