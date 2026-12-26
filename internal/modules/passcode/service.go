package passcode

import (
	"context"
	"crypto/subtle"
	"strings"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
	"github.com/noirrs/fortis-one-backend/internal/core/security/crypto/argon2id"
	"github.com/noirrs/fortis-one-backend/internal/core/security/crypto/pepper"
	"github.com/noirrs/fortis-one-backend/internal/core/security/matrix"
	"github.com/noirrs/fortis-one-backend/internal/modules/passcode/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/logging"
	. "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	types "github.com/noirrs/fortis-one-backend/internal/shared/types/logging"
)

// GridChallenge is the public representation of a matrix challenge grid.
// It contains the grid ID (used when submitting positions) and the cell contents.
// The ExpiresAt field is intentionally omitted from JSON to avoid leaking TTL info.
type GridChallenge struct {
	ID    string     `json:"id"`
	Rows  int        `json:"rows"`
	Cols  int        `json:"cols"`
	Cells [][]string `json:"cells"`
}

// MaxPasscodeExpiryDuration caps how far in the future a non-root passcode's
// ExpiresAt may be set, forcing periodic rotation instead of indefinite access.
const MaxPasscodeExpiryDuration = 30 * 24 * time.Hour

// SessionRevoker is the subset of auth.SessionService needed to cascade a
// passcode deletion into revocation of every session issued from it. Defined
// here (rather than importing the auth package) to keep passcode independent
// of auth — auth already depends on passcode/models, so the reverse import
// would risk a cycle if auth ever needs more from this package.
type SessionRevoker interface {
	RevokeSessionsByPasscodeID(ctx context.Context, passcodeID uuid.UUID) error
}

type PasscodeService interface {
	CreatePasscode(ctx context.Context, passcode *models.Passcode) error
	CreateRootPasscode(ctx context.Context, passcode *models.Passcode, positions []models.GridPosition) error
	GenerateGrid(ctx context.Context) (*GridChallenge, error)
	VerifyMatrixChallenge(ctx context.Context, gridID, response string) error
	GetPasscodeByUUID(ctx context.Context, id uuid.UUID) (*models.Passcode, error)
	GetPasscodeByName(ctx context.Context, name string) (*models.Passcode, error)
	GetRootPasscode(ctx context.Context) (*models.Passcode, error)
	ValidatePasscode(ctx context.Context, name, rawPasscode string) (*models.Passcode, error)
	DeletePasscode(ctx context.Context, id uuid.UUID) error
}

type passcodeService struct {
	repo      PasscodeRepository
	validator *validator.Validate
	logger    *logging.Logger
	argon2Cfg argon2id.Config
	gridStore *matrix.RedisGridStore
	pepper    []byte
	dummyHash string // pre-computed hash to burn argon2id time on "not found" lookups
	sessions  SessionRevoker
}

func NewPasscodeService(
	repo PasscodeRepository,
	validator *validator.Validate,
	logger *logging.Logger,
	argon2Cfg argon2id.Config,
	gridStore *matrix.RedisGridStore,
	pepperBytes []byte,
	sessions SessionRevoker,
) PasscodeService {
	// Pre-compute a dummy hash at startup so ValidatePasscode can burn argon2id
	// time even when the passcode name is not found — prevents timing oracles.
	dummy, _ := argon2id.Hash("__fortis_timing_equalizer__", argon2Cfg)
	return &passcodeService{
		repo:      repo,
		validator: validator,
		logger:    logger,
		argon2Cfg: argon2Cfg,
		gridStore: gridStore,
		pepper:    pepperBytes,
		dummyHash: dummy,
		sessions:  sessions,
	}
}

// peppered returns the HMAC-SHA256(pepper, raw) input that is fed into argon2id.
func (s *passcodeService) peppered(raw string) string {
	return pepper.Apply(s.pepper, raw)
}

func (s *passcodeService) CreatePasscode(ctx context.Context, passcode *models.Passcode) error {
	if err := s.validator.Struct(passcode); err != nil { // verify structure, field constraints, etc.
		return ErrInvalidInput
	}

	if passcode.AccessLevel == models.AccessLevelRoot { // root passcode creation is separated
		return ErrForbidden
	}
	if passcode.CreatedBy == uuid.Nil { // must have a valid creator
		return ErrInvalidInput
	}

	// Verify the creator exists and has not expired.
	creator, err := s.repo.GetPasscodeByUUID(ctx, passcode.CreatedBy)
	if err != nil {
		s.logger.WithField("error", err.Error()).Error(types.MsgPasscodeGetFailed)
		return ErrInternal
	}
	if creator == nil {
		return ErrInvalidInput
	}
	if creator.ExpiresAt != nil && creator.ExpiresAt.Before(time.Now()) { // nil for root passcodes, otherwise must be in the future
		return ErrUnauthorized
	}

	// Only admin and root passcodes may create new passcodes.
	if creator.AccessLevel != models.AccessLevelAdmin && creator.AccessLevel != models.AccessLevelRoot {
		return ErrForbidden
	}

	// All non-root passcodes must carry a future expiry, capped to prevent indefinite access.
	if passcode.ExpiresAt == nil || passcode.ExpiresAt.Before(time.Now()) {
		return ErrInvalidInput
	}
	if maxExpiry := time.Now().Add(MaxPasscodeExpiryDuration); passcode.ExpiresAt.After(maxExpiry) {
		passcode.ExpiresAt = &maxExpiry
	}
	if strings.TrimSpace(passcode.EncryptedPasscode) == "" {
		return ErrInvalidInput
	}

	existing, err := s.repo.GetPasscodeByName(ctx, passcode.Name)
	if err != nil {
		s.logger.WithField("error", err.Error()).Error(types.MsgPasscodeGetByNameFailed)
		return ErrInternal
	}
	if existing != nil {
		return ErrPasscodeAlreadyExists
	}

	hash, err := argon2id.Hash(s.peppered(passcode.EncryptedPasscode), s.argon2Cfg)
	if err != nil {
		return ErrInternal
	}
	passcode.EncryptedPasscode = hash
	passcode.EncryptionType = "argon2id"

	if err := s.repo.CreatePasscode(ctx, passcode); err != nil {
		if err == ErrPasscodeAlreadyExists {
			return ErrPasscodeAlreadyExists
		}
		s.logger.WithField("error", err.Error()).Error(types.MsgPasscodeCreateFailed)
		return ErrInternal
	}
	return nil
}

// createRootPasscode creates the single system-level root passcode.
// It rejects if a root passcode already exists (enforced both here and by a
// partial unique DB index to prevent TOCTOU races).
// ExpiresAt and CreatedBy are always cleared — root passcodes have no owner or expiry.
func (s *passcodeService) createRootPasscode(ctx context.Context, passcode *models.Passcode) error {
	if passcode.Name == "" || strings.TrimSpace(passcode.EncryptedPasscode) == "" {
		return ErrInvalidInput
	}
	passcode.AccessLevel = models.AccessLevelRoot

	// check if a root passcode already exists; only one is allowed
	roots, err := s.repo.GetPasscodeByAccessLevel(ctx, models.AccessLevelRoot)
	if err != nil {
		s.logger.WithField("error", err.Error()).Error(types.MsgPasscodeGetByAccessLevelFailed)
		return ErrInternal
	}
	if len(roots) > 0 {
		return ErrForbidden // only one root passcode is allowed
	}

	// check if a passcode with the same name already exists; names must be unique
	existing, err := s.repo.GetPasscodeByName(ctx, passcode.Name)
	if err != nil {
		s.logger.WithField("error", err.Error()).Error(types.MsgPasscodeGetByNameFailed)
		return ErrInternal
	}
	if existing != nil {
		return ErrPasscodeAlreadyExists
	}

	// hash the raw passcode with pepper and argon2id before storing
	hash, err := argon2id.Hash(s.peppered(passcode.EncryptedPasscode), s.argon2Cfg)
	if err != nil {
		return ErrInternal
	}
	passcode.EncryptedPasscode = hash
	passcode.EncryptionType = "argon2id"
	passcode.CreatedBy = uuid.Nil
	passcode.ExpiresAt = nil // root passcodes do not expire

	if err := s.repo.CreatePasscode(ctx, passcode); err != nil {
		if err == ErrPasscodeAlreadyExists {
			return ErrPasscodeAlreadyExists
		}
		s.logger.WithField("error", err.Error()).Error(types.MsgPasscodeCreateFailed)
		return ErrInternal
	}
	return nil
}

// CreateRootPasscode creates the single system-level root passcode.
// positions are the operator's chosen coordinate sequence stored as their
// Flow B second factor; they are independent of the raw passcode on the struct.
func (s *passcodeService) CreateRootPasscode(ctx context.Context, passcode *models.Passcode, positions []models.GridPosition) error {
	if len(positions) < matrix.MinPositions { // require at least the minimum number of positions for a valid challenge. e.g. 5 for a 5x5 grid
		return ErrInvalidInput
	}
	for _, p := range positions { // validate each position is within the grid bounds
		if p.Row < 0 || p.Row >= matrix.GridSize || p.Col < 0 || p.Col >= matrix.GridSize {
			return ErrInvalidInput
		}
	}
	passcode.GridPositions = positions
	return s.createRootPasscode(ctx, passcode)
}

// GenerateGrid creates a GridSize×GridSize matrix challenge grid, stores it in the
// grid store with a short TTL, and returns a challenge for the caller to display.
func (s *passcodeService) GenerateGrid(ctx context.Context) (*GridChallenge, error) {
	grid, err := matrix.GenerateGrid()
	if err != nil {
		s.logger.WithField("error", err.Error()).Error(types.MsgGridGenerateFailed)
		return nil, ErrInvalidInput
	}
	if err := s.gridStore.Store(grid); err != nil {
		s.logger.WithField("error", err.Error()).Error(types.MsgGridGenerateFailed)
		return nil, ErrInternal
	}
	return &GridChallenge{
		ID:    grid.ID,
		Rows:  grid.Rows,
		Cols:  grid.Cols,
		Cells: grid.Cells,
	}, nil
}

func (s *passcodeService) GetRootPasscode(ctx context.Context) (*models.Passcode, error) {
	roots, err := s.repo.GetPasscodeByAccessLevel(ctx, models.AccessLevelRoot)
	if err != nil {
		s.logger.WithField("error", err.Error()).Error(types.MsgPasscodeGetByAccessLevelFailed)
		return nil, ErrInternal
	}
	if len(roots) == 0 {
		return nil, ErrNotFound
	}
	return roots[0], nil
}

// VerifyMatrixChallenge fetches the grid by gridID, derives the expected response
// from the root passcode's stored GridPositions, and does a constant-time compare.
// The grid is always consumed (deleted) regardless of outcome — one-time use.
func (s *passcodeService) VerifyMatrixChallenge(ctx context.Context, gridID, response string) error {
	grid, err := s.gridStore.Get(gridID)
	_ = s.gridStore.Delete(gridID) // consume immediately regardless of outcome
	if err != nil {
		if err == matrix.ErrGridExpired || err == matrix.ErrGridNotFound {
			return ErrGridExpired
		}
		return ErrInternal
	}

	root, err := s.GetRootPasscode(ctx)
	if err != nil {
		return ErrInternal // root passcode must exist for the system to function
	}
	if len(root.GridPositions) == 0 {
		return ErrInternal // root passcode must have stored grid positions for verification
	}

	positions := make([]matrix.Position, len(root.GridPositions))
	for i, p := range root.GridPositions {
		positions[i] = matrix.Position{Row: p.Row, Col: p.Col}
	}

	expected, err := grid.DerivePasscode(positions)
	if err != nil {
		return ErrInvalidInput
	}

	if subtle.ConstantTimeCompare([]byte(response), []byte(expected)) != 1 {
		return ErrUnauthorized
	}
	return nil
}

func (s *passcodeService) GetPasscodeByUUID(ctx context.Context, id uuid.UUID) (*models.Passcode, error) {
	if id == uuid.Nil {
		return nil, ErrInvalidInput
	}

	p, err := s.repo.GetPasscodeByUUID(ctx, id)
	if err != nil {
		s.logger.WithField("error", err.Error()).Error(types.MsgPasscodeGetFailed)
		return nil, ErrInternal
	}
	if p == nil {
		return nil, ErrNotFound
	}
	return p, nil
}

func (s *passcodeService) GetPasscodeByName(ctx context.Context, name string) (*models.Passcode, error) {
	if name == "" {
		return nil, ErrInvalidInput
	}

	p, err := s.repo.GetPasscodeByName(ctx, name)
	if err != nil {
		s.logger.WithField("error", err.Error()).Error(types.MsgPasscodeGetByNameFailed)
		return nil, ErrInternal
	}
	if p == nil {
		return nil, ErrNotFound
	}
	return p, nil
}

// ValidatePasscode looks up by name and verifies raw against the stored argon2id hash.
// Always returns ErrUnauthorized on any auth failure — never distinguish not-found from
// wrong-password to callers.
func (s *passcodeService) ValidatePasscode(ctx context.Context, name, rawPasscode string) (*models.Passcode, error) {
	if name == "" || rawPasscode == "" {
		return nil, ErrInvalidInput
	}

	p, err := s.repo.GetPasscodeByName(ctx, name)
	if err != nil {
		s.logger.WithField("error", err.Error()).Error(types.MsgPasscodeGetByNameFailed)
		return nil, ErrInternal
	}
	if p == nil {
		// Burn argon2id time to prevent timing oracle: "not found" must be
		// indistinguishable from "wrong password" to an external observer.
		_, _ = argon2id.Verify("__fortis_timing_equalizer__", s.dummyHash)
		return nil, ErrUnauthorized
	}

	if p.ExpiresAt != nil && p.ExpiresAt.Before(time.Now()) {
		return nil, ErrUnauthorized
	}

	ok, err := argon2id.Verify(s.peppered(rawPasscode), p.EncryptedPasscode)
	if err != nil {
		return nil, ErrInternal
	}
	if !ok {
		return nil, ErrUnauthorized
	}

	// Best-effort: a failure to record usage must not block authentication.
	if err := s.repo.IncrementUsedCount(ctx, p.UUID); err != nil {
		s.logger.WithField("error", err.Error()).Error(types.MsgPasscodeUpdateFailed)
	}

	return p, nil
}

func (s *passcodeService) DeletePasscode(ctx context.Context, id uuid.UUID) error {
	if id == uuid.Nil {
		return ErrInvalidInput
	}

	p, err := s.repo.GetPasscodeByUUID(ctx, id)
	if err != nil {
		if err == ErrNotFound {
			return ErrNotFound
		}
		s.logger.WithField("error", err.Error()).Error(types.MsgPasscodeGetFailed)
		return ErrInternal
	}
	if p == nil { // no need but to be safe, check for nil
		return ErrNotFound
	}

	// The root passcode is the system's trust anchor and must never be deleted
	// through the normal passcode lifecycle — doing so would brick the system.
	if p.AccessLevel == models.AccessLevelRoot {
		return ErrForbidden
	}

	if err := s.repo.DeletePasscodeByUUID(ctx, id); err != nil {
		s.logger.WithField("error", err.Error()).Error(types.MsgPasscodeDeleteFailed)
		return ErrInternal
	}

	// Cascade to session revocation: a deleted passcode must not leave active
	// sessions behind. This runs synchronously and surfaces failure — unlike
	// IncrementUsedCount's best-effort pattern above, a lingering session on a
	// deleted passcode is a security-relevant dangling state, not a cosmetic one.
	if s.sessions != nil {
		if err := s.sessions.RevokeSessionsByPasscodeID(ctx, id); err != nil {
			s.logger.WithField("error", err.Error()).Error(types.MsgSessionDeleteByPasscodeFailed)
			return ErrInternal
		}
	}

	return nil
}
