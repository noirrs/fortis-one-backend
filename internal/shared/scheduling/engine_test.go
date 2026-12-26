package scheduling

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/shared/recurrence"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
)

// fakeStore records engine calls for assertions.
type fakeStore[T any] struct {
	upserts        []OccurrenceKey
	deleteTemplate []uuid.UUID
	deleteFrom     []string
	updateTemplate []uuid.UUID
	updateFrom     []string
	updatePatch    []Patch
}

func (f *fakeStore[T]) UpsertOccurrence(_ context.Context, k OccurrenceKey, _ T) error {
	f.upserts = append(f.upserts, k)
	return nil
}
func (f *fakeStore[T]) DeleteFutureUnprotected(_ context.Context, templateID uuid.UUID, from string) error {
	f.deleteTemplate = append(f.deleteTemplate, templateID)
	f.deleteFrom = append(f.deleteFrom, from)
	return nil
}
func (f *fakeStore[T]) UpdateFutureUnprotected(_ context.Context, templateID uuid.UUID, from string, p Patch) error {
	f.updateTemplate = append(f.updateTemplate, templateID)
	f.updateFrom = append(f.updateFrom, from)
	f.updatePatch = append(f.updatePatch, p)
	return nil
}
func (f *fakeStore[T]) ShiftLinkedOpenOccurrences(_ context.Context, _ uuid.UUID, _ int) (int, error) {
	return 0, nil
}

var _ OccurrenceStore[string] = (*fakeStore[string])(nil)

func dailySpec(start, horizon string) RecurringSpec {
	return RecurringSpec{
		Recurrence:  recurrence.Rule{Freq: recurrence.FreqDaily, Interval: 1, StartDate: start},
		Active:      true,
		HorizonDate: horizon,
	}
}

func TestMaterialize_EmptyHorizon_StartsAtRuleStart(t *testing.T) {
	store := &fakeStore[string]{}
	spec := dailySpec("2026-01-01", "") // never materialized
	tid := uuid.New()

	newHorizon, err := Materialize(context.Background(), store, spec, tid, "2026-01-01", 2, func(d string) string { return d })
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if newHorizon != "2026-01-03" {
		t.Errorf("newHorizon: got %q want 2026-01-03", newHorizon)
	}
	gotDates := datesOf(store.upserts)
	want := []string{"2026-01-01", "2026-01-02", "2026-01-03"}
	if !equalStr(gotDates, want) {
		t.Errorf("upsert dates: got %v want %v", gotDates, want)
	}
}

func TestMaterialize_AdvancesOnlyNewWindow(t *testing.T) {
	store := &fakeStore[string]{}
	spec := dailySpec("2026-01-01", "2026-01-05") // already through the 5th
	tid := uuid.New()

	newHorizon, err := Materialize(context.Background(), store, spec, tid, "2026-01-05", 2, func(d string) string { return d })
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if newHorizon != "2026-01-07" {
		t.Errorf("newHorizon: got %q want 2026-01-07", newHorizon)
	}
	gotDates := datesOf(store.upserts)
	want := []string{"2026-01-06", "2026-01-07"} // NOT re-materializing 1..5
	if !equalStr(gotDates, want) {
		t.Errorf("only new window: got %v want %v", gotDates, want)
	}
}

func TestMaterialize_AlreadyAtHorizon_NoOp(t *testing.T) {
	store := &fakeStore[string]{}
	spec := dailySpec("2026-01-01", "2026-01-31")
	tid := uuid.New()

	newHorizon, err := Materialize(context.Background(), store, spec, tid, "2026-01-05", 2, func(d string) string { return d })
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if newHorizon != "2026-01-31" {
		t.Errorf("horizon should be unchanged: got %q", newHorizon)
	}
	if len(store.upserts) != 0 {
		t.Errorf("expected no upserts, got %d", len(store.upserts))
	}
}

func TestMaterialize_InactiveSpec_NoOp(t *testing.T) {
	store := &fakeStore[string]{}
	spec := dailySpec("2026-01-01", "2026-01-05")
	spec.Active = false
	tid := uuid.New()

	newHorizon, err := Materialize(context.Background(), store, spec, tid, "2026-01-05", 2, func(d string) string { return d })
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if newHorizon != spec.HorizonDate {
		t.Errorf("newHorizon: got %q want unchanged %q", newHorizon, spec.HorizonDate)
	}
	if len(store.upserts) != 0 {
		t.Errorf("expected no upserts, got %d", len(store.upserts))
	}
}

func TestMaterialize_MalformedHorizon_ReturnsError(t *testing.T) {
	store := &fakeStore[string]{}
	spec := dailySpec("2026-01-01", "not-a-date")
	spec.Active = true
	tid := uuid.New()

	_, err := Materialize(context.Background(), store, spec, tid, "2026-01-05", 2, func(d string) string { return d })
	if err == nil {
		t.Fatal("expected error for malformed horizonDate, got nil")
	}
	if !errors.Is(err, errs.ErrInvalidInput) {
		t.Errorf("expected errors.Is(err, errs.ErrInvalidInput), got %v", err)
	}
	if len(store.upserts) != 0 {
		t.Errorf("expected no upserts, got %d", len(store.upserts))
	}
}

// helpers
func datesOf(keys []OccurrenceKey) []string {
	out := make([]string, len(keys))
	for i, k := range keys {
		out[i] = k.Date
	}
	return out
}
func equalStr(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestMaterialize_InvalidRule_ErrorsAndDoesNotAdvanceHorizon verifies that a
// spec whose recurrence cannot be evaluated (Expand returns nil) is reported as
// invalid input and does NOT advance the horizon — so the bad spec resurfaces
// on the next run instead of being silently skipped forever.
func TestMaterialize_InvalidRule_ErrorsAndDoesNotAdvanceHorizon(t *testing.T) {
	store := &fakeStore[string]{}
	spec := RecurringSpec{
		Recurrence:  recurrence.Rule{}, // zero value: toRRule fails => Expand returns nil
		Active:      true,
		HorizonDate: "2026-07-01",
	}

	got, err := Materialize(context.Background(), store, spec, uuid.New(), "2026-07-10", 30, func(d string) string { return d })
	if !errors.Is(err, errs.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
	if got != "2026-07-01" {
		t.Errorf("horizon must not advance on invalid spec: got %q want 2026-07-01", got)
	}
	if len(store.upserts) != 0 {
		t.Errorf("no occurrences should be materialized on invalid spec, got %d", len(store.upserts))
	}
}
