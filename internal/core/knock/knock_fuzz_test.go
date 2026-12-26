package knock

import (
	"context"
	"testing"
)

// FuzzVerify_Timestamp fuzzes the timestamp field. Verify must never panic
// regardless of input — malformed, huge, negative, or non-numeric timestamps
// must all resolve to a clean error.
func FuzzVerify_Timestamp(f *testing.F) {
	seeds := []string{"0", "-1", "99999999999999", "abc", "", "\x00", "1.5", "+123", "  123  ", "0x1A"}
	for _, s := range seeds {
		f.Add(s)
	}

	v := NewVerifier(testKey, 30, nil)

	f.Fuzz(func(t *testing.T, ts string) {
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("Verify panicked on timestamp %q: %v", ts, r)
			}
		}()
		_ = v.Verify(context.Background(), "aabbccdd", ts)
	})
}

// FuzzVerify_Signature fuzzes the signature field (expected to be hex).
func FuzzVerify_Signature(f *testing.F) {
	seeds := []string{"", "not-hex", "aabbcc", "AABBCC", "\x00\x01", "gg", "00"}
	for _, s := range seeds {
		f.Add(s)
	}

	v := NewVerifier(testKey, 30, nil)

	f.Fuzz(func(t *testing.T, sig string) {
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("Verify panicked on signature %q: %v", sig, r)
			}
		}()
		ts := "1700000000"
		_ = v.Verify(context.Background(), sig, ts)
	})
}
