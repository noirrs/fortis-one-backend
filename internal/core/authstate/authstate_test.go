//go:build integration

package authstate_test

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/noirrs/fortis-one-backend/internal/core/authstate"
	"github.com/noirrs/fortis-one-backend/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newStore(t *testing.T) *authstate.Store {
	t.Helper()
	return authstate.NewStore(testutil.StartRedis(t))
}

// ── SetAwaitingTelegram / IsAwaitingTelegram ──────────────────────────────────

func TestSetAwaitingTelegram_KeyExists(t *testing.T) {
	store := newStore(t)
	cancelled := false
	cancel := func() { cancelled = true }

	err := store.SetAwaitingTelegram(context.Background(), "1.2.3.4", cancel, 10*time.Second)
	require.NoError(t, err)

	found, err := store.IsAwaitingTelegram(context.Background(), "1.2.3.4")
	require.NoError(t, err)
	assert.True(t, found)
	assert.False(t, cancelled, "cancel must not fire on set")
}

func TestIsAwaitingTelegram_UnknownIP(t *testing.T) {
	store := newStore(t)

	found, err := store.IsAwaitingTelegram(context.Background(), "9.9.9.9")
	require.NoError(t, err)
	assert.False(t, found)
}

// ── TransitionToPasscodePending ───────────────────────────────────────────────

func TestTransitionToPasscodePending_ReadsBack(t *testing.T) {
	store := newStore(t)
	require.NoError(t, store.SetAwaitingTelegram(context.Background(), "1.1.1.1", func() {}, 30*time.Second))

	err := store.TransitionToPasscodePending(context.Background(), "1.1.1.1", "flow_a", 30*time.Second)
	require.NoError(t, err)

	// awaiting_telegram key must be gone
	found, err := store.IsAwaitingTelegram(context.Background(), "1.1.1.1")
	require.NoError(t, err)
	assert.False(t, found, "awaiting_telegram key must be cleared after transition")

	// passcode_pending key must be set with the flow value
	flow, err := store.GetPasscodePending(context.Background(), "1.1.1.1")
	require.NoError(t, err)
	assert.Equal(t, "flow_a", flow)
}

func TestGetPasscodePending_UnknownIP_ReturnsErrNoState(t *testing.T) {
	store := newStore(t)
	_, err := store.GetPasscodePending(context.Background(), "9.9.9.9")
	assert.ErrorIs(t, err, authstate.ErrNoState)
}

// ── SetMatrixPending / GetMatrixPending ───────────────────────────────────────

func TestSetMatrixPending_ReadsBack(t *testing.T) {
	store := newStore(t)
	gridID := "grid-abc-123"

	err := store.SetMatrixPending(context.Background(), "2.2.2.2", gridID, 30*time.Second)
	require.NoError(t, err)

	got, err := store.GetMatrixPending(context.Background(), "2.2.2.2")
	require.NoError(t, err)
	assert.Equal(t, gridID, got)
}

func TestGetMatrixPending_UnknownIP_ReturnsErrNoState(t *testing.T) {
	store := newStore(t)
	_, err := store.GetMatrixPending(context.Background(), "9.9.9.9")
	assert.ErrorIs(t, err, authstate.ErrNoState)
}

// ── DeleteAll ─────────────────────────────────────────────────────────────────

func TestDeleteAll_ClearsAllKeys(t *testing.T) {
	store := newStore(t)
	ip := "3.3.3.3"

	require.NoError(t, store.SetAwaitingTelegram(context.Background(), ip, func() {}, 30*time.Second))
	require.NoError(t, store.SetMatrixPending(context.Background(), ip, "some-grid", 30*time.Second))
	require.NoError(t, store.TransitionToPasscodePending(context.Background(), ip, "flow_b", 30*time.Second))

	store.DeleteAll(context.Background(), ip)

	found, _ := store.IsAwaitingTelegram(context.Background(), ip)
	assert.False(t, found, "awaiting_telegram must be cleared")

	_, err := store.GetPasscodePending(context.Background(), ip)
	assert.ErrorIs(t, err, authstate.ErrNoState, "passcode_pending must be cleared")

	_, err = store.GetMatrixPending(context.Background(), ip)
	assert.ErrorIs(t, err, authstate.ErrNoState, "matrix_pending must be cleared")
}

func TestDeleteAll_FiresCancelFunc(t *testing.T) {
	store := newStore(t)
	ip := "4.4.4.4"
	cancelled := false

	require.NoError(t, store.SetAwaitingTelegram(context.Background(), ip, func() { cancelled = true }, 30*time.Second))
	store.DeleteAll(context.Background(), ip)

	assert.True(t, cancelled, "DeleteAll must fire the registered cancel function")
}

// ── TTL enforcement ───────────────────────────────────────────────────────────

func TestPasscodePending_TTLExpiry(t *testing.T) {
	store := newStore(t)
	ip := "5.5.5.5"

	require.NoError(t, store.TransitionToPasscodePending(context.Background(), ip, "flow_a", 1*time.Second))

	flow, err := store.GetPasscodePending(context.Background(), ip)
	require.NoError(t, err)
	assert.Equal(t, "flow_a", flow)

	time.Sleep(1500 * time.Millisecond)

	_, err = store.GetPasscodePending(context.Background(), ip)
	assert.ErrorIs(t, err, authstate.ErrNoState, "key must expire after TTL")
}

// ── IP isolation ──────────────────────────────────────────────────────────────

func TestStateIsolation_DifferentIPs(t *testing.T) {
	store := newStore(t)

	require.NoError(t, store.TransitionToPasscodePending(context.Background(), "10.0.0.1", "flow_a", 30*time.Second))

	// A different IP must see no state
	_, err := store.GetPasscodePending(context.Background(), "10.0.0.2")
	assert.ErrorIs(t, err, authstate.ErrNoState, "state must not bleed between IPs")
}

// TestConcurrentIPIsolation fires 10 concurrent knocks (SetAwaitingTelegram +
// TransitionToPasscodePending) from 10 distinct IPs and verifies each IP ends up
// with exactly its own flow value and no cross-contamination. Run with -race to
// catch any data races in the in-memory cancels map.
func TestConcurrentIPIsolation(t *testing.T) {
	store := newStore(t)
	const n = 10

	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			ip := fmt.Sprintf("10.0.1.%d", i)
			flow := fmt.Sprintf("flow-%d", i)

			require.NoError(t, store.SetAwaitingTelegram(context.Background(), ip, func() {}, 30*time.Second))
			require.NoError(t, store.TransitionToPasscodePending(context.Background(), ip, flow, 30*time.Second))
		}(i)
	}
	wg.Wait()

	for i := 0; i < n; i++ {
		ip := fmt.Sprintf("10.0.1.%d", i)
		expected := fmt.Sprintf("flow-%d", i)

		got, err := store.GetPasscodePending(context.Background(), ip)
		require.NoError(t, err)
		assert.Equal(t, expected, got, "IP %s must see only its own flow value", ip)
	}
}
