package authstate

import (
	"context"
	"errors"
	"sync"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

const (
	keyAwaitingTelegram = "fortis:auth:state:awaiting_telegram:"
	keyPasscodePending  = "fortis:auth:state:passcode_pending:"
	keyMatrixPending    = "fortis:auth:state:matrix_pending:"
)

var ErrNoState = errors.New("authstate: no active auth state for this IP")

// Store manages the Redis TTL keys that drive the auth state machine and holds
// in-memory cancel functions for active Telegram long-poll goroutines.
type Store struct {
	rdb     *goredis.Client
	mu      sync.Mutex
	cancels map[string]context.CancelFunc // keyed by IP
}

func NewStore(rdb *goredis.Client) *Store {
	return &Store{
		rdb:     rdb,
		cancels: make(map[string]context.CancelFunc),
	}
}

// SetAwaitingTelegram marks an IP as having an open knock with a pending Telegram confirmation.
// The cancel function is stored in-memory so it can be fired on success or timeout.
func (s *Store) SetAwaitingTelegram(ctx context.Context, ip string, cancel context.CancelFunc, ttl time.Duration) error {
	if err := s.rdb.Set(ctx, keyAwaitingTelegram+ip, "1", ttl).Err(); err != nil {
		return err
	} // 1 is arbitrary, we just need a value to exist for the key. 0 would be confusing.
	s.mu.Lock()
	s.cancels[ip] = cancel
	s.mu.Unlock()
	return nil
}

func (s *Store) IsAwaitingTelegram(ctx context.Context, ip string) (bool, error) {
	err := s.rdb.Get(ctx, keyAwaitingTelegram+ip).Err()
	if err == goredis.Nil {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// TransitionToPasscodePending clears the awaiting-telegram state and sets the
// passcode-pending state, allowing the IP to hit /passcode-login.
// flow must be "flow_a" or "flow_b".
func (s *Store) TransitionToPasscodePending(ctx context.Context, ip, flow string, ttl time.Duration) error {
	pipe := s.rdb.Pipeline()
	pipe.Del(ctx, keyAwaitingTelegram+ip)
	pipe.Del(ctx, keyMatrixPending+ip)
	pipe.Set(ctx, keyPasscodePending+ip, flow, ttl)
	_, err := pipe.Exec(ctx)
	return err
}

func (s *Store) GetPasscodePending(ctx context.Context, ip string) (string, error) {
	flow, err := s.rdb.Get(ctx, keyPasscodePending+ip).Result()
	if err == goredis.Nil {
		return "", ErrNoState
	}
	return flow, err
}

// SetMatrixPending stores the active gridID for an IP entering Flow B.
func (s *Store) SetMatrixPending(ctx context.Context, ip, gridID string, ttl time.Duration) error {
	return s.rdb.Set(ctx, keyMatrixPending+ip, gridID, ttl).Err()
}

func (s *Store) GetMatrixPending(ctx context.Context, ip string) (string, error) {
	gridID, err := s.rdb.Get(ctx, keyMatrixPending+ip).Result()
	if err == goredis.Nil {
		return "", ErrNoState
	}
	return gridID, err
}

// DeleteAll removes every auth state key for the given IP and fires the
// Telegram goroutine cancel function if one is registered.
// Call this on any auth failure or after successful session issuance.
func (s *Store) DeleteAll(ctx context.Context, ip string) {
	s.rdb.Del(ctx,
		keyAwaitingTelegram+ip,
		keyPasscodePending+ip,
		keyMatrixPending+ip,
	)

	s.mu.Lock()
	if cancel, ok := s.cancels[ip]; ok {
		cancel()
		delete(s.cancels, ip)
	}
	s.mu.Unlock()
}
