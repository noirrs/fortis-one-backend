package handlers

import (
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	authmw "github.com/noirrs/fortis-one-backend/internal/modules/auth/middleware"
	passcodeModels "github.com/noirrs/fortis-one-backend/internal/modules/passcode/models"
	. "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	types "github.com/noirrs/fortis-one-backend/internal/shared/types/logging"
)

// defaultPasscodeExpiryDays is used when the caller does not specify expiresInDays.
// PasscodeService.CreatePasscode clamps this down to MaxPasscodeExpiryDuration regardless.
const defaultPasscodeExpiryDays = 30

// requesterPasscode resolves the AccessLevel-bearing Passcode behind the current
// session, so admin-only handlers below can authorize the caller. RequireSession
// has already proven the session itself is valid; this answers "how privileged
// is it". A session's own ExpiresAt (up to 30 days) is independent of its
// backing passcode's ExpiresAt — nothing revokes a session early just because
// the passcode that opened it later expires — so an expired non-root passcode
// is rejected here even though its session may still be technically active.
func (h *Handler) requesterPasscode(c fiber.Ctx) (*passcodeModels.Passcode, error) {
	session, err := h.SessionService.GetSessionByUUID(c.Context(), authmw.GetSessionID(c))
	if err != nil {
		return nil, err
	}
	p, err := h.PasscodeService.GetPasscodeByUUID(c.Context(), session.PasscodeID)
	if err != nil {
		return nil, err
	}
	if p.ExpiresAt != nil && p.ExpiresAt.Before(time.Now()) {
		return nil, ErrUnauthorized
	}
	return p, nil
}

// requireAdminRequester resolves the calling session's passcode and confirms it
// is admin/root, unexpired, and thus permitted to manage other passcodes. On
// failure it writes the response itself and returns a nil Passcode — callers
// should treat a nil return as "already responded, stop here."
func (h *Handler) requireAdminRequester(c fiber.Ctx) (*passcodeModels.Passcode, error) {
	requester, err := h.requesterPasscode(c)
	if err != nil {
		if err == ErrUnauthorized {
			return nil, c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "forbidden"})
		}
		return nil, c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "internal server error"})
	}
	if !requester.AccessLevel.AtLeast(passcodeModels.AccessLevelAdmin) {
		return nil, c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "forbidden"})
	}
	return requester, nil
}

// CreatePasscode issues a new non-root passcode, scoped to an access level at
// or below the caller's own. Only admin/root sessions may call this.
// POST /api/v1/auth/passcodes  (requires RequireSession middleware)
func (h *Handler) CreatePasscode(c fiber.Ctx) error {
	requester, resErr := h.requireAdminRequester(c)
	if requester == nil {
		return resErr
	}

	var body struct {
		Name              string   `json:"name"`
		Passcode          string   `json:"passcode"`
		AccessLevel       string   `json:"accessLevel"`
		AccessibleModules []string `json:"accessibleModules"`
		Location          string   `json:"location"`
		ExpiresInDays     int      `json:"expiresInDays"`
	}
	if err := c.Bind().JSON(&body); err != nil ||
		strings.TrimSpace(body.Name) == "" ||
		strings.TrimSpace(body.Passcode) == "" ||
		strings.TrimSpace(body.Location) == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "name, passcode, and location are required"})
	}
	if body.ExpiresInDays <= 0 {
		body.ExpiresInDays = defaultPasscodeExpiryDays
	}
	expiresAt := time.Now().Add(time.Duration(body.ExpiresInDays) * 24 * time.Hour)

	p := &passcodeModels.Passcode{
		Name:              body.Name,
		CreatedBy:         requester.UUID,
		AccessLevel:       passcodeModels.AccessLevel(body.AccessLevel),
		AccessibleModules: body.AccessibleModules,
		EncryptedPasscode: body.Passcode,
		Location:          body.Location,
		ExpiresAt:         &expiresAt,
	}

	if err := h.PasscodeService.CreatePasscode(c.Context(), p); err != nil {
		switch err {
		case ErrForbidden:
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "forbidden"})
		case ErrUnauthorized:
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "creator passcode has expired"})
		case ErrInvalidInput:
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid passcode fields"})
		case ErrPasscodeAlreadyExists:
			return c.Status(fiber.StatusConflict).JSON(fiber.Map{"error": "a passcode with this name already exists"})
		default:
			h.Logger.WithField("error", err.Error()).Error(types.MsgPasscodeCreateFailed)
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "internal server error"})
		}
	}

	h.Logger.WithField("name", p.Name).Success(types.MsgAdminPasscodeCreated)
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"id":          p.UUID,
		"name":        p.Name,
		"accessLevel": p.AccessLevel,
		"expiresAt":   p.ExpiresAt,
	})
}

// DeletePasscode permanently deletes a non-root passcode and cascades to revoke
// its active sessions (see PasscodeService.DeletePasscode). DeletePasscode has
// no caller-identity check of its own, so authorization happens here: only
// admin/root sessions may call this.
// DELETE /api/v1/auth/passcodes/:id  (requires RequireSession middleware)
func (h *Handler) DeletePasscode(c fiber.Ctx) error {
	requester, resErr := h.requireAdminRequester(c)
	if requester == nil {
		return resErr
	}

	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid passcode id"})
	}

	if err := h.PasscodeService.DeletePasscode(c.Context(), id); err != nil {
		switch err {
		case ErrNotFound:
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "passcode not found"})
		case ErrForbidden:
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "cannot delete the root passcode"})
		case ErrInvalidInput:
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid passcode id"})
		default:
			h.Logger.WithField("error", err.Error()).Error(types.MsgPasscodeDeleteFailed)
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "internal server error"})
		}
	}

	h.Logger.WithField("id", id.String()).Success(types.MsgAdminPasscodeDeleted)
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"message": "passcode deleted"})
}
