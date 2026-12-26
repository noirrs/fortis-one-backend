package matrix

import (
	"context"
	"encoding/json"
	"fmt"

	goredis "github.com/redis/go-redis/v9"
)

const redisKeyPrefix = "fortis:auth:grid:"

// RedisGridStore stores short-lived Grid sessions in Redis.
// TTL is enforced by Redis key expiry — no background cleanup needed.
type RedisGridStore struct {
	rdb *goredis.Client
}

func NewRedisGridStore(rdb *goredis.Client) *RedisGridStore {
	return &RedisGridStore{rdb: rdb}
}

func (s *RedisGridStore) Store(g *Grid) error {
	data, err := json.Marshal(g) // marshal function is used to convert the Grid struct into JSON format for storage in Redis.
	if err != nil {
		return fmt.Errorf("matrix: failed to marshal grid: %w", err)
	}

	ctx := context.Background()
	ttl := g.ExpiresAt.Sub(timeNow())
	if ttl <= 0 {
		return ErrGridExpired
	}

	return s.rdb.Set(ctx, redisKeyPrefix+g.ID, data, ttl).Err()
}

func (s *RedisGridStore) Get(id string) (*Grid, error) {
	ctx := context.Background()

	data, err := s.rdb.Get(ctx, redisKeyPrefix+id).Bytes()
	if err == goredis.Nil {
		// Key absent — either never existed or TTL expired; Redis handles both the same way.
		return nil, ErrGridExpired
	}
	if err != nil {
		return nil, fmt.Errorf("matrix: redis get failed: %w", err)
	}

	var g Grid
	if err := json.Unmarshal(data, &g); err != nil {
		return nil, fmt.Errorf("matrix: failed to unmarshal grid: %w", err)
	}

	return &g, nil // pointer return is used to allow returning nil in case of an error, and to avoid unnecessary copying of the Grid struct when it is returned successfully.
}

func (s *RedisGridStore) Delete(id string) error {
	return s.rdb.Del(context.Background(), redisKeyPrefix+id).Err()
}
