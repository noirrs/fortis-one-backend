package handlers

import (
	"errors"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/modules/macros"
	"github.com/noirrs/fortis-one-backend/internal/shared/logging"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	types "github.com/noirrs/fortis-one-backend/internal/shared/types/logging"
)

// defaultListLimit mirrors MacroService.ListInstances' own default so the
// query param behaves the same whether or not the caller specifies it.
const defaultListLimit = 100

// writeServiceError maps a MacroService error onto an HTTP response. These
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

// GetTemplate returns the standing MacroTemplate singleton, get-or-create.
// GET /api/v1/macros/template  (requires RequireSession middleware)
func (h *Handler) GetTemplate(c fiber.Ctx) error {
	t, err := h.Service.GetTemplate(c.Context())
	if err != nil {
		return writeServiceError(c, h.Logger, err)
	}
	return c.Status(fiber.StatusOK).JSON(t)
}

// UpdateTemplate applies a partial update to the standing MacroTemplate and
// cascades new targets onto future, not-yet-logged days.
// PATCH /api/v1/macros/template  (requires RequireSession middleware)
func (h *Handler) UpdateTemplate(c fiber.Ctx) error {
	var req macros.UpdateTemplateReq
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid request body"})
	}

	t, err := h.Service.UpdateTemplate(c.Context(), req)
	if err != nil {
		return writeServiceError(c, h.Logger, err)
	}
	return c.Status(fiber.StatusOK).JSON(t)
}

// ListInstances returns MacroInstances with date in [from, to], paginated.
// GET /api/v1/macros/instances?from=&to=&limit=&offset=  (requires RequireSession middleware)
func (h *Handler) ListInstances(c fiber.Ctx) error {
	from := fiber.Query[string](c, "from")
	to := fiber.Query[string](c, "to")
	limit := fiber.Query[int](c, "limit", defaultListLimit)
	offset := fiber.Query[int](c, "offset", 0)

	items, err := h.Service.ListInstances(c.Context(), from, to, limit, offset)
	if err != nil {
		return writeServiceError(c, h.Logger, err)
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"items": items})
}

// GetToday returns today's MacroInstance, lazily materializing it from the
// standing template on first access.
// GET /api/v1/macros/instances/today  (requires RequireSession middleware)
func (h *Handler) GetToday(c fiber.Ctx) error {
	inst, err := h.Service.GetTodayInstance(c.Context())
	if err != nil {
		return writeServiceError(c, h.Logger, err)
	}
	return c.Status(fiber.StatusOK).JSON(inst)
}

// LogInstance applies a partial update to a day's MacroInstance.
// PATCH /api/v1/macros/instances/:id/log  (requires RequireSession middleware)
func (h *Handler) LogInstance(c fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid instance id"})
	}

	var req macros.LogReq
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid request body"})
	}

	inst, err := h.Service.LogInstance(c.Context(), id, req)
	if err != nil {
		return writeServiceError(c, h.Logger, err)
	}
	return c.Status(fiber.StatusOK).JSON(inst)
}
