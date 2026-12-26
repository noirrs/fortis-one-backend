package handlers_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/core/server"
	authModels "github.com/noirrs/fortis-one-backend/internal/modules/auth/models"
	"github.com/noirrs/fortis-one-backend/internal/modules/lms"
	qhandlers "github.com/noirrs/fortis-one-backend/internal/modules/lms/handlers"
	qmodels "github.com/noirrs/fortis-one-backend/internal/modules/lms/models"
	passcodeModels "github.com/noirrs/fortis-one-backend/internal/modules/passcode/models"
)

// --- fakes ---

type fakeSessions struct {
	byID map[uuid.UUID]*authModels.Session
}

func (f *fakeSessions) GetSessionByUUID(_ context.Context, id uuid.UUID) (*authModels.Session, error) {
	return f.byID[id], nil
}

type fakePasscodes struct {
	byID map[uuid.UUID]*passcodeModels.Passcode
}

func (f *fakePasscodes) GetPasscodeByUUID(_ context.Context, id uuid.UUID) (*passcodeModels.Passcode, error) {
	return f.byID[id], nil
}

type fakeSync struct{}

func (fakeSync) ApproveCourse(context.Context, int64) (*qmodels.CourseLink, error) { return nil, nil }
func (fakeSync) RemoveCourse(context.Context, int64) error                         { return nil }
func (fakeSync) SyncAll(context.Context) (*lms.SyncSummary, error) {
	return &lms.SyncSummary{}, nil
}
func (fakeSync) ListApproved(context.Context) ([]lms.ApprovedCourse, error) {
	return []lms.ApprovedCourse{}, nil
}

type fakeDiscovery struct{}

func (fakeDiscovery) Discover(context.Context) (*lms.Discovery, error) {
	return &lms.Discovery{}, nil
}

// buildApp wires the lms routes behind a test "requireSession" that injects
// the given session id into locals (the real middleware sets the same
// "session_id" key), reusing the production DefaultErrorHandler so wrong-method
// 404 behaviour is exercised exactly as in prod.
func buildApp(sid uuid.UUID, sessions *fakeSessions, passcodes *fakePasscodes) *fiber.App {
	app := fiber.New(fiber.Config{ErrorHandler: server.DefaultErrorHandler})
	fakeRequireSession := func(c fiber.Ctx) error {
		c.Locals("session_id", sid)
		return c.Next()
	}
	h := &qhandlers.Handler{
		Discovery: fakeDiscovery{},
		Sync:      fakeSync{},
		Sessions:  sessions,
		Passcodes: passcodes,
	}
	qhandlers.RegisterRoutes(app.Group("/api/v1/lms"), h, fakeRequireSession, 10000)
	return app
}

func setup(level passcodeModels.AccessLevel) (*fiber.App, uuid.UUID) {
	sid := uuid.New()
	pid := uuid.New()
	sess := &authModels.Session{PasscodeID: pid}
	sess.UUID = sid
	pc := &passcodeModels.Passcode{AccessLevel: level}
	pc.UUID = pid
	app := buildApp(sid,
		&fakeSessions{byID: map[uuid.UUID]*authModels.Session{sid: sess}},
		&fakePasscodes{byID: map[uuid.UUID]*passcodeModels.Passcode{pid: pc}},
	)
	return app, sid
}

func TestAdminGate_AllowsAdmin(t *testing.T) {
	app, _ := setup(passcodeModels.AccessLevelAdmin)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/lms/status", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("Test: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("admin GET /status = %d, want 200", resp.StatusCode)
	}
}

func TestAdminGate_RejectsNonAdmin(t *testing.T) {
	app, _ := setup(passcodeModels.AccessLevelRead)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/lms/discovery", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("Test: %v", err)
	}
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("read-level GET /discovery = %d, want 403", resp.StatusCode)
	}
}

func TestWrongMethod_Returns404NotAllow(t *testing.T) {
	app, _ := setup(passcodeModels.AccessLevelAdmin)
	// /sync is POST-only; PUT must look like an unknown route (404, no Allow).
	req := httptest.NewRequest(http.MethodPut, "/api/v1/lms/sync", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("Test: %v", err)
	}
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("wrong-method = %d, want 404", resp.StatusCode)
	}
	if resp.Header.Get("Allow") != "" {
		t.Errorf("Allow header leaked: %q", resp.Header.Get("Allow"))
	}
}
