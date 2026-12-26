package handlers

import (
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	ipmw "github.com/noirrs/fortis-one-backend/internal/core/server/middleware"
	authmw "github.com/noirrs/fortis-one-backend/internal/modules/auth/middleware"
	types "github.com/noirrs/fortis-one-backend/internal/shared/types/logging"
)

// Refresh rotates the access + refresh tokens for a still-valid session.
// POST /api/v1/auth/refresh — public group (the access token is expired by the
// time this is called), authenticated by the FORTIS_REFRESH cookie. Every
// failure path returns ghost() (zero information leakage).
func (h *Handler) Refresh(c fiber.Ctx) error {
	raw := c.Cookies(authmw.RefreshCookieName)
	if raw == "" {
		return ghost()
	}

	claims, err := h.JWTSigner.VerifyRefresh(raw)
	if err != nil {
		return ghost()
	}

	ip := ipmw.GetIP(c)
	ua := c.Get("User-Agent")

	session, err := h.SessionService.ValidateSession(c.Context(), claims.SessionID, ip, ua)
	if err != nil {
		return ghost()
	}

	// Reuse detection: a refresh token whose jti no longer matches the session's
	// current one is a replay of an already-rotated token. Revoke the whole
	// session so neither the attacker nor the legitimate holder can continue.
	if claims.TokenID != session.RefreshTokenID {
		_ = h.SessionService.RevokeSession(c.Context(), session.UUID)
		if h.Logger != nil {
			h.Logger.WithField("ip", ip).Warn(types.MsgSessionRevoked)
		}
		return ghost()
	}

	newJTI := uuid.New()
	if err := h.SessionService.RotateRefreshToken(c.Context(), session.UUID, newJTI); err != nil {
		return ghost()
	}

	accessToken, err := h.JWTSigner.SignAccess(session.UUID, session.PasscodeID)
	if err != nil {
		return ghost()
	}

	refreshTTL := h.JWTSigner.RefreshTTL()
	if remaining := time.Until(session.ExpiresAt); remaining < refreshTTL {
		refreshTTL = remaining
	}
	refreshToken, err := h.JWTSigner.SignRefresh(session.UUID, session.PasscodeID, newJTI, refreshTTL)
	if err != nil {
		return ghost()
	}

	c.Cookie(&fiber.Cookie{
		Name:     authmw.CookieName,
		Value:    accessToken,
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

	return c.Status(fiber.StatusOK).JSON(fiber.Map{"message": "refreshed"})
}
