package middleware

import (
	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	jwtpkg "github.com/noirrs/fortis-one-backend/internal/core/security/jwt"
	ipmw "github.com/noirrs/fortis-one-backend/internal/core/server/middleware"
	authsvc "github.com/noirrs/fortis-one-backend/internal/modules/auth"
)

const (
	CookieName        = "FORTIS_SESSION"
	RefreshCookieName = "FORTIS_REFRESH"
	RefreshCookiePath = "/api/v1/auth/refresh"
	sessionIDKey      = "session_id"
)

// RequireSession validates the FORTIS_SESSION cookie and binds the session UUID
// to the request Locals for downstream handlers.
func RequireSession(signer *jwtpkg.Signer, sessions authsvc.SessionService) fiber.Handler {
	return func(c fiber.Ctx) error {
		token := c.Cookies(CookieName)
		if token == "" {
			return fiber.ErrNotFound
		}

		claims, err := signer.VerifyAccess(token)
		if err != nil {
			return fiber.ErrNotFound
		}

		ip := ipmw.GetIP(c)
		ua := c.Get("User-Agent")

		session, err := sessions.ValidateSession(c.Context(), claims.SessionID, ip, ua)
		if err != nil {
			return fiber.ErrNotFound
		}

		c.Locals(sessionIDKey, session.UUID)
		return c.Next()
	}
}

func GetSessionID(c fiber.Ctx) uuid.UUID {
	id, _ := c.Locals(sessionIDKey).(uuid.UUID)
	return id
}
