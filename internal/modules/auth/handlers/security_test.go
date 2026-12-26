package handlers_test

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"github.com/noirrs/fortis-one-backend/internal/core/authstate"
	"github.com/noirrs/fortis-one-backend/internal/core/knock"
	jwtpkg "github.com/noirrs/fortis-one-backend/internal/core/security/jwt"
	"github.com/noirrs/fortis-one-backend/internal/core/server"
	"github.com/noirrs/fortis-one-backend/internal/core/telegram"
	"github.com/noirrs/fortis-one-backend/internal/modules/auth/handlers"
	authmw "github.com/noirrs/fortis-one-backend/internal/modules/auth/middleware"
	fortisErrors "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ── Keys ─────────────────────────────────────────────────────────────────────

var (
	testKnockKey = []byte("test-knock-key-exactly-32-bytes!")
	testJWTKey   = []byte("test-jwt-signing-key-32-bytes!!!")
)

// ── Fakes ─────────────────────────────────────────────────────────────────────

type fakeNonceStore struct{ seen map[string]struct{} }

func (f *fakeNonceStore) CheckAndSet(_ context.Context, nonce string, _ time.Duration) (bool, error) {
	if _, exists := f.seen[nonce]; exists {
		return true, nil
	}
	f.seen[nonce] = struct{}{}
	return false, nil
}

// fakeAuthState is exercised by both the handler's background goroutine
// (Knock spawns one to await Telegram confirmation) and the test goroutine
// polling via require.Eventually, so its maps need their own lock — the real
// authstate.Store gets this for free from Redis's per-command atomicity.
type fakeAuthState struct {
	mu              sync.Mutex
	passcodePending map[string]string
	matrixPending   map[string]string
}

func (f *fakeAuthState) SetAwaitingTelegram(_ context.Context, _ string, _ context.CancelFunc, _ time.Duration) error {
	return nil
}
func (f *fakeAuthState) IsAwaitingTelegram(_ context.Context, _ string) (bool, error) {
	return false, nil
}
func (f *fakeAuthState) TransitionToPasscodePending(_ context.Context, ip, flow string, _ time.Duration) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.passcodePending == nil {
		f.passcodePending = make(map[string]string)
	}
	f.passcodePending[ip] = flow
	return nil
}
func (f *fakeAuthState) GetPasscodePending(_ context.Context, ip string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	v, ok := f.passcodePending[ip]
	if !ok {
		return "", authstate.ErrNoState
	}
	return v, nil
}
func (f *fakeAuthState) SetMatrixPending(_ context.Context, ip, gridID string, _ time.Duration) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.matrixPending == nil {
		f.matrixPending = make(map[string]string)
	}
	f.matrixPending[ip] = gridID
	return nil
}
func (f *fakeAuthState) GetMatrixPending(_ context.Context, ip string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	v, ok := f.matrixPending[ip]
	if !ok {
		return "", authstate.ErrNoState
	}
	return v, nil
}
func (f *fakeAuthState) DeleteAll(_ context.Context, ip string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.passcodePending, ip)
	delete(f.matrixPending, ip)
}

type noopWAF struct{}

func (n *noopWAF) OpenWindow(_ context.Context, _ string) error           { return nil }
func (n *noopWAF) OpenWindowForPath(_ context.Context, _, _ string) error { return nil }
func (n *noopWAF) CloseWindow(_ context.Context) error                    { return nil }

type noopGeoIP struct{}

func (n *noopGeoIP) CountryCode(_ string) (string, error) { return "FR", nil }

type noopTelegram struct{}

func (n *noopTelegram) SendKnockNotification(_ context.Context, _, _ string, _ time.Duration) (*telegram.KnockNotification, error) {
	ch := make(chan struct{}, 1)
	return &telegram.KnockNotification{
		ConfirmCh: ch,
		Cancel:    func() {},
	}, nil
}

type stubPasscodeService struct {
	validateErr error
}

func (s *stubPasscodeService) ValidatePasscode(_ context.Context, _, _ string) (interface{}, error) {
	return nil, s.validateErr
}
func (s *stubPasscodeService) CreatePasscode(_ context.Context, _ interface{}) error { return nil }
func (s *stubPasscodeService) CreateRootPasscode(_ context.Context, _ interface{}, _ interface{}) error {
	return nil
}
func (s *stubPasscodeService) GenerateGrid(_ context.Context) (interface{}, error) { return nil, nil }
func (s *stubPasscodeService) VerifyMatrixChallenge(_ context.Context, _, _ string) error {
	return fortisErrors.ErrUnauthorized
}
func (s *stubPasscodeService) GetPasscodeByUUID(_ context.Context, _ uuid.UUID) (interface{}, error) {
	return nil, nil
}
func (s *stubPasscodeService) GetPasscodeByName(_ context.Context, _ string) (interface{}, error) {
	return nil, nil
}
func (s *stubPasscodeService) GetRootPasscode(_ context.Context) (interface{}, error) {
	return nil, fortisErrors.ErrNotFound
}
func (s *stubPasscodeService) DeletePasscode(_ context.Context, _ uuid.UUID) error { return nil }

// ── App builder ───────────────────────────────────────────────────────────────

func buildTestApp(t *testing.T, state *fakeAuthState) *fiber.App {
	t.Helper()
	nonces := &fakeNonceStore{seen: make(map[string]struct{})}
	verifier := knock.NewVerifier(testKnockKey, 30, nonces)
	jwtSigner := jwtpkg.NewSigner(testJWTKey, "fortis-test", 15*time.Minute, 240*time.Hour)

	h := &handlers.Handler{
		PasscodeService: nil, // not needed for ghost-path tests
		SessionService:  nil,
		WAF:             &noopWAF{},
		Telegram:        &noopTelegram{},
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
	return app
}

func sign(ts string) string {
	mac := hmac.New(sha256.New, testKnockKey)
	fmt.Fprint(mac, ts)
	return hex.EncodeToString(mac.Sum(nil))
}

func assertGhost(t *testing.T, resp *http.Response) {
	t.Helper()
	assert.Equal(t, http.StatusNotFound, resp.StatusCode, "expected ghost 404")
}

func jsonBody(t *testing.T, v any) *bytes.Reader {
	t.Helper()
	b, err := json.Marshal(v)
	require.NoError(t, err)
	return bytes.NewReader(b)
}

// ── Zero-leakage matrix ───────────────────────────────────────────────────────

func TestGhost_KnockEmptyBody(t *testing.T) {
	app := buildTestApp(t, &fakeAuthState{})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/knock", nil)
	resp, err := app.Test(req, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)
	assertGhost(t, resp)
}

func TestGhost_KnockWrongHMAC(t *testing.T) {
	app := buildTestApp(t, &fakeAuthState{})
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/knock",
		jsonBody(t, map[string]string{
			"signature": "aabbccddeeff00112233445566778899aabbccddeeff00112233445566778899",
			"timestamp": ts,
		}))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)
	assertGhost(t, resp)
}

func TestGhost_KnockExpiredTimestamp(t *testing.T) {
	app := buildTestApp(t, &fakeAuthState{})
	old := strconv.FormatInt(time.Now().Add(-60*time.Second).Unix(), 10)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/knock",
		jsonBody(t, map[string]string{"signature": sign(old), "timestamp": old}))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)
	assertGhost(t, resp)
}

func TestGhost_KnockReplay(t *testing.T) {
	app := buildTestApp(t, &fakeAuthState{})
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	body := jsonBody(t, map[string]string{"signature": sign(ts), "timestamp": ts})

	req1 := httptest.NewRequest(http.MethodPost, "/api/v1/auth/knock", body)
	req1.Header.Set("Content-Type", "application/json")
	resp1, err := app.Test(req1, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)
	assert.Equal(t, http.StatusAccepted, resp1.StatusCode, "first knock should be 202")

	// replay the same signature
	body2 := jsonBody(t, map[string]string{"signature": sign(ts), "timestamp": ts})
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/auth/knock", body2)
	req2.Header.Set("Content-Type", "application/json")
	resp2, err := app.Test(req2, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)
	assertGhost(t, resp2)
}

func TestGhost_PasscodeLoginNoKnockState(t *testing.T) {
	app := buildTestApp(t, &fakeAuthState{})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/passcode-login",
		jsonBody(t, map[string]string{"name": "fortis-root", "passcode": "secret"}))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)
	assertGhost(t, resp)
}

func TestGhost_MatrixVerifyNoState(t *testing.T) {
	app := buildTestApp(t, &fakeAuthState{})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/matrix-verify",
		jsonBody(t, map[string]string{"grid_id": uuid.New().String(), "response": "ABCD"}))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)
	assertGhost(t, resp)
}

func TestGhost_LogoutNoCookie(t *testing.T) {
	app := buildTestApp(t, &fakeAuthState{})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	resp, err := app.Test(req, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)
	assertGhost(t, resp)
}

func TestGhost_LogoutExpiredCookie(t *testing.T) {
	app := buildTestApp(t, &fakeAuthState{})
	expiredSigner := jwtpkg.NewSigner(testJWTKey, "fortis-test", -1*time.Second, 240*time.Hour)
	token, err := expiredSigner.SignAccess(uuid.New(), uuid.New())
	require.NoError(t, err)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	req.AddCookie(&http.Cookie{Name: authmw.CookieName, Value: token})
	resp, err := app.Test(req, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)
	assertGhost(t, resp)
}

func TestGhost_WrongMethodOnRealRoute(t *testing.T) {
	// Fiber's router generates a 405 (with an Allow header) for a path that
	// matches a real route but not the requested method — before any
	// route-specific middleware, including RequireSession, ever runs. That
	// would confirm a route's existence (and its allowed methods) to a caller
	// who hasn't proven anything, so it must be normalized to look identical
	// to hitting a genuinely unknown route.
	app := buildTestApp(t, &fakeAuthState{})

	wrongMethod := httptest.NewRequest(http.MethodGet, "/api/v1/auth/knock", nil)
	wrongMethodResp, err := app.Test(wrongMethod, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)

	unknown := httptest.NewRequest(http.MethodGet, "/api/v1/auth/this-route-does-not-exist", nil)
	unknownResp, err := app.Test(unknown, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)

	assertGhost(t, wrongMethodResp)
	assert.Empty(t, wrongMethodResp.Header.Get("Allow"), "must not leak the route's allowed methods")
	assert.Equal(t, unknownResp.StatusCode, wrongMethodResp.StatusCode, "wrong-method and unknown-route must be indistinguishable")
}

// ── State machine — cannot skip steps ────────────────────────────────────────

func TestStateSkip_PasscodeLoginBeforeKnock(t *testing.T) {
	// No state set for this IP — must ghost
	app := buildTestApp(t, &fakeAuthState{})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/passcode-login",
		jsonBody(t, map[string]string{"name": "root", "passcode": "pw"}))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)
	assertGhost(t, resp)
}

func TestStateSkip_MatrixVerifyBeforeNPKnock(t *testing.T) {
	app := buildTestApp(t, &fakeAuthState{})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/matrix-verify",
		jsonBody(t, map[string]string{"grid_id": "some-id", "response": "ABCD"}))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)
	assertGhost(t, resp)
}
