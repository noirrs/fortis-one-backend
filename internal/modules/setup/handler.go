package setup

import (
	"context"

	"github.com/gofiber/fiber/v3"
	"github.com/noirrs/fortis-one-backend/internal/modules/passcode"
	passcodeModels "github.com/noirrs/fortis-one-backend/internal/modules/passcode/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/logging"
	. "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	types "github.com/noirrs/fortis-one-backend/internal/shared/types/logging"
)

// WAFClient is the subset of cloudflare.WAFClient used by the setup handler.
type WAFClient interface {
	OpenSetupWindow(ctx context.Context) error
	CloseWindow(ctx context.Context) error
}

type Handler struct {
	PasscodeService   passcode.PasscodeService
	WAF               WAFClient
	CancelSetupWindow context.CancelFunc
	Logger            *logging.Logger
}

// Status reports whether the root passcode has been created.
// GET /api/v1/setup/status — always open, no guard middleware.
func (h *Handler) Status(c fiber.Ctx) error {
	_, err := h.PasscodeService.GetRootPasscode(c.Context())
	if err == ErrNotFound {
		return c.Status(fiber.StatusOK).JSON(fiber.Map{"rootExists": false})
	}
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "internal server error"})
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"rootExists": true})
}

// GenerateGrid produces a fresh 5×5 matrix challenge grid for the operator to
// select their memorised coordinate sequence from.
// POST /api/v1/setup/generate-grid — blocked by RequireNoRoot if root already exists.
func (h *Handler) GenerateGrid(c fiber.Ctx) error {
	grid, err := h.PasscodeService.GenerateGrid(c.Context())
	if err != nil {
		h.Logger.WithField("error", err.Error()).Error(types.MsgGridGenerateFailed)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "internal server error"})
	}
	h.Logger.Info(types.MsgSetupGridGenerated, nil)
	return c.Status(fiber.StatusOK).JSON(grid)
}

// CreateRoot creates the single system-level root passcode with its matrix grid positions.
// POST /api/v1/setup/create-root — blocked by RequireNoRoot if root already exists.
// On success: closes the Cloudflare WAF setup window and cancels the safety timer goroutine.
func (h *Handler) CreateRoot(c fiber.Ctx) error {
	var body struct {
		Name      string `json:"name"`
		Passcode  string `json:"passcode"`
		Positions []struct {
			Row int `json:"row"`
			Col int `json:"col"`
		} `json:"positions"`
	}
	if err := c.Bind().JSON(&body); err != nil || body.Name == "" || body.Passcode == "" || len(body.Positions) == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "name, passcode, and positions are required"})
	}

	positions := make([]passcodeModels.GridPosition, len(body.Positions))
	for i, p := range body.Positions {
		positions[i] = passcodeModels.GridPosition{Row: p.Row, Col: p.Col}
	}

	p := &passcodeModels.Passcode{
		Name:              body.Name,
		EncryptedPasscode: body.Passcode,
		Location:          "GLOBAL",
	}

	if err := h.PasscodeService.CreateRootPasscode(c.Context(), p, positions); err != nil {
		switch err {
		case ErrForbidden:
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "root passcode already exists"})
		case ErrInvalidInput:
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid positions or passcode"})
		case ErrPasscodeAlreadyExists:
			return c.Status(fiber.StatusConflict).JSON(fiber.Map{"error": "a passcode with this name already exists"})
		default:
			h.Logger.WithField("error", err.Error()).Error(types.MsgSetupRootCreateFailed)
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "internal server error"})
		}
	}

	// Close the WAF setup window and stop the safety timer.
	go h.WAF.CloseWindow(context.Background())
	h.CancelSetupWindow()

	h.Logger.Success(types.MsgSetupRootCreated, nil)
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"message": "root passcode created"})
}
