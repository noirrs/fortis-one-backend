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
	"github.com/noirrs/fortis-one-backend/internal/modules/goals"
	"github.com/noirrs/fortis-one-backend/internal/modules/goals/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
)

// fakeGoalSvc is an in-memory GoalSvc for handler unit tests.
type fakeGoalSvc struct{ goals map[uuid.UUID]*models.Goal }

func newFakeGoalSvc() *fakeGoalSvc { return &fakeGoalSvc{goals: map[uuid.UUID]*models.Goal{}} }

func (f *fakeGoalSvc) Create(_ context.Context, g *models.Goal) error {
	if err := g.Validate(); err != nil {
		return err
	}
	g.BeforeCreate()
	f.goals[g.UUID] = g
	return nil
}

func (f *fakeGoalSvc) Get(_ context.Context, id uuid.UUID) (*models.Goal, error) {
	g, ok := f.goals[id]
	if !ok {
		return nil, errs.ErrNotFound
	}
	return g, nil
}

func (f *fakeGoalSvc) List(_ context.Context, q goals.GoalQuery) ([]*models.Goal, goals.GoalStats, error) {
	stats := goals.GoalStats{ByStatus: map[string]int{}, ByCategory: map[string]int{}}
	var out []*models.Goal
	for _, g := range f.goals {
		if q.Status != "" && g.Status != q.Status {
			continue
		}
		if q.Category != "" && g.Category != q.Category {
			continue
		}
		out = append(out, g)
		stats.ByStatus[string(g.Status)]++
		if g.Category != "" {
			stats.ByCategory[g.Category]++
		}
	}
	return out, stats, nil
}

func (f *fakeGoalSvc) Update(_ context.Context, id uuid.UUID, req goals.UpdateGoalReq) (*models.Goal, error) {
	g, ok := f.goals[id]
	if !ok {
		return nil, errs.ErrNotFound
	}
	if req.Status != nil {
		g.Status = *req.Status
	}
	if req.Progress != nil {
		g.Progress = *req.Progress
	}
	if err := g.Validate(); err != nil {
		return nil, err
	}
	return g, nil
}

func (f *fakeGoalSvc) Delete(_ context.Context, id uuid.UUID) error {
	if _, ok := f.goals[id]; !ok {
		return errs.ErrNotFound
	}
	delete(f.goals, id)
	return nil
}

var _ GoalSvc = (*fakeGoalSvc)(nil)

// fakeHabitSvc is an in-memory HabitSvc for handler unit tests.
type fakeHabitSvc struct {
	habits    map[uuid.UUID]*models.Habit
	instances map[uuid.UUID]*models.HabitInstance
}

func newFakeHabitSvc() *fakeHabitSvc {
	return &fakeHabitSvc{habits: map[uuid.UUID]*models.Habit{}, instances: map[uuid.UUID]*models.HabitInstance{}}
}

func (f *fakeHabitSvc) CreateHabit(_ context.Context, h *models.Habit) error {
	// No cutoff defaulting here — the handler resolves the default at the
	// boundary and passes a concrete value (including an explicit 0).
	if err := h.Validate(); err != nil {
		return err
	}
	h.BeforeCreate()
	f.habits[h.UUID] = h
	return nil
}

func (f *fakeHabitSvc) GetHabitView(_ context.Context, id uuid.UUID) (*goals.HabitView, error) {
	h, ok := f.habits[id]
	if !ok {
		return nil, errs.ErrNotFound
	}
	return &goals.HabitView{Habit: h, Streak: 2, BestStreak: 4, CompletedToday: true}, nil
}

func (f *fakeHabitSvc) ListHabits(_ context.Context, activeOnly bool) ([]goals.HabitView, error) {
	var out []goals.HabitView
	for _, h := range f.habits {
		if activeOnly && !h.Active {
			continue
		}
		out = append(out, goals.HabitView{Habit: h, Streak: 1, BestStreak: 1, CompletedToday: true})
	}
	return out, nil
}

func (f *fakeHabitSvc) UpdateHabit(_ context.Context, id uuid.UUID, req goals.UpdateHabitReq) (*models.Habit, error) {
	h, ok := f.habits[id]
	if !ok {
		return nil, errs.ErrNotFound
	}
	if req.Name != nil {
		h.Name = *req.Name
	}
	if err := h.Validate(); err != nil {
		return nil, err
	}
	return h, nil
}

func (f *fakeHabitSvc) DeleteHabit(_ context.Context, id uuid.UUID) error {
	if _, ok := f.habits[id]; !ok {
		return errs.ErrNotFound
	}
	delete(f.habits, id)
	return nil
}

func (f *fakeHabitSvc) ListInstances(_ context.Context, q goals.HabitInstanceQuery) ([]*models.HabitInstance, error) {
	var out []*models.HabitInstance
	for _, m := range f.instances {
		if q.HabitID != nil && m.HabitID != *q.HabitID {
			continue
		}
		out = append(out, m)
	}
	return out, nil
}

func (f *fakeHabitSvc) SetInstanceStatus(_ context.Context, id uuid.UUID, status domain.Status) (*models.HabitInstance, error) {
	switch status {
	case domain.StatusDone, domain.StatusSkipped, domain.StatusPending:
	default:
		return nil, errs.ErrInvalidInput
	}
	m, ok := f.instances[id]
	if !ok {
		return nil, errs.ErrNotFound
	}
	m.Status = status
	return m, nil
}

func (f *fakeHabitSvc) History(_ context.Context, habitID uuid.UUID, from, to string) (*goals.HabitHistory, error) {
	if _, ok := f.habits[habitID]; !ok {
		return nil, errs.ErrNotFound
	}
	return &goals.HabitHistory{Items: []*models.HabitInstance{}, Streak: 3, BestStreak: 5, Adherence: 80}, nil
}

var _ HabitSvc = (*fakeHabitSvc)(nil)

// buildTestApp wires a standalone fiber.App with the production error handler
// (so 405->404 and error-body shapes match production) and mounts the Goals &
// Habits handlers directly, WITHOUT RequireSession — session auth is exercised
// by the auth module's own tests; here we test handler logic only.
func buildTestApp() (*fiber.App, *fakeGoalSvc, *fakeHabitSvc) {
	fg := newFakeGoalSvc()
	fh := newFakeHabitSvc()
	h := &Handler{Goals: fg, Habits: fh}

	app := fiber.New(fiber.Config{ErrorHandler: server.DefaultErrorHandler})
	r := app.Group("/api/v1")

	r.Post("/goals", h.CreateGoal)
	r.Get("/goals", h.ListGoals)
	r.Get("/goals/:id", h.GetGoal)
	r.Patch("/goals/:id", h.UpdateGoal)
	r.Delete("/goals/:id", h.DeleteGoal)

	r.Post("/habits", h.CreateHabit)
	r.Get("/habits", h.ListHabits)
	r.Patch("/habits/instances/:id/status", h.SetHabitInstanceStatus)
	r.Get("/habits/:id", h.GetHabit)
	r.Patch("/habits/:id", h.UpdateHabit)
	r.Delete("/habits/:id", h.DeleteHabit)
	r.Get("/habits/:id/instances", h.ListHabitInstances)
	r.Get("/habits/:id/history", h.GetHabitHistory)

	return app, fg, fh
}

func doJSON(t *testing.T, app *fiber.App, method, path string, body any) *http.Response {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode body: %v", err)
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
		t.Fatalf("decode body: %v", err)
	}
}

func TestCreateGoal_201(t *testing.T) {
	app, _, _ := buildTestApp()
	resp := doJSON(t, app, http.MethodPost, "/api/v1/goals", map[string]any{
		"title": "Run a marathon", "status": "on-track", "progress": 10,
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("want 201, got %d", resp.StatusCode)
	}
	var g models.Goal
	decodeJSON(t, resp, &g)
	if g.Title != "Run a marathon" || g.UUID == uuid.Nil {
		t.Fatalf("unexpected goal: %+v", g)
	}
}

func TestCreateGoal_BadStatus_400(t *testing.T) {
	app, _, _ := buildTestApp()
	resp := doJSON(t, app, http.MethodPost, "/api/v1/goals", map[string]any{
		"title": "x", "status": "bogus", "progress": 0,
	})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("want 400, got %d", resp.StatusCode)
	}
}

func TestGetGoal_Missing_404(t *testing.T) {
	app, _, _ := buildTestApp()
	resp := doJSON(t, app, http.MethodGet, "/api/v1/goals/"+uuid.NewString(), nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("want 404, got %d", resp.StatusCode)
	}
}

func TestGetGoal_BadID_400(t *testing.T) {
	app, _, _ := buildTestApp()
	resp := doJSON(t, app, http.MethodGet, "/api/v1/goals/not-a-uuid", nil)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("want 400, got %d", resp.StatusCode)
	}
}

func TestCreateHabit_201(t *testing.T) {
	app, _, _ := buildTestApp()
	resp := doJSON(t, app, http.MethodPost, "/api/v1/habits", map[string]any{
		"name":       "Meditate",
		"active":     true,
		"recurrence": map[string]any{"freq": "DAILY", "interval": 1, "startDate": "2026-06-01"},
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("want 201, got %d", resp.StatusCode)
	}
	var hb models.Habit
	decodeJSON(t, resp, &hb)
	if hb.Name != "Meditate" || hb.StreakCutoffHour != 2 {
		t.Fatalf("unexpected habit: %+v", hb)
	}
}

func TestSetHabitInstanceStatus_200(t *testing.T) {
	app, _, fh := buildTestApp()
	inst := &models.HabitInstance{HabitID: uuid.New()}
	inst.BeforeCreate()
	inst.Status = domain.StatusPending
	fh.instances[inst.UUID] = inst

	resp := doJSON(t, app, http.MethodPatch, "/api/v1/habits/instances/"+inst.UUID.String()+"/status",
		map[string]any{"status": "done"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("want 200, got %d", resp.StatusCode)
	}
	var m models.HabitInstance
	decodeJSON(t, resp, &m)
	if m.Status != domain.StatusDone {
		t.Fatalf("want done, got %q", m.Status)
	}
}

func TestHabitHistory_200_HasDerivedKeys(t *testing.T) {
	app, _, fh := buildTestApp()
	hb := &models.Habit{Name: "Meditate"}
	hb.BeforeCreate()
	fh.habits[hb.UUID] = hb

	resp := doJSON(t, app, http.MethodGet, "/api/v1/habits/"+hb.UUID.String()+"/history?from=2026-06-01&to=2026-06-30", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("want 200, got %d", resp.StatusCode)
	}
	var body map[string]json.RawMessage
	decodeJSON(t, resp, &body)
	for _, k := range []string{"items", "streak", "bestStreak", "adherence"} {
		if _, ok := body[k]; !ok {
			t.Fatalf("history response missing key %q: %v", k, body)
		}
	}
}

func TestCreateHabit_ExplicitZeroCutoff_Persists(t *testing.T) {
	app, _, _ := buildTestApp()
	resp := doJSON(t, app, http.MethodPost, "/api/v1/habits", map[string]any{
		"name":             "Meditate",
		"active":           true,
		"streakCutoffHour": 0, // explicit no-grace must survive, not coerce to 2
		"recurrence":       map[string]any{"freq": "DAILY", "interval": 1, "startDate": "2026-06-01"},
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("want 201, got %d", resp.StatusCode)
	}
	var hb models.Habit
	decodeJSON(t, resp, &hb)
	if hb.StreakCutoffHour != 0 {
		t.Fatalf("explicit cutoff 0 must persist, got %d", hb.StreakCutoffHour)
	}
}

func TestGetHabit_ReturnsDerivedKeys(t *testing.T) {
	app, _, fh := buildTestApp()
	hb := &models.Habit{Name: "Meditate"}
	hb.BeforeCreate()
	fh.habits[hb.UUID] = hb

	resp := doJSON(t, app, http.MethodGet, "/api/v1/habits/"+hb.UUID.String(), nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("want 200, got %d", resp.StatusCode)
	}
	var body map[string]json.RawMessage
	decodeJSON(t, resp, &body)
	for _, k := range []string{"name", "streak", "bestStreak", "completedToday"} {
		if _, ok := body[k]; !ok {
			t.Fatalf("GET /habits/:id missing key %q: %v", k, body)
		}
	}
}

func TestSetHabitInstanceStatus_InProgress_400(t *testing.T) {
	app, _, fh := buildTestApp()
	inst := &models.HabitInstance{HabitID: uuid.New()}
	inst.BeforeCreate()
	inst.Status = domain.StatusPending
	fh.instances[inst.UUID] = inst

	resp := doJSON(t, app, http.MethodPatch, "/api/v1/habits/instances/"+inst.UUID.String()+"/status",
		map[string]any{"status": "in_progress"})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("in_progress is meaningless for a check-in; want 400, got %d", resp.StatusCode)
	}
}

func TestHabitHistory_BadDate_400(t *testing.T) {
	app, _, fh := buildTestApp()
	hb := &models.Habit{Name: "Meditate"}
	hb.BeforeCreate()
	fh.habits[hb.UUID] = hb

	resp := doJSON(t, app, http.MethodGet, "/api/v1/habits/"+hb.UUID.String()+"/history?from=2026-06-01&to=garbage", nil)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("malformed 'to' must 400, got %d", resp.StatusCode)
	}
}

func TestWrongMethod_404(t *testing.T) {
	app, _, _ := buildTestApp()
	// PUT is not registered on /goals — must 404 (not 405), per zero-leakage policy.
	resp := doJSON(t, app, http.MethodPut, "/api/v1/goals", nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("want 404 for wrong method, got %d", resp.StatusCode)
	}
}
