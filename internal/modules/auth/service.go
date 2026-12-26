package auth

import (
	"context"
	"time"

	"github.com/google/uuid"
	authModels "github.com/noirrs/fortis-one-backend/internal/modules/auth/models"
	passcodeModels "github.com/noirrs/fortis-one-backend/internal/modules/passcode/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/logging"
	. "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	types "github.com/noirrs/fortis-one-backend/internal/shared/types/logging"
)

// rootSessionDuration caps sessions for passcodes with no ExpiresAt (root only).
const rootSessionDuration = time.Hour * 24 * 365 * 100 // infinite duration is not possible with MongoDB TTL indexes
const maxNonRootSessionDuration = time.Hour * 24 * 30  // 30 days

// PasscodeLookup is the subset of passcode.PasscodeService needed to verify that a
// session's backing passcode still exists and hasn't expired. Defined here rather
// than importing the passcode package directly: passcode.PasscodeService already
// depends on auth.SessionService (as SessionRevoker) for cascade revocation on
// delete, so importing passcode here would create an import cycle. Wired in at
// bootstrap via SetPasscodeLookup once both services exist.
type PasscodeLookup interface {
	GetPasscodeByUUID(ctx context.Context, id uuid.UUID) (*passcodeModels.Passcode, error)
}

type SessionService interface {
	CreateSession(ctx context.Context, passcode *passcodeModels.Passcode, loginIP, userAgent, location string) (*authModels.Session, error)
	GetSessionByUUID(ctx context.Context, id uuid.UUID) (*authModels.Session, error)
	ValidateSession(ctx context.Context, id uuid.UUID, loginIP, userAgent string) (*authModels.Session, error)
	RevokeSession(ctx context.Context, id uuid.UUID) error
	RevokeSessionsByPasscodeID(ctx context.Context, passcodeID uuid.UUID) error
	RotateRefreshToken(ctx context.Context, sessionID, newJTI uuid.UUID) error
	SetPasscodeLookup(pl PasscodeLookup)
}

type sessionService struct {
	repo      SessionRepository
	logger    *logging.Logger
	passcodes PasscodeLookup
}

func NewSessionService(repo SessionRepository, logger *logging.Logger) SessionService {
	return &sessionService{
		repo:   repo,
		logger: logger,
	}
}

// SetPasscodeLookup wires the passcode-existence/expiry check used by ValidateSession.
// Left unset, ValidateSession falls back to session-only checks (e.g. in tests that
// construct a sessionService without a passcode service available).
func (s *sessionService) SetPasscodeLookup(pl PasscodeLookup) {
	s.passcodes = pl
}

func (s *sessionService) CreateSession(ctx context.Context, passcode *passcodeModels.Passcode, loginIP, userAgent, location string) (*authModels.Session, error) {
	if passcode == nil {
		return nil, ErrUnauthorized
	}
	if loginIP == "" || userAgent == "" || location == "" {
		return nil, ErrInvalidInput
	}

	now := time.Now().UTC()
	var expiresAt time.Time
	if passcode.ExpiresAt != nil {
		if passcode.ExpiresAt.Before(now) {
			return nil, ErrUnauthorized
		}
		if passcode.ExpiresAt.Sub(now) > maxNonRootSessionDuration {
			expiresAt = now.Add(maxNonRootSessionDuration)
		} else {
			expiresAt = *passcode.ExpiresAt
		}
	} else {
		expiresAt = now.Add(rootSessionDuration)
	}

	session := &authModels.Session{
		PasscodeID:     passcode.UUID,
		LoginIP:        loginIP,
		UserAgent:      userAgent,
		Location:       location,
		ExpiresAt:      expiresAt,
		RefreshTokenID: uuid.New(), // initial refresh-token jti; rotated on each /refresh
	}

	if err := s.repo.CreateSession(ctx, session); err != nil {
		s.logger.WithField("error", err.Error()).Error(types.MsgSessionCreateFailed)
		return nil, ErrInternal
	}

	return session, nil
}

func (s *sessionService) GetSessionByUUID(ctx context.Context, id uuid.UUID) (*authModels.Session, error) {
	if id == uuid.Nil {
		return nil, ErrInvalidInput
	}

	session, err := s.repo.GetSessionByUUID(ctx, id)
	if err != nil {
		s.logger.WithField("error", err.Error()).Error(types.MsgSessionGetFailed)
		return nil, ErrInternal
	}
	if session == nil {
		return nil, ErrUnauthorized
	}

	return session, nil
}

func (s *sessionService) ValidateSession(ctx context.Context, id uuid.UUID, loginIP, userAgent string) (*authModels.Session, error) {
	session, err := s.GetSessionByUUID(ctx, id)
	if err != nil {
		return nil, err
	}

	if time.Now().After(session.ExpiresAt) {
		return nil, ErrUnauthorized
	}
	if session.LoginIP != loginIP {
		return nil, ErrUnauthorized
	}
	if session.UserAgent != userAgent {
		return nil, ErrUnauthorized
	}

	// A session's own ExpiresAt is set at creation and never re-derived — it does not
	// shrink if the backing passcode is later deleted or expires. Re-check the passcode
	// itself here so a session outlives its passcode for at most one validation, not
	// up to the session's full remaining TTL (up to 30 days for non-root passcodes).
	if s.passcodes != nil {
		p, err := s.passcodes.GetPasscodeByUUID(ctx, session.PasscodeID)
		if err != nil {
			return nil, ErrUnauthorized
		}
		if p.ExpiresAt != nil && p.ExpiresAt.Before(time.Now()) {
			return nil, ErrUnauthorized
		}
	}

	// Country validation for non-root sessions is handled in the handler, not here.

	return session, nil
}

func (s *sessionService) RevokeSession(ctx context.Context, id uuid.UUID) error {
	if id == uuid.Nil {
		return ErrInvalidInput
	}

	if err := s.repo.DeleteSessionByUUID(ctx, id); err != nil {
		s.logger.WithField("error", err.Error()).Error(types.MsgSessionDeleteFailed)
		return ErrInternal
	}

	return nil
}

// RotateRefreshToken swaps the session's stored refresh-token jti to newJTI. It
// deliberately does not touch ExpiresAt — refreshing never extends a session's
// absolute lifetime.
func (s *sessionService) RotateRefreshToken(ctx context.Context, sessionID, newJTI uuid.UUID) error {
	if sessionID == uuid.Nil || newJTI == uuid.Nil {
		return ErrInvalidInput
	}

	if err := s.repo.RotateRefreshToken(ctx, sessionID, newJTI); err != nil {
		s.logger.WithField("error", err.Error()).Error(types.MsgSessionUpdateFailed)
		return ErrInternal
	}

	return nil
}

func (s *sessionService) RevokeSessionsByPasscodeID(ctx context.Context, passcodeID uuid.UUID) error {
	if passcodeID == uuid.Nil {
		return ErrInvalidInput
	}

	if err := s.repo.DeleteSessionsByPasscodeID(ctx, passcodeID); err != nil {
		s.logger.WithField("error", err.Error()).Error(types.MsgSessionDeleteByPasscodeFailed)
		return ErrInternal
	}

	return nil
}
