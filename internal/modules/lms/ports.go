package lms

import (
	"context"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/core/canvas"
	"github.com/noirrs/fortis-one-backend/internal/modules/academia"
	acadmodels "github.com/noirrs/fortis-one-backend/internal/modules/academia/models"
)

// CanvasAPI is the narrow slice of the Canvas client the sync depends on.
// Declaring it here (rather than taking *canvas.Client directly) lets the sync
// and discovery services be tested against a fake without any HTTP.
type CanvasAPI interface {
	ListCourses(ctx context.Context) ([]canvas.Course, error)
	GetCourse(ctx context.Context, courseID int64) (canvas.Course, error)
	ListAssignmentGroups(ctx context.Context, courseID int64) ([]canvas.AssignmentGroup, error)
	ListCalendarEvents(ctx context.Context, courseID int64) ([]canvas.CalendarEvent, error)
	ListAnnouncements(ctx context.Context, courseID int64) ([]canvas.Announcement, error)
	ListFiles(ctx context.Context, courseID int64) ([]canvas.File, error)
	ListModules(ctx context.Context, courseID int64) ([]canvas.Module, error)
}

// compile-time assertion that the real client satisfies the port.
var _ CanvasAPI = (*canvas.Client)(nil)

// AcademiaSink is how lms writes into the academia module without importing
// its concrete services into call sites. The academia CourseService and
// AssessmentService satisfy the three methods between them; bootstrap supplies a
// tiny adapter that fans out to both (see academiaSink in bootstrap). This
// mirrors the SessionRevoker/PasscodeLookup pattern and keeps the dependency
// one-directional (lms -> academia), so there is no import cycle.
type AcademiaSink interface {
	UpsertCourseFromExternal(ctx context.Context, ext academia.ExternalCourse) (*acadmodels.Course, error)
	UpsertAssessmentFromExternal(ctx context.Context, ext academia.ExternalAssessment) (*acadmodels.Assessment, error)
	DeleteStaleExternalAssessments(ctx context.Context, courseID uuid.UUID, source string, keep map[string]bool) (int, error)
}
