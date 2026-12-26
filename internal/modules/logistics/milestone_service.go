package logistics

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/modules/logistics/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/logging"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	types "github.com/noirrs/fortis-one-backend/internal/shared/types/logging"
)

// CreateMilestoneReq carries the client-controllable fields of a new milestone.
type CreateMilestoneReq struct {
	Title    string
	Date     string // "YYYY-MM-DD" -> Milestone.Date (the event date)
	Time     *string
	Category string
	Notes    string
}

// UpdateMilestoneReq is a partial update; nil fields are left unchanged.
type UpdateMilestoneReq struct {
	Title    *string
	Date     *string
	Time     *string
	Category *string
	Notes    *string
}

// MilestoneService owns the logistics Milestone lifecycle: CRUD, prep-task
// creation as linked GroundOps missions, and date-move recompute of open prep
// dates. It reuses the GroundOps mission store for prep (same LinkedMilestoneID
// mechanism as Documents) and the package-level docLayout / daysBetween helpers.
// Unlike DocumentService it needs no clock: a Milestone has no derived status.
type MilestoneService struct {
	milestones MilestoneRepository
	missions   MissionRepository
	logger     *logging.Logger
}

func NewMilestoneService(milestones MilestoneRepository, missions MissionRepository, logger *logging.Logger) *MilestoneService {
	return &MilestoneService{milestones: milestones, missions: missions, logger: logger}
}

func (s *MilestoneService) log(msg types.LogMessage, fields map[string]any) {
	if s.logger != nil {
		s.logger.Log(types.Info, msg, fields)
	}
}

func (s *MilestoneService) CreateMilestone(ctx context.Context, req CreateMilestoneReq) (*models.Milestone, error) {
	m := &models.Milestone{
		Category: models.NormalizeCategory(req.Category),
		Notes:    req.Notes,
	}
	m.Title = req.Title
	m.Date = req.Date
	m.Time = req.Time
	if err := m.Validate(); err != nil {
		return nil, err
	}
	if err := s.milestones.Create(ctx, m); err != nil {
		return nil, err
	}
	s.log(types.MsgMilestoneCreated, map[string]any{"milestoneId": m.UUID})
	return m, nil
}

func (s *MilestoneService) GetMilestone(ctx context.Context, id uuid.UUID) (*models.Milestone, error) {
	m, err := s.milestones.GetByUUID(ctx, id)
	if err != nil {
		return nil, err
	}
	if m == nil {
		return nil, errs.ErrNotFound
	}
	return m, nil
}

func (s *MilestoneService) ListMilestones(ctx context.Context, q MilestoneQuery) ([]*models.Milestone, error) {
	if q.Category != "" {
		q.Category = models.NormalizeCategory(q.Category)
	}
	return s.milestones.List(ctx, q)
}

// UpdateMilestone applies the non-nil fields. If the date changes, it shifts
// the milestone's OPEN (not-done) prep tasks by the same number of days — a
// prep task already marked done is left in place.
func (s *MilestoneService) UpdateMilestone(ctx context.Context, id uuid.UUID, req UpdateMilestoneReq) (*models.Milestone, error) {
	m, err := s.milestones.GetByUUID(ctx, id)
	if err != nil {
		return nil, err
	}
	if m == nil {
		return nil, errs.ErrNotFound
	}
	oldDate := m.Date

	if req.Title != nil {
		m.Title = *req.Title
	}
	if req.Date != nil {
		m.Date = *req.Date
	}
	if req.Time != nil {
		m.Time = req.Time
	}
	if req.Category != nil {
		m.Category = models.NormalizeCategory(*req.Category)
	}
	if req.Notes != nil {
		m.Notes = *req.Notes
	}
	if err := m.Validate(); err != nil {
		return nil, err
	}
	if err := s.milestones.Update(ctx, m); err != nil {
		return nil, err
	}
	s.log(types.MsgMilestoneUpdated, map[string]any{"milestoneId": m.UUID})

	if req.Date != nil && *req.Date != oldDate {
		delta, derr := daysBetween(oldDate, *req.Date)
		if derr == nil && delta != 0 {
			moved, serr := s.missions.ShiftLinkedOpenOccurrences(ctx, m.UUID, delta)
			if serr != nil {
				return nil, serr
			}
			s.log(types.MsgMilestoneDateRecomputed, map[string]any{"milestoneId": m.UUID, "deltaDays": delta, "moved": moved})
		}
	}
	return m, nil
}

// DeleteMilestone removes the milestone and unlinks (does not delete) its prep
// missions — they survive as standalone GroundOps errands. Unlink runs before
// delete for the same reason as DeleteDocument: unlink is idempotent and its
// end-state is the intended outcome, so a delete failure stays retryable. The
// 404 gate is the final Delete (UnlinkByMilestone treats zero matches as
// success).
func (s *MilestoneService) DeleteMilestone(ctx context.Context, id uuid.UUID) error {
	if err := s.missions.UnlinkByMilestone(ctx, id); err != nil {
		return err
	}
	if err := s.milestones.Delete(ctx, id); err != nil {
		return err
	}
	s.log(types.MsgMilestoneDeleted, map[string]any{"milestoneId": id})
	return nil
}

// AddPrep creates a one-time GroundOps mission linked to the milestone and
// records its id in the milestone's LinkedTaskIDs. Reuses AddPrepReq (shared
// with Documents).
func (s *MilestoneService) AddPrep(ctx context.Context, milestoneID uuid.UUID, req AddPrepReq) (*models.GroundOpsMission, error) {
	m, err := s.milestones.GetByUUID(ctx, milestoneID)
	if err != nil {
		return nil, err
	}
	if m == nil {
		return nil, errs.ErrNotFound
	}
	// Prep is a one-time mission; its date must be well-formed "YYYY-MM-DD".
	// This path calls InsertOneTime directly (bypassing GroundOpsService), so it
	// guards the date and normalizes the category itself — a malformed date would
	// later break ShiftLinkedOpenOccurrences' $dateFromString pipeline.
	if _, err := time.Parse(docLayout, req.Date); err != nil {
		return nil, fmt.Errorf("invalid prep date %q: want YYYY-MM-DD: %w", req.Date, errs.ErrInvalidInput)
	}
	mission := &models.GroundOpsMission{Title: req.Title, Notes: req.Notes, Category: req.Category, Priority: domain.PriorityMedium}
	mission.Date = req.Date
	mission.Time = req.Time
	mission.Status = domain.StatusPending
	mission.LinkedMilestoneID = &milestoneID
	mission.Category = models.NormalizeCategory(mission.Category)
	if err := mission.Validate(); err != nil {
		return nil, err
	}
	if err := s.missions.InsertOneTime(ctx, mission); err != nil {
		return nil, err
	}
	m.LinkedTaskIDs = append(m.LinkedTaskIDs, mission.UUID)
	if err := s.milestones.Update(ctx, m); err != nil {
		return nil, err
	}
	s.log(types.MsgMilestonePrepAdded, map[string]any{"milestoneId": milestoneID, "missionId": mission.UUID})
	return mission, nil
}

func (s *MilestoneService) ListPrep(ctx context.Context, milestoneID uuid.UUID) ([]*models.GroundOpsMission, error) {
	m, err := s.milestones.GetByUUID(ctx, milestoneID)
	if err != nil {
		return nil, err
	}
	if m == nil {
		return nil, errs.ErrNotFound
	}
	return s.missions.List(ctx, MissionQuery{LinkedMilestoneID: &milestoneID})
}
