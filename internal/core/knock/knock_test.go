package knock

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var testKey = []byte("test-secret-key-32-bytes-exactly")

// fakeNonceStore is an in-memory NonceStore for unit tests — no Redis needed.
type fakeNonceStore struct {
	seen map[string]struct{}
}

func newFakeNonceStore() *fakeNonceStore {
	return &fakeNonceStore{seen: make(map[string]struct{})}
}

func (f *fakeNonceStore) CheckAndSet(_ context.Context, nonce string, _ time.Duration) (bool, error) {
	if _, exists := f.seen[nonce]; exists {
		return true, nil
	}
	f.seen[nonce] = struct{}{}
	return false, nil
}

func validSignature(key []byte, timestamp string) string {
	mac := hmac.New(sha256.New, key)
	fmt.Fprint(mac, timestamp)
	return hex.EncodeToString(mac.Sum(nil))
}

func TestVerify_ValidSignature(t *testing.T) {
	v := NewVerifier(testKey, 30, nil)
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	sig := validSignature(testKey, ts)

	err := v.Verify(context.Background(), sig, ts)
	require.NoError(t, err)
}

func TestVerify_WrongKey(t *testing.T) {
	v := NewVerifier(testKey, 30, nil)
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	sig := validSignature([]byte("different-key-entirely"), ts)

	err := v.Verify(context.Background(), sig, ts)
	assert.ErrorIs(t, err, ErrInvalidSignature)
}

func TestVerify_ExpiredTimestamp(t *testing.T) {
	v := NewVerifier(testKey, 30, nil)
	old := strconv.FormatInt(time.Now().Add(-60*time.Second).Unix(), 10)
	sig := validSignature(testKey, old)

	err := v.Verify(context.Background(), sig, old)
	assert.ErrorIs(t, err, ErrExpiredTimestamp)
}

func TestVerify_FutureTimestamp(t *testing.T) {
	v := NewVerifier(testKey, 30, nil)
	future := strconv.FormatInt(time.Now().Add(60*time.Second).Unix(), 10)
	sig := validSignature(testKey, future)

	err := v.Verify(context.Background(), sig, future)
	assert.ErrorIs(t, err, ErrExpiredTimestamp)
}

func TestVerify_MalformedTimestamp(t *testing.T) {
	v := NewVerifier(testKey, 30, nil)

	cases := []string{"", "abc", "12.34", "\x00", "9999999999999999999999"}
	for _, ts := range cases {
		err := v.Verify(context.Background(), "aabbcc", ts)
		assert.ErrorIs(t, err, ErrBadTimestamp, "timestamp=%q", ts)
	}
}

func TestVerify_BadHex(t *testing.T) {
	v := NewVerifier(testKey, 30, nil)
	ts := strconv.FormatInt(time.Now().Unix(), 10)

	err := v.Verify(context.Background(), "not-hex!!", ts)
	assert.ErrorIs(t, err, ErrInvalidSignature)
}

func TestVerify_ReplayDetected(t *testing.T) {
	nonces := newFakeNonceStore()
	v := NewVerifier(testKey, 30, nonces)
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	sig := validSignature(testKey, ts)

	err := v.Verify(context.Background(), sig, ts)
	require.NoError(t, err, "first use should pass")

	err = v.Verify(context.Background(), sig, ts)
	assert.ErrorIs(t, err, ErrReplay, "second use should be rejected as replay")
}

func TestVerify_NoNonceStore_AllowsReuse(t *testing.T) {
	v := NewVerifier(testKey, 30, nil) // no nonce store
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	sig := validSignature(testKey, ts)

	require.NoError(t, v.Verify(context.Background(), sig, ts))
	require.NoError(t, v.Verify(context.Background(), sig, ts), "without nonce store reuse is allowed")
}

func TestVerify_DifferentSignaturesSameWindow_BothPass(t *testing.T) {
	nonces := newFakeNonceStore()
	v := NewVerifier(testKey, 30, nonces)

	ts1 := strconv.FormatInt(time.Now().Unix(), 10)
	ts2 := strconv.FormatInt(time.Now().Add(1*time.Second).Unix(), 10)

	err := v.Verify(context.Background(), validSignature(testKey, ts1), ts1)
	require.NoError(t, err)

	err = v.Verify(context.Background(), validSignature(testKey, ts2), ts2)
	require.NoError(t, err, "different timestamp = different signature = not a replay")
}
