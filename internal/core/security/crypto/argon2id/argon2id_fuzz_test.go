package argon2id

import "testing"

// FuzzVerify_EncodedHash fuzzes the encoded PHC hash string. Verify must never
// panic on malformed input — always return ErrInvalidHash or (false, nil).
func FuzzVerify_EncodedHash(f *testing.F) {
	valid, _ := Hash("seed-password", testCfg)
	seeds := []string{
		valid,
		"",
		"notahash",
		"$argon2id$",
		"$argon2id$v=19$m=65536,t=1,p=1$salt$hash",
		"$argon2id$v=19$m=abc,t=1,p=1$c2FsdA$aGFzaA",
		"$$$$$$",
	}
	for _, s := range seeds {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, encoded string) {
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("Verify panicked on encoded %q: %v", encoded, r)
			}
		}()
		_, _ = Verify("any-password", encoded)
	})
}
