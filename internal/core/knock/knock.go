package knock

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"time"
)

var (
	ErrInvalidSignature = errors.New("knock: invalid signature")
	ErrExpiredTimestamp = errors.New("knock: timestamp outside allowed window")
	ErrBadTimestamp     = errors.New("knock: malformed timestamp")
	ErrReplay           = errors.New("knock: signature already used (replay detected)")
)

// Verifier validates knock payloads — an HMAC-SHA256 signature over a Unix timestamp
// using a pre-shared secret fetched from Vault KV at bootstrap.
type Verifier struct {
	key        []byte
	window     time.Duration
	nonceStore NonceStore // nil = replay protection disabled (e.g. tests without Redis)
}

func NewVerifier(keyBytes []byte, windowSecs int, nonceStore NonceStore) *Verifier {
	return &Verifier{
		key:        keyBytes,
		window:     time.Duration(windowSecs) * time.Second,
		nonceStore: nonceStore,
	}
}

// Verify checks that signature == HMAC-SHA256(key, timestamp), that the timestamp
// falls within the replay window, and that this exact signature has not been seen
// before (replay protection via nonceStore). Returns nil on success.
func (v *Verifier) Verify(ctx context.Context, signature, timestamp string) error {
	ts, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil {
		return ErrBadTimestamp
	}

	age := time.Since(time.Unix(ts, 0)).Abs()
	if age > v.window {
		return ErrExpiredTimestamp
	}

	expected := v.sign(timestamp)
	got, err := hex.DecodeString(signature)
	if err != nil {
		return ErrInvalidSignature
	}

	if !hmac.Equal(got, expected) {
		return ErrInvalidSignature
	}

	if v.nonceStore != nil {
		seen, err := v.nonceStore.CheckAndSet(ctx, signature, v.window+5*time.Second)
		if err != nil {
			return fmt.Errorf("knock: nonce store unavailable: %w", err)
		}
		if seen {
			return ErrReplay
		}
	}

	return nil
}

func (v *Verifier) sign(timestamp string) []byte {
	mac := hmac.New(sha256.New, v.key)
	fmt.Fprint(mac, timestamp)
	return mac.Sum(nil)
}
