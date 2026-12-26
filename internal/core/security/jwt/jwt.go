package jwt

import (
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

var (
	ErrInvalidToken  = errors.New("jwt: invalid or expired token")
	ErrInvalidClaims = errors.New("jwt: claims missing required fields")
)

const (
	TokenTypeAccess  = "access"
	TokenTypeRefresh = "refresh"
)

type Claims struct {
	SessionID  uuid.UUID `json:"sid"`
	PasscodeID uuid.UUID `json:"pid"`
	Type       string    `json:"typ"`
	TokenID    uuid.UUID `json:"jti,omitempty"` // rotation id; set on refresh tokens
	jwt.RegisteredClaims
}

type Signer struct {
	key        []byte // secret key obtained from Vault for signing and verifying JWTs
	issuer     string
	accessTTL  time.Duration
	refreshTTL time.Duration
}

func NewSigner(keyBytes []byte, issuer string, accessTTL, refreshTTL time.Duration) *Signer {
	return &Signer{
		key:        keyBytes,
		issuer:     issuer,
		accessTTL:  accessTTL,
		refreshTTL: refreshTTL,
	}
}

// RefreshTTL is the configured maximum lifetime of a refresh token. Callers clamp
// this down to a session's remaining life before signing.
func (s *Signer) RefreshTTL() time.Duration { return s.refreshTTL }

func (s *Signer) sign(sessionID, passcodeID, jti uuid.UUID, typ string, ttl time.Duration) (string, error) {
	now := time.Now().UTC()
	claims := Claims{
		SessionID:  sessionID,
		PasscodeID: passcodeID,
		Type:       typ,
		TokenID:    jti,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    s.issuer,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString(s.key)
	if err != nil {
		return "", fmt.Errorf("jwt: signing failed: %w", err)
	}
	return signed, nil
}

// SignAccess mints a short-lived access token (typ="access", no jti).
func (s *Signer) SignAccess(sessionID, passcodeID uuid.UUID) (string, error) {
	return s.sign(sessionID, passcodeID, uuid.Nil, TokenTypeAccess, s.accessTTL)
}

// SignRefresh mints a refresh token (typ="refresh") carrying the rotation id jti.
// ttl is caller-provided (already clamped to the session's remaining life).
func (s *Signer) SignRefresh(sessionID, passcodeID, jti uuid.UUID, ttl time.Duration) (string, error) {
	return s.sign(sessionID, passcodeID, jti, TokenTypeRefresh, ttl)
}

func (s *Signer) verify(tokenString, wantType string) (*Claims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &Claims{}, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("jwt: unexpected signing method %v", t.Header["alg"])
		}
		return s.key, nil
	}, jwt.WithIssuer(s.issuer), jwt.WithExpirationRequired())

	if err != nil {
		return nil, ErrInvalidToken
	}

	claims, ok := token.Claims.(*Claims)
	if !ok || claims.SessionID == uuid.Nil || claims.PasscodeID == uuid.Nil {
		return nil, ErrInvalidClaims
	}
	if claims.Type != wantType {
		return nil, ErrInvalidToken
	}
	if wantType == TokenTypeRefresh && claims.TokenID == uuid.Nil {
		return nil, ErrInvalidClaims
	}

	return claims, nil
}

// VerifyAccess validates signature, issuer, expiry, and that typ=="access".
func (s *Signer) VerifyAccess(token string) (*Claims, error) { return s.verify(token, TokenTypeAccess) }

// VerifyRefresh validates signature, issuer, expiry, that typ=="refresh", and a
// non-nil jti.
func (s *Signer) VerifyRefresh(token string) (*Claims, error) {
	return s.verify(token, TokenTypeRefresh)
}
