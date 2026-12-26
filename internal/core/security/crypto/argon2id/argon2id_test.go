package argon2id

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var testCfg = Config{
	Memory:      64 * 1024,
	Iterations:  1,
	Parallelism: 1,
	KeyLen:      32,
	SaltLen:     16,
}

func TestHash_ProducesValidPHC(t *testing.T) {
	h, err := Hash("password", testCfg)
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(h, "$argon2id$"), "hash must start with PHC identifier")
	parts := strings.Split(h, "$")
	assert.Len(t, parts, 6, "PHC string must have exactly 6 dollar-delimited parts")
}

func TestHash_DifferentSaltsEachCall(t *testing.T) {
	h1, err := Hash("password", testCfg)
	require.NoError(t, err)
	h2, err := Hash("password", testCfg)
	require.NoError(t, err)
	assert.NotEqual(t, h1, h2, "two hashes of the same password must differ (random salts)")
}

func TestVerify_CorrectPassword(t *testing.T) {
	h, err := Hash("correct-horse-battery-staple", testCfg)
	require.NoError(t, err)

	ok, err := Verify("correct-horse-battery-staple", h)
	require.NoError(t, err)
	assert.True(t, ok)
}

func TestVerify_WrongPassword(t *testing.T) {
	h, err := Hash("correct", testCfg)
	require.NoError(t, err)

	ok, err := Verify("incorrect", h)
	require.NoError(t, err)
	assert.False(t, ok)
}

func TestVerify_EmptyPassword(t *testing.T) {
	h, err := Hash("password", testCfg)
	require.NoError(t, err)

	ok, err := Verify("", h)
	require.NoError(t, err)
	assert.False(t, ok)
}

func TestVerify_MalformedHash(t *testing.T) {
	cases := []string{
		"",
		"notahash",
		"$argon2id$",
		"$argon2id$v=19$m=65536,t=1,p=1$badsalt",
		"$bcrypt$v=19$m=65536,t=1,p=1$salt$hash",
	}
	for _, encoded := range cases {
		_, err := Verify("password", encoded)
		assert.ErrorIs(t, err, ErrInvalidHash, "encoded=%q", encoded)
	}
}

func TestVerify_TamperedHash(t *testing.T) {
	h, err := Hash("password", testCfg)
	require.NoError(t, err)

	// Flip a character well before the end of the hash segment, not the last
	// character of the string: base64's final character can carry "don't care"
	// tail bits (padding), so replacing it with a fixed value occasionally
	// decodes to the exact same bytes as the original by coincidence, making
	// the tamper a no-op and the test flaky. A middle character has no such
	// ambiguity — any change there always changes the decoded bytes.
	idx := len(h) - 10
	replacement := byte('X')
	if h[idx] == replacement {
		replacement = 'Y'
	}
	tampered := h[:idx] + string(replacement) + h[idx+1:]

	ok, err := Verify("password", tampered)
	// may be ErrInvalidHash (bad base64) or ok=false — either is acceptable
	if err == nil {
		assert.False(t, ok)
	}
}
