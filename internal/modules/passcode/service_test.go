package passcode

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
	"github.com/noirrs/fortis-one-backend/internal/core/security/crypto/argon2id"
	"github.com/noirrs/fortis-one-backend/internal/core/security/crypto/pepper"
	"github.com/noirrs/fortis-one-backend/internal/core/security/matrix"
	"github.com/noirrs/fortis-one-backend/internal/modules/passcode/models"
	. "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	"github.com/noirrs/fortis-one-backend/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ── Fake repository ───────────────────────────────────────────────────────────

type fakePasscodeRepo struct {
	byUUID              map[uuid.UUID]*models.Passcode
	byName              map[string]*models.Passcode
	createErr           error
	getByUUIDErr        error
	getByNameErr        error
	getByAccessLevelErr error
	deleteErr           error
	incrementErr        error
	incrementCalls      []uuid.UUID
}

func newFakeRepo() *fakePasscodeRepo {
	return &fakePasscodeRepo{
		byUUID: make(map[uuid.UUID]*models.Passcode),
		byName: make(map[string]*models.Passcode),
	}
}

func (f *fakePasscodeRepo) CreatePasscode(_ context.Context, p *models.Passcode) error {
	if f.createErr != nil {
		return f.createErr
	}
	if p.UUID == uuid.Nil {
		p.UUID = uuid.New()
	}
	if _, exists := f.byName[p.Name]; exists {
		return ErrPasscodeAlreadyExists
	}
	f.byUUID[p.UUID] = p
	f.byName[p.Name] = p
	return nil
}

func (f *fakePasscodeRepo) GetPasscodeByUUID(_ context.Context, id uuid.UUID) (*models.Passcode, error) {
	if f.getByUUIDErr != nil {
		return nil, f.getByUUIDErr
	}
	return f.byUUID[id], nil
}

func (f *fakePasscodeRepo) GetPasscodeByName(_ context.Context, name string) (*models.Passcode, error) {
	if f.getByNameErr != nil {
		return nil, f.getByNameErr
	}
	return f.byName[name], nil
}

func (f *fakePasscodeRepo) GetPasscodeByAccessLevel(_ context.Context, level models.AccessLevel) ([]*models.Passcode, error) {
	if f.getByAccessLevelErr != nil {
		return nil, f.getByAccessLevelErr
	}
	var result []*models.Passcode
	for _, p := range f.byUUID {
		if p.AccessLevel == level {
			result = append(result, p)
		}
	}
	return result, nil
}

func (f *fakePasscodeRepo) DeletePasscodeByUUID(_ context.Context, id uuid.UUID) error {
	if f.deleteErr != nil {
		return f.deleteErr
	}
	if p, ok := f.byUUID[id]; ok {
		delete(f.byName, p.Name)
		delete(f.byUUID, id)
	}
	return nil
}

func (f *fakePasscodeRepo) IncrementUsedCount(_ context.Context, id uuid.UUID) error {
	f.incrementCalls = append(f.incrementCalls, id)
	if f.incrementErr != nil {
		return f.incrementErr
	}
	if p, ok := f.byUUID[id]; ok {
		p.UsedCount++
	}
	return nil
}

// ── Fake session revoker ──────────────────────────────────────────────────────

type fakeSessionRevoker struct {
	revokedFor []uuid.UUID
	err        error
}

func (f *fakeSessionRevoker) RevokeSessionsByPasscodeID(_ context.Context, passcodeID uuid.UUID) error {
	f.revokedFor = append(f.revokedFor, passcodeID)
	return f.err
}

// ── Test service builder ──────────────────────────────────────────────────────

var testPepper = []byte("test-pepper-value")

func newTestService(repo PasscodeRepository) PasscodeService {
	return newTestServiceWithRevoker(repo, nil)
}

func newTestServiceWithRevoker(repo PasscodeRepository, revoker SessionRevoker) PasscodeService {
	return NewPasscodeService(
		repo,
		validator.New(),
		nil, // logger is nil-safe
		testutil.FastArgon2Cfg(),
		matrix.NewRedisGridStore(nil), // not invoked by the paths under test
		testPepper,
		revoker,
	)
}

func futureTime(d time.Duration) *time.Time {
	t := time.Now().Add(d)
	return &t
}

func pastTime(d time.Duration) *time.Time {
	t := time.Now().Add(-d)
	return &t
}

// ── CreatePasscode ────────────────────────────────────────────────────────────

func TestCreatePasscode_Success(t *testing.T) {
	repo := newFakeRepo()
	svc := newTestService(repo)

	creator := &models.Passcode{AccessLevel: models.AccessLevelAdmin, ExpiresAt: futureTime(24 * time.Hour)}
	creator.UUID = uuid.New()
	repo.byUUID[creator.UUID] = creator

	p := &models.Passcode{
		Name:              "new-passcode",
		CreatedBy:         creator.UUID,
		AccessLevel:       models.AccessLevelRead,
		EncryptedPasscode: "raw-secret",
		ExpiresAt:         futureTime(48 * time.Hour),
		Location:          "FR",
	}

	err := svc.CreatePasscode(context.Background(), p)
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(p.EncryptedPasscode, "$argon2id$"), "passcode must be hashed before storage")
	assert.Equal(t, "argon2id", p.EncryptionType)
}

func TestCreatePasscode_RejectsRootAccessLevel(t *testing.T) {
	repo := newFakeRepo()
	svc := newTestService(repo)

	p := &models.Passcode{
		Name: "root-level-passcode", AccessLevel: models.AccessLevelRoot, CreatedBy: uuid.New(),
		EncryptedPasscode: "raw", ExpiresAt: futureTime(time.Hour), Location: "FR",
	}
	err := svc.CreatePasscode(context.Background(), p)
	assert.ErrorIs(t, err, ErrForbidden)
}

func TestCreatePasscode_RejectsMissingCreatedBy(t *testing.T) {
	repo := newFakeRepo()
	svc := newTestService(repo)

	p := &models.Passcode{
		Name: "x", AccessLevel: models.AccessLevelRead, CreatedBy: uuid.Nil,
		EncryptedPasscode: "raw", ExpiresAt: futureTime(time.Hour), Location: "FR",
	}
	err := svc.CreatePasscode(context.Background(), p)
	assert.ErrorIs(t, err, ErrInvalidInput)
}

func TestCreatePasscode_RejectsUnknownCreator(t *testing.T) {
	repo := newFakeRepo()
	svc := newTestService(repo)

	p := &models.Passcode{
		Name: "x", AccessLevel: models.AccessLevelRead, CreatedBy: uuid.New(),
		EncryptedPasscode: "raw", ExpiresAt: futureTime(time.Hour), Location: "FR",
	}
	err := svc.CreatePasscode(context.Background(), p)
	assert.ErrorIs(t, err, ErrInvalidInput)
}

func TestCreatePasscode_RejectsExpiredCreator(t *testing.T) {
	repo := newFakeRepo()
	svc := newTestService(repo)

	creator := &models.Passcode{AccessLevel: models.AccessLevelAdmin, ExpiresAt: pastTime(time.Hour)}
	creator.UUID = uuid.New()
	repo.byUUID[creator.UUID] = creator

	p := &models.Passcode{
		Name: "expired-creator-child", AccessLevel: models.AccessLevelRead, CreatedBy: creator.UUID,
		EncryptedPasscode: "raw", ExpiresAt: futureTime(time.Hour), Location: "FR",
	}
	err := svc.CreatePasscode(context.Background(), p)
	assert.ErrorIs(t, err, ErrUnauthorized)
}

func TestCreatePasscode_RejectsNonAdminCreator(t *testing.T) {
	repo := newFakeRepo()
	svc := newTestService(repo)

	creator := &models.Passcode{AccessLevel: models.AccessLevelWrite, ExpiresAt: futureTime(time.Hour)}
	creator.UUID = uuid.New()
	repo.byUUID[creator.UUID] = creator

	p := &models.Passcode{
		Name: "non-admin-creator-child", AccessLevel: models.AccessLevelRead, CreatedBy: creator.UUID,
		EncryptedPasscode: "raw", ExpiresAt: futureTime(time.Hour), Location: "FR",
	}
	err := svc.CreatePasscode(context.Background(), p)
	assert.ErrorIs(t, err, ErrForbidden)
}

func TestCreatePasscode_RejectsMissingExpiry(t *testing.T) {
	repo := newFakeRepo()
	svc := newTestService(repo)

	creator := &models.Passcode{AccessLevel: models.AccessLevelAdmin, ExpiresAt: futureTime(time.Hour)}
	creator.UUID = uuid.New()
	repo.byUUID[creator.UUID] = creator

	p := &models.Passcode{
		Name: "x", AccessLevel: models.AccessLevelRead, CreatedBy: creator.UUID,
		EncryptedPasscode: "raw", ExpiresAt: nil, Location: "FR",
	}
	err := svc.CreatePasscode(context.Background(), p)
	assert.ErrorIs(t, err, ErrInvalidInput)
}

func TestCreatePasscode_RejectsPastExpiry(t *testing.T) {
	repo := newFakeRepo()
	svc := newTestService(repo)

	creator := &models.Passcode{AccessLevel: models.AccessLevelAdmin, ExpiresAt: futureTime(time.Hour)}
	creator.UUID = uuid.New()
	repo.byUUID[creator.UUID] = creator

	p := &models.Passcode{
		Name: "x", AccessLevel: models.AccessLevelRead, CreatedBy: creator.UUID,
		EncryptedPasscode: "raw", ExpiresAt: pastTime(time.Hour), Location: "FR",
	}
	err := svc.CreatePasscode(context.Background(), p)
	assert.ErrorIs(t, err, ErrInvalidInput)
}

func TestCreatePasscode_ClampsExpiryBeyondMaxDuration(t *testing.T) {
	repo := newFakeRepo()
	svc := newTestService(repo)

	creator := &models.Passcode{AccessLevel: models.AccessLevelAdmin, ExpiresAt: futureTime(24 * time.Hour)}
	creator.UUID = uuid.New()
	repo.byUUID[creator.UUID] = creator

	p := &models.Passcode{
		Name: "past-cap-passcode", AccessLevel: models.AccessLevelRead, CreatedBy: creator.UUID,
		EncryptedPasscode: "raw", ExpiresAt: futureTime(MaxPasscodeExpiryDuration + time.Hour), Location: "FR",
	}
	before := time.Now()
	err := svc.CreatePasscode(context.Background(), p)
	require.NoError(t, err)
	require.NotNil(t, p.ExpiresAt)
	assert.True(t, p.ExpiresAt.Before(before.Add(MaxPasscodeExpiryDuration+time.Minute)), "expiry should be clamped to the max duration, not left at the requested value")
	assert.True(t, p.ExpiresAt.After(before.Add(MaxPasscodeExpiryDuration-time.Minute)), "clamped expiry should land right at the max duration")
}

func TestCreatePasscode_AllowsExpiryWithinMaxDuration(t *testing.T) {
	repo := newFakeRepo()
	svc := newTestService(repo)

	creator := &models.Passcode{AccessLevel: models.AccessLevelAdmin, ExpiresAt: futureTime(MaxPasscodeExpiryDuration + time.Hour)}
	creator.UUID = uuid.New()
	repo.byUUID[creator.UUID] = creator

	p := &models.Passcode{
		Name: "within-cap-passcode", AccessLevel: models.AccessLevelRead, CreatedBy: creator.UUID,
		EncryptedPasscode: "raw", ExpiresAt: futureTime(MaxPasscodeExpiryDuration - time.Hour), Location: "FR",
	}
	err := svc.CreatePasscode(context.Background(), p)
	assert.NoError(t, err)
}

func TestCreatePasscode_RejectsDuplicateName(t *testing.T) {
	repo := newFakeRepo()
	svc := newTestService(repo)

	creator := &models.Passcode{AccessLevel: models.AccessLevelAdmin, ExpiresAt: futureTime(time.Hour)}
	creator.UUID = uuid.New()
	repo.byUUID[creator.UUID] = creator

	existing := &models.Passcode{Name: "dup", AccessLevel: models.AccessLevelRead}
	existing.UUID = uuid.New()
	repo.byUUID[existing.UUID] = existing
	repo.byName["dup"] = existing

	p := &models.Passcode{
		Name: "dup", AccessLevel: models.AccessLevelRead, CreatedBy: creator.UUID,
		EncryptedPasscode: "raw", ExpiresAt: futureTime(time.Hour), Location: "FR",
	}
	err := svc.CreatePasscode(context.Background(), p)
	assert.ErrorIs(t, err, ErrPasscodeAlreadyExists)
}

// ── CreateRootPasscode ────────────────────────────────────────────────────────

func validPositions() []models.GridPosition {
	return []models.GridPosition{{Row: 0, Col: 0}, {Row: 1, Col: 1}, {Row: 2, Col: 2}, {Row: 3, Col: 3}}
}

func TestCreateRootPasscode_Success(t *testing.T) {
	repo := newFakeRepo()
	svc := newTestService(repo)

	p := &models.Passcode{Name: "root-1", EncryptedPasscode: "raw-root-secret"}
	err := svc.CreateRootPasscode(context.Background(), p, validPositions())
	require.NoError(t, err)

	stored := repo.byName["root-1"]
	require.NotNil(t, stored)
	assert.Equal(t, models.AccessLevelRoot, stored.AccessLevel)
	assert.Nil(t, stored.ExpiresAt, "root passcodes never expire")
	assert.Equal(t, uuid.Nil, stored.CreatedBy)
	assert.Len(t, stored.GridPositions, len(validPositions()))
}

func TestCreateRootPasscode_RejectsTooFewPositions(t *testing.T) {
	repo := newFakeRepo()
	svc := newTestService(repo)

	p := &models.Passcode{Name: "root-1", EncryptedPasscode: "raw"}
	err := svc.CreateRootPasscode(context.Background(), p, []models.GridPosition{{Row: 0, Col: 0}})
	assert.ErrorIs(t, err, ErrInvalidInput)
}

func TestCreateRootPasscode_RejectsOutOfBoundsPosition(t *testing.T) {
	repo := newFakeRepo()
	svc := newTestService(repo)

	positions := validPositions()
	positions[0] = models.GridPosition{Row: matrix.GridSize, Col: 0} // out of bounds

	p := &models.Passcode{Name: "root-1", EncryptedPasscode: "raw"}
	err := svc.CreateRootPasscode(context.Background(), p, positions)
	assert.ErrorIs(t, err, ErrInvalidInput)
}

func TestCreateRootPasscode_RejectsIfRootAlreadyExists(t *testing.T) {
	repo := newFakeRepo()
	svc := newTestService(repo)

	existingRoot := &models.Passcode{Name: "existing-root", AccessLevel: models.AccessLevelRoot}
	existingRoot.UUID = uuid.New()
	repo.byUUID[existingRoot.UUID] = existingRoot
	repo.byName["existing-root"] = existingRoot

	p := &models.Passcode{Name: "second-root", EncryptedPasscode: "raw"}
	err := svc.CreateRootPasscode(context.Background(), p, validPositions())
	assert.ErrorIs(t, err, ErrForbidden)
}

// ── ValidatePasscode ──────────────────────────────────────────────────────────

func seedPasscode(t *testing.T, repo *fakePasscodeRepo, svc PasscodeService, name, raw string, level models.AccessLevel, expiresAt *time.Time) *models.Passcode {
	t.Helper()
	creator := &models.Passcode{AccessLevel: models.AccessLevelAdmin, ExpiresAt: futureTime(time.Hour)}
	creator.UUID = uuid.New()
	repo.byUUID[creator.UUID] = creator

	p := &models.Passcode{
		Name: name, AccessLevel: level, CreatedBy: creator.UUID,
		EncryptedPasscode: raw, ExpiresAt: expiresAt, Location: "FR",
	}
	if level == models.AccessLevelRoot {
		require.NoError(t, svc.CreateRootPasscode(context.Background(), p, validPositions()))
	} else {
		require.NoError(t, svc.CreatePasscode(context.Background(), p))
	}
	return p
}

func TestValidatePasscode_CorrectCredentials(t *testing.T) {
	repo := newFakeRepo()
	svc := newTestService(repo)
	seedPasscode(t, repo, svc, "valid-user", "correct-passcode", models.AccessLevelRead, futureTime(time.Hour))

	got, err := svc.ValidatePasscode(context.Background(), "valid-user", "correct-passcode")
	require.NoError(t, err)
	assert.Equal(t, "valid-user", got.Name)
}

func TestValidatePasscode_UnknownName(t *testing.T) {
	repo := newFakeRepo()
	svc := newTestService(repo)

	_, err := svc.ValidatePasscode(context.Background(), "ghost-user", "whatever")
	assert.ErrorIs(t, err, ErrUnauthorized)
}

func TestValidatePasscode_WrongPassword(t *testing.T) {
	repo := newFakeRepo()
	svc := newTestService(repo)
	seedPasscode(t, repo, svc, "user2", "correct", models.AccessLevelRead, futureTime(time.Hour))

	_, err := svc.ValidatePasscode(context.Background(), "user2", "incorrect")
	assert.ErrorIs(t, err, ErrUnauthorized)
}

func TestValidatePasscode_ExpiredPasscode(t *testing.T) {
	repo := newFakeRepo()
	svc := newTestService(repo)

	// CreatePasscode itself rejects a past ExpiresAt, so an expired-but-stored
	// passcode is seeded directly into the repo, bypassing that guard — this
	// simulates a passcode that was valid at creation and has since expired.
	hash, err := argon2id.Hash(pepper.Apply(testPepper, "pw"), testutil.FastArgon2Cfg())
	require.NoError(t, err)
	expired := &models.Passcode{
		Name: "expired-user", AccessLevel: models.AccessLevelRead,
		EncryptedPasscode: hash, EncryptionType: "argon2id",
		ExpiresAt: pastTime(time.Hour), Location: "FR",
	}
	expired.UUID = uuid.New()
	repo.byUUID[expired.UUID] = expired
	repo.byName["expired-user"] = expired

	_, err = svc.ValidatePasscode(context.Background(), "expired-user", "pw")
	assert.ErrorIs(t, err, ErrUnauthorized)
}

func TestValidatePasscode_EmptyInputs(t *testing.T) {
	repo := newFakeRepo()
	svc := newTestService(repo)

	_, err := svc.ValidatePasscode(context.Background(), "", "pw")
	assert.ErrorIs(t, err, ErrInvalidInput)

	_, err = svc.ValidatePasscode(context.Background(), "name", "")
	assert.ErrorIs(t, err, ErrInvalidInput)
}

func TestValidatePasscode_IncrementsUsedCountOnSuccess(t *testing.T) {
	repo := newFakeRepo()
	svc := newTestService(repo)
	p := seedPasscode(t, repo, svc, "count-user", "pw", models.AccessLevelRead, futureTime(time.Hour))

	_, err := svc.ValidatePasscode(context.Background(), "count-user", "pw")
	require.NoError(t, err)
	assert.Contains(t, repo.incrementCalls, p.UUID)
}

func TestValidatePasscode_DoesNotIncrementOnFailure(t *testing.T) {
	repo := newFakeRepo()
	svc := newTestService(repo)
	seedPasscode(t, repo, svc, "nofail-user", "pw", models.AccessLevelRead, futureTime(time.Hour))

	_, err := svc.ValidatePasscode(context.Background(), "nofail-user", "wrong")
	require.Error(t, err)
	assert.Empty(t, repo.incrementCalls)
}

// ── Timing oracle proof ───────────────────────────────────────────────────────
// Proves the fix for the timing side-channel: an unknown passcode name must
// take approximately the same time as a wrong-password lookup, because both
// paths now run one argon2id operation.

func TestValidatePasscode_TimingParity_UnknownNameVsWrongPassword(t *testing.T) {
	repo := newFakeRepo()
	svc := newTestService(repo)
	seedPasscode(t, repo, svc, "timing-user", "correct-pw", models.AccessLevelRead, futureTime(time.Hour))

	const samples = 8
	var unknownTotal, wrongPwTotal time.Duration

	for i := 0; i < samples; i++ {
		start := time.Now()
		_, _ = svc.ValidatePasscode(context.Background(), "does-not-exist", "irrelevant")
		unknownTotal += time.Since(start)

		start = time.Now()
		_, _ = svc.ValidatePasscode(context.Background(), "timing-user", "wrong-password")
		wrongPwTotal += time.Since(start)
	}

	unknownAvg := unknownTotal / samples
	wrongPwAvg := wrongPwTotal / samples

	diff := unknownAvg - wrongPwAvg
	if diff < 0 {
		diff = -diff
	}

	t.Logf("unknown-name avg=%v wrong-password avg=%v diff=%v", unknownAvg, wrongPwAvg, diff)
	assert.Less(t, diff, 30*time.Millisecond,
		"unknown-name and wrong-password paths must take comparable time (timing oracle)")
}

// ── GetRootPasscode ───────────────────────────────────────────────────────────

func TestGetRootPasscode_NotFound(t *testing.T) {
	repo := newFakeRepo()
	svc := newTestService(repo)

	_, err := svc.GetRootPasscode(context.Background())
	assert.ErrorIs(t, err, ErrNotFound)
}

func TestGetRootPasscode_Found(t *testing.T) {
	repo := newFakeRepo()
	svc := newTestService(repo)
	seedPasscode(t, repo, svc, "the-root", "pw", models.AccessLevelRoot, nil)

	got, err := svc.GetRootPasscode(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "the-root", got.Name)
}

// ── DeletePasscode ────────────────────────────────────────────────────────────

func TestDeletePasscode_Success(t *testing.T) {
	repo := newFakeRepo()
	svc := newTestService(repo)
	p := seedPasscode(t, repo, svc, "to-delete", "pw", models.AccessLevelRead, futureTime(time.Hour))

	err := svc.DeletePasscode(context.Background(), p.UUID)
	require.NoError(t, err)
	assert.Nil(t, repo.byUUID[p.UUID])
}

func TestDeletePasscode_RejectsRoot(t *testing.T) {
	repo := newFakeRepo()
	svc := newTestService(repo)
	p := seedPasscode(t, repo, svc, "root-cant-delete", "pw", models.AccessLevelRoot, nil)

	err := svc.DeletePasscode(context.Background(), p.UUID)
	assert.ErrorIs(t, err, ErrForbidden)
}

func TestDeletePasscode_NotFound(t *testing.T) {
	repo := newFakeRepo()
	svc := newTestService(repo)

	err := svc.DeletePasscode(context.Background(), uuid.New())
	assert.ErrorIs(t, err, ErrNotFound)
}

func TestDeletePasscode_NilUUID(t *testing.T) {
	repo := newFakeRepo()
	svc := newTestService(repo)

	err := svc.DeletePasscode(context.Background(), uuid.Nil)
	assert.ErrorIs(t, err, ErrInvalidInput)
}

func TestDeletePasscode_CascadesToSessionRevocation(t *testing.T) {
	repo := newFakeRepo()
	revoker := &fakeSessionRevoker{}
	svc := newTestServiceWithRevoker(repo, revoker)
	p := seedPasscode(t, repo, svc, "cascade-delete", "pw", models.AccessLevelRead, futureTime(time.Hour))

	err := svc.DeletePasscode(context.Background(), p.UUID)
	require.NoError(t, err)
	assert.Equal(t, []uuid.UUID{p.UUID}, revoker.revokedFor, "deleting a passcode must revoke every session issued from it")
}

func TestDeletePasscode_RevocationFailure_ReturnsInternal(t *testing.T) {
	repo := newFakeRepo()
	revoker := &fakeSessionRevoker{err: ErrInternal}
	svc := newTestServiceWithRevoker(repo, revoker)
	p := seedPasscode(t, repo, svc, "cascade-fail", "pw", models.AccessLevelRead, futureTime(time.Hour))

	err := svc.DeletePasscode(context.Background(), p.UUID)
	assert.ErrorIs(t, err, ErrInternal, "a revocation failure must be surfaced, not swallowed")
}

func TestDeletePasscode_NilRevoker_StillSucceeds(t *testing.T) {
	// Passing a nil SessionRevoker (e.g. in contexts without a session layer)
	// must not panic — DeletePasscode should simply skip the cascade.
	repo := newFakeRepo()
	svc := newTestServiceWithRevoker(repo, nil)
	p := seedPasscode(t, repo, svc, "no-revoker", "pw", models.AccessLevelRead, futureTime(time.Hour))

	err := svc.DeletePasscode(context.Background(), p.UUID)
	assert.NoError(t, err)
}
