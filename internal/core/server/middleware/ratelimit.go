package middleware

import (
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/limiter"
)

// RateLimit returns a per-IP fixed-window rate limiter capped at maxPerMinute
// requests per 60-second window. Must be registered after ExtractIP so the
// key generator uses our Cloudflare-aware IP extraction (GetIP) rather than
// Fiber's raw c.IP(), which would be spoofable behind a misconfigured proxy.
//
// On limit-exceeded, the response is fiber.ErrNotFound — identical to ghost()
// — rather than the conventional 429. Per the zero-leakage policy, an
// unauthenticated caller must not learn that a rate limit exists; a 429 would
// itself be a signal that the route is real and being rate-limited.
//
// Uses Fiber's default in-memory store, scoped to a single process. If this
// service is ever horizontally scaled, replace Storage with a Redis-backed
// fiber.Storage implementation so limits are shared across instances.
func RateLimit(maxPerMinute int) fiber.Handler {
	return limiter.New(limiter.Config{
		Max:        maxPerMinute,
		Expiration: 1 * time.Minute,
		// X-RateLimit-* and Retry-After would mark the route as real.
		DisableHeaders: true,
		KeyGenerator: func(c fiber.Ctx) string {
			return GetIP(c)
		},
		LimitReached: func(c fiber.Ctx) error {
			return fiber.ErrNotFound
		},
	})
}
