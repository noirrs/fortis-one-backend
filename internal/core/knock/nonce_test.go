//go:build integration

package knock_test

import (
	"context"
	"testing"
	"time"

	"github.com/noirrs/fortis-one-backend/internal/core/knock"
	"github.com/noirrs/fortis-one-backend/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRedisNonceStore_FirstCallAllowed(t *testing.T) {
	rdb := testutil.StartRedis(t)
	store := knock.NewRedisNonceStore(rdb)

	seen, err := store.CheckAndSet(context.Background(), "sig-abc", 10*time.Second)
	require.NoError(t, err)
	assert.False(t, seen, "first call must not be marked as seen")
}

func TestRedisNonceStore_SecondCallReplay(t *testing.T) {
	rdb := testutil.StartRedis(t)
	store := knock.NewRedisNonceStore(rdb)

	_, err := store.CheckAndSet(context.Background(), "sig-replay", 10*time.Second)
	require.NoError(t, err)

	seen, err := store.CheckAndSet(context.Background(), "sig-replay", 10*time.Second)
	require.NoError(t, err)
	assert.True(t, seen, "second call with same nonce must be marked as replay")
}

func TestRedisNonceStore_DifferentNonces_BothAllowed(t *testing.T) {
	rdb := testutil.StartRedis(t)
	store := knock.NewRedisNonceStore(rdb)

	seen1, err := store.CheckAndSet(context.Background(), "sig-one", 10*time.Second)
	require.NoError(t, err)
	seen2, err := store.CheckAndSet(context.Background(), "sig-two", 10*time.Second)
	require.NoError(t, err)

	assert.False(t, seen1)
	assert.False(t, seen2)
}

func TestRedisNonceStore_TTLExpiry(t *testing.T) {
	rdb := testutil.StartRedis(t)
	store := knock.NewRedisNonceStore(rdb)

	_, err := store.CheckAndSet(context.Background(), "sig-ttl", 1*time.Second)
	require.NoError(t, err)

	// Confirm it's seen immediately
	seen, err := store.CheckAndSet(context.Background(), "sig-ttl", 1*time.Second)
	require.NoError(t, err)
	assert.True(t, seen)

	// Wait for TTL to expire
	time.Sleep(1500 * time.Millisecond)

	// After expiry, the nonce is gone — not a replay
	seen, err = store.CheckAndSet(context.Background(), "sig-ttl", 1*time.Second)
	require.NoError(t, err)
	assert.False(t, seen, "after TTL expiry the nonce should be cleared")
}
