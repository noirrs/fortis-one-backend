package handlers_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"github.com/noirrs/fortis-one-backend/internal/core/knock"
	jwtpkg "github.com/noirrs/fortis-one-backend/internal/core/security/jwt"
	"github.com/noirrs/fortis-one-backend/internal/core/server"
	"github.com/noirrs/fortis-one-backend/internal/core/telegram"
	authsvc "github.com/noirrs/fortis-one-backend/internal/modules/auth"
	"github.com/noirrs/fortis-one-backend/internal/modules/auth/handlers"
	authmw "github.com/noirrs/fortis-one-backend/internal/modules/auth/middleware"
	authModels "github.com/noirrs/fortis-one-backend/internal/modules/auth/models"
	"github.com/noirrs/fortis-one-backend/internal/modules/passcode"
	passcodeModels "github.com/noirrs/fortis-one-backend/internal/modules/passcode/models"
	fortisErrors "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ── Full fakes for the happy path ─────────────────────────────────────────────

// fakeFullPasscodeService implements passcode.PasscodeService with just enough
// behavior to drive ValidatePasscode; every other method is a harmless no-op.
type fakeFullPasscodeService struct {
	valid *passcodeModels.Passcode
	pw    string
}

func (f *fakeFullPasscodeService) ValidatePasscode(_ context.Context, name, raw string) (*passcodeModels.Passcode, error) {
	if f.valid != nil && name == f.valid.Name && raw == f.pw {
		return f.valid, nil
	}
	return nil, fortisErrors.ErrUnauthorized
}
func (f *fakeFullPasscodeService) CreatePasscode(_ context.Context, _ *passcodeModels.Passcode) error {
	return nil
}
func (f *fakeFullPasscodeService) CreateRootPasscode(_ context.Context, _ *passcodeModels.Passcode, _ []passcodeModels.GridPosition) error {
	return nil
}
func (f *fakeFullPasscodeService) GenerateGrid(_ context.Context) (*passcode.GridChallenge, error) {
	return nil, nil
}
func (f *fakeFullPasscodeService) VerifyMatrixChallenge(_ context.Context, _, _ string) error {
	return fortisErrors.ErrUnauthorized
}
func (f *fakeFullPasscodeService) GetPasscodeByUUID(_ context.Context, _ uuid.UUID) (*passcodeModels.Passcode, error) {
	return nil, fortisErrors.ErrNotFound
}
func (f *fakeFullPasscodeService) GetPasscodeByName(_ context.Context, _ string) (*passcodeModels.Passcode, error) {
	return nil, fortisErrors.ErrNotFound
}
func (f *fakeFullPasscodeService) GetRootPasscode(_ context.Context) (*passcodeModels.Passcode, error) {
	return nil, fortisErrors.ErrNotFound
}
func (f *fakeFullPasscodeService) DeletePasscode(_ context.Context, _ uuid.UUID) error { return nil }

// fakeSessionService implements authsvc.SessionService in-memory.
type fakeSessionService struct {
	sessions map[uuid.UUID]*authModels.Session
}

func newFakeSessionService() *fakeSessionService {
	return &fakeSessionService{sessions: make(map[uuid.UUID]*authModels.Session)}
}

func (f *fakeSessionService) CreateSession(_ context.Context, p *passcodeModels.Passcode, loginIP, ua, location string) (*authModels.Session, error) {
	s := &authModels.Session{
		PasscodeID: p.UUID,
		LoginIP:    loginIP,
		UserAgent:  ua,
		Location:   location,
		ExpiresAt:  time.Now().Add(time.Hour),
	}
	s.BeforeCreate()
	s.RefreshTokenID = uuid.New()
	f.sessions[s.UUID] = s
	return s, nil
}
func (f *fakeSessionService) GetSessionByUUID(_ context.Context, id uuid.UUID) (*authModels.Session, error) {
	s, ok := f.sessions[id]
	if !ok {
		return nil, fortisErrors.ErrUnauthorized
	}
	return s, nil
}
func (f *fakeSessionService) ValidateSession(_ context.Context, id uuid.UUID, loginIP, ua string) (*authModels.Session, error) {
	s, ok := f.sessions[id]
	if !ok || s.LoginIP != loginIP || s.UserAgent != ua {
		return nil, fortisErrors.ErrUnauthorized
	}
	return s, nil
}
func (f *fakeSessionService) RevokeSession(_ context.Context, id uuid.UUID) error {
	delete(f.sessions, id)
	return nil
}
func (f *fakeSessionService) RevokeSessionsByPasscodeID(_ context.Context, pid uuid.UUID) error {
	for k, s := range f.sessions {
		if s.PasscodeID == pid {
			delete(f.sessions, k)
		}
	}
	return nil
}
func (f *fakeSessionService) RotateRefreshToken(_ context.Context, sessionID, newJTI uuid.UUID) error {
	s, ok := f.sessions[sessionID]
	if !ok {
		return fortisErrors.ErrUnauthorized
	}
	s.RefreshTokenID = newJTI
	return nil
}
func (f *fakeSessionService) SetPasscodeLookup(_ authsvc.PasscodeLookup) {}

var _ authsvc.SessionService = (*fakeSessionService)(nil)
var _ passcode.PasscodeService = (*fakeFullPasscodeService)(nil)

// controllableTelegram lets the test fire the confirm signal on demand.
type controllableTelegram struct {
	confirmCh chan struct{}
	cancelled bool
}

func newControllableTelegram() *controllableTelegram {
	return &controllableTelegram{confirmCh: make(chan struct{}, 1)}
}

func (c *controllableTelegram) SendKnockNotification(_ context.Context, _, _ string, _ time.Duration) (*telegram.KnockNotification, error) {
	return &telegram.KnockNotification{
		ConfirmCh: c.confirmCh,
		Cancel:    func() { c.cancelled = true },
	}, nil
}

// ── Full app builder ──────────────────────────────────────────────────────────

func buildFullApp(t *testing.T, passcodeSvc passcode.PasscodeService, sessionSvc authsvc.SessionService, tg *controllableTelegram) (*fiber.App, *fakeAuthState) {
	t.Helper()
	state := &fakeAuthState{}
	nonces := &fakeNonceStore{seen: make(map[string]struct{})}
	verifier := knock.NewVerifier(testKnockKey, 30, nonces)
	jwtSigner := jwtpkg.NewSigner(testJWTKey, "fortis-test", 15*time.Minute, 240*time.Hour)

	h := &handlers.Handler{
		PasscodeService: passcodeSvc,
		SessionService:  sessionSvc,
		WAF:             &noopWAF{},
		Telegram:        tg,
		AuthState:       state,
		KnockVerifier:   verifier,
		JWTSigner:       jwtSigner,
		GeoIP:           &noopGeoIP{},
		Logger:          nil,
	}

	app := fiber.New(fiber.Config{
		ErrorHandler: server.DefaultErrorHandler,
	})
	handlers.RegisterRoutes(app.Group("/api/v1/auth"), h, 100000)
	return app, state
}

// ── Full Flow A: knock → confirm → passcode-login ────────────────────────────

func TestFlowA_FullSuccess_CookieAttributes(t *testing.T) {
	rootPasscode := &passcodeModels.Passcode{
		Name: "fortis-root", AccessLevel: passcodeModels.AccessLevelRoot, Location: "GLOBAL",
	}
	rootPasscode.UUID = uuid.New()

	passcodeSvc := &fakeFullPasscodeService{valid: rootPasscode, pw: "correct-horse-battery"}
	sessionSvc := newFakeSessionService()
	tg := newControllableTelegram()

	app, state := buildFullApp(t, passcodeSvc, sessionSvc, tg)

	// Step 1: knock
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/knock",
		jsonBody(t, map[string]string{"signature": sign(ts), "timestamp": ts}))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)
	require.Equal(t, http.StatusAccepted, resp.StatusCode)

	// Step 2: simulate Telegram confirm tap
	tg.confirmCh <- struct{}{}

	// Step 3: wait for the background goroutine to transition state
	require.Eventually(t, func() bool {
		_, err := state.GetPasscodePending(context.Background(), "0.0.0.0")
		return err == nil
	}, 2*time.Second, 10*time.Millisecond, "state must transition to passcode_pending after confirm")

	// Step 4: passcode-login
	loginReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/passcode-login",
		jsonBody(t, map[string]string{"name": "fortis-root", "passcode": "correct-horse-battery"}))
	loginReq.Header.Set("Content-Type", "application/json")
	loginResp, err := app.Test(loginReq, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, loginResp.StatusCode)

	// Step 5: cookie attributes — login issues both the access and refresh cookies
	cookies := loginResp.Cookies()
	require.Len(t, cookies, 2)

	var cookie, refreshCookie *http.Cookie
	for _, ck := range cookies {
		switch ck.Name {
		case authmw.CookieName:
			cookie = ck
		case authmw.RefreshCookieName:
			refreshCookie = ck
		}
	}

	require.NotNil(t, cookie, "access cookie must be present")
	assert.True(t, cookie.HttpOnly, "session cookie must be HttpOnly")
	assert.True(t, cookie.Secure, "session cookie must be Secure")
	assert.Equal(t, http.SameSiteStrictMode, cookie.SameSite, "session cookie must be SameSite=Strict")
	assert.True(t, cookie.Expires.IsZero(), "session cookie must not set Expires (browser session cookie)")

	require.NotNil(t, refreshCookie, "refresh cookie must be present")
	assert.True(t, refreshCookie.HttpOnly, "refresh cookie must be HttpOnly")
	assert.True(t, refreshCookie.Secure, "refresh cookie must be Secure")
	assert.Equal(t, http.SameSiteStrictMode, refreshCookie.SameSite, "refresh cookie must be SameSite=Strict")
	assert.Equal(t, "/api/v1/auth/refresh", refreshCookie.Path, "refresh cookie must be path-scoped to /refresh")
	assert.NotEmpty(t, refreshCookie.Value, "refresh cookie must carry a token")

	// Step 6: /session with the issued cookie confirms the session and leaks nothing extra
	sessionReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/session", nil)
	sessionReq.AddCookie(cookie)
	sessionResp, err := app.Test(sessionReq, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, sessionResp.StatusCode)

	var body map[string]any
	require.NoError(t, json.NewDecoder(sessionResp.Body).Decode(&body))
	assert.Equal(t, map[string]any{"authenticated": true}, body, "/session must return exactly {authenticated:true}, nothing more")
}

func TestSession_NoCookie_Ghost(t *testing.T) {
	app, _ := buildFullApp(t, &fakeFullPasscodeService{}, newFakeSessionService(), newControllableTelegram())

	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/session", nil)
	resp, err := app.Test(req, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)
	assertGhost(t, resp)
}

func TestSession_ExpiredCookie_Ghost(t *testing.T) {
	app, _ := buildFullApp(t, &fakeFullPasscodeService{}, newFakeSessionService(), newControllableTelegram())

	expiredSigner := jwtpkg.NewSigner(testJWTKey, "fortis-test", -1*time.Second, 240*time.Hour)
	token, err := expiredSigner.SignAccess(uuid.New(), uuid.New())
	require.NoError(t, err)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/session", nil)
	req.AddCookie(&http.Cookie{Name: authmw.CookieName, Value: token})
	resp, err := app.Test(req, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)
	assertGhost(t, resp)
}

func TestFlowA_WrongPasscode_Ghost(t *testing.T) {
	rootPasscode := &passcodeModels.Passcode{Name: "fortis-root", AccessLevel: passcodeModels.AccessLevelRoot, Location: "GLOBAL"}
	rootPasscode.UUID = uuid.New()

	passcodeSvc := &fakeFullPasscodeService{valid: rootPasscode, pw: "correct-horse-battery"}
	sessionSvc := newFakeSessionService()
	tg := newControllableTelegram()

	app, state := buildFullApp(t, passcodeSvc, sessionSvc, tg)

	ts := strconv.FormatInt(time.Now().Unix(), 10)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/knock",
		jsonBody(t, map[string]string{"signature": sign(ts), "timestamp": ts}))
	req.Header.Set("Content-Type", "application/json")
	_, err := app.Test(req, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)

	tg.confirmCh <- struct{}{}
	require.Eventually(t, func() bool {
		_, err := state.GetPasscodePending(context.Background(), "0.0.0.0")
		return err == nil
	}, 2*time.Second, 10*time.Millisecond)

	loginReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/passcode-login",
		jsonBody(t, map[string]string{"name": "fortis-root", "passcode": "wrong-password"}))
	loginReq.Header.Set("Content-Type", "application/json")
	loginResp, err := app.Test(loginReq, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)
	assertGhost(t, loginResp)
}
