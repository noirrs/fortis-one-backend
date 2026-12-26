//go:build integration

package auth_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	auth "github.com/noirrs/fortis-one-backend/internal/modules/auth"
	authModels "github.com/noirrs/fortis-one-backend/internal/modules/auth/models"
	"github.com/noirrs/fortis-one-backend/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newSessionRepo(t *testing.T) auth.SessionRepository {
	t.Helper()
	db := testutil.StartMongo(t, "fortis_test")
	return auth.NewSessionRepository(db, nil)
}

func makeSession(passcodeID uuid.UUID) *authModels.Session {
	s := &authModels.Session{
		PasscodeID: passcodeID,
		LoginIP:    "1.2.3.4",
		UserAgent:  "TestAgent/1.0",
		Location:   "FR",
		ExpiresAt:  time.Now().Add(24 * time.Hour),
	}
	s.BeforeCreate()
	return s
}

// ── CreateSession / GetSessionByUUID ─────────────────────────────────────────

func TestCreateSession_StoresAndRetrievable(t *testing.T) {
	repo := newSessionRepo(t)
	pid := uuid.New()
	s := makeSession(pid)

	err := repo.CreateSession(context.Background(), s)
	require.NoError(t, err)

	got, err := repo.GetSessionByUUID(context.Background(), s.UUID)
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, s.UUID, got.UUID)
	assert.Equal(t, pid, got.PasscodeID)
	assert.Equal(t, "1.2.3.4", got.LoginIP)
	assert.Equal(t, "TestAgent/1.0", got.UserAgent)
}

func TestGetSessionByUUID_NotFound_ReturnsNil(t *testing.T) {
	repo := newSessionRepo(t)

	got, err := repo.GetSessionByUUID(context.Background(), uuid.New())
	require.NoError(t, err)
	assert.Nil(t, got)
}

// ── DeleteSessionByUUID ───────────────────────────────────────────────────────

func TestDeleteSessionByUUID_RemovesRecord(t *testing.T) {
	repo := newSessionRepo(t)
	s := makeSession(uuid.New())
	require.NoError(t, repo.CreateSession(context.Background(), s))

	err := repo.DeleteSessionByUUID(context.Background(), s.UUID)
	require.NoError(t, err)

	got, err := repo.GetSessionByUUID(context.Background(), s.UUID)
	require.NoError(t, err)
	assert.Nil(t, got, "session must not exist after deletion")
}

func TestDeleteSessionByUUID_UnknownUUID_NoError(t *testing.T) {
	repo := newSessionRepo(t)
	err := repo.DeleteSessionByUUID(context.Background(), uuid.New())
	assert.NoError(t, err)
}

// ── DeleteSessionsByPasscodeID ────────────────────────────────────────────────

func TestDeleteSessionsByPasscodeID_RemovesAll(t *testing.T) {
	repo := newSessionRepo(t)
	pid := uuid.New()

	s1 := makeSession(pid)
	s2 := makeSession(pid)
	s3 := makeSession(uuid.New()) // different passcode

	require.NoError(t, repo.CreateSession(context.Background(), s1))
	require.NoError(t, repo.CreateSession(context.Background(), s2))
	require.NoError(t, repo.CreateSession(context.Background(), s3))

	err := repo.DeleteSessionsByPasscodeID(context.Background(), pid)
	require.NoError(t, err)

	got1, _ := repo.GetSessionByUUID(context.Background(), s1.UUID)
	got2, _ := repo.GetSessionByUUID(context.Background(), s2.UUID)
	got3, _ := repo.GetSessionByUUID(context.Background(), s3.UUID)

	assert.Nil(t, got1, "session 1 must be deleted")
	assert.Nil(t, got2, "session 2 must be deleted")
	assert.NotNil(t, got3, "session from different passcode must survive")
}

func TestDeleteSessionsByPasscodeID_UnknownID_NoError(t *testing.T) {
	repo := newSessionRepo(t)
	err := repo.DeleteSessionsByPasscodeID(context.Background(), uuid.New())
	assert.NoError(t, err)
}

// ── IP + UserAgent binding ────────────────────────────────────────────────────

func TestSession_IPAndUAStoredCorrectly(t *testing.T) {
	repo := newSessionRepo(t)
	s := makeSession(uuid.New())
	s.LoginIP = "203.0.113.5"
	s.UserAgent = "Mozilla/5.0 (Macintosh)"

	require.NoError(t, repo.CreateSession(context.Background(), s))

	got, err := repo.GetSessionByUUID(context.Background(), s.UUID)
	require.NoError(t, err)
	assert.Equal(t, "203.0.113.5", got.LoginIP)
	assert.Equal(t, "Mozilla/5.0 (Macintosh)", got.UserAgent)
}
