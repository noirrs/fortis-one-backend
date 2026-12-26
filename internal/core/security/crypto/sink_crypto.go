package crypto

import (
	"encoding/json"

	"github.com/noirrs/fortis-one-backend/internal/core/security/aad"
	"github.com/noirrs/fortis-one-backend/internal/core/security/crypto/keys"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/logging"
)

type EncryptedPayload struct {
	EncryptedDataKey []byte `json:"encrypted_data_key"`
	Nonce            []byte `json:"nonce"`
	Ciphertext       []byte `json:"ciphertext"`
	Timestamp        any    `json:"ts"`
	AAD              []byte `json:"aad,omitempty"`
}

func NewSinkCrypto(keyManager *keys.KeyManager) *SinkCrypto {
	return &SinkCrypto{
		keyManager: keyManager,
	}
}

type SinkCrypto struct {
	keyManager *keys.KeyManager
}

func (s *SinkCrypto) EncryptForSink(v types.LogEntry) (*EncryptedPayload, error) {
	key, err := s.keyManager.GetActiveDataKey()
	if err != nil {
		return nil, err
	}
	defer keys.SecureZero(key.Plaintext)

	raw, err := json.Marshal(v) // serialize log entry to JSON bytes
	if err != nil {
		return nil, err
	}
	defer keys.SecureZero(raw)

	nonce, ct, err := EncryptAESGCM(key.Plaintext, raw)
	if err != nil {
		return nil, err
	}

	aad := aadmanager.GenerateForLog(v.ServiceName, v.Component, string(v.Environment))

	return &EncryptedPayload{
		EncryptedDataKey: key.Encrypted,
		Nonce:            nonce,
		Ciphertext:       ct,
		Timestamp:        v.Timestamp,
		AAD:              aad,
	}, nil
}
