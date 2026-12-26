package models

import (
	"time"

	"github.com/google/uuid"
	"github.com/noirrs/fortis-one-backend/internal/shared/models"
)

type Session struct {
	models.BaseModel `bson:",inline"` // uuid field serves directly as the unique SessionID (Token ID)
	PasscodeID       uuid.UUID        `bson:"passcodeId" json:"passcodeId"` // ID reference of the Passcode that opened this session
	LoginIP          string           `bson:"loginIp" json:"loginIp"`       // IP address at login time (guards against IP hijacking / session pinning)
	UserAgent        string           `bson:"userAgent" json:"userAgent"`   // Browser and OS signature (device fingerprint check)
	Location         string           `bson:"location" json:"location"`     // Country code at login time (e.g. "DE", "FR" — geographic lock enforcement)
	ExpiresAt        time.Time        `bson:"expiresAt" json:"expiresAt"`   // Hard expiry after which the session is invalid and will be removed by MongoDB TTL
	RefreshTokenID   uuid.UUID        `bson:"refreshTokenId" json:"-"`      // jti of the currently-valid refresh token; rotated on each refresh (reuse detection)
}

func GetCollectionName() string {
	return "sessions"
}

func (s *Session) BeforeCreate() {
	s.BaseModel.BeforeCreate()
	if s.ExpiresAt.IsZero() {
		s.ExpiresAt = time.Now().UTC().Add(30 * 24 * time.Hour) // Default session expiry: 30 days from creation
	}
}

// Hard-delete only: the document is fully removed on logout or when the linked passcode is deleted.
