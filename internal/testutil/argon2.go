package testutil

import "github.com/noirrs/fortis-one-backend/internal/core/security/crypto/argon2id"

// FastArgon2Cfg returns an argon2id config with minimal work factor for tests.
// Never use in production — these params are intentionally weak.
func FastArgon2Cfg() argon2id.Config {
	return argon2id.Config{
		Memory:      64 * 1024,
		Iterations:  1,
		Parallelism: 1,
		KeyLen:      32,
		SaltLen:     16,
	}
}
