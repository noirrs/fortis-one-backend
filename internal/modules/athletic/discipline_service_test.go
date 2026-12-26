package athletic

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/noirrs/fortis-one-backend/internal/modules/athletic/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
)

func errorsIsInvalid(err error) bool { return errors.Is(err, errs.ErrInvalidInput) }

type fakeMacro struct{ days map[string]*MacroDay }

func (f *fakeMacro) DayFor(_ context.Context, date string) (*MacroDay, error) {
	return f.days[date], nil
}

type fakeInstLister struct {
	byDate map[string][]*models.TrainingInstance
}

func (f *fakeInstLister) List(_ context.Context, q InstanceQuery) ([]*models.TrainingInstance, error) {
	var out []*models.TrainingInstance
	for d, ms := range f.byDate {
		if (q.From == "" || d >= q.From) && (q.To == "" || d <= q.To) {
			out = append(out, ms...)
		}
	}
	return out, nil
}

func inst(date string, status domain.Status) *models.TrainingInstance {
	m := &models.TrainingInstance{}
	m.Date = date
	m.Status = status
	return m
}

// newDiscipline builds a service with a fixed clock so "partial" (date>=today)
// is deterministic. today = 2026-06-05.
func newDiscipline(insts *fakeInstLister, macro *fakeMacro) *DisciplineService {
	s := NewDisciplineService(insts, macro, time.UTC, nil)
	s.SetNow(func() time.Time { return time.Date(2026, 6, 5, 12, 0, 0, 0, time.UTC) })
	return s
}

func TestDiscipline_NoData_IsNullNotZero(t *testing.T) {
	svc := newDiscipline(&fakeInstLister{byDate: map[string][]*models.TrainingInstance{}}, &fakeMacro{days: map[string]*MacroDay{}})
	got, err := svc.Range(context.Background(), "2026-06-02", "2026-06-02")
	if err != nil {
		t.Fatalf("range: %v", err)
	}
	e := got[0]
	if e.HasData {
		t.Fatalf("no-data day must have hasData=false")
	}
	if e.Index != nil || e.Components.Nutrition != nil || e.Components.Training != nil || e.Components.Supplements != nil {
		t.Fatalf("no-data day must have null index + components, got %+v idx=%v", e.Components, e.Index)
	}
	if e.Partial {
		t.Fatalf("2026-06-02 is before today 2026-06-05; must not be partial")
	}
}

func TestDiscipline_FullDay_AllPresent100(t *testing.T) {
	day := &MacroDay{
		Date:           "2026-06-02",
		TargetCalories: 2000, CurrentCalories: 2000,
		TargetProtein: 150, CurrentProtein: 150,
		TargetCarbs: 200, CurrentCarbs: 200,
		TargetFat: 60, CurrentFat: 60,
		Supplements: []SupplementTick{{Taken: true}, {Taken: true}},
	}
	svc := newDiscipline(
		&fakeInstLister{byDate: map[string][]*models.TrainingInstance{"2026-06-02": {inst("2026-06-02", domain.StatusDone)}}},
		&fakeMacro{days: map[string]*MacroDay{"2026-06-02": day}})
	e := mustEntry(t, svc, "2026-06-02")
	if !e.HasData || e.Partial {
		t.Fatalf("full past day: hasData true, partial false; got hasData=%v partial=%v", e.HasData, e.Partial)
	}
	if ptr(e.Components.Nutrition) != 100 || ptr(e.Components.Training) != 100 || ptr(e.Components.Supplements) != 100 || ptr(e.Index) != 100 {
		t.Fatalf("full day should be 100 across the board: %+v idx=%v", e.Components, e.Index)
	}
}

func TestDiscipline_NutritionOnly_IndexIsNutrition(t *testing.T) {
	// macro logged (all hit), no training instances, no supplements configured
	day := &MacroDay{Date: "2026-06-02", TargetCalories: 2000, CurrentCalories: 2000,
		TargetProtein: 150, CurrentProtein: 150, TargetCarbs: 200, CurrentCarbs: 200, TargetFat: 60, CurrentFat: 60}
	svc := newDiscipline(&fakeInstLister{byDate: map[string][]*models.TrainingInstance{}}, &fakeMacro{days: map[string]*MacroDay{"2026-06-02": day}})
	e := mustEntry(t, svc, "2026-06-02")
	if e.Components.Training != nil || e.Components.Supplements != nil {
		t.Fatalf("no training/supplements data must be null, got %+v", e.Components)
	}
	if ptr(e.Components.Nutrition) != 100 || ptr(e.Index) != 100 {
		t.Fatalf("index must equal the only present component (nutrition=100), got idx=%v", e.Index)
	}
	if !e.HasData {
		t.Fatalf("a logged day has data")
	}
}

func TestDiscipline_ZeroTargetMacroExcluded(t *testing.T) {
	day := &MacroDay{Date: "2026-06-02", TargetCalories: 2000, CurrentCalories: 2000,
		TargetProtein: 150, CurrentProtein: 150, TargetCarbs: 200, CurrentCarbs: 200, TargetFat: 0, CurrentFat: 0}
	svc := newDiscipline(&fakeInstLister{byDate: map[string][]*models.TrainingInstance{}}, &fakeMacro{days: map[string]*MacroDay{"2026-06-02": day}})
	e := mustEntry(t, svc, "2026-06-02")
	if ptr(e.Components.Nutrition) != 100 {
		t.Fatalf("zero-target macro should be excluded, nutrition want 100 got %v", e.Components.Nutrition)
	}
}

func TestDiscipline_TwoComponents_Renormalized(t *testing.T) {
	// nutrition present=100, training present=0 (pending on a PAST day = missed),
	// supplements absent. index = round((0.40*100 + 0.35*0) / 0.75) = 53.
	day := &MacroDay{Date: "2026-06-02", TargetCalories: 2000, CurrentCalories: 2000,
		TargetProtein: 150, CurrentProtein: 150, TargetCarbs: 200, CurrentCarbs: 200, TargetFat: 60, CurrentFat: 60}
	svc := newDiscipline(
		&fakeInstLister{byDate: map[string][]*models.TrainingInstance{"2026-06-02": {inst("2026-06-02", domain.StatusPending)}}},
		&fakeMacro{days: map[string]*MacroDay{"2026-06-02": day}})
	e := mustEntry(t, svc, "2026-06-02")
	if ptr(e.Components.Nutrition) != 100 || ptr(e.Components.Training) != 0 || e.Components.Supplements != nil {
		t.Fatalf("components: want nutrition 100, training 0, supplements nil; got %+v", e.Components)
	}
	if ptr(e.Index) != 53 {
		t.Fatalf("renormalized index want 53 (40/0.75), got %v", e.Index)
	}
}

func TestDiscipline_SupplementsMissed_IsRealZeroNotNull(t *testing.T) {
	// one supplement configured, not taken -> supplements = 0 (real), contributes
	// to the index: round((0.40*100 + 0.25*0)/0.65) = 62.
	day := &MacroDay{Date: "2026-06-02", TargetCalories: 2000, CurrentCalories: 2000,
		TargetProtein: 150, CurrentProtein: 150, TargetCarbs: 200, CurrentCarbs: 200, TargetFat: 60, CurrentFat: 60,
		Supplements: []SupplementTick{{Taken: false}}}
	svc := newDiscipline(&fakeInstLister{byDate: map[string][]*models.TrainingInstance{}}, &fakeMacro{days: map[string]*MacroDay{"2026-06-02": day}})
	e := mustEntry(t, svc, "2026-06-02")
	if e.Components.Supplements == nil || *e.Components.Supplements != 0 {
		t.Fatalf("configured-but-untaken supplements must be a real 0, not nil; got %v", e.Components.Supplements)
	}
	if ptr(e.Index) != 62 {
		t.Fatalf("index with supplements=0 present want 62 (40/0.65), got %v", e.Index)
	}
}

func TestDiscipline_TrainingOnly_IndexIsTraining(t *testing.T) {
	svc := newDiscipline(
		&fakeInstLister{byDate: map[string][]*models.TrainingInstance{"2026-06-02": {inst("2026-06-02", domain.StatusDone)}}},
		&fakeMacro{days: map[string]*MacroDay{}})
	e := mustEntry(t, svc, "2026-06-02")
	if e.Components.Nutrition != nil || e.Components.Supplements != nil {
		t.Fatalf("no macro log -> nutrition/supplements nil, got %+v", e.Components)
	}
	if ptr(e.Components.Training) != 100 || ptr(e.Index) != 100 || !e.HasData {
		t.Fatalf("training-only day: index == training == 100, hasData true; got idx=%v hasData=%v", e.Index, e.HasData)
	}
}

func TestDiscipline_Today_IsPartial(t *testing.T) {
	// today = 2026-06-05, with a pending instance -> partial, data present
	svc := newDiscipline(
		&fakeInstLister{byDate: map[string][]*models.TrainingInstance{"2026-06-05": {inst("2026-06-05", domain.StatusPending)}}},
		&fakeMacro{days: map[string]*MacroDay{}})
	e := mustEntry(t, svc, "2026-06-05")
	if !e.Partial {
		t.Fatalf("today must be flagged partial")
	}
	if !e.HasData {
		t.Fatalf("a day with an instance has training data")
	}
	if ptr(e.Components.Training) != 0 {
		t.Fatalf("pending-only instance -> training 0%% (but partial), got %v", e.Components.Training)
	}
}

func TestDiscipline_RejectsInvertedAndOversizeWindow(t *testing.T) {
	svc := newDiscipline(&fakeInstLister{byDate: map[string][]*models.TrainingInstance{}}, &fakeMacro{days: map[string]*MacroDay{}})
	if _, err := svc.Range(context.Background(), "2026-06-10", "2026-06-01"); !errorsIsInvalid(err) {
		t.Fatalf("want ErrInvalidInput for to<from, got %v", err)
	}
	if _, err := svc.Range(context.Background(), "2000-01-01", "2026-12-31"); !errorsIsInvalid(err) {
		t.Fatalf("want ErrInvalidInput for oversize window, got %v", err)
	}
}

func mustEntry(t *testing.T, svc *DisciplineService, date string) DisciplineEntry {
	t.Helper()
	got, err := svc.Range(context.Background(), date, date)
	if err != nil {
		t.Fatalf("range: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("want 1 entry, got %d", len(got))
	}
	return got[0]
}

func ptr(p *int) int {
	if p == nil {
		return -1
	}
	return *p
}
