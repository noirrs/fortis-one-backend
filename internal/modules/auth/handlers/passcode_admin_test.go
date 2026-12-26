package handlers_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	jwtpkg "github.com/noirrs/fortis-one-backend/internal/core/security/jwt"
	authsvc "github.com/noirrs/fortis-one-backend/internal/modules/auth"
	authmw "github.com/noirrs/fortis-one-backend/internal/modules/auth/middleware"
	"github.com/noirrs/fortis-one-backend/internal/modules/passcode"
	passcodeModels "github.com/noirrs/fortis-one-backend/internal/modules/passcode/models"
	fortisErrors "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// recordingPasscodeService implements passcode.PasscodeService with an in-memory
// UUID lookup table (for resolving the requester's own passcode) plus recorded
// calls to Create/Delete, so admin-endpoint tests can assert who was allowed to
// do what without a real database.
type recordingPasscodeService struct {
	byUUID      map[uuid.UUID]*passcodeModels.Passcode
	createErr   error
	deleteErr   error
	createCalls []*passcodeModels.Passcode
	deleteCalls []uuid.UUID
}

func newRecordingPasscodeService() *recordingPasscodeService {
	return &recordingPasscodeService{byUUID: make(map[uuid.UUID]*passcodeModels.Passcode)}
}

func (f *recordingPasscodeService) ValidatePasscode(_ context.Context, _, _ string) (*passcodeModels.Passcode, error) {
	return nil, fortisErrors.ErrUnauthorized
}
func (f *recordingPasscodeService) CreatePasscode(_ context.Context, p *passcodeModels.Passcode) error {
	f.createCalls = append(f.createCalls, p)
	if f.createErr != nil {
		return f.createErr
	}
	p.UUID = uuid.New()
	return nil
}
func (f *recordingPasscodeService) CreateRootPasscode(_ context.Context, _ *passcodeModels.Passcode, _ []passcodeModels.GridPosition) error {
	return nil
}
func (f *recordingPasscodeService) GenerateGrid(_ context.Context) (*passcode.GridChallenge, error) {
	return nil, nil
}
func (f *recordingPasscodeService) VerifyMatrixChallenge(_ context.Context, _, _ string) error {
	return fortisErrors.ErrUnauthorized
}
func (f *recordingPasscodeService) GetPasscodeByUUID(_ context.Context, id uuid.UUID) (*passcodeModels.Passcode, error) {
	p, ok := f.byUUID[id]
	if !ok {
		return nil, fortisErrors.ErrNotFound
	}
	return p, nil
}
func (f *recordingPasscodeService) GetPasscodeByName(_ context.Context, _ string) (*passcodeModels.Passcode, error) {
	return nil, fortisErrors.ErrNotFound
}
func (f *recordingPasscodeService) GetRootPasscode(_ context.Context) (*passcodeModels.Passcode, error) {
	return nil, fortisErrors.ErrNotFound
}
func (f *recordingPasscodeService) DeletePasscode(_ context.Context, id uuid.UUID) error {
	f.deleteCalls = append(f.deleteCalls, id)
	return f.deleteErr
}

var _ passcode.PasscodeService = (*recordingPasscodeService)(nil)

// sessionCookieFor spins up a real session (via the fake SessionService) bound to
// requester, and signs a JWT for it with the same key buildFullApp uses, so the
// resulting cookie passes RequireSession end-to-end (IP "0.0.0.0", empty UA — the
// same values a bare httptest.NewRequest resolves to with no headers set).
func sessionCookieFor(t *testing.T, sessionSvc authsvc.SessionService, requester *passcodeModels.Passcode) *http.Cookie {
	t.Helper()
	session, err := sessionSvc.CreateSession(context.Background(), requester, "0.0.0.0", "", "FR")
	require.NoError(t, err)
	jwtSigner := jwtpkg.NewSigner(testJWTKey, "fortis-test", 15*time.Minute, 240*time.Hour)
	token, err := jwtSigner.SignAccess(session.UUID, requester.UUID)
	require.NoError(t, err)
	return &http.Cookie{Name: authmw.CookieName, Value: token}
}

func TestCreatePasscode_AdminSession_Succeeds(t *testing.T) {
	svc := newRecordingPasscodeService()
	sessionSvc := newFakeSessionService()

	admin := &passcodeModels.Passcode{Name: "admin-1", AccessLevel: passcodeModels.AccessLevelAdmin, Location: "FR"}
	admin.UUID = uuid.New()
	svc.byUUID[admin.UUID] = admin

	app, _ := buildFullApp(t, svc, sessionSvc, newControllableTelegram())
	cookie := sessionCookieFor(t, sessionSvc, admin)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/passcodes",
		jsonBody(t, map[string]any{"name": "new-read-passcode", "passcode": "raw-pw", "accessLevel": "read", "location": "FR"}))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(cookie)

	resp, err := app.Test(req, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)
	assert.Equal(t, http.StatusCreated, resp.StatusCode)
	require.Len(t, svc.createCalls, 1)
	assert.Equal(t, admin.UUID, svc.createCalls[0].CreatedBy, "CreatedBy must come from the session, never client input")
}

func TestCreatePasscode_ReadSession_Forbidden(t *testing.T) {
	svc := newRecordingPasscodeService()
	sessionSvc := newFakeSessionService()

	reader := &passcodeModels.Passcode{Name: "reader-1", AccessLevel: passcodeModels.AccessLevelRead, Location: "FR"}
	reader.UUID = uuid.New()
	svc.byUUID[reader.UUID] = reader

	app, _ := buildFullApp(t, svc, sessionSvc, newControllableTelegram())
	cookie := sessionCookieFor(t, sessionSvc, reader)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/passcodes",
		jsonBody(t, map[string]any{"name": "new-passcode", "passcode": "raw-pw", "accessLevel": "read", "location": "FR"}))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(cookie)

	resp, err := app.Test(req, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)
	assert.Empty(t, svc.createCalls, "a read-level session must never reach CreatePasscode")
}

func TestCreatePasscode_NoSession_Ghost(t *testing.T) {
	svc := newRecordingPasscodeService()
	app, _ := buildFullApp(t, svc, newFakeSessionService(), newControllableTelegram())

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/passcodes",
		jsonBody(t, map[string]any{"name": "x", "passcode": "y", "accessLevel": "read", "location": "FR"}))
	req.Header.Set("Content-Type", "application/json")

	resp, err := app.Test(req, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)
	assertGhost(t, resp)
}

func TestDeletePasscode_ExpiredAdminSession_Forbidden(t *testing.T) {
	svc := newRecordingPasscodeService()
	sessionSvc := newFakeSessionService()

	// The session itself is still within its own 30-day TTL, but the passcode
	// that opened it expired yesterday — ValidateSession never re-checks this,
	// so requireAdminRequester must catch it.
	expiredAdmin := &passcodeModels.Passcode{Name: "admin-1", AccessLevel: passcodeModels.AccessLevelAdmin, Location: "FR"}
	expiredAdmin.UUID = uuid.New()
	yesterday := time.Now().Add(-24 * time.Hour)
	expiredAdmin.ExpiresAt = &yesterday
	svc.byUUID[expiredAdmin.UUID] = expiredAdmin

	app, _ := buildFullApp(t, svc, sessionSvc, newControllableTelegram())
	cookie := sessionCookieFor(t, sessionSvc, expiredAdmin)

	req := httptest.NewRequest(http.MethodDelete, "/api/v1/auth/passcodes/"+uuid.New().String(), nil)
	req.AddCookie(cookie)

	resp, err := app.Test(req, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)
	assert.Equal(t, http.StatusForbidden, resp.StatusCode, "an expired admin passcode must not authorize deletion even if its session is still technically active")
	assert.Empty(t, svc.deleteCalls)
}

func TestDeletePasscode_AdminSession_Succeeds(t *testing.T) {
	svc := newRecordingPasscodeService()
	sessionSvc := newFakeSessionService()

	admin := &passcodeModels.Passcode{Name: "admin-1", AccessLevel: passcodeModels.AccessLevelAdmin, Location: "FR"}
	admin.UUID = uuid.New()
	svc.byUUID[admin.UUID] = admin

	app, _ := buildFullApp(t, svc, sessionSvc, newControllableTelegram())
	cookie := sessionCookieFor(t, sessionSvc, admin)

	target := uuid.New()
	req := httptest.NewRequest(http.MethodDelete, "/api/v1/auth/passcodes/"+target.String(), nil)
	req.AddCookie(cookie)

	resp, err := app.Test(req, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	require.Len(t, svc.deleteCalls, 1)
	assert.Equal(t, target, svc.deleteCalls[0])
}

func TestDeletePasscode_WriteSession_Forbidden(t *testing.T) {
	svc := newRecordingPasscodeService()
	sessionSvc := newFakeSessionService()

	writer := &passcodeModels.Passcode{Name: "writer-1", AccessLevel: passcodeModels.AccessLevelWrite, Location: "FR"}
	writer.UUID = uuid.New()
	svc.byUUID[writer.UUID] = writer

	app, _ := buildFullApp(t, svc, sessionSvc, newControllableTelegram())
	cookie := sessionCookieFor(t, sessionSvc, writer)

	req := httptest.NewRequest(http.MethodDelete, "/api/v1/auth/passcodes/"+uuid.New().String(), nil)
	req.AddCookie(cookie)

	resp, err := app.Test(req, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)
	assert.Empty(t, svc.deleteCalls, "a write-level session must never reach DeletePasscode")
}

func TestDeletePasscode_RootTarget_Forbidden(t *testing.T) {
	svc := newRecordingPasscodeService()
	svc.deleteErr = fortisErrors.ErrForbidden
	sessionSvc := newFakeSessionService()

	admin := &passcodeModels.Passcode{Name: "admin-1", AccessLevel: passcodeModels.AccessLevelAdmin, Location: "FR"}
	admin.UUID = uuid.New()
	svc.byUUID[admin.UUID] = admin

	app, _ := buildFullApp(t, svc, sessionSvc, newControllableTelegram())
	cookie := sessionCookieFor(t, sessionSvc, admin)

	req := httptest.NewRequest(http.MethodDelete, "/api/v1/auth/passcodes/"+uuid.New().String(), nil)
	req.AddCookie(cookie)

	resp, err := app.Test(req, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)
	assert.Equal(t, http.StatusForbidden, resp.StatusCode, "the service's root-deletion guard must surface as 403, not 500")
}
