package keys

import (
	"context"
	"encoding/base64"
	"fmt"

	vault "github.com/hashicorp/vault/api"
)

type VaultClient struct {
	client *vault.Client
}

func NewVaultClient(addr, token string) (*VaultClient, error) {
	cfg := vault.DefaultConfig()
	cfg.Address = addr

	c, err := vault.NewClient(cfg)
	if err != nil {
		return nil, err
	}

	c.SetToken(token)

	return &VaultClient{
		client: c,
	}, nil
}

// key: symmetric encryption, transit key name in Vault (e.g., "data-master", "log-master", "secret-master")
// GenerateDataKey returns (plaintext, encrypted) | plaintext is only in RAM, encrypted ciphertext will be stored in DB with metadata
func (v *VaultClient) GenerateDataKey(ctx context.Context, key string) ([]byte, []byte, error) {
	path := fmt.Sprintf("transit/datakey/plaintext/%s", key)

	sec, err := v.client.Logical().WriteWithContext(ctx, path, nil)
	if err != nil {
		return nil, nil, err
	}

	pt, err := base64.StdEncoding.DecodeString(sec.Data["plaintext"].(string))
	if err != nil {
		return nil, nil, err
	}

	ct := []byte(sec.Data["ciphertext"].(string))
	return pt, ct, nil // pt: plaintext data key, ct: encrypted data key, nil error
}

// DecryptDataKey decrypts the encrypted data key using Vault and returns the plaintext data key
func (v *VaultClient) DecryptDataKey(ctx context.Context, key string, encrypted []byte) ([]byte, error) {
	path := fmt.Sprintf("transit/decrypt/%s", key)

	sec, err := v.client.Logical().WriteWithContext(ctx, path, map[string]interface{}{
		"ciphertext": string(encrypted),
	})
	if err != nil {
		return nil, err
	}

	return base64.StdEncoding.DecodeString(sec.Data["plaintext"].(string)) // .(string) to convert from interface{} to string, then decode base64 to get plaintext bytes
}

// GetKVSecret reads a raw secret value from Vault KV v2 at the given path.
// The path should be the logical path without the "secret/" mount prefix
// (e.g. "fortis/passcode-pepper" for mount "secret/").
// Returns the raw bytes of the "value" field in the secret data.
func (v *VaultClient) GetKVSecret(ctx context.Context, path string) ([]byte, error) {
	sec, err := v.client.KVv2("secret").Get(ctx, path)
	if err != nil {
		return nil, fmt.Errorf("vault: KV read failed for path %q: %w", path, err)
	}
	if sec == nil || sec.Data == nil {
		return nil, fmt.Errorf("vault: no data at path %q", path)
	}

	raw, ok := sec.Data["value"] // ok checks if "value" key exists in the map
	if !ok {
		return nil, fmt.Errorf("vault: missing \"value\" field at path %q", path)
	}

	switch v := raw.(type) {
	case string:
		return []byte(v), nil
	case []byte:
		return v, nil
	default:
		return nil, fmt.Errorf("vault: unexpected type %T for \"value\" at path %q", raw, path)
	}
}
