package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v3"

	"github.com/noirrs/fortis-one-backend/internal/core/server"
	"github.com/noirrs/fortis-one-backend/internal/modules/dashboard"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
)

type fakeCalendarSvc struct{}

func (fakeCalendarSvc) Calendar(_ context.Context, from, to string) (*dashboard.CalendarResult, error) {
	if from == "" || to == "" {
		return nil, errs.ErrInvalidInput
	}
	return &dashboard.CalendarResult{Items: nil, Kinds: []string{"mission", "training", "study"}}, nil
}

var _ CalendarSvc = fakeCalendarSvc{}

type fakeAlertSvc struct{}

func (fakeAlertSvc) Build(_ context.Context) ([]dashboard.Alert, error) {
	due := "2026-06-01"
	return []dashboard.Alert{{ID: "mission-overdue:x", Severity: "HIGH", Module: "logistics", Title: "Overdue: rent", Action: "Complete", DueDate: &due}}, nil
}

var _ AlertSvc = fakeAlertSvc{}

func buildApp() *fiber.App {
	h := &Handler{Calendar: fakeCalendarSvc{}, Alerts: fakeAlertSvc{}}
	app := fiber.New(fiber.Config{ErrorHandler: server.DefaultErrorHandler})
	noAuth := func(c fiber.Ctx) error { return c.Next() }
	RegisterRoutes(app.Group("/api/v1"), h, noAuth, 100000)
	return app
}

func do(t *testing.T, app *fiber.App, method, path string) *http.Response {
	t.Helper()
	resp, err := app.Test(httptest.NewRequest(method, path, nil))
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	return resp
}

func TestGetCalendar_Returns200WithKinds(t *testing.T) {
	app := buildApp()
	resp := do(t, app, http.MethodGet, "/api/v1/calendar?from=2026-06-01&to=2026-06-30")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status: got %d want 200", resp.StatusCode)
	}
	var body struct {
		Items []any    `json:"items"`
		Kinds []string `json:"kinds"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&body)
	if len(body.Kinds) != 3 {
		t.Fatalf("kinds coverage missing from response, got %v", body.Kinds)
	}
}

func TestGetCalendar_MissingRange_Returns400(t *testing.T) {
	app := buildApp()
	resp := do(t, app, http.MethodGet, "/api/v1/calendar")
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status: got %d want 400", resp.StatusCode)
	}
}

func TestGetAlerts_Returns200WithItems(t *testing.T) {
	app := buildApp()
	resp := do(t, app, http.MethodGet, "/api/v1/alerts")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status: got %d want 200", resp.StatusCode)
	}
	var body struct {
		Items []struct {
			Severity string  `json:"severity"`
			DueDate  *string `json:"dueDate"`
		} `json:"items"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&body)
	if len(body.Items) != 1 || body.Items[0].Severity != "HIGH" {
		t.Fatalf("alerts body wrong: %+v", body.Items)
	}
}

func TestCalendar_WrongMethod_Returns404(t *testing.T) {
	app := buildApp()
	resp := do(t, app, http.MethodPost, "/api/v1/calendar")
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("wrong method should 404, got %d", resp.StatusCode)
	}
	if resp.Header.Get("Allow") != "" {
		t.Errorf("Allow header must be stripped, got %q", resp.Header.Get("Allow"))
	}
}
