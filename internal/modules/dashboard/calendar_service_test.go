package dashboard

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/shared/scheduling"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
)

type fakeReader struct{ items []scheduling.CalendarItem }

func (f fakeReader) Occurrences(_ context.Context, from, to string, _ scheduling.Filter) ([]scheduling.CalendarItem, error) {
	var out []scheduling.CalendarItem
	for _, it := range f.items {
		if it.Date >= from && it.Date <= to {
			out = append(out, it)
		}
	}
	return out, nil
}

func item(date, tm, kind string, mod domain.Module) scheduling.CalendarItem {
	ci := scheduling.CalendarItem{ID: uuid.New(), Date: date, Title: kind, Module: mod, Kind: kind}
	if tm != "" {
		ci.Time = &tm
	}
	return ci
}

func TestCalendar_MergesSortsAndDeclaresKinds(t *testing.T) {
	r1 := fakeReader{items: []scheduling.CalendarItem{
		item("2026-06-02", "09:00", "mission", domain.ModuleLogistics),
		item("2026-06-01", "", "mission", domain.ModuleLogistics),
	}}
	r2 := fakeReader{items: []scheduling.CalendarItem{
		item("2026-06-02", "07:00", "study", domain.ModuleAcademia),
	}}
	svc := NewCalendarService([]string{"mission", "study"}, nil, r1, r2)

	res, err := svc.Calendar(context.Background(), "2026-06-01", "2026-06-30")
	if err != nil {
		t.Fatalf("calendar: %v", err)
	}
	if len(res.Items) != 3 {
		t.Fatalf("want 3 merged items, got %d", len(res.Items))
	}
	// sorted: 06-01 (untimed), then 06-02 07:00, then 06-02 09:00
	if res.Items[0].Date != "2026-06-01" || res.Items[1].Date != "2026-06-02" ||
		res.Items[1].Time == nil || *res.Items[1].Time != "07:00" || res.Items[2].Time == nil || *res.Items[2].Time != "09:00" {
		t.Fatalf("items not sorted by date then time: %+v", res.Items)
	}
	if len(res.Kinds) != 2 || res.Kinds[0] != "mission" || res.Kinds[1] != "study" {
		t.Fatalf("kinds must declare coverage, got %v", res.Kinds)
	}
}

func TestCalendar_EmptyIsNilItems(t *testing.T) {
	svc := NewCalendarService([]string{"mission"}, nil, fakeReader{})
	res, err := svc.Calendar(context.Background(), "2026-06-01", "2026-06-02")
	if err != nil {
		t.Fatalf("calendar: %v", err)
	}
	if res.Items != nil {
		t.Fatalf("empty result must be nil items (marshals to null), got %#v", res.Items)
	}
	if len(res.Kinds) != 1 {
		t.Fatalf("kinds still declared when empty, got %v", res.Kinds)
	}
}

func TestCalendar_RejectsBadInvertedOversizeRange(t *testing.T) {
	svc := NewCalendarService([]string{"mission"}, nil, fakeReader{})
	if _, err := svc.Calendar(context.Background(), "nope", "2026-06-02"); !errors.Is(err, errs.ErrInvalidInput) {
		t.Fatalf("bad from -> want ErrInvalidInput, got %v", err)
	}
	if _, err := svc.Calendar(context.Background(), "2026-06-10", "2026-06-01"); !errors.Is(err, errs.ErrInvalidInput) {
		t.Fatalf("inverted -> want ErrInvalidInput, got %v", err)
	}
	if _, err := svc.Calendar(context.Background(), "2020-01-01", "2026-12-31"); !errors.Is(err, errs.ErrInvalidInput) {
		t.Fatalf("oversize -> want ErrInvalidInput, got %v", err)
	}
}
