package academia

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/modules/academia/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/logging"
	"github.com/noirrs/fortis-one-backend/internal/shared/recurrence"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	types "github.com/noirrs/fortis-one-backend/internal/shared/types/logging"
)

// StudyService owns study blocks (recurring templates), their materialized
// sessions, and session logging. Unlike the athletic TrainingService there is
// no single-active constraint: many blocks are active and independent.
type StudyService struct {
	blocks   StudyBlockRepository
	sessions StudySessionRepository
	logger   *logging.Logger
	now      func() time.Time
	loc      *time.Location
}

func NewStudyService(blocks StudyBlockRepository, sessions StudySessionRepository, loc *time.Location, logger *logging.Logger) *StudyService {
	if loc == nil {
		loc = time.UTC
	}
	return &StudyService{blocks: blocks, sessions: sessions, logger: logger, now: time.Now, loc: loc}
}

func (s *StudyService) SetNow(f func() time.Time) { s.now = f }

func (s *StudyService) today() string { return s.now().In(s.loc).Format(assessLayout) }

func studyDayBefore(d string) string {
	t, err := time.Parse(assessLayout, d)
	if err != nil {
		return d
	}
	return t.AddDate(0, 0, -1).Format(assessLayout)
}

func (s *StudyService) log(msg types.LogMessage, fields map[string]any) {
	if s.logger != nil {
		s.logger.Log(types.Info, msg, fields)
	}
}

// UpdateStudyBlockReq is a partial update; nil fields are left unchanged.
type UpdateStudyBlockReq struct {
	Title       *string
	Active      *bool
	CourseID    *uuid.UUID
	Time        *string
	DurationMin *int
	TopicID     *uuid.UUID
	Recurrence  *recurrence.Rule
}

// --- blocks ------------------------------------------------------------------

func (s *StudyService) CreateBlock(ctx context.Context, b *models.StudyBlock) error {
	if err := b.Validate(); err != nil {
		return err
	}
	today := s.today()
	b.HorizonDate = studyDayBefore(today) // so the first materialize covers [today, target]
	if err := s.blocks.Create(ctx, b); err != nil {
		return err
	}
	s.log(types.MsgStudyBlockCreated, map[string]any{"blockId": b.UUID, "active": b.Active})
	if b.Active {
		if err := s.materializeBlock(ctx, b, today); err != nil {
			return err
		}
	}
	return nil
}

func (s *StudyService) GetBlock(ctx context.Context, id uuid.UUID) (*models.StudyBlock, error) {
	b, err := s.blocks.GetByUUID(ctx, id)
	if err != nil {
		return nil, err
	}
	if b == nil {
		return nil, errs.ErrNotFound
	}
	return b, nil
}

func (s *StudyService) ListBlocks(ctx context.Context, activeOnly bool, q StudyBlockQuery) ([]*models.StudyBlock, error) {
	return s.blocks.List(ctx, activeOnly, q)
}

func (s *StudyService) UpdateBlock(ctx context.Context, id uuid.UUID, req UpdateStudyBlockReq) (*models.StudyBlock, error) {
	b, err := s.GetBlock(ctx, id)
	if err != nil {
		return nil, err
	}
	if req.Title != nil {
		b.Title = *req.Title
	}
	if req.Active != nil {
		b.Active = *req.Active
	}
	if req.CourseID != nil {
		b.CourseID = req.CourseID
	}
	if req.Time != nil {
		b.Time = *req.Time
	}
	if req.DurationMin != nil {
		b.DurationMin = *req.DurationMin
	}
	if req.TopicID != nil {
		b.TopicID = req.TopicID
	}
	if req.Recurrence != nil {
		b.Recurrence = *req.Recurrence
	}
	if err := b.Validate(); err != nil {
		return nil, err
	}

	today := s.today()
	// Reset the horizon BEFORE re-materializing so the materializer re-expands
	// from today; otherwise the stale horizon makes from>target and the deleted
	// future is never refilled (the Athletic C1 lesson).
	b.HorizonDate = studyDayBefore(today)
	if err := s.blocks.Update(ctx, b); err != nil {
		return nil, err
	}
	if err := s.sessions.DeleteFutureByBlock(ctx, id, today); err != nil {
		return nil, err
	}
	if b.Active {
		if err := s.materializeBlock(ctx, b, today); err != nil {
			return nil, err
		}
	}
	s.log(types.MsgStudyBlockUpdated, map[string]any{"blockId": id, "active": b.Active})
	return s.GetBlock(ctx, id)
}

func (s *StudyService) DeleteBlock(ctx context.Context, id uuid.UUID) error {
	if err := s.blocks.Delete(ctx, id); err != nil {
		return err
	}
	if err := s.sessions.DeleteFutureByBlock(ctx, id, s.today()); err != nil {
		return err
	}
	s.log(types.MsgStudyBlockDeleted, map[string]any{"blockId": id})
	return nil
}

// materializeBlock expands one block and persists its new horizon.
func (s *StudyService) materializeBlock(ctx context.Context, b *models.StudyBlock, today string) error {
	newHorizon, err := MaterializeBlock(ctx, s.sessions, b, today, defaultStudyHorizonDays)
	if err != nil {
		return err
	}
	if err := s.blocks.SetHorizon(ctx, b.UUID, newHorizon); err != nil {
		return err
	}
	s.log(types.MsgStudyMaterializeRun, map[string]any{"blockId": b.UUID, "horizon": newHorizon})
	return nil
}

// MaterializeActiveBlocks materializes every active block forward. No exclusive
// active — all active blocks are independent streams.
func (s *StudyService) MaterializeActiveBlocks(ctx context.Context, today string) error {
	active, err := s.blocks.ListActive(ctx)
	if err != nil {
		return err
	}
	for _, b := range active {
		if err := s.materializeBlock(ctx, b, today); err != nil {
			return err
		}
	}
	return nil
}

// --- sessions ----------------------------------------------------------------

func (s *StudyService) ListSessions(ctx context.Context, q StudySessionQuery) ([]*models.StudySession, error) {
	return s.sessions.List(ctx, q)
}

func (s *StudyService) GetSession(ctx context.Context, id uuid.UUID) (*models.StudySession, error) {
	m, err := s.sessions.GetByUUID(ctx, id)
	if err != nil {
		return nil, err
	}
	if m == nil {
		return nil, errs.ErrNotFound
	}
	return m, nil
}

func (s *StudyService) LogSession(ctx context.Context, id uuid.UUID, hours *float64, notes string) (*models.StudySession, error) {
	if hours != nil && *hours < 0 {
		return nil, fmt.Errorf("hoursLogged negative: %w", errs.ErrInvalidInput)
	}
	now := s.now().In(s.loc)
	if err := s.sessions.SetLog(ctx, id, hours, notes, &now); err != nil {
		return nil, err
	}
	s.log(types.MsgStudySessionLogged, map[string]any{"sessionId": id})
	return s.GetSession(ctx, id)
}

func (s *StudyService) SetSessionStatus(ctx context.Context, id uuid.UUID, status domain.Status) (*models.StudySession, error) {
	if !status.Valid() {
		return nil, fmt.Errorf("status %q invalid: %w", status, errs.ErrInvalidInput)
	}
	var completedAt *time.Time
	if status == domain.StatusDone {
		now := s.now().In(s.loc)
		completedAt = &now
	}
	if err := s.sessions.SetStatus(ctx, id, status, completedAt); err != nil {
		return nil, err
	}
	s.log(types.MsgStudySessionStatusSet, map[string]any{"sessionId": id, "status": status})
	return s.GetSession(ctx, id)
}
