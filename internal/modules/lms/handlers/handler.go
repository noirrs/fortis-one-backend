// Package handlers exposes the LMS HTTP layer: course discovery, allowlist
// management, and sync triggers. Every route sits behind RequireSession and is
// further gated to admin/root sessions (these endpoints touch the operator's
// Canvas integration). Because callers have proven identity, failures return
// real HTTP status codes (not the auth module's ghost()/404 convention).
package handlers

import (
	"context"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	authmw "github.com/noirrs/fortis-one-backend/internal/modules/auth/middleware"
	authModels "github.com/noirrs/fortis-one-backend/internal/modules/auth/models"
	"github.com/noirrs/fortis-one-backend/internal/modules/lms"
	qmodels "github.com/noirrs/fortis-one-backend/internal/modules/lms/models"
	passcodeModels "github.com/noirrs/fortis-one-backend/internal/modules/passcode/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/logging"
)

// DiscoverySvc is the discovery subset the HTTP layer needs.
type DiscoverySvc interface {
	Discover(ctx context.Context) (*lms.Discovery, error)
}

// SyncSvc is the sync subset the HTTP layer needs.
type SyncSvc interface {
	ApproveCourse(ctx context.Context, canvasID int64) (*qmodels.CourseLink, error)
	RemoveCourse(ctx context.Context, canvasID int64) error
	SyncAll(ctx context.Context) (*lms.SyncSummary, error)
	ListApproved(ctx context.Context) ([]lms.ApprovedCourse, error)
}

// SessionResolver / PasscodeResolver are the narrow slices needed to resolve the
// caller's access level for the admin gate (same pattern as passcode-admin).
type SessionResolver interface {
	GetSessionByUUID(ctx context.Context, id uuid.UUID) (*authModels.Session, error)
}
type PasscodeResolver interface {
	GetPasscodeByUUID(ctx context.Context, id uuid.UUID) (*passcodeModels.Passcode, error)
}

// Handler holds the LMS HTTP dependencies.
type Handler struct {
	Discovery DiscoverySvc
	Sync      SyncSvc
	Sessions  SessionResolver
	Passcodes PasscodeResolver
	Logger    *logging.Logger
}

// requesterIsAdmin resolves the calling session's passcode and confirms it is
// admin/root and unexpired. On failure it writes a 403 response and returns
// false — callers should `return` immediately when it returns false.
func (h *Handler) requesterIsAdmin(c fiber.Ctx) bool {
	forbidden := func() bool {
		_ = c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "forbidden"})
		return false
	}
	session, err := h.Sessions.GetSessionByUUID(c.Context(), authmw.GetSessionID(c))
	if err != nil || session == nil {
		return forbidden()
	}
	p, err := h.Passcodes.GetPasscodeByUUID(c.Context(), session.PasscodeID)
	if err != nil || p == nil {
		return forbidden()
	}
	if p.ExpiresAt != nil && p.ExpiresAt.Before(time.Now()) {
		return forbidden()
	}
	if !p.AccessLevel.AtLeast(passcodeModels.AccessLevelAdmin) {
		return forbidden()
	}
	return true
}
