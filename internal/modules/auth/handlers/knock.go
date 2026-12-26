package handlers

import (
	"context"
	"time"

	"github.com/gofiber/fiber/v3"
	ipmw "github.com/noirrs/fortis-one-backend/internal/core/server/middleware"
	types "github.com/noirrs/fortis-one-backend/internal/shared/types/logging"
)

// Knock handles Flow A — standard access via HMAC-signed knock from a trusted device.
// POST /api/v1/auth/knock
func (h *Handler) Knock(c fiber.Ctx) error {
	ip := ipmw.GetIP(c)

	var body struct {
		Signature string `json:"signature"`
		Timestamp string `json:"timestamp"`
	}
	if err := c.Bind().JSON(&body); err != nil || body.Signature == "" || body.Timestamp == "" {
		return ghost()
	}

	if err := h.KnockVerifier.Verify(c.Context(), body.Signature, body.Timestamp); err != nil {
		h.Logger.WithField("ip", ip).Warn(types.MsgKnockFailed)
		return ghost()
	}

	if err := h.WAF.OpenWindow(context.Background(), ip); err != nil {
		h.Logger.WithField("error", err.Error()).Error(types.MsgKnockFailed)
		return ghost()
	}

	notif, err := h.Telegram.SendKnockNotification(context.Background(), ip, body.Timestamp, 30*time.Second)
	if err != nil {
		h.Logger.WithField("error", err.Error()).Error(types.MsgKnockFailed)
		_ = h.WAF.CloseWindow(context.Background())
		return ghost()
	}

	if err := h.AuthState.SetAwaitingTelegram(context.Background(), ip, notif.Cancel, 30*time.Second); err != nil {
		h.Logger.WithField("error", err.Error()).Error(types.MsgKnockFailed)
		notif.Cancel()
		_ = h.WAF.CloseWindow(context.Background())
		return ghost()
	}

	h.Logger.WithField("ip", ip).Info(types.MsgKnockReceived)

	go func() {
		select {
		case <-notif.ConfirmCh:
			ctx := context.Background()
			if err := h.AuthState.TransitionToPasscodePending(ctx, ip, "flow_a", 30*time.Second); err != nil {
				h.AuthState.DeleteAll(ctx, ip)
				_ = h.WAF.CloseWindow(ctx)
				return
			}
			h.Logger.WithField("ip", ip).Info(types.MsgKnockConfirmed)

		case <-time.After(30 * time.Second):
			ctx := context.Background()
			h.AuthState.DeleteAll(ctx, ip)
			_ = h.WAF.CloseWindow(ctx)
			h.Logger.WithField("ip", ip).Warn(types.MsgKnockExpired)
		}
	}()

	return c.SendStatus(fiber.StatusAccepted)
}
