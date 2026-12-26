package middleware

import (
	"time"

	"github.com/gofiber/fiber/v3"
)

// MinResponseTime ensures every response on the wrapped routes takes at least d.
// If the handler finishes early (e.g. ghost() on bad input), the remainder is slept
// before the response is flushed. This masks timing oracles on auth endpoints —
// an attacker cannot distinguish "passcode not found" (fast DB miss) from "wrong
// password" (argon2id ~300ms) by measuring response latency.
func MinResponseTime(d time.Duration) fiber.Handler {
	return func(c fiber.Ctx) error {
		start := time.Now()
		err := c.Next()
		if remaining := d - time.Since(start); remaining > 0 {
			time.Sleep(remaining)
		}
		return err
	}
}
