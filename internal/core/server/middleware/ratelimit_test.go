package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newRateLimitedApp(max int) *fiber.App {
	app := fiber.New(fiber.Config{
		ErrorHandler: func(c fiber.Ctx, err error) error {
			code := fiber.StatusInternalServerError
			if e, ok := err.(*fiber.Error); ok {
				code = e.Code
			}
			return c.Status(code).JSON(fiber.Map{"error": http.StatusText(code)})
		},
	})
	app.Use(ExtractIP)
	app.Use(RateLimit(max))
	app.Get("/", func(c fiber.Ctx) error { return c.SendStatus(fiber.StatusOK) })
	return app
}

func TestRateLimit_AllowsWithinLimit(t *testing.T) {
	app := newRateLimitedApp(5)

	for i := 0; i < 5; i++ {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		resp, err := app.Test(req, fiber.TestConfig{Timeout: 2 * time.Second})
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode, "request %d should be within the limit", i+1)
	}
}

func TestRateLimit_BlocksOverLimit(t *testing.T) {
	app := newRateLimitedApp(3)

	for i := 0; i < 3; i++ {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		resp, err := app.Test(req, fiber.TestConfig{Timeout: 2 * time.Second})
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, resp.StatusCode)
	}

	// The 4th request within the same window must be rejected.
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	resp, err := app.Test(req, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode, "over-limit request must be rejected")
}

func TestRateLimit_OverLimitLooksLikeGhost(t *testing.T) {
	app := newRateLimitedApp(1)

	first := httptest.NewRequest(http.MethodGet, "/", nil)
	_, err := app.Test(first, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)

	second := httptest.NewRequest(http.MethodGet, "/", nil)
	resp, err := app.Test(second, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)

	// Must be indistinguishable from ghost()/unknown-route: 404 with the
	// same JSON error body, never 429.
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	assert.NotEqual(t, http.StatusTooManyRequests, resp.StatusCode,
		"rate limiting must never leak a 429 to an unauthenticated caller")
}

// Limiter headers would tell an unauthenticated caller which paths are real:
// an unknown route carries none, so neither may a rate-limited one — within the
// limit or over it.
func TestRateLimit_EmitsNoRateLimitHeaders(t *testing.T) {
	app := newRateLimitedApp(1)

	for _, want := range []int{http.StatusOK, http.StatusNotFound} {
		resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/", nil), fiber.TestConfig{Timeout: 2 * time.Second})
		require.NoError(t, err)
		require.Equal(t, want, resp.StatusCode)
		for _, h := range []string{"X-RateLimit-Limit", "X-RateLimit-Remaining", "X-RateLimit-Reset", "Retry-After"} {
			assert.Empty(t, resp.Header.Get(h), "%s must not be sent (status %d)", h, want)
		}
	}
}
