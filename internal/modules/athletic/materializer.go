package athletic

import (
	"context"
	"time"

	"github.com/noirrs/fortis-one-backend/internal/modules/athletic/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/recurrence"
	"github.com/noirrs/fortis-one-backend/internal/shared/scheduling"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
)

const dateLayout = "2006-01-02"

// defaultHorizonDays is how far ahead the active program materializes. Hardcoded
// here (the intended fallback once the Settings module owns it).
const defaultHorizonDays = 30

// InstanceUpserter is the subset of InstanceRepository the materializer needs.
type InstanceUpserter interface {
	UpsertOccurrence(ctx context.Context, key scheduling.OccurrenceKey, doc *models.TrainingInstance) error
}

func nextDay(d string) string {
	t, err := time.Parse(dateLayout, d)
	if err != nil {
		return d
	}
	return t.AddDate(0, 0, 1).Format(dateLayout)
}

// Materialize expands the program's weekly per-session schedule into
// training_instances over (HorizonDate, today+horizonDays]. Each session is its
// own weekly stream keyed by SessionID, so two sessions on the same weekday
// produce distinct (sessionId, date) rows. Upserts are $setOnInsert (via the
// store), so logged/done instances are never clobbered. Returns the new horizon
// (= target) for the caller to persist.
func Materialize(ctx context.Context, store InstanceUpserter, p *models.TrainingProgram, today string, horizonDays int) (string, error) {
	tt, err := time.Parse(dateLayout, today)
	if err != nil {
		return p.HorizonDate, err
	}
	target := tt.AddDate(0, 0, horizonDays).Format(dateLayout)
	from := nextDay(p.HorizonDate)

	sessByID := make(map[string]models.SessionDef, len(p.Sessions))
	for _, s := range p.Sessions {
		sessByID[s.SessionID.String()] = s
	}

	for _, d := range p.Week {
		for _, sid := range d.SessionIDs {
			s, ok := sessByID[sid.String()]
			if !ok {
				continue
			}
			rule := recurrence.Rule{Freq: recurrence.FreqWeekly, Interval: 1, ByWeekday: []string{d.Day}, StartDate: from}
			for _, date := range rule.Expand(from, target) {
				inst := &models.TrainingInstance{
					ProgramID: p.UUID, SessionID: sid, Type: s.Type, Title: s.Title, Focus: s.Focus,
					SessionTime: s.Time, Load: d.Load, PlannedDuration: s.Duration, Blocks: s.Blocks,
				}
				inst.Date = date
				inst.Status = domain.StatusPending
				tid := sid
				inst.TemplateID = &tid
				inst.BeforeCreate()
				if err := store.UpsertOccurrence(ctx, scheduling.OccurrenceKey{TemplateID: sid, Date: date}, inst); err != nil {
					return p.HorizonDate, err
				}
			}
		}
	}
	return target, nil
}
