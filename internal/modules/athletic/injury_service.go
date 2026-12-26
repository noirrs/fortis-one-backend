package athletic

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/modules/athletic/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/logging"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	types "github.com/noirrs/fortis-one-backend/internal/shared/types/logging"
)

// InjuryService owns the Injury lifecycle including the progression log.
type InjuryService struct {
	injuries InjuryRepository
	logger   *logging.Logger
}

func NewInjuryService(injuries InjuryRepository, logger *logging.Logger) *InjuryService {
	return &InjuryService{injuries: injuries, logger: logger}
}

func (s *InjuryService) log(msg types.LogMessage, fields map[string]any) {
	if s.logger != nil {
		s.logger.Log(types.Info, msg, fields)
	}
}

// UpdateInjuryReq is a partial update; nil fields are left unchanged.
type UpdateInjuryReq struct {
	Name      *string
	Status    *string
	StartedAt *string
	Notes     *string
}

func (s *InjuryService) Create(ctx context.Context, i *models.Injury) error {
	if err := i.Validate(); err != nil {
		return err
	}
	if i.Updates == nil {
		// Persist as an empty array (not BSON null) so later $push appends work.
		i.Updates = []models.InjuryUpdate{}
	}
	if err := s.injuries.Create(ctx, i); err != nil {
		return err
	}
	s.log(types.MsgInjuryCreated, map[string]any{"injuryId": i.UUID})
	return nil
}

func (s *InjuryService) Get(ctx context.Context, id uuid.UUID) (*models.Injury, error) {
	i, err := s.injuries.GetByUUID(ctx, id)
	if err != nil {
		return nil, err
	}
	if i == nil {
		return nil, errs.ErrNotFound
	}
	return i, nil
}

func (s *InjuryService) List(ctx context.Context, status string) ([]*models.Injury, error) {
	return s.injuries.List(ctx, status)
}

func (s *InjuryService) Update(ctx context.Context, id uuid.UUID, req UpdateInjuryReq) (*models.Injury, error) {
	i, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if req.Name != nil {
		i.Name = *req.Name
	}
	if req.Status != nil {
		i.Status = *req.Status
	}
	if req.StartedAt != nil {
		i.StartedAt = *req.StartedAt
	}
	if req.Notes != nil {
		i.Notes = *req.Notes
	}
	if err := i.Validate(); err != nil {
		return nil, err
	}
	if err := s.injuries.Update(ctx, i); err != nil {
		return nil, err
	}
	s.log(types.MsgInjuryUpdated, map[string]any{"injuryId": id})
	return i, nil
}

func (s *InjuryService) Delete(ctx context.Context, id uuid.UUID) error {
	if err := s.injuries.Delete(ctx, id); err != nil {
		return err
	}
	s.log(types.MsgInjuryDeleted, map[string]any{"injuryId": id})
	return nil
}

// AppendUpdate validates then appends one progression entry.
func (s *InjuryService) AppendUpdate(ctx context.Context, id uuid.UUID, u models.InjuryUpdate) error {
	if _, err := time.Parse("2006-01-02", u.Date); err != nil {
		return fmt.Errorf("update date %q must be YYYY-MM-DD: %w", u.Date, errs.ErrInvalidInput)
	}
	if err := s.injuries.AppendUpdate(ctx, id, u); err != nil {
		return err
	}
	s.log(types.MsgInjuryProgressAppended, map[string]any{"injuryId": id})
	return nil
}
