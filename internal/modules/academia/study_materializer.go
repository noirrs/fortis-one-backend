package academia

import (
	"context"
	"time"

	"github.com/noirrs/fortis-one-backend/internal/modules/academia/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/scheduling"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
)

// defaultStudyHorizonDays is how far ahead an active study block materializes.
// Hardcoded (the intended fallback once the Settings module owns it).
const defaultStudyHorizonDays = 30

// StudySessionUpserter is the subset of StudySessionRepository the materializer needs.
type StudySessionUpserter interface {
	UpsertOccurrence(ctx context.Context, key scheduling.OccurrenceKey, doc *models.StudySession) error
}

func studyNextDay(d string) string {
	t, err := time.Parse(assessLayout, d)
	if err != nil {
		return d
	}
	return t.AddDate(0, 0, 1).Format(assessLayout)
}

func optTime(hhmm string) *string {
	if hhmm == "" {
		return nil
	}
	return &hhmm
}

// MaterializeBlock expands the block's own recurrence into study_sessions over
// (HorizonDate, today+horizonDays]. Upserts are $setOnInsert (via the store) so
// a logged/done session is never clobbered. Returns the new horizon (= target)
// for the caller to persist.
func MaterializeBlock(ctx context.Context, store StudySessionUpserter, b *models.StudyBlock, today string, horizonDays int) (string, error) {
	tt, err := time.Parse(assessLayout, today)
	if err != nil {
		return b.HorizonDate, err
	}
	target := tt.AddDate(0, 0, horizonDays).Format(assessLayout)
	from := studyNextDay(b.HorizonDate)

	for _, date := range b.Recurrence.Expand(from, target) {
		s := &models.StudySession{BlockID: b.UUID, CourseID: b.CourseID, Title: b.Title, TopicID: b.TopicID, PlannedMin: b.DurationMin}
		s.Date = date
		s.Time = optTime(b.Time)
		s.Status = domain.StatusPending
		tid := b.UUID
		s.TemplateID = &tid
		s.BeforeCreate()
		if err := store.UpsertOccurrence(ctx, scheduling.OccurrenceKey{TemplateID: b.UUID, Date: date}, s); err != nil {
			return b.HorizonDate, err
		}
	}
	return target, nil
}
