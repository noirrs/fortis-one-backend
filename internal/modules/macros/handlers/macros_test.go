package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/noirrs/fortis-one-backend/internal/core/server"
	"github.com/noirrs/fortis-one-backend/internal/modules/macros"
	"github.com/noirrs/fortis-one-backend/internal/modules/macros/models"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
)

// ── fakeService ──────────────────────────────────────────────────────────────

// fakeService implements MacroService with configurable return values/errors,
// so handler tests exercise real Fiber request/response plumbing without a
// database.
type fakeService struct {
	template    *models.MacroTemplate
	templateErr error

	updateErr error

	todayInst *models.MacroInstance
	todayErr  error

	listItems []*models.MacroInstance
	listErr   error

	logInst *models.MacroInstance
	logErr  error
}

func (f *fakeService) GetTemplate(_ context.Context) (*models.MacroTemplate, error) {
	if f.templateErr != nil {
		return nil, f.templateErr
	}
	return f.template, nil
}

func (f *fakeService) UpdateTemplate(_ context.Context, _ macros.UpdateTemplateReq) (*models.MacroTemplate, error) {
	if f.updateErr != nil {
		return nil, f.updateErr
	}
	return f.template, nil
}

func (f *fakeService) GetTodayInstance(_ context.Context) (*models.MacroInstance, error) {
	if f.todayErr != nil {
		return nil, f.todayErr
	}
	return f.todayInst, nil
}

func (f *fakeService) ListInstances(_ context.Context, _, _ string, _, _ int) ([]*models.MacroInstance, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}
	return f.listItems, nil
}

func (f *fakeService) LogInstance(_ context.Context, _ uuid.UUID, _ macros.LogReq) (*models.MacroInstance, error) {
	if f.logErr != nil {
		return nil, f.logErr
	}
	return f.logInst, nil
}

var _ MacroService = (*fakeService)(nil)

// ── app builder ──────────────────────────────────────────────────────────────

// buildTestApp mounts the macros handlers directly, WITHOUT
// authmw.RequireSession — this is a unit test of the handler/router/error
// mapping logic, not of session auth (that's already covered in the auth
// module's own tests). It reuses server.DefaultErrorHandler so a wrong
// method on a real route 404s the same way production does.
func buildTestApp(t *testing.T, svc MacroService) *fiber.App {
	t.Helper()

	h := &Handler{Service: svc, Logger: nil}

	app := fiber.New(fiber.Config{ErrorHandler: server.DefaultErrorHandler})
	r := app.Group("/api/v1/macros")
	r.Get("/template", h.GetTemplate)
	r.Patch("/template", h.UpdateTemplate)
	r.Get("/instances", h.ListInstances)
	r.Get("/instances/today", h.GetToday)
	r.Patch("/instances/:id/log", h.LogInstance)

	return app
}

// ── tests ────────────────────────────────────────────────────────────────────

func TestUpdateTemplate_InvalidInput_Returns400(t *testing.T) {
	svc := &fakeService{updateErr: errs.ErrInvalidInput}
	app := buildTestApp(t, svc)

	req := httptest.NewRequest(http.MethodPatch, "/api/v1/macros/template", bytes.NewReader([]byte("{}")))
	req.Header.Set("Content-Type", "application/json")

	resp, err := app.Test(req, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestUpdateTemplate_MalformedJSON_Returns400(t *testing.T) {
	svc := &fakeService{}
	app := buildTestApp(t, svc)

	req := httptest.NewRequest(http.MethodPatch, "/api/v1/macros/template", bytes.NewReader([]byte("{not json")))
	req.Header.Set("Content-Type", "application/json")

	resp, err := app.Test(req, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestLogInstance_BadID_Returns400(t *testing.T) {
	svc := &fakeService{}
	app := buildTestApp(t, svc)

	req := httptest.NewRequest(http.MethodPatch, "/api/v1/macros/instances/not-a-uuid/log", nil)
	req.Header.Set("Content-Type", "application/json")

	resp, err := app.Test(req, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestGetToday_HappyPath_Returns200(t *testing.T) {
	inst := &models.MacroInstance{Date: "2026-07-23", TargetCalories: 2400}
	svc := &fakeService{todayInst: inst}
	app := buildTestApp(t, svc)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/macros/instances/today", nil)

	resp, err := app.Test(req, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	var got map[string]any
	require.NoError(t, json.Unmarshal(body, &got))
	assert.Equal(t, "2026-07-23", got["date"], "handler must serialize the service's instance date")
	assert.EqualValues(t, 2400, got["targetCalories"], "handler must serialize the service's instance targetCalories")
}

func TestLogInstance_NotFound_Returns404(t *testing.T) {
	svc := &fakeService{logErr: errs.ErrNotFound}
	app := buildTestApp(t, svc)

	id := uuid.New()
	req := httptest.NewRequest(http.MethodPatch, "/api/v1/macros/instances/"+id.String()+"/log", bytes.NewReader([]byte("{}")))
	req.Header.Set("Content-Type", "application/json")

	resp, err := app.Test(req, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
}

func TestWrongMethod_Returns404NotDefault405(t *testing.T) {
	svc := &fakeService{}
	app := buildTestApp(t, svc)

	// /template is only registered for GET and PATCH; POST should hit
	// Fiber's router-level 405 path, which server.DefaultErrorHandler
	// normalizes to a bare 404 (no Allow header) instead of leaking the
	// route's existence and allowed methods.
	req := httptest.NewRequest(http.MethodPost, "/api/v1/macros/template", nil)

	resp, err := app.Test(req, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	assert.Empty(t, resp.Header.Get("Allow"), "Allow header must be stripped")
}

func TestListInstances_WrapsItems(t *testing.T) {
	items := []*models.MacroInstance{
		{Date: "2026-07-01"},
		{Date: "2026-07-02"},
	}
	svc := &fakeService{listItems: items}
	app := buildTestApp(t, svc)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/macros/instances?from=2026-07-01&to=2026-07-31", nil)

	resp, err := app.Test(req, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	var got struct {
		Items []map[string]any `json:"items"`
	}
	require.NoError(t, json.Unmarshal(body, &got), "response body must be a JSON object with an items key, not a bare array")
	require.Len(t, got.Items, 2, "items must contain exactly the instances returned by the service")
	assert.Equal(t, "2026-07-01", got.Items[0]["date"])
	assert.Equal(t, "2026-07-02", got.Items[1]["date"])
}

func TestGetTemplate_InternalError_Returns500(t *testing.T) {
	svc := &fakeService{templateErr: errs.ErrDatabase}
	app := buildTestApp(t, svc)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/macros/template", nil)

	resp, err := app.Test(req, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)
	assert.Equal(t, http.StatusInternalServerError, resp.StatusCode)
}
