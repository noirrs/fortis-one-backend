package athletic

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/noirrs/fortis-one-backend/internal/modules/athletic/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/logging"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
)

func invalidDate(which, v string) error {
	return fmt.Errorf("%s date %q must be YYYY-MM-DD: %w", which, v, errs.ErrInvalidInput)
}

// maxDisciplineDays bounds the [from,to] window. The index is computed day by
// day with a macro read per day, so an unbounded window is a resource-exhaustion
// vector even for an authenticated caller. One year of daily history is plenty.
const maxDisciplineDays = 366

// Discipline index weighting (hardcoded fallbacks; see Settings module note).
// Weights are re-normalized over whichever components are present on a day, so
// a day missing a component still yields a 0..100 index from the rest.
const (
	wNutrition   = 0.40
	wTraining    = 0.35
	wSupplements = 0.25
)

// DisciplineComponents are the three per-day sub-scores (each 0..100), or nil
// when there is no data for that component that day — nil means "no data", NOT
// zero. (A logged-but-missed macro is a real 0; an unlogged day is nil.)
type DisciplineComponents struct {
	Nutrition   *int `json:"nutrition"`
	Training    *int `json:"training"`
	Supplements *int `json:"supplements"`
}

// DisciplineEntry is one day's composite adherence index plus its components.
// Index is nil when the day has no data at all (HasData=false). Partial=true
// marks a day that is not yet complete (today or later), so the number is a
// running total, not a verdict — the UI should render it accordingly.
type DisciplineEntry struct {
	Date       string               `json:"date"`
	HasData    bool                 `json:"hasData"`
	Partial    bool                 `json:"partial"`
	Index      *int                 `json:"index"`
	Components DisciplineComponents `json:"components"`
}

// instanceLister is the subset of InstanceRepository the discipline service
// needs (satisfied by InstanceRepository; a fake in tests).
type instanceLister interface {
	List(ctx context.Context, q InstanceQuery) ([]*models.TrainingInstance, error)
}

// DisciplineService computes the daily adherence index from Macros + training.
type DisciplineService struct {
	instances instanceLister
	macros    MacroReader
	logger    *logging.Logger
	now       func() time.Time
	loc       *time.Location
}

func NewDisciplineService(instances instanceLister, macros MacroReader, loc *time.Location, logger *logging.Logger) *DisciplineService {
	if loc == nil {
		loc = time.UTC
	}
	return &DisciplineService{instances: instances, macros: macros, logger: logger, now: time.Now, loc: loc}
}

func (s *DisciplineService) SetNow(f func() time.Time) { s.now = f }

func (s *DisciplineService) today() string { return s.now().In(s.loc).Format(dateLayout) }

// Range returns one DisciplineEntry per day in the inclusive [from, to] window.
func (s *DisciplineService) Range(ctx context.Context, from, to string) ([]DisciplineEntry, error) {
	start, err := time.Parse(dateLayout, from)
	if err != nil {
		return nil, invalidDate("from", from)
	}
	end, err := time.Parse(dateLayout, to)
	if err != nil {
		return nil, invalidDate("to", to)
	}
	if end.Before(start) {
		return nil, fmt.Errorf("'to' %q is before 'from' %q: %w", to, from, errs.ErrInvalidInput)
	}
	if days := int(end.Sub(start).Hours()/24) + 1; days > maxDisciplineDays {
		return nil, fmt.Errorf("date window %d days exceeds max %d: %w", days, maxDisciplineDays, errs.ErrInvalidInput)
	}

	// Bucket training instances by date in one query.
	insts, err := s.instances.List(ctx, InstanceQuery{From: from, To: to})
	if err != nil {
		return nil, err
	}
	type pd struct{ planned, done int }
	byDate := map[string]*pd{}
	for _, m := range insts {
		b := byDate[m.Date]
		if b == nil {
			b = &pd{}
			byDate[m.Date] = b
		}
		b.planned++
		if m.Status == domain.StatusDone {
			b.done++
		}
	}

	today := s.today()
	var out []DisciplineEntry
	for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
		date := d.Format(dateLayout)

		// training: present only if the day has materialized instances.
		var training *int
		if b := byDate[date]; b != nil && b.planned > 0 {
			v := pct(b.done, b.planned)
			training = &v
		}

		md, err := s.macros.DayFor(ctx, date)
		if err != nil {
			return nil, err
		}
		nutrition, supplements := nutritionAndSupplements(md)

		idx := weightedIndex(nutrition, training, supplements)
		out = append(out, DisciplineEntry{
			Date:       date,
			HasData:    idx != nil,
			Partial:    date >= today, // the day isn't over yet -> running total, not a verdict
			Index:      idx,
			Components: DisciplineComponents{Nutrition: nutrition, Training: training, Supplements: supplements},
		})
	}
	return out, nil
}

// nutritionAndSupplements derives the two macro-fed components. nil means "no
// data" (no log that day, or no basis to score): no MacroDay -> both nil; a log
// with no positive macro targets -> nutrition nil; a log with no supplements
// configured -> supplements nil.
func nutritionAndSupplements(md *MacroDay) (nutrition, supplements *int) {
	if md == nil {
		return nil, nil
	}
	comps := []struct{ cur, tgt int }{
		{md.CurrentCalories, md.TargetCalories},
		{md.CurrentProtein, md.TargetProtein},
		{md.CurrentCarbs, md.TargetCarbs},
		{md.CurrentFat, md.TargetFat},
	}
	sum, n := 0, 0
	for _, c := range comps {
		if c.tgt <= 0 { // no target set for this macro -> excluded
			continue
		}
		sum += pct(c.cur, c.tgt)
		n++
	}
	if n > 0 {
		v := sum / n
		nutrition = &v
	}
	if len(md.Supplements) > 0 {
		taken := 0
		for _, s := range md.Supplements {
			if s.Taken {
				taken++
			}
		}
		v := pct(taken, len(md.Supplements))
		supplements = &v
	}
	return nutrition, supplements
}

// weightedIndex averages the present components by their weights, re-normalized
// so the result is 0..100 regardless of which are present. nil if none present.
func weightedIndex(nutrition, training, supplements *int) *int {
	num, den := 0.0, 0.0
	add := func(v *int, w float64) {
		if v != nil {
			num += w * float64(*v)
			den += w
		}
	}
	add(nutrition, wNutrition)
	add(training, wTraining)
	add(supplements, wSupplements)
	if den == 0 {
		return nil
	}
	v := clamp0100(int(math.Round(num / den)))
	return &v
}

// pct returns cur/tgt as a 0..100 int, capped at 100.
func pct(cur, tgt int) int {
	if tgt <= 0 {
		return 0
	}
	p := int(math.Round(float64(cur) / float64(tgt) * 100))
	return clamp0100(p)
}

func clamp0100(v int) int {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}
