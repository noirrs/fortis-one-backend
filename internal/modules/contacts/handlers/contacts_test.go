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
	"github.com/noirrs/fortis-one-backend/internal/modules/contacts"
	"github.com/noirrs/fortis-one-backend/internal/modules/contacts/models"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
)

// ── fakeService ──────────────────────────────────────────────────────────────

// fakeService implements ContactService with configurable return
// values/errors, so handler tests exercise real Fiber request/response
// plumbing without a database.
type fakeService struct {
	created     *models.Contact
	createErr   error
	got         *models.Contact
	getErr      error
	updated     *models.Contact
	updateErr   error
	deleteErr   error
	listItems   []*models.Contact
	listErr     error
	activity    *models.ContactActivity
	activityErr error
	actItems    []*models.ContactActivity
	actListErr  error
}

func (f *fakeService) Create(_ context.Context, _ contacts.CreateContactReq) (*models.Contact, error) {
	if f.createErr != nil {
		return nil, f.createErr
	}
	return f.created, nil
}

func (f *fakeService) Get(_ context.Context, _ uuid.UUID) (*models.Contact, error) {
	if f.getErr != nil {
		return nil, f.getErr
	}
	return f.got, nil
}

func (f *fakeService) Update(_ context.Context, _ uuid.UUID, _ contacts.UpdateContactReq) (*models.Contact, error) {
	if f.updateErr != nil {
		return nil, f.updateErr
	}
	return f.updated, nil
}

func (f *fakeService) Delete(_ context.Context, _ uuid.UUID) error {
	return f.deleteErr
}

func (f *fakeService) List(_ context.Context, _ contacts.ContactFilter, _, _ int) ([]*models.Contact, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}
	return f.listItems, nil
}

func (f *fakeService) AddActivity(_ context.Context, _ uuid.UUID, _ contacts.AddActivityReq) (*models.ContactActivity, error) {
	if f.activityErr != nil {
		return nil, f.activityErr
	}
	return f.activity, nil
}

func (f *fakeService) ListActivities(_ context.Context, _ uuid.UUID, _, _ int) ([]*models.ContactActivity, error) {
	if f.actListErr != nil {
		return nil, f.actListErr
	}
	return f.actItems, nil
}

var _ ContactService = (*fakeService)(nil)

// ── app builder ──────────────────────────────────────────────────────────────

// buildTestApp mounts the contacts handlers directly, WITHOUT
// authmw.RequireSession — this is a unit test of the handler/router/error
// mapping logic, not of session auth (that's already covered in the auth
// module's own tests). It reuses server.DefaultErrorHandler so a wrong
// method on a real route 404s the same way production does.
func buildTestApp(t *testing.T, svc ContactService) *fiber.App {
	t.Helper()

	h := &Handler{Service: svc, Logger: nil}

	app := fiber.New(fiber.Config{ErrorHandler: server.DefaultErrorHandler})
	r := app.Group("/api/v1/contacts")
	r.Get("/", h.List)
	r.Post("/", h.Create)
	r.Get("/:id", h.Get)
	r.Patch("/:id", h.Update)
	r.Delete("/:id", h.Delete)
	r.Post("/:id/activity", h.AddActivity)
	r.Get("/:id/activity", h.ListActivities)

	return app
}

// ── tests ────────────────────────────────────────────────────────────────────

func TestList_WrapsItems(t *testing.T) {
	items := []*models.Contact{
		{Name: "Alice"},
		{Name: "Bob"},
	}
	svc := &fakeService{listItems: items}
	app := buildTestApp(t, svc)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/contacts", nil)

	resp, err := app.Test(req, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	var got struct {
		Items []map[string]any `json:"items"`
	}
	require.NoError(t, json.Unmarshal(body, &got), "response body must be a JSON object with an items key, not a bare array")
	require.Len(t, got.Items, 2, "items must contain exactly the contacts returned by the service")
	assert.Equal(t, "Alice", got.Items[0]["name"])
	assert.Equal(t, "Bob", got.Items[1]["name"])
}

func TestCreate_MalformedJSON_Returns400(t *testing.T) {
	svc := &fakeService{}
	app := buildTestApp(t, svc)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/contacts", bytes.NewReader([]byte("{not json")))
	req.Header.Set("Content-Type", "application/json")

	resp, err := app.Test(req, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestCreate_InvalidInput_Returns400(t *testing.T) {
	svc := &fakeService{createErr: errs.ErrInvalidInput}
	app := buildTestApp(t, svc)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/contacts", bytes.NewReader([]byte("{}")))
	req.Header.Set("Content-Type", "application/json")

	resp, err := app.Test(req, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestCreate_HappyPath_Returns201(t *testing.T) {
	created := &models.Contact{Name: "Alice", Category: models.CategoryMentor}
	svc := &fakeService{created: created}
	app := buildTestApp(t, svc)

	body := `{"name":"Alice","category":"mentor","relatedModule":"career","status":"active"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/contacts", bytes.NewReader([]byte(body)))
	req.Header.Set("Content-Type", "application/json")

	resp, err := app.Test(req, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)
	assert.Equal(t, http.StatusCreated, resp.StatusCode)

	respBody, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	var got map[string]any
	require.NoError(t, json.Unmarshal(respBody, &got))
	assert.Equal(t, "Alice", got["name"])
	assert.Equal(t, "mentor", got["category"])
}

func TestGet_BadID_Returns400(t *testing.T) {
	svc := &fakeService{}
	app := buildTestApp(t, svc)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/contacts/not-a-uuid", nil)

	resp, err := app.Test(req, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestGet_NotFound_Returns404(t *testing.T) {
	svc := &fakeService{getErr: errs.ErrNotFound}
	app := buildTestApp(t, svc)

	id := uuid.New()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/contacts/"+id.String(), nil)

	resp, err := app.Test(req, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
}

func TestGet_HappyPath_Returns200(t *testing.T) {
	c := &models.Contact{Name: "Carol", Email: "carol@example.com"}
	svc := &fakeService{got: c}
	app := buildTestApp(t, svc)

	id := uuid.New()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/contacts/"+id.String(), nil)

	resp, err := app.Test(req, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	var got map[string]any
	require.NoError(t, json.Unmarshal(body, &got))
	assert.Equal(t, "Carol", got["name"])
	assert.Equal(t, "carol@example.com", got["email"])
}

func TestUpdate_MalformedJSON_Returns400(t *testing.T) {
	svc := &fakeService{}
	app := buildTestApp(t, svc)

	id := uuid.New()
	req := httptest.NewRequest(http.MethodPatch, "/api/v1/contacts/"+id.String(), bytes.NewReader([]byte("{not json")))
	req.Header.Set("Content-Type", "application/json")

	resp, err := app.Test(req, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestUpdate_BadID_Returns400(t *testing.T) {
	svc := &fakeService{}
	app := buildTestApp(t, svc)

	req := httptest.NewRequest(http.MethodPatch, "/api/v1/contacts/not-a-uuid", bytes.NewReader([]byte("{}")))
	req.Header.Set("Content-Type", "application/json")

	resp, err := app.Test(req, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestUpdate_NotFound_Returns404(t *testing.T) {
	svc := &fakeService{updateErr: errs.ErrNotFound}
	app := buildTestApp(t, svc)

	id := uuid.New()
	req := httptest.NewRequest(http.MethodPatch, "/api/v1/contacts/"+id.String(), bytes.NewReader([]byte("{}")))
	req.Header.Set("Content-Type", "application/json")

	resp, err := app.Test(req, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
}

func TestDelete_Returns204(t *testing.T) {
	svc := &fakeService{}
	app := buildTestApp(t, svc)

	id := uuid.New()
	req := httptest.NewRequest(http.MethodDelete, "/api/v1/contacts/"+id.String(), nil)

	resp, err := app.Test(req, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)
	assert.Equal(t, http.StatusNoContent, resp.StatusCode)

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.Empty(t, body, "204 response must have no body")
}

func TestDelete_BadID_Returns400(t *testing.T) {
	svc := &fakeService{}
	app := buildTestApp(t, svc)

	req := httptest.NewRequest(http.MethodDelete, "/api/v1/contacts/not-a-uuid", nil)

	resp, err := app.Test(req, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestDelete_NotFound_Returns404(t *testing.T) {
	svc := &fakeService{deleteErr: errs.ErrNotFound}
	app := buildTestApp(t, svc)

	id := uuid.New()
	req := httptest.NewRequest(http.MethodDelete, "/api/v1/contacts/"+id.String(), nil)

	resp, err := app.Test(req, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
}

func TestAddActivity_HappyPath_Returns201(t *testing.T) {
	a := &models.ContactActivity{Type: models.ActivityCall, Note: "left voicemail", Date: "2026-07-20"}
	svc := &fakeService{activity: a}
	app := buildTestApp(t, svc)

	id := uuid.New()
	body := `{"type":"call","note":"left voicemail","date":"2026-07-20"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/contacts/"+id.String()+"/activity", bytes.NewReader([]byte(body)))
	req.Header.Set("Content-Type", "application/json")

	resp, err := app.Test(req, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)
	assert.Equal(t, http.StatusCreated, resp.StatusCode)

	respBody, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	var got map[string]any
	require.NoError(t, json.Unmarshal(respBody, &got))
	assert.Equal(t, "call", got["type"])
	assert.Equal(t, "left voicemail", got["note"])
	assert.Equal(t, "2026-07-20", got["date"])
}

func TestAddActivity_BadID_Returns400(t *testing.T) {
	svc := &fakeService{}
	app := buildTestApp(t, svc)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/contacts/not-a-uuid/activity", bytes.NewReader([]byte("{}")))
	req.Header.Set("Content-Type", "application/json")

	resp, err := app.Test(req, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestAddActivity_MalformedJSON_Returns400(t *testing.T) {
	svc := &fakeService{}
	app := buildTestApp(t, svc)

	id := uuid.New()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/contacts/"+id.String()+"/activity", bytes.NewReader([]byte("{not json")))
	req.Header.Set("Content-Type", "application/json")

	resp, err := app.Test(req, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestAddActivity_NotFound_Returns404(t *testing.T) {
	svc := &fakeService{activityErr: errs.ErrNotFound}
	app := buildTestApp(t, svc)

	id := uuid.New()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/contacts/"+id.String()+"/activity", bytes.NewReader([]byte("{}")))
	req.Header.Set("Content-Type", "application/json")

	resp, err := app.Test(req, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
}

func TestListActivities_WrapsItems(t *testing.T) {
	items := []*models.ContactActivity{
		{Type: models.ActivityEmail, Date: "2026-07-01"},
		{Type: models.ActivityCall, Date: "2026-07-02"},
	}
	svc := &fakeService{actItems: items}
	app := buildTestApp(t, svc)

	id := uuid.New()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/contacts/"+id.String()+"/activity", nil)

	resp, err := app.Test(req, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	var got struct {
		Items []map[string]any `json:"items"`
	}
	require.NoError(t, json.Unmarshal(body, &got), "response body must be a JSON object with an items key, not a bare array")
	require.Len(t, got.Items, 2)
	assert.Equal(t, "email", got.Items[0]["type"])
	assert.Equal(t, "call", got.Items[1]["type"])
}

func TestListActivities_BadID_Returns400(t *testing.T) {
	svc := &fakeService{}
	app := buildTestApp(t, svc)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/contacts/not-a-uuid/activity", nil)

	resp, err := app.Test(req, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestListActivities_NotFound_Returns404(t *testing.T) {
	svc := &fakeService{actListErr: errs.ErrNotFound}
	app := buildTestApp(t, svc)

	id := uuid.New()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/contacts/"+id.String()+"/activity", nil)

	resp, err := app.Test(req, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
}

func TestList_InternalError_Returns500(t *testing.T) {
	svc := &fakeService{listErr: errs.ErrDatabase}
	app := buildTestApp(t, svc)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/contacts", nil)

	resp, err := app.Test(req, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)
	assert.Equal(t, http.StatusInternalServerError, resp.StatusCode)
}

func TestWrongMethod_Returns404NotDefault405(t *testing.T) {
	svc := &fakeService{}
	app := buildTestApp(t, svc)

	// / is only registered for GET and POST; PUT should hit Fiber's
	// router-level 405 path, which server.DefaultErrorHandler normalizes to
	// a bare 404 (no Allow header) instead of leaking the route's existence
	// and allowed methods.
	req := httptest.NewRequest(http.MethodPut, "/api/v1/contacts", nil)

	resp, err := app.Test(req, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	assert.Empty(t, resp.Header.Get("Allow"), "Allow header must be stripped")
}
