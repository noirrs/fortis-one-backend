package handlers

import (
	"context"
	"time"

	"github.com/gofiber/fiber/v3"
	ipmw "github.com/noirrs/fortis-one-backend/internal/core/server/middleware"
	types "github.com/noirrs/fortis-one-backend/internal/shared/types/logging"
)

const passcodeLoginWindowTTL = 15 * time.Second
const passcodeLoginPath = "/api/v1/auth/passcode-login"

// MatrixVerify handles the Flow B challenge-response step.
// POST /api/v1/auth/matrix-verify
func (h *Handler) MatrixVerify(c fiber.Ctx) error {
	ip := ipmw.GetIP(c)

	var body struct {
		GridID   string `json:"grid_id"`
		Response string `json:"response"`
	}
	if err := c.Bind().JSON(&body); err != nil || body.GridID == "" || body.Response == "" {
		return ghost()
	}

	expectedGridID, err := h.AuthState.GetMatrixPending(context.Background(), ip)
	if err != nil {
		return ghost()
	}
	if body.GridID != expectedGridID {
		h.fail(ip, "grid_id mismatch")
		return ghost()
	}

	if err := h.PasscodeService.VerifyMatrixChallenge(c.Context(), body.GridID, body.Response); err != nil {
		h.Logger.WithField("ip", ip).WithField("reason", err.Error()).Warn(types.MsgMatrixVerifyFailed)
		h.fail(ip, err.Error())
		return ghost()
	}

	if err := h.AuthState.TransitionToPasscodePending(context.Background(), ip, "flow_b", passcodeLoginWindowTTL); err != nil {
		h.Logger.WithField("error", err.Error()).Error(types.MsgMatrixVerifyFailed)
		h.fail(ip, "state transition failed")
		return ghost()
	}

	if err := h.WAF.OpenWindowForPath(context.Background(), ip, passcodeLoginPath); err != nil {
		h.Logger.WithField("error", err.Error()).Error(types.MsgMatrixVerifyFailed)
		h.AuthState.DeleteAll(context.Background(), ip)
		return ghost()
	}

	h.Logger.WithField("ip", ip).Info(types.MsgMatrixVerifySuccess)
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"message": "proceed to passcode login"})
}

// fail cleans up all state for this IP and closes the WAF window immediately.
// Called on any matrix verification failure (single attempt enforced).
func (h *Handler) fail(ip, reason string) {
	ctx := context.Background()
	h.AuthState.DeleteAll(ctx, ip)
	_ = h.WAF.CloseWindow(ctx)
	h.Logger.WithField("ip", ip).WithField("reason", reason).Warn(types.MsgMatrixVerifyFailed)
}
