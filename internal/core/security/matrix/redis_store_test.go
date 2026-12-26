//go:build integration

package matrix_test

import (
	"testing"
	"time"

	"github.com/noirrs/fortis-one-backend/internal/core/security/matrix"
	"github.com/noirrs/fortis-one-backend/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRedisGridStore_StoreAndGet(t *testing.T) {
	rdb := testutil.StartRedis(t)
	store := matrix.NewRedisGridStore(rdb)

	g, err := matrix.GenerateGrid()
	require.NoError(t, err)

	require.NoError(t, store.Store(g))

	got, err := store.Get(g.ID)
	require.NoError(t, err)
	assert.Equal(t, g.ID, got.ID)
	assert.Equal(t, g.Cells, got.Cells)
}

func TestRedisGridStore_GetUnknownID_ReturnsExpired(t *testing.T) {
	rdb := testutil.StartRedis(t)
	store := matrix.NewRedisGridStore(rdb)

	_, err := store.Get("does-not-exist")
	assert.ErrorIs(t, err, matrix.ErrGridExpired)
}

func TestRedisGridStore_Delete_ConsumesGrid(t *testing.T) {
	rdb := testutil.StartRedis(t)
	store := matrix.NewRedisGridStore(rdb)

	g, err := matrix.GenerateGrid()
	require.NoError(t, err)
	require.NoError(t, store.Store(g))

	require.NoError(t, store.Delete(g.ID))

	_, err = store.Get(g.ID)
	assert.ErrorIs(t, err, matrix.ErrGridExpired, "grid must be gone after Delete")
}

func TestRedisGridStore_TTLExpiry(t *testing.T) {
	rdb := testutil.StartRedis(t)
	store := matrix.NewRedisGridStore(rdb)

	g, err := matrix.GenerateGrid()
	require.NoError(t, err)
	g.ExpiresAt = time.Now().Add(1 * time.Second)
	require.NoError(t, store.Store(g))

	// still present immediately
	_, err = store.Get(g.ID)
	require.NoError(t, err)

	time.Sleep(1500 * time.Millisecond)

	_, err = store.Get(g.ID)
	assert.ErrorIs(t, err, matrix.ErrGridExpired, "grid must expire via Redis TTL")
}

func TestRedisGridStore_Store_AlreadyExpiredGrid_Rejected(t *testing.T) {
	rdb := testutil.StartRedis(t)
	store := matrix.NewRedisGridStore(rdb)

	g, err := matrix.GenerateGrid()
	require.NoError(t, err)
	g.ExpiresAt = time.Now().Add(-1 * time.Second) // already expired

	err = store.Store(g)
	assert.ErrorIs(t, err, matrix.ErrGridExpired)
}
