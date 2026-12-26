package jwt

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	testKey        = []byte("test-signing-key-at-least-32bytes!")
	testIssuer     = "fortis-test"
	testTTL        = 15 * time.Minute
	testRefreshTTL = 240 * time.Hour
)

func newTestSigner() *Signer {
	return NewSigner(testKey, testIssuer, testTTL, testRefreshTTL)
}

func TestSign_Verify_RoundTrip(t *testing.T) {
	s := newTestSigner()
	sessionID := uuid.New()
	passcodeID := uuid.New()

	token, err := s.SignAccess(sessionID, passcodeID)
	require.NoError(t, err)
	assert.NotEmpty(t, token)

	claims, err := s.VerifyAccess(token)
	require.NoError(t, err)
	assert.Equal(t, sessionID, claims.SessionID)
	assert.Equal(t, passcodeID, claims.PasscodeID)
}

func TestVerify_ExpiredToken(t *testing.T) {
	s := NewSigner(testKey, testIssuer, -1*time.Second, testRefreshTTL) // already expired
	token, err := s.SignAccess(uuid.New(), uuid.New())
	require.NoError(t, err)

	_, err = s.VerifyAccess(token)
	assert.ErrorIs(t, err, ErrInvalidToken)
}

func TestVerify_WrongKey(t *testing.T) {
	signer := newTestSigner()
	verifier := NewSigner([]byte("completely-different-key-here!!"), testIssuer, testTTL, testRefreshTTL)

	token, err := signer.SignAccess(uuid.New(), uuid.New())
	require.NoError(t, err)

	_, err = verifier.VerifyAccess(token)
	assert.ErrorIs(t, err, ErrInvalidToken)
}

func TestVerify_WrongIssuer(t *testing.T) {
	signer := newTestSigner()
	verifier := NewSigner(testKey, "other-issuer", testTTL, testRefreshTTL)

	token, err := signer.SignAccess(uuid.New(), uuid.New())
	require.NoError(t, err)

	_, err = verifier.VerifyAccess(token)
	assert.ErrorIs(t, err, ErrInvalidToken)
}

func TestVerify_TamperedPayload(t *testing.T) {
	s := newTestSigner()
	token, err := s.SignAccess(uuid.New(), uuid.New())
	require.NoError(t, err)

	// JWT is header.payload.signature — tamper with the payload segment
	parts := strings.Split(token, ".")
	require.Len(t, parts, 3)
	parts[1] = parts[1] + "tampered"
	tampered := strings.Join(parts, ".")

	_, err = s.VerifyAccess(tampered)
	assert.ErrorIs(t, err, ErrInvalidToken)
}

func TestVerify_EmptyToken(t *testing.T) {
	s := newTestSigner()
	_, err := s.VerifyAccess("")
	assert.ErrorIs(t, err, ErrInvalidToken)
}

func TestVerify_GarbageToken(t *testing.T) {
	s := newTestSigner()
	_, err := s.VerifyAccess("not.a.jwt")
	assert.ErrorIs(t, err, ErrInvalidToken)
}

func TestAccessToken_TypeAndVerify(t *testing.T) {
	s := newTestSigner()
	sid, pid := uuid.New(), uuid.New()

	tok, err := s.SignAccess(sid, pid)
	require.NoError(t, err)

	claims, err := s.VerifyAccess(tok)
	require.NoError(t, err)
	assert.Equal(t, TokenTypeAccess, claims.Type)
	assert.Equal(t, sid, claims.SessionID)

	// An access token must be rejected by VerifyRefresh.
	_, err = s.VerifyRefresh(tok)
	assert.ErrorIs(t, err, ErrInvalidToken)
}

func TestRefreshToken_CarriesJTI_AndTypeIsolation(t *testing.T) {
	s := newTestSigner()
	sid, pid, jti := uuid.New(), uuid.New(), uuid.New()

	tok, err := s.SignRefresh(sid, pid, jti, time.Hour)
	require.NoError(t, err)

	claims, err := s.VerifyRefresh(tok)
	require.NoError(t, err)
	assert.Equal(t, TokenTypeRefresh, claims.Type)
	assert.Equal(t, jti, claims.TokenID)
	assert.Equal(t, sid, claims.SessionID)

	// A refresh token must be rejected by VerifyAccess.
	_, err = s.VerifyAccess(tok)
	assert.ErrorIs(t, err, ErrInvalidToken)
}

func TestRefreshToken_ExpiredRejected(t *testing.T) {
	s := newTestSigner()
	tok, err := s.SignRefresh(uuid.New(), uuid.New(), uuid.New(), -1*time.Second)
	require.NoError(t, err)
	_, err = s.VerifyRefresh(tok)
	assert.ErrorIs(t, err, ErrInvalidToken)
}

func TestVerifyRefresh_RejectsNilJTI(t *testing.T) {
	s := newTestSigner()
	// A refresh-typed token with a nil jti must be rejected.
	tok, err := s.SignRefresh(uuid.New(), uuid.New(), uuid.Nil, time.Hour)
	require.NoError(t, err)
	_, err = s.VerifyRefresh(tok)
	assert.ErrorIs(t, err, ErrInvalidClaims)
}

func TestRefreshTTL_Exposed(t *testing.T) {
	s := newTestSigner()
	assert.Equal(t, testRefreshTTL, s.RefreshTTL())
}
