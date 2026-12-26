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

func newApp(floor time.Duration, handlerDelay time.Duration) *fiber.App {
	app := fiber.New()
	app.Use(MinResponseTime(floor))
	app.Get("/", func(c fiber.Ctx) error {
		if handlerDelay > 0 {
			time.Sleep(handlerDelay)
		}
		return c.SendStatus(fiber.StatusOK)
	})
	return app
}

func TestMinResponseTime_EnforcesFloor(t *testing.T) {
	floor := 100 * time.Millisecond
	app := newApp(floor, 0) // handler returns instantly

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	start := time.Now()
	resp, err := app.Test(req, fiber.TestConfig{Timeout: 5 * time.Second})
	elapsed := time.Since(start)

	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.GreaterOrEqual(t, elapsed, floor, "response must not arrive before the floor")
}

func TestMinResponseTime_SlowHandlerNotPenalised(t *testing.T) {
	floor := 50 * time.Millisecond
	handlerTime := 150 * time.Millisecond
	app := newApp(floor, handlerTime)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	start := time.Now()
	resp, err := app.Test(req, fiber.TestConfig{Timeout: 5 * time.Second})
	elapsed := time.Since(start)

	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	// Should take at least the handler time, but not floor+handler time
	assert.GreaterOrEqual(t, elapsed, handlerTime)
	assert.Less(t, elapsed, handlerTime+floor, "middleware must not add the full floor on top of an already-slow handler")
}

func TestMinResponseTime_ZeroFloor_ImmediateReturn(t *testing.T) {
	app := newApp(0, 0)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	start := time.Now()
	_, err := app.Test(req, fiber.TestConfig{Timeout: 5 * time.Second})
	elapsed := time.Since(start)

	require.NoError(t, err)
	assert.Less(t, elapsed, 50*time.Millisecond, "zero floor should impose no delay")
}
