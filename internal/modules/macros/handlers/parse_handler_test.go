package handlers_test

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/core/server"
	"github.com/noirrs/fortis-one-backend/internal/modules/macros"
	mh "github.com/noirrs/fortis-one-backend/internal/modules/macros/handlers"
)

type fakeParse struct {
	res *macros.ParseResult
	err error
}

func (f fakeParse) Parse(context.Context, string) (*macros.ParseResult, error) {
	return f.res, f.err
}

func buildMacroApp(parser mh.ParseSvc) *fiber.App {
	app := fiber.New(fiber.Config{ErrorHandler: server.DefaultErrorHandler})
	sid := uuid.New() // stable per app, so the per-session limiter key repeats
	fakeRequireSession := func(c fiber.Ctx) error {
		c.Locals("session_id", sid)
		return c.Next()
	}
	h := &mh.Handler{Parser: parser}
	mh.RegisterRoutes(app.Group("/api/v1/macros"), h, fakeRequireSession, 100000)
	return app
}

func post(t *testing.T, app *fiber.App, body string) *http.Response {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/macros/parse", bytes.NewReader([]byte(body)))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("Test: %v", err)
	}
	return resp
}

func TestParseHandler_503WhenUnconfigured(t *testing.T) {
	app := buildMacroApp(nil) // Parser nil
	resp := post(t, app, `{"text":"200g chicken"}`)
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("unconfigured = %d, want 503", resp.StatusCode)
	}
}

func TestParseHandler_422OnEmptyAndOversized(t *testing.T) {
	app := buildMacroApp(fakeParse{res: &macros.ParseResult{}})
	if r := post(t, app, `{"text":"   "}`); r.StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("empty text = %d, want 422", r.StatusCode)
	}
	big := `{"text":"` + strings.Repeat("a", macros.MaxParseTextLen+1) + `"}`
	if r := post(t, app, big); r.StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("oversized text = %d, want 422", r.StatusCode)
	}
}

func TestParseHandler_HappyPath(t *testing.T) {
	app := buildMacroApp(fakeParse{res: &macros.ParseResult{Ops: map[string]macros.Op{"calories": {Op: "add", Value: 330}}}})
	resp := post(t, app, `{"text":"200g chicken"}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("happy path = %d, want 200", resp.StatusCode)
	}
}

func TestParseHandler_429OnLimiterTrip(t *testing.T) {
	app := buildMacroApp(fakeParse{res: &macros.ParseResult{}})
	// Limiter is 10/min keyed by the (stable) session id; the 11th call trips it.
	var got429 bool
	for i := 0; i < 15; i++ {
		if post(t, app, `{"text":"x"}`).StatusCode == http.StatusTooManyRequests {
			got429 = true
			break
		}
	}
	if !got429 {
		t.Error("expected a 429 within 15 calls")
	}
}
