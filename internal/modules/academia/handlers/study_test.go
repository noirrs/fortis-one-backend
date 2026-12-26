package handlers

import (
	"context"
	"net/http"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/core/server"
	"github.com/noirrs/fortis-one-backend/internal/modules/academia"
	"github.com/noirrs/fortis-one-backend/internal/modules/academia/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
)

type fakeStudySvc struct {
	blocks   map[uuid.UUID]*models.StudyBlock
	sessions map[uuid.UUID]*models.StudySession
}

func newFakeStudySvc() *fakeStudySvc {
	return &fakeStudySvc{blocks: map[uuid.UUID]*models.StudyBlock{}, sessions: map[uuid.UUID]*models.StudySession{}}
}

func (f *fakeStudySvc) CreateBlock(_ context.Context, b *models.StudyBlock) error {
	if err := b.Validate(); err != nil {
		return err
	}
	b.BeforeCreate()
	f.blocks[b.UUID] = b
	return nil
}
func (f *fakeStudySvc) GetBlock(_ context.Context, id uuid.UUID) (*models.StudyBlock, error) {
	b, ok := f.blocks[id]
	if !ok {
		return nil, errs.ErrNotFound
	}
	return b, nil
}
func (f *fakeStudySvc) ListBlocks(_ context.Context, _ bool, _ academia.StudyBlockQuery) ([]*models.StudyBlock, error) {
	var out []*models.StudyBlock
	for _, b := range f.blocks {
		out = append(out, b)
	}
	return out, nil
}
func (f *fakeStudySvc) UpdateBlock(_ context.Context, id uuid.UUID, _ academia.UpdateStudyBlockReq) (*models.StudyBlock, error) {
	b, ok := f.blocks[id]
	if !ok {
		return nil, errs.ErrNotFound
	}
	return b, nil
}
func (f *fakeStudySvc) DeleteBlock(_ context.Context, id uuid.UUID) error {
	if _, ok := f.blocks[id]; !ok {
		return errs.ErrNotFound
	}
	delete(f.blocks, id)
	return nil
}
func (f *fakeStudySvc) ListSessions(_ context.Context, _ academia.StudySessionQuery) ([]*models.StudySession, error) {
	var out []*models.StudySession
	for _, s := range f.sessions {
		out = append(out, s)
	}
	return out, nil
}
func (f *fakeStudySvc) GetSession(_ context.Context, id uuid.UUID) (*models.StudySession, error) {
	s, ok := f.sessions[id]
	if !ok {
		return nil, errs.ErrNotFound
	}
	return s, nil
}
func (f *fakeStudySvc) LogSession(_ context.Context, id uuid.UUID, hours *float64, notes string) (*models.StudySession, error) {
	s, ok := f.sessions[id]
	if !ok {
		return nil, errs.ErrNotFound
	}
	if hours != nil && *hours < 0 {
		return nil, errs.ErrInvalidInput
	}
	s.HoursLogged, s.Notes, s.Status = hours, notes, domain.StatusDone
	return s, nil
}
func (f *fakeStudySvc) SetSessionStatus(_ context.Context, id uuid.UUID, status domain.Status) (*models.StudySession, error) {
	s, ok := f.sessions[id]
	if !ok {
		return nil, errs.ErrNotFound
	}
	if !status.Valid() {
		return nil, errs.ErrInvalidInput
	}
	s.Status = status
	return s, nil
}

var _ StudySvc = (*fakeStudySvc)(nil)

type fakeDashboardSvc struct{}

func (fakeDashboardSvc) Build(_ context.Context) (*academia.AcademiaDashboard, error) {
	return &academia.AcademiaDashboard{}, nil
}

var _ DashboardSvc = fakeDashboardSvc{}

func buildStudyApp() (*fiber.App, *fakeStudySvc) {
	fs := newFakeStudySvc()
	h := &Handler{Study: fs, Dashboard: fakeDashboardSvc{}}
	app := fiber.New(fiber.Config{ErrorHandler: server.DefaultErrorHandler})
	noAuth := func(c fiber.Ctx) error { return c.Next() }
	RegisterRoutes(app.Group("/api/v1/academia"), h, noAuth, 100000)
	return app, fs
}

func TestCreateStudyBlock_Returns201(t *testing.T) {
	app, _ := buildStudyApp()
	body := map[string]any{
		"title": "Calc", "durationMin": 60, "active": false,
		"recurrence": map[string]any{"freq": "WEEKLY", "interval": 1, "byWeekday": []string{"MON"}, "startDate": "2026-06-01"},
	}
	resp := doJSON(t, app, http.MethodPost, "/api/v1/academia/study-blocks", body)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("status: got %d want 201", resp.StatusCode)
	}
}

func TestGetStudyBlock_BadID_Returns400(t *testing.T) {
	app, _ := buildStudyApp()
	resp := doJSON(t, app, http.MethodGet, "/api/v1/academia/study-blocks/not-a-uuid", nil)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status: got %d want 400", resp.StatusCode)
	}
}

func TestGetStudyBlock_Missing_Returns404(t *testing.T) {
	app, _ := buildStudyApp()
	resp := doJSON(t, app, http.MethodGet, "/api/v1/academia/study-blocks/"+uuid.New().String(), nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status: got %d want 404", resp.StatusCode)
	}
}

func TestLogStudySession_Returns200Done(t *testing.T) {
	app, fs := buildStudyApp()
	s := &models.StudySession{Title: "s"}
	s.Date = "2026-06-01"
	s.Status = domain.StatusPending
	s.BeforeCreate()
	fs.sessions[s.UUID] = s

	hrs := 1.5
	resp := doJSON(t, app, http.MethodPatch, "/api/v1/academia/study-sessions/"+s.UUID.String()+"/log",
		map[string]any{"hoursLogged": hrs, "notes": "ok"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status: got %d want 200", resp.StatusCode)
	}
	var got models.StudySession
	decodeJSON(t, resp, &got)
	if got.Status != domain.StatusDone || got.HoursLogged == nil || *got.HoursLogged != 1.5 {
		t.Fatalf("log not applied: %+v", got)
	}
}

func TestGetDashboard_Returns200(t *testing.T) {
	app, _ := buildStudyApp()
	resp := doJSON(t, app, http.MethodGet, "/api/v1/academia/dashboard", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status: got %d want 200", resp.StatusCode)
	}
}

func TestStudyBlock_WrongMethod_Returns404(t *testing.T) {
	app, _ := buildStudyApp()
	resp := doJSON(t, app, http.MethodPut, "/api/v1/academia/study-blocks/"+uuid.New().String(), nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("wrong method should 404, got %d", resp.StatusCode)
	}
	if resp.Header.Get("Allow") != "" {
		t.Errorf("Allow header must be stripped, got %q", resp.Header.Get("Allow"))
	}
}
