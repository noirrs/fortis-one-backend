package handlers

import (
	"context"
	"time"

	"github.com/gofiber/fiber/v3"
	jwtpkg "github.com/noirrs/fortis-one-backend/internal/core/security/jwt"
	"github.com/noirrs/fortis-one-backend/internal/core/telegram"
	authsvc "github.com/noirrs/fortis-one-backend/internal/modules/auth"
	"github.com/noirrs/fortis-one-backend/internal/modules/passcode"
	"github.com/noirrs/fortis-one-backend/internal/shared/logging"
)

// WAFClient is the subset of cloudflare.WAFClient used by auth handlers.
type WAFClient interface {
	OpenWindow(ctx context.Context, ip string) error
	OpenWindowForPath(ctx context.Context, ip, path string) error
	CloseWindow(ctx context.Context) error
}

// AuthStateStore is the subset of authstate.Store used by auth handlers.
type AuthStateStore interface {
	SetAwaitingTelegram(ctx context.Context, ip string, cancel context.CancelFunc, ttl time.Duration) error
	IsAwaitingTelegram(ctx context.Context, ip string) (bool, error)
	TransitionToPasscodePending(ctx context.Context, ip, flow string, ttl time.Duration) error
	GetPasscodePending(ctx context.Context, ip string) (string, error)
	SetMatrixPending(ctx context.Context, ip, gridID string, ttl time.Duration) error
	GetMatrixPending(ctx context.Context, ip string) (string, error)
	DeleteAll(ctx context.Context, ip string)
}

// GeoIPResolver is the subset of geoip.Resolver used by auth handlers.
type GeoIPResolver interface {
	CountryCode(ip string) (string, error)
}

// KnockVerifier is the subset of knock.Verifier used by auth handlers.
type KnockVerifier interface {
	Verify(ctx context.Context, signature, timestamp string) error
}

// TelegramBot is the subset of telegram.Bot used by auth handlers.
type TelegramBot interface {
	SendKnockNotification(ctx context.Context, ip, timestamp string, windowTTL time.Duration) (*telegram.KnockNotification, error)
}

type Handler struct {
	PasscodeService passcode.PasscodeService
	SessionService  authsvc.SessionService
	WAF             WAFClient
	Telegram        TelegramBot
	AuthState       AuthStateStore
	KnockVerifier   KnockVerifier
	JWTSigner       *jwtpkg.Signer
	GeoIP           GeoIPResolver
	Logger          *logging.Logger
}

// ghost returns fiber.ErrNotFound — byte-for-byte identical to hitting an unknown route.
// Every failure path in unauthenticated handlers must use this. Never return 400/401/403/500
// to an unauthenticated caller; doing so confirms the route exists and leaks state.
func ghost() error {
	return fiber.ErrNotFound
}
