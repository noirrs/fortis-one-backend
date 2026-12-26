package handlers

import (
	"context"
	"net/http"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/core/server"
	"github.com/noirrs/fortis-one-backend/internal/modules/logistics"
	"github.com/noirrs/fortis-one-backend/internal/modules/logistics/models"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
)

// fakeSideQuestService is an in-memory SideQuestService for handler unit tests.
type fakeSideQuestService struct {
	quests map[uuid.UUID]*models.SideQuest
}

func newFakeSideQuestService() *fakeSideQuestService {
	return &fakeSideQuestService{quests: map[uuid.UUID]*models.SideQuest{}}
}

func (f *fakeSideQuestService) CreateSideQuest(_ context.Context, req logistics.CreateSideQuestReq) (*models.SideQuest, error) {
	sq := &models.SideQuest{Name: req.Name, Progress: req.Progress, Total: req.Total, Unit: req.Unit, Accent: req.Accent}
	if err := sq.Validate(); err != nil {
		return nil, err
	}
	sq.BeforeCreate()
	f.quests[sq.UUID] = sq
	return sq, nil
}

func (f *fakeSideQuestService) GetSideQuest(_ context.Context, id uuid.UUID) (*models.SideQuest, error) {
	sq, ok := f.quests[id]
	if !ok {
		return nil, errs.ErrNotFound
	}
	return sq, nil
}

func (f *fakeSideQuestService) ListSideQuests(_ context.Context) ([]*models.SideQuest, error) {
	out := make([]*models.SideQuest, 0, len(f.quests))
	for _, sq := range f.quests {
		out = append(out, sq)
	}
	return out, nil
}

func (f *fakeSideQuestService) UpdateSideQuest(_ context.Context, id uuid.UUID, req logistics.UpdateSideQuestReq) (*models.SideQuest, error) {
	sq, ok := f.quests[id]
	if !ok {
		return nil, errs.ErrNotFound
	}
	if req.Progress != nil {
		sq.Progress = *req.Progress
	}
	if err := sq.Validate(); err != nil {
		return nil, err
	}
	return sq, nil
}

func (f *fakeSideQuestService) DeleteSideQuest(_ context.Context, id uuid.UUID) error {
	if _, ok := f.quests[id]; !ok {
		return errs.ErrNotFound
	}
	delete(f.quests, id)
	return nil
}

func buildSideQuestTestApp() (*fiber.App, *fakeSideQuestService) {
	fake := newFakeSideQuestService()
	h := &Handler{SideQuests: fake}
	app := fiber.New(fiber.Config{ErrorHandler: server.DefaultErrorHandler})
	g := app.Group("/api/v1/logistics")
	g.Post("/side-quests", h.CreateSideQuest)
	g.Get("/side-quests", h.ListSideQuests)
	g.Get("/side-quests/:id", h.GetSideQuest)
	g.Patch("/side-quests/:id", h.UpdateSideQuest)
	g.Delete("/side-quests/:id", h.DeleteSideQuest)
	return app, fake
}

func validSideQuestBody() map[string]any {
	return map[string]any{"name": "Cooking", "progress": 10, "total": 100, "unit": "%", "accent": "#00D2BE"}
}

func TestListSideQuests_ReturnsItemsWrapper(t *testing.T) {
	app, fake := buildSideQuestTestApp()
	sq := &models.SideQuest{Name: "X", Progress: 0, Total: 10, Unit: "u", Accent: "#00D2BE"}
	sq.BeforeCreate()
	fake.quests[sq.UUID] = sq

	resp := doJSON(t, app, http.MethodGet, "/api/v1/logistics/side-quests", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status: got %d want 200", resp.StatusCode)
	}
	var got struct {
		Items []map[string]any `json:"items"`
	}
	decodeJSON(t, resp, &got)
	if len(got.Items) != 1 {
		t.Errorf("items: got %d want 1", len(got.Items))
	}
}

func TestCreateSideQuest_MalformedJSON_400(t *testing.T) {
	app, _ := buildSideQuestTestApp()
	resp := doJSON(t, app, http.MethodPost, "/api/v1/logistics/side-quests", "{not json")
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status: got %d want 400", resp.StatusCode)
	}
}

func TestCreateSideQuest_Happy_201(t *testing.T) {
	app, _ := buildSideQuestTestApp()
	resp := doJSON(t, app, http.MethodPost, "/api/v1/logistics/side-quests", validSideQuestBody())
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("status: got %d want 201", resp.StatusCode)
	}
	var got map[string]any
	decodeJSON(t, resp, &got)
	if got["name"] != "Cooking" || got["accent"] != "#00D2BE" {
		t.Errorf("body: got %+v", got)
	}
}

func TestGetSideQuest_BadUUID_400(t *testing.T) {
	app, _ := buildSideQuestTestApp()
	resp := doJSON(t, app, http.MethodGet, "/api/v1/logistics/side-quests/not-a-uuid", nil)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status: got %d want 400", resp.StatusCode)
	}
}

func TestGetSideQuest_NotFound_404(t *testing.T) {
	app, _ := buildSideQuestTestApp()
	resp := doJSON(t, app, http.MethodGet, "/api/v1/logistics/side-quests/"+uuid.New().String(), nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status: got %d want 404", resp.StatusCode)
	}
}

func TestDeleteSideQuest_204(t *testing.T) {
	app, fake := buildSideQuestTestApp()
	sq := &models.SideQuest{Name: "X", Progress: 0, Total: 10, Unit: "u", Accent: "#00D2BE"}
	sq.BeforeCreate()
	fake.quests[sq.UUID] = sq
	resp := doJSON(t, app, http.MethodDelete, "/api/v1/logistics/side-quests/"+sq.UUID.String(), nil)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("status: got %d want 204", resp.StatusCode)
	}
}

func TestSideQuests_WrongMethod_404(t *testing.T) {
	app, _ := buildSideQuestTestApp()
	resp := doJSON(t, app, http.MethodPut, "/api/v1/logistics/side-quests", nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("wrong method must 404 via DefaultErrorHandler: got %d", resp.StatusCode)
	}
}
