package keys

import "time"

type DataKey struct {
	Plaintext []byte // AES-256 key (RAM only)
	Encrypted []byte // vault:v1:....
	CreatedAt time.Time
}

type KeyPurpose string

const (
	KeyPurposeLogs     KeyPurpose = "logs"
	KeyPurposeSecrets  KeyPurpose = "secrets"
	KeyPurposePayloads KeyPurpose = "payloads"
)

type KeyMetadata struct {
	ID        string
	Purpose   KeyPurpose
	CreatedAt int64
}
