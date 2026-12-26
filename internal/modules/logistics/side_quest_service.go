package logistics

import (
	"context"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/modules/logistics/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/logging"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	types "github.com/noirrs/fortis-one-backend/internal/shared/types/logging"
)

// CreateSideQuestReq carries the client-controllable fields of a new side quest.
type CreateSideQuestReq struct {
	Name     string
	Progress float64
	Total    float64
	Unit     string
	Accent   string
}

// UpdateSideQuestReq is a partial update; nil fields are left unchanged.
type UpdateSideQuestReq struct {
	Name     *string
	Progress *float64
	Total    *float64
	Unit     *string
	Accent   *string
}

// SideQuestService owns the SideQuest lifecycle: plain CRUD with validation.
type SideQuestService struct {
	repo   SideQuestRepository
	logger *logging.Logger
}

func NewSideQuestService(repo SideQuestRepository, logger *logging.Logger) *SideQuestService {
	return &SideQuestService{repo: repo, logger: logger}
}

func (s *SideQuestService) log(msg types.LogMessage, fields map[string]any) {
	if s.logger != nil {
		s.logger.Log(types.Info, msg, fields)
	}
}

func (s *SideQuestService) CreateSideQuest(ctx context.Context, req CreateSideQuestReq) (*models.SideQuest, error) {
	sq := &models.SideQuest{
		Name: req.Name, Progress: req.Progress, Total: req.Total, Unit: req.Unit, Accent: req.Accent,
	}
	if err := sq.Validate(); err != nil {
		return nil, err
	}
	if err := s.repo.Create(ctx, sq); err != nil {
		return nil, err
	}
	s.log(types.MsgSideQuestCreated, map[string]any{"sideQuestId": sq.UUID})
	return sq, nil
}

func (s *SideQuestService) GetSideQuest(ctx context.Context, id uuid.UUID) (*models.SideQuest, error) {
	sq, err := s.repo.GetByUUID(ctx, id)
	if err != nil {
		return nil, err
	}
	if sq == nil {
		return nil, errs.ErrNotFound
	}
	return sq, nil
}

func (s *SideQuestService) ListSideQuests(ctx context.Context) ([]*models.SideQuest, error) {
	return s.repo.List(ctx)
}

func (s *SideQuestService) UpdateSideQuest(ctx context.Context, id uuid.UUID, req UpdateSideQuestReq) (*models.SideQuest, error) {
	sq, err := s.repo.GetByUUID(ctx, id)
	if err != nil {
		return nil, err
	}
	if sq == nil {
		return nil, errs.ErrNotFound
	}
	if req.Name != nil {
		sq.Name = *req.Name
	}
	if req.Progress != nil {
		sq.Progress = *req.Progress
	}
	if req.Total != nil {
		sq.Total = *req.Total
	}
	if req.Unit != nil {
		sq.Unit = *req.Unit
	}
	if req.Accent != nil {
		sq.Accent = *req.Accent
	}
	if err := sq.Validate(); err != nil {
		return nil, err
	}
	if err := s.repo.Update(ctx, sq); err != nil {
		return nil, err
	}
	s.log(types.MsgSideQuestUpdated, map[string]any{"sideQuestId": sq.UUID})
	return sq, nil
}

func (s *SideQuestService) DeleteSideQuest(ctx context.Context, id uuid.UUID) error {
	if err := s.repo.Delete(ctx, id); err != nil {
		return err
	}
	s.log(types.MsgSideQuestDeleted, map[string]any{"sideQuestId": id})
	return nil
}
