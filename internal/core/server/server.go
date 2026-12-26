package server

import (
	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/cors"
	"github.com/noirrs/fortis-one-backend/internal/core/config"
)

type Server struct {
	app *fiber.App
}

// New builds the Fiber app. corsOrigins allows cross-origin requests with credentials from the
// listed origins (e.g. a frontend dev server on a different port) — see config.CORSConfig. Empty
// or nil disables CORS entirely, which is the expected production posture behind a same-origin
// proxy or when frontend and API share an origin.
func New(cfg config.ServerConfig, corsOrigins []string) *Server {
	app := fiber.New(fiber.Config{
		// CF-Connecting-IP is the authoritative source for client IPs behind Cloudflare.
		ProxyHeader:  "CF-Connecting-IP",
		ReadTimeout:  cfg.ReadTimeout,
		WriteTimeout: cfg.WriteTimeout,
		ErrorHandler: DefaultErrorHandler,
	})

	if len(corsOrigins) > 0 {
		app.Use(cors.New(cors.Config{
			AllowOrigins:     corsOrigins,
			AllowCredentials: true, // required so the browser attaches/reads FORTIS_SESSION cross-origin
			AllowMethods:     []string{"GET", "POST", "PATCH", "DELETE", "OPTIONS"},
			AllowHeaders:     []string{"Content-Type"},
		}))
	}

	return &Server{app: app}
}

func (s *Server) App() *fiber.App {
	return s.app
}

func (s *Server) Listen(addr string) error {
	return s.app.Listen(addr)
}

// DefaultErrorHandler is the app-wide Fiber error handler. Exported so tests can
// register routes through the exact same handler production uses rather than a
// second, potentially-diverging copy.
func DefaultErrorHandler(c fiber.Ctx, err error) error {
	code := fiber.StatusInternalServerError
	var e *fiber.Error
	if ferr, ok := err.(*fiber.Error); ok {
		e = ferr
		code = e.Code
	}

	// Fiber generates a 405 (with an Allow header listing valid methods) when a
	// path matches a registered route but the method doesn't — before any
	// route-specific middleware, including RequireSession, ever runs. That
	// confirms the route exists and reveals its allowed methods to a caller who
	// hasn't proven anything, the exact leak the ghost() pattern exists to
	// prevent elsewhere. Normalize it to be indistinguishable from a genuinely
	// unknown route.
	if code == fiber.StatusMethodNotAllowed {
		c.Response().Header.Del("Allow")
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Not Found"})
	}

	return c.Status(code).JSON(fiber.Map{"error": err.Error()})
}
