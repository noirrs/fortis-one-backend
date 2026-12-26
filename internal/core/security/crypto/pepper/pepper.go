package pepper

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
)

// Apply computes HMAC-SHA256(pepper, rawPasscode) and returns the result as a
// base64url-encoded string. This output is used as the input to argon2id,
// making offline cracking impossible without also compromising Vault.
func Apply(pepper []byte, rawPasscode string) string {
	mac := hmac.New(sha256.New, pepper)
	mac.Write([]byte(rawPasscode))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
