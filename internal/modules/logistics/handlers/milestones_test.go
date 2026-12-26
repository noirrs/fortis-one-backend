package handlers

import (
	"net/http"
	"testing"

	"context"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/core/server"
	"github.com/noirrs/fortis-one-backend/internal/modules/logistics"
	"github.com/noirrs/fortis-one-backend/internal/modules/logistics/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
)

// fakeMilestoneService is an in-memory MilestoneService for handler unit tests.
type fakeMilestoneService struct {
	milestones map[uuid.UUID]*models.Milestone
	prep       map[uuid.UUID][]*models.GroundOpsMission
}

func newFakeMilestoneService() *fakeMilestoneService {
	return &fakeMilestoneService{
		milestones: map[uuid.UUID]*models.Milestone{},
		prep:       map[uuid.UUID][]*models.GroundOpsMission{},
	}
}

func (f *fakeMilestoneService) CreateMilestone(_ context.Context, req logistics.CreateMilestoneReq) (*models.Milestone, error) {
	m := &models.Milestone{Category: req.Category, Notes: req.Notes}
	m.Title = req.Title
	m.Date = req.Date
	m.Time = req.Time
	if err := m.Validate(); err != nil {
		return nil, err
	}
	m.BeforeCreate()
	f.milestones[m.UUID] = m
	return m, nil
}

func (f *fakeMilestoneService) GetMilestone(_ context.Context, id uuid.UUID) (*models.Milestone, error) {
	m, ok := f.milestones[id]
	if !ok {
		return nil, errs.ErrNotFound
	}
	return m, nil
}

func (f *fakeMilestoneService) ListMilestones(_ context.Context, q logistics.MilestoneQuery) ([]*models.Milestone, error) {
	var out []*models.Milestone
	for _, m := range f.milestones {
		if q.Category != "" && m.Category != q.Category {
			continue
		}
		out = append(out, m)
	}
	return out, nil
}

func (f *fakeMilestoneService) UpdateMilestone(_ context.Context, id uuid.UUID, req logistics.UpdateMilestoneReq) (*models.Milestone, error) {
	m, ok := f.milestones[id]
	if !ok {
		return nil, errs.ErrNotFound
	}
	if req.Title != nil {
		m.Title = *req.Title
	}
	if req.Date != nil {
		m.Date = *req.Date
	}
	if req.Time != nil {
		m.Time = req.Time
	}
	if req.Category != nil {
		m.Category = *req.Category
	}
	if req.Notes != nil {
		m.Notes = *req.Notes
	}
	if err := m.Validate(); err != nil {
		return nil, err
	}
	return m, nil
}

func (f *fakeMilestoneService) DeleteMilestone(_ context.Context, id uuid.UUID) error {
	if _, ok := f.milestones[id]; !ok {
		return errs.ErrNotFound
	}
	delete(f.milestones, id)
	return nil
}

func (f *fakeMilestoneService) AddPrep(_ context.Context, milestoneID uuid.UUID, req logistics.AddPrepReq) (*models.GroundOpsMission, error) {
	if _, ok := f.milestones[milestoneID]; !ok {
		return nil, errs.ErrNotFound
	}
	m := &models.GroundOpsMission{Title: req.Title, Notes: req.Notes, Category: req.Category, Priority: domain.PriorityMedium}
	m.Date = req.Date
	m.Time = req.Time
	m.Status = domain.StatusPending
	m.LinkedMilestoneID = &milestoneID
	m.BeforeCreate()
	f.prep[milestoneID] = append(f.prep[milestoneID], m)
	return m, nil
}

func (f *fakeMilestoneService) ListPrep(_ context.Context, milestoneID uuid.UUID) ([]*models.GroundOpsMission, error) {
	if _, ok := f.milestones[milestoneID]; !ok {
		return nil, errs.ErrNotFound
	}
	return f.prep[milestoneID], nil
}

var _ MilestoneService = (*fakeMilestoneService)(nil)

func buildMilestoneTestApp() (*fiber.App, *fakeMilestoneService) {
	fake := newFakeMilestoneService()
	h := &Handler{Milestones: fake}
	app := fiber.New(fiber.Config{ErrorHandler: server.DefaultErrorHandler})
	g := app.Group("/api/v1/logistics")
	g.Post("/milestones", h.CreateMilestone)
	g.Get("/milestones", h.ListMilestones)
	g.Get("/milestones/:id", h.GetMilestone)
	g.Patch("/milestones/:id", h.UpdateMilestone)
	g.Delete("/milestones/:id", h.DeleteMilestone)
	g.Post("/milestones/:id/prep", h.AddMilestonePrep)
	g.Get("/milestones/:id/prep", h.ListMilestonePrep)
	return app, fake
}

func TestCreateMilestone_HappyPath_Returns201(t *testing.T) {
	app, fake := buildMilestoneTestApp()
	resp := doJSON(t, app, http.MethodPost, "/api/v1/logistics/milestones",
		map[string]any{"title": "Move-out day", "date": "2026-09-01", "category": "RELOCATION"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("status: got %d want 201", resp.StatusCode)
	}
	if len(fake.milestones) != 1 {
		t.Errorf("milestone not stored")
	}
}

func TestCreateMilestone_Invalid_Returns400(t *testing.T) {
	app, _ := buildMilestoneTestApp()
	// missing date (Milestone.Validate rejects) -> actionable 400
	resp := doJSON(t, app, http.MethodPost, "/api/v1/logistics/milestones",
		map[string]any{"title": "No date", "category": "RELOCATION"})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status: got %d want 400", resp.StatusCode)
	}
}

func TestGetMilestone_BadID_Returns400(t *testing.T) {
	app, _ := buildMilestoneTestApp()
	resp := doJSON(t, app, http.MethodGet, "/api/v1/logistics/milestones/not-a-uuid", nil)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status: got %d want 400", resp.StatusCode)
	}
}

func TestGetMilestone_Missing_Returns404(t *testing.T) {
	app, _ := buildMilestoneTestApp()
	resp := doJSON(t, app, http.MethodGet, "/api/v1/logistics/milestones/"+uuid.New().String(), nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status: got %d want 404", resp.StatusCode)
	}
}

func TestUpdateMilestone_Returns200(t *testing.T) {
	app, fake := buildMilestoneTestApp()
	m := &models.Milestone{Category: "RELOCATION"}
	m.Title = "Move-out"
	m.Date = "2026-09-01"
	m.BeforeCreate()
	fake.milestones[m.UUID] = m

	resp := doJSON(t, app, http.MethodPatch, "/api/v1/logistics/milestones/"+m.UUID.String(),
		map[string]any{"title": "Move-out (revised)"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status: got %d want 200", resp.StatusCode)
	}
	if fake.milestones[m.UUID].Title != "Move-out (revised)" {
		t.Errorf("update not applied")
	}
}

func TestDeleteMilestone_Missing_Returns404(t *testing.T) {
	app, _ := buildMilestoneTestApp()
	resp := doJSON(t, app, http.MethodDelete, "/api/v1/logistics/milestones/"+uuid.New().String(), nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status: got %d want 404", resp.StatusCode)
	}
}

func TestAddAndListMilestonePrep(t *testing.T) {
	app, fake := buildMilestoneTestApp()
	m := &models.Milestone{Category: "RELOCATION"}
	m.Title = "Move-out"
	m.Date = "2026-09-01"
	m.BeforeCreate()
	fake.milestones[m.UUID] = m

	add := doJSON(t, app, http.MethodPost, "/api/v1/logistics/milestones/"+m.UUID.String()+"/prep",
		map[string]any{"title": "Find new housing", "category": "RELOCATION", "date": "2026-08-01"})
	if add.StatusCode != http.StatusCreated {
		t.Fatalf("add prep status: got %d want 201", add.StatusCode)
	}
	list := doJSON(t, app, http.MethodGet, "/api/v1/logistics/milestones/"+m.UUID.String()+"/prep", nil)
	if list.StatusCode != http.StatusOK {
		t.Fatalf("list prep status: got %d want 200", list.StatusCode)
	}
}

func TestMilestone_WrongMethod_Returns404(t *testing.T) {
	app, _ := buildMilestoneTestApp()
	resp := doJSON(t, app, http.MethodPut, "/api/v1/logistics/milestones/"+uuid.New().String(), nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("wrong method should 404, got %d", resp.StatusCode)
	}
	if resp.Header.Get("Allow") != "" {
		t.Errorf("Allow header must be stripped, got %q", resp.Header.Get("Allow"))
	}
}
