package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/noirrs/fortis-one-backend/internal/core/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func testServerConfig() config.ServerConfig {
	return config.ServerConfig{ReadTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second}
}

func TestNew_NoCORSOrigins_NoHeadersAdded(t *testing.T) {
	srv := New(testServerConfig(), nil)
	srv.App().Get("/ping", func(c fiber.Ctx) error { return c.SendStatus(fiber.StatusOK) })

	req := httptest.NewRequest(http.MethodGet, "/ping", nil)
	req.Header.Set("Origin", "http://localhost:3000")
	resp, err := srv.App().Test(req, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)

	assert.Empty(t, resp.Header.Get("Access-Control-Allow-Origin"), "no CORS config means no CORS headers, even with an Origin header present")
}

func TestNew_AllowedOrigin_HeadersPresent(t *testing.T) {
	srv := New(testServerConfig(), []string{"http://localhost:3000"})
	srv.App().Get("/ping", func(c fiber.Ctx) error { return c.SendStatus(fiber.StatusOK) })

	req := httptest.NewRequest(http.MethodGet, "/ping", nil)
	req.Header.Set("Origin", "http://localhost:3000")
	resp, err := srv.App().Test(req, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)

	assert.Equal(t, "http://localhost:3000", resp.Header.Get("Access-Control-Allow-Origin"))
	assert.Equal(t, "true", resp.Header.Get("Access-Control-Allow-Credentials"))
}

func TestNew_DisallowedOrigin_NoAllowHeader(t *testing.T) {
	srv := New(testServerConfig(), []string{"http://localhost:3000"})
	srv.App().Get("/ping", func(c fiber.Ctx) error { return c.SendStatus(fiber.StatusOK) })

	req := httptest.NewRequest(http.MethodGet, "/ping", nil)
	req.Header.Set("Origin", "http://evil.example.com")
	resp, err := srv.App().Test(req, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)

	assert.Empty(t, resp.Header.Get("Access-Control-Allow-Origin"), "an origin not in the allowlist must not be echoed back")
}

func TestNew_Preflight_ReturnsAllowedMethodsAndHeaders(t *testing.T) {
	srv := New(testServerConfig(), []string{"http://localhost:3000"})
	srv.App().Post("/login", func(c fiber.Ctx) error { return c.SendStatus(fiber.StatusOK) })

	req := httptest.NewRequest(http.MethodOptions, "/login", nil)
	req.Header.Set("Origin", "http://localhost:3000")
	req.Header.Set("Access-Control-Request-Method", "POST")
	req.Header.Set("Access-Control-Request-Headers", "Content-Type")
	resp, err := srv.App().Test(req, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)

	assert.Equal(t, "http://localhost:3000", resp.Header.Get("Access-Control-Allow-Origin"))
	assert.Contains(t, resp.Header.Get("Access-Control-Allow-Methods"), "POST")
	assert.Contains(t, resp.Header.Get("Access-Control-Allow-Headers"), "Content-Type")
}

// Resource modules use PATCH and DELETE (side quests, documents, courses,
// assessments, ...). The browser blocks any method not advertised in the
// preflight's Access-Control-Allow-Methods, surfacing as a "Failed to fetch"
// with no request ever reaching the server. So every write verb the API routes
// use must be allowed.
func TestNew_Preflight_AllowsWriteMethods(t *testing.T) {
	srv := New(testServerConfig(), []string{"http://localhost:3000"})

	for _, method := range []string{"PATCH", "DELETE"} {
		req := httptest.NewRequest(http.MethodOptions, "/api/v1/logistics/side-quests/x", nil)
		req.Header.Set("Origin", "http://localhost:3000")
		req.Header.Set("Access-Control-Request-Method", method)
		resp, err := srv.App().Test(req, fiber.TestConfig{Timeout: 2 * time.Second})
		require.NoError(t, err)

		assert.Contains(t, resp.Header.Get("Access-Control-Allow-Methods"), method,
			"%s must be in the CORS allow-methods or the browser blocks it", method)
	}
}
