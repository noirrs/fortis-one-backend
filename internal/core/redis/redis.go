package redis

import (
	"context"
	"fmt"
	"time"

	"github.com/noirrs/fortis-one-backend/internal/core/config"
	goredis "github.com/redis/go-redis/v9"
)

// Client wraps go-redis to provide a single connection point for the application.
type Client struct {
	rdb *goredis.Client
}

func NewClient(cfg config.RedisConfig) (*Client, error) {
	rdb := goredis.NewClient(&goredis.Options{
		Addr:     cfg.Address,
		Password: cfg.Password,
		DB:       cfg.DB,
	})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := rdb.Ping(ctx).Err(); err != nil {
		return nil, fmt.Errorf("redis: connection failed: %w", err)
	}

	return &Client{rdb: rdb}, nil
}

// Unwrap returns the underlying go-redis client for use by packages that need
// the full redis API (e.g. authstate, matrix RedisGridStore).
func (c *Client) Unwrap() *goredis.Client {
	return c.rdb
}

func (c *Client) Close() error {
	return c.rdb.Close()
}
