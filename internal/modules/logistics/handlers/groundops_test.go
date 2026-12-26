package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/core/server"
	"github.com/noirrs/fortis-one-backend/internal/modules/logistics"
	"github.com/noirrs/fortis-one-backend/internal/modules/logistics/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/recurrence"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
)

// fakeService is an in-memory implementation of GroundOpsService for handler
// unit tests. No Docker, no Mongo — just enough behavior to exercise the
// handler logic (input validation, error mapping, JSON shapes).
type fakeService struct {
	templates map[uuid.UUID]*models.GroundOpsTemplate
	missions  map[uuid.UUID]*models.GroundOpsMission
}

func newFakeService() *fakeService {
	return &fakeService{
		templates: map[uuid.UUID]*models.GroundOpsTemplate{},
		missions:  map[uuid.UUID]*models.GroundOpsMission{},
	}
}

func (f *fakeService) CreateTemplate(_ context.Context, t *models.GroundOpsTemplate) error {
	if err := t.Recurrence.Validate(); err != nil {
		return errs.ErrInvalidInput
	}
	if !models.ValidCategory(t.Category) {
		return errs.ErrInvalidInput
	}
	t.BeforeCreate()
	f.templates[t.UUID] = t
	return nil
}

func (f *fakeService) ListTemplates(_ context.Context, activeOnly bool) ([]*models.GroundOpsTemplate, error) {
	var out []*models.GroundOpsTemplate
	for _, t := range f.templates {
		if activeOnly && !t.Active {
			continue
		}
		out = append(out, t)
	}
	return out, nil
}

func (f *fakeService) GetTemplate(_ context.Context, id uuid.UUID) (*models.GroundOpsTemplate, error) {
	t, ok := f.templates[id]
	if !ok {
		return nil, errs.ErrNotFound
	}
	return t, nil
}

func (f *fakeService) UpdateTemplate(_ context.Context, id uuid.UUID, req logistics.UpdateTemplateReq) (*models.GroundOpsTemplate, error) {
	t, ok := f.templates[id]
	if !ok {
		return nil, errs.ErrNotFound
	}
	if req.Category != nil {
		if !models.ValidCategory(*req.Category) {
			return nil, errs.ErrInvalidInput
		}
		t.Category = *req.Category
	}
	if req.Title != nil {
		t.Title = *req.Title
	}
	if req.Notes != nil {
		t.Notes = *req.Notes
	}
	if req.Priority != nil {
		t.Priority = *req.Priority
	}
	if req.Recurrence != nil {
		if err := req.Recurrence.Validate(); err != nil {
			return nil, errs.ErrInvalidInput
		}
		t.Recurrence = *req.Recurrence
	}
	if req.Active != nil {
		t.Active = *req.Active
	}
	return t, nil
}

func (f *fakeService) DeleteTemplate(_ context.Context, id uuid.UUID) error {
	if _, ok := f.templates[id]; !ok {
		return errs.ErrNotFound
	}
	delete(f.templates, id)
	return nil
}

func (f *fakeService) CreateMission(_ context.Context, m *models.GroundOpsMission) error {
	if !models.ValidCategory(m.Category) {
		return errs.ErrInvalidInput
	}
	if m.Status == "" {
		m.Status = domain.StatusPending
	}
	if !m.Status.Valid() {
		return errs.ErrInvalidInput
	}
	m.BeforeCreate()
	f.missions[m.UUID] = m
	return nil
}

func (f *fakeService) ListMissions(_ context.Context, q logistics.MissionQuery) ([]*models.GroundOpsMission, error) {
	var out []*models.GroundOpsMission
	for _, m := range f.missions {
		if q.Category != "" && m.Category != q.Category {
			continue
		}
		if q.Status != "" && m.Status != q.Status {
			continue
		}
		if q.From != "" && m.Date < q.From {
			continue
		}
		if q.To != "" && m.Date > q.To {
			continue
		}
		out = append(out, m)
	}
	return out, nil
}

func (f *fakeService) GetMission(_ context.Context, id uuid.UUID) (*models.GroundOpsMission, error) {
	m, ok := f.missions[id]
	if !ok {
		return nil, errs.ErrNotFound
	}
	return m, nil
}

func (f *fakeService) PatchMission(_ context.Context, id uuid.UUID, req logistics.PatchMissionReq) (*models.GroundOpsMission, error) {
	m, ok := f.missions[id]
	if !ok {
		return nil, errs.ErrNotFound
	}
	if req.Category != nil {
		if !models.ValidCategory(*req.Category) {
			return nil, errs.ErrInvalidInput
		}
		m.Category = *req.Category
	}
	if req.Title != nil {
		m.Title = *req.Title
	}
	if req.Notes != nil {
		m.Notes = *req.Notes
	}
	if req.Time != nil {
		m.Time = req.Time
	}
	if req.Priority != nil {
		m.Priority = *req.Priority
	}
	if req.Date != nil {
		m.Date = *req.Date
	}
	m.Detached = true
	return m, nil
}

func (f *fakeService) SetMissionStatus(_ context.Context, id uuid.UUID, status domain.Status) (*models.GroundOpsMission, error) {
	if !status.Valid() {
		return nil, errs.ErrInvalidInput
	}
	m, ok := f.missions[id]
	if !ok {
		return nil, errs.ErrNotFound
	}
	m.Status = status
	return m, nil
}

func (f *fakeService) DeleteMission(_ context.Context, id uuid.UUID) error {
	m, ok := f.missions[id]
	if !ok {
		return errs.ErrNotFound
	}
	// Mirror the service rule: still-attached recurring instances and
	// prep-linked missions are refused.
	if m.TemplateID != nil && !m.Detached {
		return errs.ErrInvalidInput
	}
	if m.LinkedMilestoneID != nil {
		return errs.ErrInvalidInput
	}
	delete(f.missions, id)
	return nil
}

var _ GroundOpsService = (*fakeService)(nil)

// buildTestApp wires a standalone fiber.App with the production error handler
// (so 405->404 and error body shapes match production) and mounts the
// GroundOps handlers directly, WITHOUT RequireSession — session auth is
// exercised by the auth module's own tests; here we test handler logic only.
func buildTestApp() (*fiber.App, *fakeService) {
	fake := newFakeService()
	h := &Handler{Service: fake}

	app := fiber.New(fiber.Config{ErrorHandler: server.DefaultErrorHandler})
	g := app.Group("/api/v1/logistics/groundops")

	g.Post("/templates", h.CreateTemplate)
	g.Get("/templates", h.ListTemplates)
	g.Get("/templates/:id", h.GetTemplate)
	g.Patch("/templates/:id", h.UpdateTemplate)
	g.Delete("/templates/:id", h.DeleteTemplate)

	g.Post("/missions", h.CreateMission)
	g.Get("/missions", h.ListMissions)
	g.Get("/missions/:id", h.GetMission)
	g.Patch("/missions/:id", h.PatchMission)
	g.Patch("/missions/:id/status", h.SetMissionStatus)
	g.Delete("/missions/:id", h.DeleteMission)

	return app, fake
}

func doJSON(t *testing.T, app *fiber.App, method, path string, body any) *http.Response {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode request body: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	return resp
}

func decodeJSON(t *testing.T, resp *http.Response, out any) {
	t.Helper()
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		t.Fatalf("decode response body: %v", err)
	}
}

func validRecurrence() recurrence.Rule {
	return recurrence.Rule{
		Freq:      recurrence.FreqDaily,
		Interval:  1,
		StartDate: "2026-07-20",
	}
}

func TestCreateTemplate_BadRecurrence_Returns400(t *testing.T) {
	app, _ := buildTestApp()

	body := map[string]any{
		"title":    "Trash pickup",
		"category": "ERRAND",
		"priority": "low",
		"recurrence": map[string]any{
			"freq":     "NOT_A_FREQ",
			"interval": 1,
		},
		"active": true,
	}
	resp := doJSON(t, app, http.MethodPost, "/api/v1/logistics/groundops/templates", body)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusBadRequest)
	}
}

func TestCreateTemplate_EmptyCategory_Returns400(t *testing.T) {
	app, _ := buildTestApp()

	// Categories are open-ended; only an empty one is rejected.
	body := map[string]any{
		"title":      "Trash pickup",
		"category":   "",
		"priority":   "low",
		"recurrence": validRecurrence(),
		"active":     true,
	}
	resp := doJSON(t, app, http.MethodPost, "/api/v1/logistics/groundops/templates", body)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusBadRequest)
	}
}

func TestCreateTemplate_Valid_Returns201(t *testing.T) {
	app, fake := buildTestApp()

	body := map[string]any{
		"title":      "Trash pickup",
		"notes":      "bins to curb",
		"category":   "ERRAND",
		"priority":   "low",
		"recurrence": validRecurrence(),
		"active":     true,
	}
	resp := doJSON(t, app, http.MethodPost, "/api/v1/logistics/groundops/templates", body)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusCreated)
	}
	var got models.GroundOpsTemplate
	decodeJSON(t, resp, &got)
	if got.Title != "Trash pickup" {
		t.Errorf("title: got %q", got.Title)
	}
	if len(fake.templates) != 1 {
		t.Errorf("expected 1 template stored, got %d", len(fake.templates))
	}
}

func TestGetTemplate_Missing_Returns404(t *testing.T) {
	app, _ := buildTestApp()

	resp := doJSON(t, app, http.MethodGet, "/api/v1/logistics/groundops/templates/"+uuid.New().String(), nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusNotFound)
	}
}

func TestGetTemplate_BadID_Returns400(t *testing.T) {
	app, _ := buildTestApp()

	resp := doJSON(t, app, http.MethodGet, "/api/v1/logistics/groundops/templates/not-a-uuid", nil)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusBadRequest)
	}
}

func TestDeleteTemplate_BadID_Returns400(t *testing.T) {
	app, _ := buildTestApp()

	resp := doJSON(t, app, http.MethodDelete, "/api/v1/logistics/groundops/templates/not-a-uuid", nil)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusBadRequest)
	}
}

func TestDeleteTemplate_Missing_Returns404(t *testing.T) {
	app, _ := buildTestApp()

	resp := doJSON(t, app, http.MethodDelete, "/api/v1/logistics/groundops/templates/"+uuid.New().String(), nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusNotFound)
	}
}

func TestCreateMission_EmptyCategory_Returns400(t *testing.T) {
	app, _ := buildTestApp()

	// Categories are open-ended; only an empty one is rejected.
	body := map[string]any{
		"title":    "Pack boxes",
		"category": "",
		"priority": "medium",
		"date":     "2026-07-25",
	}
	resp := doJSON(t, app, http.MethodPost, "/api/v1/logistics/groundops/missions", body)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusBadRequest)
	}
}

func TestCreateMission_BadStatus_Returns400(t *testing.T) {
	app, fake := buildTestApp()

	body := map[string]any{
		"title":    "Pack boxes",
		"category": "ERRAND",
		"priority": "medium",
		"date":     "2026-07-25",
		"status":   "garbage",
	}
	resp := doJSON(t, app, http.MethodPost, "/api/v1/logistics/groundops/missions", body)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusBadRequest)
	}
	if len(fake.missions) != 0 {
		t.Errorf("bad status must not persist a mission, got %d stored", len(fake.missions))
	}
}

func TestGetMission_Missing_Returns404(t *testing.T) {
	app, _ := buildTestApp()

	resp := doJSON(t, app, http.MethodGet, "/api/v1/logistics/groundops/missions/"+uuid.New().String(), nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusNotFound)
	}
}

func TestGetMission_BadID_Returns400(t *testing.T) {
	app, _ := buildTestApp()

	resp := doJSON(t, app, http.MethodGet, "/api/v1/logistics/groundops/missions/not-a-uuid", nil)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusBadRequest)
	}
}

func TestSetMissionStatus_HappyPath_Returns200WithUpdatedBody(t *testing.T) {
	app, fake := buildTestApp()

	m := &models.GroundOpsMission{Title: "Ride to airport", Category: "ARRIVAL"}
	m.BeforeCreate()
	m.Date = "2026-07-25"
	m.Status = domain.StatusPending
	fake.missions[m.UUID] = m

	resp := doJSON(t, app, http.MethodPatch, "/api/v1/logistics/groundops/missions/"+m.UUID.String()+"/status",
		map[string]any{"status": "done"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusOK)
	}
	var got models.GroundOpsMission
	decodeJSON(t, resp, &got)
	if got.Status != domain.StatusDone {
		t.Errorf("status: got %q want %q", got.Status, domain.StatusDone)
	}
	if fake.missions[m.UUID].Status != domain.StatusDone {
		t.Errorf("fake store not updated: got %q", fake.missions[m.UUID].Status)
	}
}

func TestSetMissionStatus_BadID_Returns400(t *testing.T) {
	app, _ := buildTestApp()

	resp := doJSON(t, app, http.MethodPatch, "/api/v1/logistics/groundops/missions/not-a-uuid/status",
		map[string]any{"status": "done"})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusBadRequest)
	}
}

func TestSetMissionStatus_InvalidStatus_Returns400(t *testing.T) {
	app, fake := buildTestApp()

	m := &models.GroundOpsMission{Title: "Ride to airport", Category: "ARRIVAL"}
	m.BeforeCreate()
	m.Date = "2026-07-25"
	m.Status = domain.StatusPending
	fake.missions[m.UUID] = m

	resp := doJSON(t, app, http.MethodPatch, "/api/v1/logistics/groundops/missions/"+m.UUID.String()+"/status",
		map[string]any{"status": "not-a-status"})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusBadRequest)
	}
}

func TestPatchMission_EmptyBody_Returns400(t *testing.T) {
	app, fake := buildTestApp()

	m := &models.GroundOpsMission{Title: "Ride to airport", Category: "ARRIVAL"}
	m.BeforeCreate()
	m.Date = "2026-07-25"
	m.Status = domain.StatusPending
	fake.missions[m.UUID] = m

	resp := doJSON(t, app, http.MethodPatch, "/api/v1/logistics/groundops/missions/"+m.UUID.String(), map[string]any{})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusBadRequest)
	}
	// must not have detached the mission via the service
	if fake.missions[m.UUID].Detached {
		t.Errorf("empty patch must not reach the service / detach the mission")
	}
}

func TestPatchMission_ValidField_Returns200(t *testing.T) {
	app, fake := buildTestApp()

	m := &models.GroundOpsMission{Title: "Ride to airport", Category: "ARRIVAL"}
	m.BeforeCreate()
	m.Date = "2026-07-25"
	m.Status = domain.StatusPending
	fake.missions[m.UUID] = m

	resp := doJSON(t, app, http.MethodPatch, "/api/v1/logistics/groundops/missions/"+m.UUID.String(),
		map[string]any{"title": "Ride to the airport (updated)"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusOK)
	}
	var got models.GroundOpsMission
	decodeJSON(t, resp, &got)
	if got.Title != "Ride to the airport (updated)" {
		t.Errorf("title: got %q", got.Title)
	}
}

func TestPatchMission_BadID_Returns400(t *testing.T) {
	app, _ := buildTestApp()

	resp := doJSON(t, app, http.MethodPatch, "/api/v1/logistics/groundops/missions/not-a-uuid",
		map[string]any{"title": "x"})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusBadRequest)
	}
}

func TestListTemplates_ReturnsItemsWrapper(t *testing.T) {
	app, fake := buildTestApp()

	tmpl := &models.GroundOpsTemplate{Title: "t1", Category: "ADMIN"}
	tmpl.BeforeCreate()
	tmpl.Active = true
	fake.templates[tmpl.UUID] = tmpl

	resp := doJSON(t, app, http.MethodGet, "/api/v1/logistics/groundops/templates?active=true", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusOK)
	}
	var got struct {
		Items []models.GroundOpsTemplate `json:"items"`
	}
	decodeJSON(t, resp, &got)
	if len(got.Items) != 1 {
		t.Fatalf("items: got %d want 1", len(got.Items))
	}
}

func TestListMissions_ReturnsItemsWrapper(t *testing.T) {
	app, fake := buildTestApp()

	m := &models.GroundOpsMission{Title: "m1", Category: "ERRAND"}
	m.BeforeCreate()
	m.Date = "2026-07-25"
	m.Status = domain.StatusPending
	fake.missions[m.UUID] = m

	resp := doJSON(t, app, http.MethodGet, "/api/v1/logistics/groundops/missions?from=2026-07-01&to=2026-07-31", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusOK)
	}
	var got struct {
		Items []models.GroundOpsMission `json:"items"`
	}
	decodeJSON(t, resp, &got)
	if len(got.Items) != 1 {
		t.Fatalf("items: got %d want 1", len(got.Items))
	}
}

// MethodNotAllowed on a real route must 404, not 405 — matches app-wide policy.
func TestWrongMethod_Returns404NotAllowed(t *testing.T) {
	app, _ := buildTestApp()

	resp := doJSON(t, app, http.MethodPut, "/api/v1/logistics/groundops/templates/"+uuid.New().String(), nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusNotFound)
	}
	if resp.Header.Get("Allow") != "" {
		t.Errorf("Allow header must be stripped, got %q", resp.Header.Get("Allow"))
	}
}

func TestDeleteMission_OneTime_Returns204AndRemoves(t *testing.T) {
	app, fake := buildTestApp()

	m := &models.GroundOpsMission{Title: "Renew passport", Category: "ADMIN"}
	m.BeforeCreate() // TemplateID stays nil → one-time
	m.Date = "2026-07-25"
	m.Status = domain.StatusPending
	fake.missions[m.UUID] = m

	resp := doJSON(t, app, http.MethodDelete, "/api/v1/logistics/groundops/missions/"+m.UUID.String(), nil)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusNoContent)
	}
	if _, ok := fake.missions[m.UUID]; ok {
		t.Errorf("mission must be removed from the store")
	}
}

func TestDeleteMission_RecurringInstance_Returns400(t *testing.T) {
	app, fake := buildTestApp()

	tmplID := uuid.New()
	m := &models.GroundOpsMission{Title: "Laundry", Category: "STANDING"}
	m.BeforeCreate()
	m.TemplateID = &tmplID // materialized from a template, not detached
	m.Date = "2026-07-25"
	m.Status = domain.StatusPending
	fake.missions[m.UUID] = m

	resp := doJSON(t, app, http.MethodDelete, "/api/v1/logistics/groundops/missions/"+m.UUID.String(), nil)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status: got %d want %d (recurring instance should be skipped, not deleted)", resp.StatusCode, http.StatusBadRequest)
	}
	if _, ok := fake.missions[m.UUID]; !ok {
		t.Errorf("recurring mission must NOT be removed")
	}
}

func TestDeleteMission_PrepLinked_Returns400(t *testing.T) {
	app, fake := buildTestApp()

	parent := uuid.New()
	m := &models.GroundOpsMission{Title: "Find housing", Category: "ADMIN"}
	m.BeforeCreate() // one-time (TemplateID nil) but prep-linked
	m.LinkedMilestoneID = &parent
	m.Date = "2026-07-25"
	m.Status = domain.StatusPending
	fake.missions[m.UUID] = m

	resp := doJSON(t, app, http.MethodDelete, "/api/v1/logistics/groundops/missions/"+m.UUID.String(), nil)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status: got %d want %d (prep-linked mission should be refused)", resp.StatusCode, http.StatusBadRequest)
	}
	if _, ok := fake.missions[m.UUID]; !ok {
		t.Errorf("prep-linked mission must NOT be removed")
	}
}

func TestDeleteMission_Missing_Returns404(t *testing.T) {
	app, _ := buildTestApp()

	resp := doJSON(t, app, http.MethodDelete, "/api/v1/logistics/groundops/missions/"+uuid.New().String(), nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusNotFound)
	}
}

func TestDeleteMission_BadID_Returns400(t *testing.T) {
	app, _ := buildTestApp()

	resp := doJSON(t, app, http.MethodDelete, "/api/v1/logistics/groundops/missions/not-a-uuid", nil)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusBadRequest)
	}
}
