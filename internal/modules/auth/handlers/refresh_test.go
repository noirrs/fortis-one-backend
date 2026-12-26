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
	authmw "github.com/noirrs/fortis-one-backend/internal/modules/auth/middleware"
	authModels "github.com/noirrs/fortis-one-backend/internal/modules/auth/models"
	passcodeModels "github.com/noirrs/fortis-one-backend/internal/modules/passcode/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// refreshSetup builds an app around a shared session service, creates one live
// session, and returns the app, the session, and a refresh cookie carrying that
// session's current refresh-token jti. IP "0.0.0.0" / empty UA match a bare
// httptest request (same convention as sessionCookieFor).
func refreshSetup(t *testing.T) (*fiber.App, *authModels.Session, *http.Cookie) {
	t.Helper()
	svc := newRecordingPasscodeService()
	sessionSvc := newFakeSessionService()

	requester := &passcodeModels.Passcode{Name: "root-1", AccessLevel: passcodeModels.AccessLevelRoot, Location: "FR"}
	requester.UUID = uuid.New()
	svc.byUUID[requester.UUID] = requester

	app, _ := buildFullApp(t, svc, sessionSvc, newControllableTelegram())

	session, err := sessionSvc.CreateSession(context.Background(), requester, "0.0.0.0", "", "FR")
	require.NoError(t, err)

	cookie := refreshCookieFor(t, session, requester.UUID, session.RefreshTokenID)
	return app, session, cookie
}

func refreshCookieFor(t *testing.T, session *authModels.Session, passcodeID, jti uuid.UUID) *http.Cookie {
	t.Helper()
	signer := jwtpkg.NewSigner(testJWTKey, "fortis-test", 15*time.Minute, 240*time.Hour)
	token, err := signer.SignRefresh(session.UUID, passcodeID, jti, time.Hour)
	require.NoError(t, err)
	return &http.Cookie{Name: authmw.RefreshCookieName, Value: token}
}

func postRefresh(t *testing.T, app *fiber.App, cookie *http.Cookie) *http.Response {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", nil)
	if cookie != nil {
		req.AddCookie(cookie)
	}
	resp, err := app.Test(req, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)
	return resp
}

func TestRefresh_RotatesBothCookies(t *testing.T) {
	app, _, refreshCookie := refreshSetup(t)

	resp := postRefresh(t, app, refreshCookie)
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var haveAccess bool
	var newRefresh *http.Cookie
	for _, ck := range resp.Cookies() {
		switch ck.Name {
		case authmw.CookieName:
			haveAccess = true
		case authmw.RefreshCookieName:
			newRefresh = ck
		}
	}
	assert.True(t, haveAccess, "a fresh access cookie must be issued")
	require.NotNil(t, newRefresh, "a rotated refresh cookie must be issued")
	assert.NotEqual(t, refreshCookie.Value, newRefresh.Value, "refresh token must be rotated")
	assert.Equal(t, "/api/v1/auth/refresh", newRefresh.Path)
}

func TestRefresh_ReplayOldToken_RevokesSession(t *testing.T) {
	app, _, original := refreshSetup(t)

	// First refresh rotates successfully.
	r1 := postRefresh(t, app, original)
	require.Equal(t, http.StatusOK, r1.StatusCode)

	var rotated *http.Cookie
	for _, ck := range r1.Cookies() {
		if ck.Name == authmw.RefreshCookieName {
			rotated = ck
		}
	}
	require.NotNil(t, rotated)

	// Replaying the ORIGINAL (now-rotated) token trips reuse detection → ghost.
	r2 := postRefresh(t, app, original)
	assertGhost(t, r2)

	// And the session is revoked, so even the freshly rotated token now fails.
	r3 := postRefresh(t, app, &http.Cookie{Name: authmw.RefreshCookieName, Value: rotated.Value})
	assertGhost(t, r3)
}

func TestRefresh_MissingCookie_Ghost(t *testing.T) {
	app, _, _ := refreshSetup(t)
	assertGhost(t, postRefresh(t, app, nil))
}

func TestRefresh_AccessTokenRejected_Ghost(t *testing.T) {
	app, session, _ := refreshSetup(t)

	// Present an access token in the refresh-cookie slot → wrong typ → ghost.
	signer := jwtpkg.NewSigner(testJWTKey, "fortis-test", 15*time.Minute, 240*time.Hour)
	access, err := signer.SignAccess(session.UUID, session.PasscodeID)
	require.NoError(t, err)

	resp := postRefresh(t, app, &http.Cookie{Name: authmw.RefreshCookieName, Value: access})
	assertGhost(t, resp)
}

func TestLogout_ClearsRefreshCookie(t *testing.T) {
	svc := newRecordingPasscodeService()
	sessionSvc := newFakeSessionService()

	requester := &passcodeModels.Passcode{Name: "root-1", AccessLevel: passcodeModels.AccessLevelRoot, Location: "FR"}
	requester.UUID = uuid.New()
	svc.byUUID[requester.UUID] = requester

	app, _ := buildFullApp(t, svc, sessionSvc, newControllableTelegram())
	accessCookie := sessionCookieFor(t, sessionSvc, requester)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	req.AddCookie(accessCookie)
	resp, err := app.Test(req, fiber.TestConfig{Timeout: 2 * time.Second})
	require.NoError(t, err)
	require.Equal(t, http.StatusNoContent, resp.StatusCode)

	var refreshCleared bool
	for _, ck := range resp.Cookies() {
		if ck.Name == authmw.RefreshCookieName && (ck.MaxAge < 0 || ck.Expires.Before(time.Now())) {
			refreshCleared = true
			assert.Equal(t, "/api/v1/auth/refresh", ck.Path, "refresh cookie must be cleared on its scoped path")
		}
	}
	assert.True(t, refreshCleared, "logout must expire the refresh cookie on its scoped path")
}

func TestRefresh_UnknownSession_Ghost(t *testing.T) {
	app, _, _ := refreshSetup(t)

	// A validly-signed refresh token for a session that does not exist.
	phantom := &authModels.Session{}
	phantom.UUID = uuid.New()
	cookie := refreshCookieFor(t, phantom, uuid.New(), uuid.New())

	assertGhost(t, postRefresh(t, app, cookie))
}
