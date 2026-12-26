package athletic

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/modules/athletic/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/logging"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	types "github.com/noirrs/fortis-one-backend/internal/shared/types/logging"
)

const maxFeaturedPRs = 3

// PRService owns the PersonalRecord lifecycle and enforces the featured cap.
type PRService struct {
	records PRRepository
	logger  *logging.Logger
}

func NewPRService(records PRRepository, logger *logging.Logger) *PRService {
	return &PRService{records: records, logger: logger}
}

func (s *PRService) log(msg types.LogMessage, fields map[string]any) {
	if s.logger != nil {
		s.logger.Log(types.Info, msg, fields)
	}
}

// UpdatePRReq is a partial update; nil fields are left unchanged.
type UpdatePRReq struct {
	Name     *string
	Value    *models.StringOrNumber
	Unit     *string
	Date     *string
	Kind     *string
	Featured *bool
}

func (s *PRService) Create(ctx context.Context, r *models.PersonalRecord) error {
	if err := r.Validate(); err != nil {
		return err
	}
	if r.Featured {
		if err := s.guardFeaturedCap(ctx); err != nil {
			return err
		}
	}
	if err := s.records.Create(ctx, r); err != nil {
		return err
	}
	s.log(types.MsgPersonalRecordCreated, map[string]any{"recordId": r.UUID})
	return nil
}

func (s *PRService) Get(ctx context.Context, id uuid.UUID) (*models.PersonalRecord, error) {
	r, err := s.records.GetByUUID(ctx, id)
	if err != nil {
		return nil, err
	}
	if r == nil {
		return nil, errs.ErrNotFound
	}
	return r, nil
}

func (s *PRService) List(ctx context.Context, kind string) ([]*models.PersonalRecord, error) {
	return s.records.List(ctx, kind)
}

func (s *PRService) Update(ctx context.Context, id uuid.UUID, req UpdatePRReq) (*models.PersonalRecord, error) {
	r, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	wasFeatured := r.Featured
	if req.Name != nil {
		r.Name = *req.Name
	}
	if req.Value != nil {
		r.Value = *req.Value
	}
	if req.Unit != nil {
		r.Unit = *req.Unit
	}
	if req.Date != nil {
		r.Date = *req.Date
	}
	if req.Kind != nil {
		r.Kind = *req.Kind
	}
	if req.Featured != nil {
		r.Featured = *req.Featured
	}
	if err := r.Validate(); err != nil {
		return nil, err
	}
	// promoting to featured when 3 others already are is capped
	if r.Featured && !wasFeatured {
		if err := s.guardFeaturedCap(ctx); err != nil {
			return nil, err
		}
	}
	if err := s.records.Update(ctx, r); err != nil {
		return nil, err
	}
	s.log(types.MsgPersonalRecordUpdated, map[string]any{"recordId": id})
	return r, nil
}

func (s *PRService) Delete(ctx context.Context, id uuid.UUID) error {
	if err := s.records.Delete(ctx, id); err != nil {
		return err
	}
	s.log(types.MsgPersonalRecordDeleted, map[string]any{"recordId": id})
	return nil
}

func (s *PRService) guardFeaturedCap(ctx context.Context) error {
	n, err := s.records.CountFeatured(ctx)
	if err != nil {
		return err
	}
	if n >= maxFeaturedPRs {
		return fmt.Errorf("at most %d personal records can be featured: %w", maxFeaturedPRs, errs.ErrInvalidInput)
	}
	return nil
}
