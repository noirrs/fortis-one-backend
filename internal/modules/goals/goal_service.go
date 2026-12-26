package goals

import (
	"context"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/modules/goals/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/logging"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	types "github.com/noirrs/fortis-one-backend/internal/shared/types/logging"
)

// GoalStats summarizes a goal list for the list endpoint.
type GoalStats struct {
	ByStatus   map[string]int `json:"byStatus"`
	ByCategory map[string]int `json:"byCategory"`
}

// UpdateGoalReq is a partial update; nil fields are left unchanged.
type UpdateGoalReq struct {
	Title         *string
	Description   *string
	Category      *string
	Priority      *domain.Priority
	Status        *models.GoalStatus
	DueDate       *string
	Progress      *int
	LinkedTaskIDs *[]uuid.UUID
	Notes         *string
}

type GoalService struct {
	goals  GoalRepository
	logger *logging.Logger
}

func NewGoalService(goals GoalRepository, logger *logging.Logger) *GoalService {
	return &GoalService{goals: goals, logger: logger}
}

func (s *GoalService) log(msg types.LogMessage, fields map[string]any) {
	if s.logger != nil {
		s.logger.Log(types.Info, msg, fields)
	}
}

func (s *GoalService) Create(ctx context.Context, g *models.Goal) error {
	if err := g.Validate(); err != nil {
		return err
	}
	if err := s.goals.Create(ctx, g); err != nil {
		return err
	}
	s.log(types.MsgGoalCreated, map[string]any{"goalId": g.UUID})
	return nil
}

func (s *GoalService) Get(ctx context.Context, id uuid.UUID) (*models.Goal, error) {
	g, err := s.goals.GetByUUID(ctx, id)
	if err != nil {
		return nil, err
	}
	if g == nil {
		return nil, errs.ErrNotFound
	}
	return g, nil
}

// List returns the matching goals plus byStatus/byCategory counts.
func (s *GoalService) List(ctx context.Context, q GoalQuery) ([]*models.Goal, GoalStats, error) {
	items, err := s.goals.List(ctx, q)
	if err != nil {
		return nil, GoalStats{}, err
	}
	stats := GoalStats{ByStatus: map[string]int{}, ByCategory: map[string]int{}}
	for _, g := range items {
		stats.ByStatus[string(g.Status)]++
		if g.Category != "" {
			stats.ByCategory[g.Category]++
		}
	}
	return items, stats, nil
}

func (s *GoalService) Update(ctx context.Context, id uuid.UUID, req UpdateGoalReq) (*models.Goal, error) {
	g, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if req.Title != nil {
		g.Title = *req.Title
	}
	if req.Description != nil {
		g.Description = *req.Description
	}
	if req.Category != nil {
		g.Category = *req.Category
	}
	if req.Priority != nil {
		g.Priority = *req.Priority
	}
	if req.Status != nil {
		g.Status = *req.Status
	}
	if req.DueDate != nil {
		g.DueDate = *req.DueDate
	}
	if req.Progress != nil {
		g.Progress = *req.Progress
	}
	if req.LinkedTaskIDs != nil {
		g.LinkedTaskIDs = *req.LinkedTaskIDs
	}
	if req.Notes != nil {
		g.Notes = *req.Notes
	}
	if err := g.Validate(); err != nil {
		return nil, err
	}
	if err := s.goals.Update(ctx, g); err != nil {
		return nil, err
	}
	s.log(types.MsgGoalUpdated, map[string]any{"goalId": id})
	return g, nil
}

func (s *GoalService) Delete(ctx context.Context, id uuid.UUID) error {
	if err := s.goals.Delete(ctx, id); err != nil {
		return err
	}
	s.log(types.MsgGoalDeleted, map[string]any{"goalId": id})
	return nil
}
