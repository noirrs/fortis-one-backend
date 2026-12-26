package handlers

import (
	"context"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	ipmw "github.com/noirrs/fortis-one-backend/internal/core/server/middleware"
	authmw "github.com/noirrs/fortis-one-backend/internal/modules/auth/middleware"
	passcodeModels "github.com/noirrs/fortis-one-backend/internal/modules/passcode/models"
	types "github.com/noirrs/fortis-one-backend/internal/shared/types/logging"
)

// PasscodeLogin is the convergence point for both Flow A and Flow B.
// POST /api/v1/auth/passcode-login
func (h *Handler) PasscodeLogin(c fiber.Ctx) error {
	ip := ipmw.GetIP(c)
	ua := c.Get("User-Agent")

	_, err := h.AuthState.GetPasscodePending(context.Background(), ip)
	if err != nil {
		return ghost()
	}

	var body struct {
		Name     string `json:"name"`
		Passcode string `json:"passcode"`
	}
	if err := c.Bind().JSON(&body); err != nil || body.Name == "" || body.Passcode == "" {
		return ghost()
	}

	p, err := h.PasscodeService.ValidatePasscode(c.Context(), body.Name, body.Passcode)
	if err != nil {
		h.Logger.WithField("ip", ip).Warn(types.MsgPasscodeLoginFailed)
		h.cleanup(ip)
		return ghost()
	}

	if p.AccessLevel != passcodeModels.AccessLevelRoot {
		country, geoErr := h.GeoIP.CountryCode(ip)
		if geoErr != nil || country != p.Location {
			h.Logger.WithField("ip", ip).WithField("expected", p.Location).WithField("actual", country).Warn(types.MsgPasscodeLoginFailed)
			h.cleanup(ip)
			return ghost()
		}
	}

	location, _ := h.GeoIP.CountryCode(ip)
	if location == "" {
		location = "unknown"
	}

	session, err := h.SessionService.CreateSession(c.Context(), p, ip, ua, location)
	if err != nil {
		h.Logger.WithField("error", err.Error()).Error(types.MsgPasscodeLoginFailed)
		h.cleanup(ip)
		return ghost()
	}

	token, err := h.JWTSigner.SignAccess(session.UUID, p.UUID)
	if err != nil {
		h.Logger.WithField("error", err.Error()).Error(types.MsgPasscodeLoginFailed)
		_ = h.SessionService.RevokeSession(c.Context(), session.UUID)
		h.cleanup(ip)
		return ghost()
	}

	// Tear down the Cloudflare WAF window in a goroutine — must not block the response.
	go h.WAF.CloseWindow(context.Background())

	// Clean up Redis state (also fires the Telegram goroutine cancel if Flow A).
	h.AuthState.DeleteAll(context.Background(), ip)

	// Handle expired passcode: archive asynchronously and do not block the response.
	if p.ExpiresAt != nil && p.ExpiresAt.Before(time.Now()) { // ValidatePasscode ensures that expired passcodes cannot be used, but we still want to archive them.
		go h.archiveExpiredPasscode(p.UUID)
	}

	refreshTTL := h.JWTSigner.RefreshTTL()
	if remaining := time.Until(session.ExpiresAt); remaining < refreshTTL {
		refreshTTL = remaining
	}
	refreshToken, err := h.JWTSigner.SignRefresh(session.UUID, p.UUID, session.RefreshTokenID, refreshTTL)
	if err != nil {
		h.Logger.WithField("error", err.Error()).Error(types.MsgPasscodeLoginFailed)
		_ = h.SessionService.RevokeSession(c.Context(), session.UUID)
		h.cleanup(ip)
		return ghost()
	}

	c.Cookie(&fiber.Cookie{
		Name:     authmw.CookieName,
		Value:    token,
		HTTPOnly: true,
		Secure:   true,
		SameSite: "Strict",
	})
	c.Cookie(&fiber.Cookie{
		Name:     authmw.RefreshCookieName,
		Value:    refreshToken,
		Path:     authmw.RefreshCookiePath,
		HTTPOnly: true,
		Secure:   true,
		SameSite: "Strict",
		MaxAge:   int(refreshTTL.Seconds()),
	})

	h.Logger.WithField("ip", ip).Success(types.MsgPasscodeLoginSuccess)
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"message": "authenticated"})
}

func (h *Handler) cleanup(ip string) {
	ctx := context.Background()
	h.AuthState.DeleteAll(ctx, ip)
	_ = h.WAF.CloseWindow(ctx)
}

func (h *Handler) archiveExpiredPasscode(id uuid.UUID) {
	// TODO: hard-delete from passcodes collection and insert into passcodes_archive.
	// Implemented when the archive module is added.

	// THough, validate passcode function already ensures that expired passcodes cannot be used, so this is just a cleanup task.
	// code won't even reach here unless the passcode was valid at the time of login, but expired before the session was created. Practically, impossible.
	//! Archieve and clean up should be done after getting specific error from ValidatePasscode function

}
