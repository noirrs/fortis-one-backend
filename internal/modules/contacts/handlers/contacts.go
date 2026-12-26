package handlers

import (
	"errors"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/modules/contacts"
	"github.com/noirrs/fortis-one-backend/internal/modules/contacts/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/logging"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	types "github.com/noirrs/fortis-one-backend/internal/shared/types/logging"
)

// defaultListLimit mirrors ContactService's own capLimitOffset default so
// the query param behaves the same whether or not the caller specifies it.
const defaultListLimit = 100

// createContactDTO is the wire shape for POST / — a handler-local type with
// JSON tags, translated into contacts.CreateContactReq. Kept separate from
// the service request type since that type is not JSON-tagged (it's a
// behavior type, not a wire type).
type createContactDTO struct {
	Name         string                 `json:"name"`
	Email        string                 `json:"email"`
	Phone        string                 `json:"phone"`
	Role         string                 `json:"role"`
	Organization string                 `json:"organization"`
	Category     models.ContactCategory `json:"category"`
	Module       domain.Module          `json:"relatedModule"`
	Status       models.ContactStatus   `json:"status"`
	LastContact  string                 `json:"lastContact"`
	NextAction   string                 `json:"nextAction"`
	Notes        string                 `json:"notes"`
	Metadata     models.ContactMeta     `json:"metadata"`
}

// updateContactDTO is the wire shape for PATCH /:id — all fields optional
// (nil = leave unchanged), translated into contacts.UpdateContactReq.
type updateContactDTO struct {
	Name         *string                 `json:"name"`
	Email        *string                 `json:"email"`
	Phone        *string                 `json:"phone"`
	Role         *string                 `json:"role"`
	Organization *string                 `json:"organization"`
	Category     *models.ContactCategory `json:"category"`
	Module       *domain.Module          `json:"relatedModule"`
	Status       *models.ContactStatus   `json:"status"`
	LastContact  *string                 `json:"lastContact"`
	NextAction   *string                 `json:"nextAction"`
	Notes        *string                 `json:"notes"`
	Metadata     *models.ContactMeta     `json:"metadata"`
}

// addActivityDTO is the wire shape for POST /:id/activity, translated into
// contacts.AddActivityReq.
type addActivityDTO struct {
	Type models.ActivityType `json:"type"`
	Note string              `json:"note"`
	Date string              `json:"date"`
}

// writeServiceError maps a ContactService error onto an HTTP response. These
// routes sit behind RequireSession — the caller has already proven identity
// — so, unlike the auth module's ghost() policy, real status codes are
// returned here.
func writeServiceError(c fiber.Ctx, logger *logging.Logger, err error) error {
	switch {
	case errors.Is(err, errs.ErrInvalidInput):
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	case errors.Is(err, errs.ErrNotFound):
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "not found"})
	case errors.Is(err, errs.ErrConflict):
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{"error": "conflict"})
	default:
		logger.WithField("error", err.Error()).Error(types.MsgServiceError)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "internal server error"})
	}
}

// List returns Contacts matching the given filter, paginated.
// GET /api/v1/contacts?category=&module=&status=&search=&limit=&offset=  (requires RequireSession middleware)
func (h *Handler) List(c fiber.Ctx) error {
	f := contacts.ContactFilter{
		Category: models.ContactCategory(fiber.Query[string](c, "category")),
		Module:   domain.Module(fiber.Query[string](c, "module")),
		Status:   models.ContactStatus(fiber.Query[string](c, "status")),
		Search:   fiber.Query[string](c, "search"),
	}
	limit := fiber.Query[int](c, "limit", defaultListLimit)
	offset := fiber.Query[int](c, "offset", 0)

	items, err := h.Service.List(c.Context(), f, limit, offset)
	if err != nil {
		return writeServiceError(c, h.Logger, err)
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"items": items})
}

// Create adds a new Contact.
// POST /api/v1/contacts  (requires RequireSession middleware)
func (h *Handler) Create(c fiber.Ctx) error {
	var dto createContactDTO
	if err := c.Bind().JSON(&dto); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid request body"})
	}

	req := contacts.CreateContactReq{
		Name:         dto.Name,
		Email:        dto.Email,
		Phone:        dto.Phone,
		Role:         dto.Role,
		Organization: dto.Organization,
		Category:     dto.Category,
		Module:       dto.Module,
		Status:       dto.Status,
		LastContact:  dto.LastContact,
		NextAction:   dto.NextAction,
		Notes:        dto.Notes,
		Metadata:     dto.Metadata,
	}

	ct, err := h.Service.Create(c.Context(), req)
	if err != nil {
		return writeServiceError(c, h.Logger, err)
	}
	return c.Status(fiber.StatusCreated).JSON(ct)
}

// Get returns a single Contact by id.
// GET /api/v1/contacts/:id  (requires RequireSession middleware)
func (h *Handler) Get(c fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid contact id"})
	}

	ct, err := h.Service.Get(c.Context(), id)
	if err != nil {
		return writeServiceError(c, h.Logger, err)
	}
	return c.Status(fiber.StatusOK).JSON(ct)
}

// Update applies a partial update to a Contact.
// PATCH /api/v1/contacts/:id  (requires RequireSession middleware)
func (h *Handler) Update(c fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid contact id"})
	}

	var dto updateContactDTO
	if err := c.Bind().JSON(&dto); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid request body"})
	}

	req := contacts.UpdateContactReq{
		Name:         dto.Name,
		Email:        dto.Email,
		Phone:        dto.Phone,
		Role:         dto.Role,
		Organization: dto.Organization,
		Category:     dto.Category,
		Module:       dto.Module,
		Status:       dto.Status,
		LastContact:  dto.LastContact,
		NextAction:   dto.NextAction,
		Notes:        dto.Notes,
		Metadata:     dto.Metadata,
	}

	ct, err := h.Service.Update(c.Context(), id, req)
	if err != nil {
		return writeServiceError(c, h.Logger, err)
	}
	return c.Status(fiber.StatusOK).JSON(ct)
}

// Delete removes a Contact.
// DELETE /api/v1/contacts/:id  (requires RequireSession middleware)
func (h *Handler) Delete(c fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid contact id"})
	}

	if err := h.Service.Delete(c.Context(), id); err != nil {
		return writeServiceError(c, h.Logger, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

// AddActivity appends a touchpoint to a Contact's interaction log.
// POST /api/v1/contacts/:id/activity  (requires RequireSession middleware)
func (h *Handler) AddActivity(c fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid contact id"})
	}

	var dto addActivityDTO
	if err := c.Bind().JSON(&dto); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid request body"})
	}

	req := contacts.AddActivityReq{Type: dto.Type, Note: dto.Note, Date: dto.Date}

	a, err := h.Service.AddActivity(c.Context(), id, req)
	if err != nil {
		return writeServiceError(c, h.Logger, err)
	}
	return c.Status(fiber.StatusCreated).JSON(a)
}

// ListActivities returns a Contact's interaction log, paginated.
// GET /api/v1/contacts/:id/activity?limit=&offset=  (requires RequireSession middleware)
func (h *Handler) ListActivities(c fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid contact id"})
	}

	limit := fiber.Query[int](c, "limit", defaultListLimit)
	offset := fiber.Query[int](c, "offset", 0)

	items, err := h.Service.ListActivities(c.Context(), id, limit, offset)
	if err != nil {
		return writeServiceError(c, h.Logger, err)
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"items": items})
}
