// Package handlers exposes the Academia HTTP layer: course and assessment
// CRUD, plus assessment prep-task creation, behind RequireSession. Unlike the
// auth module's unauthenticated flow, every failure here returns a real HTTP
// status code (400/404/409/500) — the caller has already proven identity via
// a valid session cookie, so there is nothing left to hide by collapsing
// every error into a 404.
package handlers

import (
	"context"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/modules/academia"
	"github.com/noirrs/fortis-one-backend/internal/modules/academia/models"
	logimodels "github.com/noirrs/fortis-one-backend/internal/modules/logistics/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/logging"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
)

// CourseService is the subset of *academia.CourseService the HTTP layer
// depends on. Declaring it as an interface here (rather than importing the
// concrete type directly into handler signatures) lets tests substitute a
// fakeCourseService without spinning up Mongo.
type CourseService interface {
	CreateCourse(ctx context.Context, req academia.CreateCourseReq) (*models.Course, error)
	GetCourse(ctx context.Context, id uuid.UUID) (*models.Course, []*models.Assessment, error)
	ListCourses(ctx context.Context, q academia.CourseQuery) ([]*models.Course, error)
	UpdateCourse(ctx context.Context, id uuid.UUID, req academia.UpdateCourseReq) (*models.Course, error)
	DeleteCourse(ctx context.Context, id uuid.UUID) error
}

// compile-time assertion that the real service satisfies the interface above.
var _ CourseService = (*academia.CourseService)(nil)

// AssessmentService is the subset of *academia.AssessmentService the HTTP
// layer needs.
type AssessmentService interface {
	CreateAssessment(ctx context.Context, req academia.CreateAssessmentReq) (*models.Assessment, error)
	GetAssessment(ctx context.Context, id uuid.UUID) (*models.Assessment, error)
	ListAssessments(ctx context.Context, q academia.AssessmentQuery) ([]*models.Assessment, error)
	UpdateAssessment(ctx context.Context, id uuid.UUID, req academia.UpdateAssessmentReq) (*models.Assessment, error)
	DeleteAssessment(ctx context.Context, id uuid.UUID) error
	AddPrep(ctx context.Context, assessmentID uuid.UUID, req academia.AddPrepReq) (*logimodels.GroundOpsMission, error)
	ListPrep(ctx context.Context, assessmentID uuid.UUID) ([]*logimodels.GroundOpsMission, error)
}

// compile-time assertion that the real service satisfies the interface above.
var _ AssessmentService = (*academia.AssessmentService)(nil)

// StudySvc is the subset of *academia.StudyService the HTTP layer needs.
type StudySvc interface {
	CreateBlock(ctx context.Context, b *models.StudyBlock) error
	GetBlock(ctx context.Context, id uuid.UUID) (*models.StudyBlock, error)
	ListBlocks(ctx context.Context, activeOnly bool, q academia.StudyBlockQuery) ([]*models.StudyBlock, error)
	UpdateBlock(ctx context.Context, id uuid.UUID, req academia.UpdateStudyBlockReq) (*models.StudyBlock, error)
	DeleteBlock(ctx context.Context, id uuid.UUID) error
	ListSessions(ctx context.Context, q academia.StudySessionQuery) ([]*models.StudySession, error)
	GetSession(ctx context.Context, id uuid.UUID) (*models.StudySession, error)
	LogSession(ctx context.Context, id uuid.UUID, hours *float64, notes string) (*models.StudySession, error)
	SetSessionStatus(ctx context.Context, id uuid.UUID, status domain.Status) (*models.StudySession, error)
}

// DashboardSvc is the subset of *academia.DashboardService the HTTP layer needs.
type DashboardSvc interface {
	Build(ctx context.Context) (*academia.AcademiaDashboard, error)
}

// compile-time assertions that the real services satisfy the interfaces above.
var (
	_ StudySvc     = (*academia.StudyService)(nil)
	_ DashboardSvc = (*academia.DashboardService)(nil)
)

// Handler holds the dependencies for the Academia HTTP layer. Session auth is
// not among them: the RequireSession middleware is built once in bootstrap and
// injected into RegisterRoutes, so this module depends on neither the auth
// service nor the JWT signer.
type Handler struct {
	Courses     CourseService
	Assessments AssessmentService
	Study       StudySvc
	Dashboard   DashboardSvc
	Logger      *logging.Logger
}
