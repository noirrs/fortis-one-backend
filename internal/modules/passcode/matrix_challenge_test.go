//go:build integration

package passcode_test

import (
	"context"
	"testing"

	"github.com/go-playground/validator/v10"
	"github.com/noirrs/fortis-one-backend/internal/core/security/matrix"
	"github.com/noirrs/fortis-one-backend/internal/modules/passcode"
	"github.com/noirrs/fortis-one-backend/internal/modules/passcode/models"
	fortisErrors "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	"github.com/noirrs/fortis-one-backend/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newIntegrationService(t *testing.T) passcode.PasscodeService {
	t.Helper()
	db := testutil.StartMongo(t, "fortis_test")
	rdb := testutil.StartRedis(t)

	repo := passcode.NewPasscodeRepository(db, nil)
	gridStore := matrix.NewRedisGridStore(rdb)

	return passcode.NewPasscodeService(
		repo, validator.New(), nil, testutil.FastArgon2Cfg(), gridStore, []byte("test-pepper"), nil,
	)
}

func TestVerifyMatrixChallenge_CorrectPositions(t *testing.T) {
	svc := newIntegrationService(t)
	ctx := context.Background()

	positions := []models.GridPosition{{Row: 0, Col: 0}, {Row: 1, Col: 1}, {Row: 2, Col: 2}, {Row: 3, Col: 3}}
	root := &models.Passcode{Name: "root-mx", EncryptedPasscode: "raw-root-secret", Location: "GLOBAL"}
	require.NoError(t, svc.CreateRootPasscode(ctx, root, positions))

	challenge, err := svc.GenerateGrid(ctx)
	require.NoError(t, err)

	// Derive the expected response the same way DerivePasscode would, using
	// the challenge cells returned to the caller (mirrors what a legitimate
	// operator reading their physical card would produce).
	var expected string
	for _, p := range positions {
		expected += challenge.Cells[p.Row][p.Col]
	}

	err = svc.VerifyMatrixChallenge(ctx, challenge.ID, expected)
	assert.NoError(t, err)
}

func TestVerifyMatrixChallenge_WrongResponse(t *testing.T) {
	svc := newIntegrationService(t)
	ctx := context.Background()

	positions := []models.GridPosition{{Row: 0, Col: 0}, {Row: 1, Col: 1}, {Row: 2, Col: 2}, {Row: 3, Col: 3}}
	root := &models.Passcode{Name: "root-mx2", EncryptedPasscode: "raw-root-secret", Location: "GLOBAL"}
	require.NoError(t, svc.CreateRootPasscode(ctx, root, positions))

	challenge, err := svc.GenerateGrid(ctx)
	require.NoError(t, err)

	err = svc.VerifyMatrixChallenge(ctx, challenge.ID, "ZZZZ")
	assert.ErrorIs(t, err, fortisErrors.ErrUnauthorized)
}

func TestVerifyMatrixChallenge_UnknownGridID(t *testing.T) {
	svc := newIntegrationService(t)
	ctx := context.Background()

	err := svc.VerifyMatrixChallenge(ctx, "non-existent-grid-id", "ABCD")
	assert.ErrorIs(t, err, fortisErrors.ErrGridExpired)
}

func TestVerifyMatrixChallenge_OneTimeUse(t *testing.T) {
	svc := newIntegrationService(t)
	ctx := context.Background()

	positions := []models.GridPosition{{Row: 0, Col: 0}, {Row: 1, Col: 1}, {Row: 2, Col: 2}, {Row: 3, Col: 3}}
	root := &models.Passcode{Name: "root-mx3", EncryptedPasscode: "raw-root-secret", Location: "GLOBAL"}
	require.NoError(t, svc.CreateRootPasscode(ctx, root, positions))

	challenge, err := svc.GenerateGrid(ctx)
	require.NoError(t, err)

	var expected string
	for _, p := range positions {
		expected += challenge.Cells[p.Row][p.Col]
	}

	// First use succeeds
	require.NoError(t, svc.VerifyMatrixChallenge(ctx, challenge.ID, expected))

	// Second use with the same grid ID must fail — grid is consumed on first use
	err = svc.VerifyMatrixChallenge(ctx, challenge.ID, expected)
	assert.ErrorIs(t, err, fortisErrors.ErrGridExpired, "grid must be single-use")
}
