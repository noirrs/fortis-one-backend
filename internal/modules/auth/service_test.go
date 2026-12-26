package auth

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	authModels "github.com/noirrs/fortis-one-backend/internal/modules/auth/models"
	passcodeModels "github.com/noirrs/fortis-one-backend/internal/modules/passcode/models"
	. "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ── Fake SessionRepository ─────────────────────────────────────────────────────

type fakeSessionRepo struct {
	byUUID map[uuid.UUID]*authModels.Session
}

func newFakeSessionRepo() *fakeSessionRepo {
	return &fakeSessionRepo{byUUID: make(map[uuid.UUID]*authModels.Session)}
}

func (f *fakeSessionRepo) CreateSession(_ context.Context, s *authModels.Session) error {
	if s.UUID == uuid.Nil {
		s.UUID = uuid.New()
	}
	f.byUUID[s.UUID] = s
	return nil
}
func (f *fakeSessionRepo) GetSessionByUUID(_ context.Context, id uuid.UUID) (*authModels.Session, error) {
	return f.byUUID[id], nil
}
func (f *fakeSessionRepo) DeleteSessionByUUID(_ context.Context, id uuid.UUID) error {
	delete(f.byUUID, id)
	return nil
}
func (f *fakeSessionRepo) DeleteSessionsByPasscodeID(_ context.Context, passcodeID uuid.UUID) error {
	for k, s := range f.byUUID {
		if s.PasscodeID == passcodeID {
			delete(f.byUUID, k)
		}
	}
	return nil
}
func (f *fakeSessionRepo) RotateRefreshToken(_ context.Context, sessionID, newJTI uuid.UUID) error {
	s, ok := f.byUUID[sessionID]
	if !ok {
		return ErrNotFound
	}
	s.RefreshTokenID = newJTI
	return nil
}

var _ SessionRepository = (*fakeSessionRepo)(nil)

// ── Fake PasscodeLookup ────────────────────────────────────────────────────────

type fakePasscodeLookup struct {
	byUUID map[uuid.UUID]*passcodeModels.Passcode
}

func (f *fakePasscodeLookup) GetPasscodeByUUID(_ context.Context, id uuid.UUID) (*passcodeModels.Passcode, error) {
	p, ok := f.byUUID[id]
	if !ok {
		return nil, ErrNotFound
	}
	return p, nil
}

var _ PasscodeLookup = (*fakePasscodeLookup)(nil)

// ── Test helpers ───────────────────────────────────────────────────────────────

const (
	testIP = "1.2.3.4"
	testUA = "test-agent"
)

func newLiveSession(repo *fakeSessionRepo, passcodeID uuid.UUID) *authModels.Session {
	s := &authModels.Session{
		PasscodeID: passcodeID,
		LoginIP:    testIP,
		UserAgent:  testUA,
		ExpiresAt:  time.Now().Add(24 * time.Hour),
	}
	_ = repo.CreateSession(context.Background(), s)
	return s
}

// ── Tests ────────────────────────────────────────────────────────────────────

func TestValidateSession_NoPasscodeLookupWired_SkipsPasscodeCheck(t *testing.T) {
	repo := newFakeSessionRepo()
	svc := NewSessionService(repo, nil)
	session := newLiveSession(repo, uuid.New())

	got, err := svc.ValidateSession(context.Background(), session.UUID, testIP, testUA)
	require.NoError(t, err)
	assert.Equal(t, session.UUID, got.UUID)
}

func TestValidateSession_PasscodeStillValid_Succeeds(t *testing.T) {
	repo := newFakeSessionRepo()
	svc := NewSessionService(repo, nil)

	passcodeID := uuid.New()
	future := time.Now().Add(48 * time.Hour)
	lookup := &fakePasscodeLookup{byUUID: map[uuid.UUID]*passcodeModels.Passcode{
		passcodeID: {ExpiresAt: &future},
	}}
	svc.SetPasscodeLookup(lookup)

	session := newLiveSession(repo, passcodeID)

	got, err := svc.ValidateSession(context.Background(), session.UUID, testIP, testUA)
	require.NoError(t, err)
	assert.Equal(t, session.UUID, got.UUID)
}

func TestValidateSession_RootPasscodeNoExpiry_Succeeds(t *testing.T) {
	repo := newFakeSessionRepo()
	svc := NewSessionService(repo, nil)

	passcodeID := uuid.New()
	lookup := &fakePasscodeLookup{byUUID: map[uuid.UUID]*passcodeModels.Passcode{
		passcodeID: {ExpiresAt: nil}, // root passcodes never expire
	}}
	svc.SetPasscodeLookup(lookup)

	session := newLiveSession(repo, passcodeID)

	_, err := svc.ValidateSession(context.Background(), session.UUID, testIP, testUA)
	require.NoError(t, err)
}

func TestValidateSession_PasscodeExpired_Unauthorized(t *testing.T) {
	repo := newFakeSessionRepo()
	svc := NewSessionService(repo, nil)

	passcodeID := uuid.New()
	past := time.Now().Add(-time.Hour)
	lookup := &fakePasscodeLookup{byUUID: map[uuid.UUID]*passcodeModels.Passcode{
		passcodeID: {ExpiresAt: &past},
	}}
	svc.SetPasscodeLookup(lookup)

	// Session itself is still well within its own TTL — only the backing passcode
	// has expired. Without the passcode re-check this would otherwise succeed.
	session := newLiveSession(repo, passcodeID)

	_, err := svc.ValidateSession(context.Background(), session.UUID, testIP, testUA)
	assert.ErrorIs(t, err, ErrUnauthorized)
}

func TestValidateSession_PasscodeDeleted_Unauthorized(t *testing.T) {
	repo := newFakeSessionRepo()
	svc := NewSessionService(repo, nil)

	// PasscodeID does not exist in the lookup at all — simulates a passcode
	// deleted out from under a still-live session (e.g. a race with the
	// cascade-revoke on delete, or any other path that missed revocation).
	lookup := &fakePasscodeLookup{byUUID: map[uuid.UUID]*passcodeModels.Passcode{}}
	svc.SetPasscodeLookup(lookup)

	session := newLiveSession(repo, uuid.New())

	_, err := svc.ValidateSession(context.Background(), session.UUID, testIP, testUA)
	assert.ErrorIs(t, err, ErrUnauthorized)
}

func TestValidateSession_IPMismatch_Unauthorized(t *testing.T) {
	repo := newFakeSessionRepo()
	svc := NewSessionService(repo, nil)
	session := newLiveSession(repo, uuid.New())

	_, err := svc.ValidateSession(context.Background(), session.UUID, "9.9.9.9", testUA)
	assert.ErrorIs(t, err, ErrUnauthorized)
}

func TestCreateSession_SeedsRefreshTokenID(t *testing.T) {
	repo := newFakeSessionRepo()
	svc := NewSessionService(repo, nil)

	p := &passcodeModels.Passcode{Name: "n", AccessLevel: passcodeModels.AccessLevelRoot, Location: "GLOBAL"}
	p.UUID = uuid.New()

	s, err := svc.CreateSession(context.Background(), p, testIP, testUA, "DE")
	require.NoError(t, err)
	assert.NotEqual(t, uuid.Nil, s.RefreshTokenID)
}

func TestRotateRefreshToken_UpdatesJTI_KeepsExpiry(t *testing.T) {
	repo := newFakeSessionRepo()
	svc := NewSessionService(repo, nil)

	p := &passcodeModels.Passcode{Name: "n", AccessLevel: passcodeModels.AccessLevelRoot, Location: "GLOBAL"}
	p.UUID = uuid.New()

	s, err := svc.CreateSession(context.Background(), p, testIP, testUA, "DE")
	require.NoError(t, err)
	originalExpiry := s.ExpiresAt
	originalJTI := s.RefreshTokenID
	newJTI := uuid.New()

	require.NoError(t, svc.RotateRefreshToken(context.Background(), s.UUID, newJTI))

	got, err := svc.GetSessionByUUID(context.Background(), s.UUID)
	require.NoError(t, err)
	assert.Equal(t, newJTI, got.RefreshTokenID)
	assert.NotEqual(t, originalJTI, got.RefreshTokenID)
	assert.WithinDuration(t, originalExpiry, got.ExpiresAt, time.Second) // expiry unchanged
}

func TestRotateRefreshToken_RejectsNilArgs(t *testing.T) {
	repo := newFakeSessionRepo()
	svc := NewSessionService(repo, nil)

	assert.ErrorIs(t, svc.RotateRefreshToken(context.Background(), uuid.Nil, uuid.New()), ErrInvalidInput)
	assert.ErrorIs(t, svc.RotateRefreshToken(context.Background(), uuid.New(), uuid.Nil), ErrInvalidInput)
}
