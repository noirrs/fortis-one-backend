package keys

import (
	"context"
	"sync"
	"time"
)

type KeyManager struct {
	vault   *VaultClient
	active  *DataKey
	mu      sync.Mutex
	ttl     time.Duration
	keyName string // Name of the transit key in Vault (e.g., "data-master", "log-master", "secret-master")
}

type KeyManagerInterface interface {
	GetActiveDataKey() (*DataKey, error)
	rotateDataKey() error
}

func NewKeyManager(vault *VaultClient, ttl time.Duration, keyName string) (*KeyManager, error) {
	km := &KeyManager{
		vault:   vault,
		ttl:     ttl,
		keyName: keyName,
	}

	if err := km.rotateDataKey(); err != nil {
		return nil, err
	}
	return km, nil
}

func (km *KeyManager) rotateDataKey() error {
	plaintext, encrypted, err := km.vault.GenerateDataKey(context.Background(), km.keyName)
	if err != nil {
		return err
	}

	km.active = &DataKey{
		Plaintext: plaintext,
		Encrypted: encrypted,
		CreatedAt: time.Now(),
	}

	return nil
}

func (km *KeyManager) GetActiveDataKey() (*DataKey, error) {
	km.mu.Lock()
	defer km.mu.Unlock()

	if km.active == nil || time.Since(km.active.CreatedAt) > km.ttl {
		if err := km.rotateDataKey(); err != nil {
			return nil, err
		}
	}

	return km.active, nil
}
