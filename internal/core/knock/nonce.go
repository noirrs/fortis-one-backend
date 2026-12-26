package knock

import (
	"context"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

const nonceKeyPrefix = "fortis:knock:nonce:"

// NonceStore records seen knock signatures and rejects replays.
// CheckAndSet must be atomic: it records the nonce only if it has not been seen,
// returning true if it was already present (replay detected).
type NonceStore interface {
	CheckAndSet(ctx context.Context, nonce string, ttl time.Duration) (alreadySeen bool, err error)
}

// RedisNonceStore implements NonceStore using Redis SET NX EX — one round trip,
// fully atomic, no race between check and set.
type RedisNonceStore struct {
	client *goredis.Client
}

func NewRedisNonceStore(client *goredis.Client) *RedisNonceStore {
	return &RedisNonceStore{client: client}
}

func (s *RedisNonceStore) CheckAndSet(ctx context.Context, nonce string, ttl time.Duration) (bool, error) {
	key := nonceKeyPrefix + nonce
	// SetNX returns true if the key was SET (first time seen), false if it already existed.
	set, err := s.client.SetNX(ctx, key, 1, ttl).Result()
	if err != nil {
		return false, err
	}
	return !set, nil // !set == already existed == replay
}
