package handlers

import (
	"context"
	"time"

	"github.com/gofiber/fiber/v3"
	ipmw "github.com/noirrs/fortis-one-backend/internal/core/server/middleware"
	types "github.com/noirrs/fortis-one-backend/internal/shared/types/logging"
)

const matrixVerifyPath = "/api/v1/auth/matrix-verify"
const matrixWindowTTL = 30 * time.Second

// NPKnock handles Flow B — no-phone emergency access via physical matrix card.
// POST /api/v1/auth/np-knock
func (h *Handler) NPKnock(c fiber.Ctx) error {
	ip := ipmw.GetIP(c)

	if err := h.WAF.OpenWindowForPath(context.Background(), ip, matrixVerifyPath); err != nil {
		h.Logger.WithField("error", err.Error()).Error(types.MsgKnockFailed)
		return ghost()
	}

	grid, err := h.PasscodeService.GenerateGrid(c.Context())
	if err != nil {
		_ = h.WAF.CloseWindow(context.Background())
		return ghost()
	}

	if err := h.AuthState.SetMatrixPending(context.Background(), ip, grid.ID, matrixWindowTTL); err != nil {
		h.Logger.WithField("error", err.Error()).Error(types.MsgKnockFailed)
		_ = h.WAF.CloseWindow(context.Background())
		return ghost()
	}

	return c.Status(fiber.StatusOK).JSON(grid)
}
