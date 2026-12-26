//go:build integration

package passcode_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/noirrs/fortis-one-backend/internal/modules/passcode"
	"github.com/noirrs/fortis-one-backend/internal/modules/passcode/models"
	fortisErrors "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	"github.com/noirrs/fortis-one-backend/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newRepo(t *testing.T) passcode.PasscodeRepository {
	t.Helper()
	db := testutil.StartMongo(t, "fortis_test")
	return passcode.NewPasscodeRepository(db, nil)
}

func makePasscode(name string, level models.AccessLevel) *models.Passcode {
	expires := time.Now().Add(30 * 24 * time.Hour)
	p := &models.Passcode{
		Name:              name,
		AccessLevel:       level,
		EncryptedPasscode: "$argon2id$dummy",
		EncryptionType:    "argon2id",
		Location:          "FR",
		ExpiresAt:         &expires,
	}
	p.BeforeCreate()
	return p
}

func makeRoot(name string) *models.Passcode {
	p := &models.Passcode{
		Name:              name,
		AccessLevel:       models.AccessLevelRoot,
		EncryptedPasscode: "$argon2id$dummy",
		EncryptionType:    "argon2id",
		Location:          "GLOBAL",
	}
	p.BeforeCreate()
	return p
}

// ── CreatePasscode ────────────────────────────────────────────────────────────

func TestCreatePasscode_StoresAndRetrievable(t *testing.T) {
	repo := newRepo(t)
	p := makePasscode("test-key", models.AccessLevelRead)

	err := repo.CreatePasscode(context.Background(), p)
	require.NoError(t, err)

	got, err := repo.GetPasscodeByUUID(context.Background(), p.UUID)
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, p.UUID, got.UUID)
	assert.Equal(t, "test-key", got.Name)
	assert.Equal(t, models.AccessLevelRead, got.AccessLevel)
}

func TestCreatePasscode_DuplicateName_Rejected(t *testing.T) {
	repo := newRepo(t)
	p1 := makePasscode("duplicate-name", models.AccessLevelRead)
	p2 := makePasscode("duplicate-name", models.AccessLevelWrite)

	require.NoError(t, repo.CreatePasscode(context.Background(), p1))
	err := repo.CreatePasscode(context.Background(), p2)
	assert.ErrorIs(t, err, fortisErrors.ErrPasscodeAlreadyExists, "duplicate name must be rejected by the unique index")
}

func TestCreatePasscode_DuplicateUUID_Rejected(t *testing.T) {
	repo := newRepo(t)
	p1 := makePasscode("name-one", models.AccessLevelRead)
	p2 := makePasscode("name-two", models.AccessLevelRead)
	p2.UUID = p1.UUID // force same UUID

	require.NoError(t, repo.CreatePasscode(context.Background(), p1))
	err := repo.CreatePasscode(context.Background(), p2)
	assert.Error(t, err, "duplicate UUID must be rejected")
}

// ── GetPasscodeByName ─────────────────────────────────────────────────────────

func TestGetPasscodeByName_Found(t *testing.T) {
	repo := newRepo(t)
	p := makePasscode("find-by-name", models.AccessLevelWrite)
	require.NoError(t, repo.CreatePasscode(context.Background(), p))

	got, err := repo.GetPasscodeByName(context.Background(), "find-by-name")
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, p.UUID, got.UUID)
}

func TestGetPasscodeByName_NotFound_ReturnsNil(t *testing.T) {
	repo := newRepo(t)

	got, err := repo.GetPasscodeByName(context.Background(), "does-not-exist")
	require.NoError(t, err)
	assert.Nil(t, got)
}

// ── GetPasscodeByAccessLevel ──────────────────────────────────────────────────

func TestGetPasscodeByAccessLevel_ReturnsAll(t *testing.T) {
	repo := newRepo(t)
	require.NoError(t, repo.CreatePasscode(context.Background(), makePasscode("r1", models.AccessLevelRead)))
	require.NoError(t, repo.CreatePasscode(context.Background(), makePasscode("r2", models.AccessLevelRead)))
	require.NoError(t, repo.CreatePasscode(context.Background(), makePasscode("w1", models.AccessLevelWrite)))

	reads, err := repo.GetPasscodeByAccessLevel(context.Background(), models.AccessLevelRead)
	require.NoError(t, err)
	assert.Len(t, reads, 2)

	writes, err := repo.GetPasscodeByAccessLevel(context.Background(), models.AccessLevelWrite)
	require.NoError(t, err)
	assert.Len(t, writes, 1)
}

func TestGetPasscodeByAccessLevel_NoMatch_ReturnsEmpty(t *testing.T) {
	repo := newRepo(t)
	roots, err := repo.GetPasscodeByAccessLevel(context.Background(), models.AccessLevelRoot)
	require.NoError(t, err)
	assert.Empty(t, roots)
}

// ── DeletePasscodeByUUID ──────────────────────────────────────────────────────

func TestDeletePasscodeByUUID_RemovesRecord(t *testing.T) {
	repo := newRepo(t)
	p := makePasscode("to-delete", models.AccessLevelRead)
	require.NoError(t, repo.CreatePasscode(context.Background(), p))

	err := repo.DeletePasscodeByUUID(context.Background(), p.UUID)
	require.NoError(t, err)

	got, err := repo.GetPasscodeByUUID(context.Background(), p.UUID)
	require.NoError(t, err)
	assert.Nil(t, got, "passcode must not be retrievable after deletion")
}

func TestDeletePasscodeByUUID_UnknownUUID_NoError(t *testing.T) {
	repo := newRepo(t)
	err := repo.DeletePasscodeByUUID(context.Background(), uuid.New())
	assert.NoError(t, err, "deleting a non-existent record must not error")
}

// ── IncrementUsedCount ────────────────────────────────────────────────────────

func TestIncrementUsedCount_Increments(t *testing.T) {
	repo := newRepo(t)
	p := makePasscode("count-me", models.AccessLevelRead)
	require.NoError(t, repo.CreatePasscode(context.Background(), p))

	require.NoError(t, repo.IncrementUsedCount(context.Background(), p.UUID))
	require.NoError(t, repo.IncrementUsedCount(context.Background(), p.UUID))

	got, err := repo.GetPasscodeByUUID(context.Background(), p.UUID)
	require.NoError(t, err)
	assert.Equal(t, 2, got.UsedCount)
}

// ── Root passcode uniqueness ──────────────────────────────────────────────────

func TestRootPasscode_OnlyOneAllowedByIndex(t *testing.T) {
	repo := newRepo(t)
	r1 := makeRoot("root-one")
	r2 := makeRoot("root-two")

	require.NoError(t, repo.CreatePasscode(context.Background(), r1))

	// Second root must fail — partial unique index enforces one root at DB level
	err := repo.CreatePasscode(context.Background(), r2)
	assert.Error(t, err, "second root passcode must be rejected by the partial unique index")
}
