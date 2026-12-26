package setup

import (
	"github.com/gofiber/fiber/v3"
	"github.com/noirrs/fortis-one-backend/internal/modules/passcode"
	fortisErrors "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
)

// RequireNoRoot blocks the request if a root passcode already exists.
// Applied to /setup/generate-grid and /setup/create-root.
// /setup/status is always open and does not use this middleware.
func RequireNoRoot(svc passcode.PasscodeService) fiber.Handler {
	return func(c fiber.Ctx) error {
		_, err := svc.GetRootPasscode(c.Context())
		if err == nil {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "setup already complete"})
		}
		if err != fortisErrors.ErrNotFound {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "internal server error"})
		}
		return c.Next()
	}
}
