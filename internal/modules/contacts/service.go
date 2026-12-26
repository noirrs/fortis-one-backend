package contacts

import (
	"context"
	"fmt"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/modules/contacts/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/logging"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	types "github.com/noirrs/fortis-one-backend/internal/shared/types/logging"
)

const minSearchLen = 3

// CreateContactReq carries all creatable Contact fields.
type CreateContactReq struct {
	Name         string
	Email        string
	Phone        string
	Role         string
	Organization string
	Category     models.ContactCategory
	Module       domain.Module
	Status       models.ContactStatus
	LastContact  string
	NextAction   string
	Notes        string
	Metadata     models.ContactMeta
}

// UpdateContactReq is a partial update; nil fields are left unchanged.
type UpdateContactReq struct {
	Name         *string
	Email        *string
	Phone        *string
	Role         *string
	Organization *string
	Category     *models.ContactCategory
	Module       *domain.Module
	Status       *models.ContactStatus
	LastContact  *string
	NextAction   *string
	Notes        *string
	Metadata     *models.ContactMeta
}

// AddActivityReq carries a single interaction-log touchpoint.
type AddActivityReq struct {
	Type models.ActivityType
	Note string
	Date string
}

// ContactService owns Contact CRUD/search and the interaction log.
type ContactService struct {
	repo   ContactRepository
	logger *logging.Logger
}

func NewContactService(repo ContactRepository, logger *logging.Logger) *ContactService {
	return &ContactService{repo: repo, logger: logger}
}

func capLimitOffset(limit, offset int) (int, int) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}
	return limit, offset
}

func (s *ContactService) Create(ctx context.Context, req CreateContactReq) (*models.Contact, error) {
	c := &models.Contact{
		Name:         req.Name,
		Email:        req.Email,
		Phone:        req.Phone,
		Role:         req.Role,
		Organization: req.Organization,
		Category:     req.Category,
		Module:       req.Module,
		Status:       req.Status,
		LastContact:  req.LastContact,
		NextAction:   req.NextAction,
		Notes:        req.Notes,
		Metadata:     req.Metadata,
	}
	if err := c.Validate(); err != nil {
		return nil, err
	}
	if err := s.repo.Create(ctx, c); err != nil {
		return nil, err
	}
	s.logger.WithField("contactUUID", c.UUID).Info(types.MsgContactCreated)
	return c, nil
}

func (s *ContactService) Get(ctx context.Context, id uuid.UUID) (*models.Contact, error) {
	c, err := s.repo.GetByUUID(ctx, id)
	if err != nil {
		return nil, err
	}
	if c == nil {
		return nil, errs.ErrNotFound
	}
	return c, nil
}

func (s *ContactService) Update(ctx context.Context, id uuid.UUID, req UpdateContactReq) (*models.Contact, error) {
	c, err := s.repo.GetByUUID(ctx, id)
	if err != nil {
		return nil, err
	}
	if c == nil {
		return nil, errs.ErrNotFound
	}

	if req.Name != nil {
		c.Name = *req.Name
	}
	if req.Email != nil {
		c.Email = *req.Email
	}
	if req.Phone != nil {
		c.Phone = *req.Phone
	}
	if req.Role != nil {
		c.Role = *req.Role
	}
	if req.Organization != nil {
		c.Organization = *req.Organization
	}
	if req.Category != nil {
		c.Category = *req.Category
	}
	if req.Module != nil {
		c.Module = *req.Module
	}
	if req.Status != nil {
		c.Status = *req.Status
	}
	if req.LastContact != nil {
		c.LastContact = *req.LastContact
	}
	if req.NextAction != nil {
		c.NextAction = *req.NextAction
	}
	if req.Notes != nil {
		c.Notes = *req.Notes
	}
	if req.Metadata != nil {
		c.Metadata = *req.Metadata
	}

	if err := c.Validate(); err != nil {
		return nil, err
	}
	if err := s.repo.Update(ctx, c); err != nil {
		return nil, err
	}
	s.logger.WithField("contactUUID", c.UUID).Info(types.MsgContactUpdated)
	return c, nil
}

func (s *ContactService) Delete(ctx context.Context, id uuid.UUID) error {
	// Delete the contact first — this is the authoritative existence gate
	// (ErrNotFound if absent). Then cascade to its interaction log so no
	// orphaned, API-unreachable ContactActivity rows are left behind (mirrors
	// PasscodeService.DeletePasscode cascading to session revocation).
	if err := s.repo.Delete(ctx, id); err != nil {
		return err
	}
	if err := s.repo.DeleteActivitiesByContact(ctx, id); err != nil {
		return err
	}
	s.logger.WithField("contactUUID", id).Info(types.MsgContactDeleted)
	return nil
}

func (s *ContactService) List(ctx context.Context, f ContactFilter, limit, offset int) ([]*models.Contact, error) {
	if f.Search != "" && utf8.RuneCountInString(f.Search) < minSearchLen {
		return nil, fmt.Errorf("search must be at least %d characters: %w", minSearchLen, errs.ErrInvalidInput)
	}
	limit, offset = capLimitOffset(limit, offset)
	return s.repo.List(ctx, f, limit, offset)
}

func (s *ContactService) AddActivity(ctx context.Context, contactID uuid.UUID, req AddActivityReq) (*models.ContactActivity, error) {
	c, err := s.repo.GetByUUID(ctx, contactID)
	if err != nil {
		return nil, err
	}
	if c == nil {
		return nil, errs.ErrNotFound
	}

	a := &models.ContactActivity{ContactID: contactID, Type: req.Type, Note: req.Note, Date: req.Date}
	if err := a.Validate(); err != nil {
		return nil, err
	}
	if err := s.repo.AddActivity(ctx, a); err != nil {
		return nil, err
	}
	s.logger.WithField("contactUUID", contactID).WithField("activityUUID", a.UUID).Info(types.MsgContactActivityAdded)
	return a, nil
}

func (s *ContactService) ListActivities(ctx context.Context, contactID uuid.UUID, limit, offset int) ([]*models.ContactActivity, error) {
	c, err := s.repo.GetByUUID(ctx, contactID)
	if err != nil {
		return nil, err
	}
	if c == nil {
		return nil, errs.ErrNotFound
	}
	limit, offset = capLimitOffset(limit, offset)
	return s.repo.ListActivities(ctx, contactID, limit, offset)
}
