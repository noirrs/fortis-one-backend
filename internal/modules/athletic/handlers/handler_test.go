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
	"github.com/noirrs/fortis-one-backend/internal/modules/athletic"
	"github.com/noirrs/fortis-one-backend/internal/modules/athletic/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
)

// --- fakes -------------------------------------------------------------------

type fakeTraining struct {
	programs  map[uuid.UUID]*models.TrainingProgram
	instances map[uuid.UUID]*models.TrainingInstance
}

func newFakeTraining() *fakeTraining {
	return &fakeTraining{programs: map[uuid.UUID]*models.TrainingProgram{}, instances: map[uuid.UUID]*models.TrainingInstance{}}
}

func (f *fakeTraining) CreateProgram(_ context.Context, p *models.TrainingProgram) error {
	p.EnsureIDs()
	if err := p.Validate(); err != nil {
		return err
	}
	p.BeforeCreate()
	f.programs[p.UUID] = p
	return nil
}
func (f *fakeTraining) GetProgram(_ context.Context, id uuid.UUID) (*models.TrainingProgram, error) {
	p, ok := f.programs[id]
	if !ok {
		return nil, errs.ErrNotFound
	}
	return p, nil
}
func (f *fakeTraining) ListPrograms(_ context.Context, activeOnly bool) ([]*models.TrainingProgram, error) {
	var out []*models.TrainingProgram
	for _, p := range f.programs {
		if activeOnly && !p.Active {
			continue
		}
		out = append(out, p)
	}
	return out, nil
}
func (f *fakeTraining) UpdateProgram(_ context.Context, id uuid.UUID, _ athletic.UpdateProgramReq) (*models.TrainingProgram, error) {
	p, ok := f.programs[id]
	if !ok {
		return nil, errs.ErrNotFound
	}
	return p, nil
}
func (f *fakeTraining) DeleteProgram(_ context.Context, id uuid.UUID) error {
	if _, ok := f.programs[id]; !ok {
		return errs.ErrNotFound
	}
	delete(f.programs, id)
	return nil
}
func (f *fakeTraining) AddPoolCategory(_ context.Context, id uuid.UUID, _ string, _ []string) error {
	if _, ok := f.programs[id]; !ok {
		return errs.ErrNotFound
	}
	return nil
}
func (f *fakeTraining) AddPoolExercise(_ context.Context, id uuid.UUID, _, _ string) error {
	if _, ok := f.programs[id]; !ok {
		return errs.ErrNotFound
	}
	return nil
}
func (f *fakeTraining) DeletePoolCategory(_ context.Context, id uuid.UUID, _ string) error {
	if _, ok := f.programs[id]; !ok {
		return errs.ErrNotFound
	}
	return nil
}
func (f *fakeTraining) ListInstances(_ context.Context, _ athletic.InstanceQuery) ([]*models.TrainingInstance, error) {
	var out []*models.TrainingInstance
	for _, m := range f.instances {
		out = append(out, m)
	}
	return out, nil
}
func (f *fakeTraining) GetInstance(_ context.Context, id uuid.UUID) (*models.TrainingInstance, error) {
	m, ok := f.instances[id]
	if !ok {
		return nil, errs.ErrNotFound
	}
	return m, nil
}
func (f *fakeTraining) LogInstance(_ context.Context, id uuid.UUID, actual *int, rpe *int, notes string) (*models.TrainingInstance, error) {
	m, ok := f.instances[id]
	if !ok {
		return nil, errs.ErrNotFound
	}
	if rpe != nil && (*rpe < 1 || *rpe > 10) {
		return nil, errs.ErrInvalidInput
	}
	m.ActualDuration, m.RPE, m.LogNotes, m.Status = actual, rpe, notes, domain.StatusDone
	return m, nil
}
func (f *fakeTraining) SetInstanceStatus(_ context.Context, id uuid.UUID, status domain.Status) (*models.TrainingInstance, error) {
	m, ok := f.instances[id]
	if !ok {
		return nil, errs.ErrNotFound
	}
	if !status.Valid() {
		return nil, errs.ErrInvalidInput
	}
	m.Status = status
	return m, nil
}

var _ TrainingSvc = (*fakeTraining)(nil)

type fakePR struct {
	records  map[uuid.UUID]*models.PersonalRecord
	featured int
}

func newFakePR() *fakePR { return &fakePR{records: map[uuid.UUID]*models.PersonalRecord{}} }

func (f *fakePR) Create(_ context.Context, r *models.PersonalRecord) error {
	if err := r.Validate(); err != nil {
		return err
	}
	if r.Featured {
		if f.featured >= 3 {
			return errs.ErrInvalidInput
		}
		f.featured++
	}
	r.BeforeCreate()
	f.records[r.UUID] = r
	return nil
}
func (f *fakePR) Get(_ context.Context, id uuid.UUID) (*models.PersonalRecord, error) {
	r, ok := f.records[id]
	if !ok {
		return nil, errs.ErrNotFound
	}
	return r, nil
}
func (f *fakePR) List(_ context.Context, _ string) ([]*models.PersonalRecord, error) {
	var out []*models.PersonalRecord
	for _, r := range f.records {
		out = append(out, r)
	}
	return out, nil
}
func (f *fakePR) Update(_ context.Context, id uuid.UUID, _ athletic.UpdatePRReq) (*models.PersonalRecord, error) {
	r, ok := f.records[id]
	if !ok {
		return nil, errs.ErrNotFound
	}
	return r, nil
}
func (f *fakePR) Delete(_ context.Context, id uuid.UUID) error {
	if _, ok := f.records[id]; !ok {
		return errs.ErrNotFound
	}
	delete(f.records, id)
	return nil
}

var _ PRSvc = (*fakePR)(nil)

type fakeInjury struct{ injuries map[uuid.UUID]*models.Injury }

func newFakeInjury() *fakeInjury { return &fakeInjury{injuries: map[uuid.UUID]*models.Injury{}} }

func (f *fakeInjury) Create(_ context.Context, i *models.Injury) error {
	if err := i.Validate(); err != nil {
		return err
	}
	i.BeforeCreate()
	f.injuries[i.UUID] = i
	return nil
}
func (f *fakeInjury) Get(_ context.Context, id uuid.UUID) (*models.Injury, error) {
	i, ok := f.injuries[id]
	if !ok {
		return nil, errs.ErrNotFound
	}
	return i, nil
}
func (f *fakeInjury) List(_ context.Context, _ string) ([]*models.Injury, error) { return nil, nil }
func (f *fakeInjury) Update(_ context.Context, id uuid.UUID, _ athletic.UpdateInjuryReq) (*models.Injury, error) {
	i, ok := f.injuries[id]
	if !ok {
		return nil, errs.ErrNotFound
	}
	return i, nil
}
func (f *fakeInjury) Delete(_ context.Context, id uuid.UUID) error {
	if _, ok := f.injuries[id]; !ok {
		return errs.ErrNotFound
	}
	delete(f.injuries, id)
	return nil
}
func (f *fakeInjury) AppendUpdate(_ context.Context, id uuid.UUID, u models.InjuryUpdate) error {
	i, ok := f.injuries[id]
	if !ok {
		return errs.ErrNotFound
	}
	i.Updates = append(i.Updates, u)
	return nil
}

var _ InjurySvc = (*fakeInjury)(nil)

type fakeDiscipline struct{}

func (fakeDiscipline) Range(_ context.Context, _, _ string) ([]athletic.DisciplineEntry, error) {
	return []athletic.DisciplineEntry{}, nil
}

var _ DisciplineSvc = fakeDiscipline{}

// --- test app ----------------------------------------------------------------

func buildTestApp() (*fiber.App, *fakeTraining, *fakePR, *fakeInjury) {
	ft, fp, fi := newFakeTraining(), newFakePR(), newFakeInjury()
	h := &Handler{Training: ft, PRs: fp, Injuries: fi, Discipline: fakeDiscipline{}}
	app := fiber.New(fiber.Config{ErrorHandler: server.DefaultErrorHandler})
	noAuth := func(c fiber.Ctx) error { return c.Next() }
	RegisterRoutes(app.Group("/api/v1/athletic"), h, noAuth, 100000)
	return app, ft, fp, fi
}

func doJSON(t *testing.T, app *fiber.App, method, path string, body any) *http.Response {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	return resp
}

// --- tests -------------------------------------------------------------------

func TestCreateProgram_Returns201(t *testing.T) {
	app, _, _, _ := buildTestApp()
	sid := uuid.New()
	body := map[string]any{
		"name":   "Pre-season",
		"active": false,
		"sessions": []map[string]any{{"sessionId": sid, "type": "gym", "title": "A", "time": "AM", "intensity": "HIGH",
			"blocks": []map[string]any{{"name": "Main", "items": []map[string]any{{"name": "Squat"}}}}}},
		"week": []map[string]any{{"day": "MON", "load": "HIGH", "sessionIds": []uuid.UUID{sid}}},
	}
	resp := doJSON(t, app, http.MethodPost, "/api/v1/athletic/training/programs", body)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("status: got %d want 201", resp.StatusCode)
	}
}

func TestGetProgram_BadID_Returns400(t *testing.T) {
	app, _, _, _ := buildTestApp()
	resp := doJSON(t, app, http.MethodGet, "/api/v1/athletic/training/programs/not-a-uuid", nil)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status: got %d want 400", resp.StatusCode)
	}
}

func TestGetProgram_Missing_Returns404(t *testing.T) {
	app, _, _, _ := buildTestApp()
	resp := doJSON(t, app, http.MethodGet, "/api/v1/athletic/training/programs/"+uuid.New().String(), nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status: got %d want 404", resp.StatusCode)
	}
}

func TestCreatePR_Featured4th_Returns400(t *testing.T) {
	app, _, _, _ := buildTestApp()
	for i := 0; i < 3; i++ {
		resp := doJSON(t, app, http.MethodPost, "/api/v1/athletic/personal-records",
			map[string]any{"name": "r", "value": i, "date": "2026-06-01", "kind": "LIFT", "featured": true})
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("seed %d: got %d want 201", i, resp.StatusCode)
		}
	}
	resp := doJSON(t, app, http.MethodPost, "/api/v1/athletic/personal-records",
		map[string]any{"name": "r4", "value": 4, "date": "2026-06-01", "kind": "LIFT", "featured": true})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("4th featured: got %d want 400", resp.StatusCode)
	}
}

func TestLogInstance_Returns200Done(t *testing.T) {
	app, ft, _, _ := buildTestApp()
	m := &models.TrainingInstance{Title: "Lower"}
	m.Date = "2026-06-01"
	m.Status = domain.StatusPending
	m.BeforeCreate()
	ft.instances[m.UUID] = m

	dur, rpe := 60, 7
	resp := doJSON(t, app, http.MethodPatch, "/api/v1/athletic/training/instances/"+m.UUID.String()+"/log",
		map[string]any{"actualDuration": dur, "rpe": rpe, "notes": "ok"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status: got %d want 200", resp.StatusCode)
	}
	var got models.TrainingInstance
	_ = json.NewDecoder(resp.Body).Decode(&got)
	if got.Status != domain.StatusDone || got.RPE == nil || *got.RPE != 7 {
		t.Fatalf("log not applied: %+v", got)
	}
}

func TestWrongMethod_Returns404NotAllowStripped(t *testing.T) {
	app, _, _, _ := buildTestApp()
	resp := doJSON(t, app, http.MethodPut, "/api/v1/athletic/training/programs/"+uuid.New().String(), nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("wrong method should 404, got %d", resp.StatusCode)
	}
	if resp.Header.Get("Allow") != "" {
		t.Errorf("Allow header must be stripped, got %q", resp.Header.Get("Allow"))
	}
}
