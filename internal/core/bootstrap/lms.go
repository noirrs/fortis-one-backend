package bootstrap

import (
	"context"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/modules/academia"
	acadmodels "github.com/noirrs/fortis-one-backend/internal/modules/academia/models"
	"github.com/noirrs/fortis-one-backend/internal/modules/lms"
)

// lmsAcademiaSink adapts the two academia services to lms.AcademiaSink:
// course upserts go to CourseService, assessment upserts/pruning to
// AssessmentService. This is the seam that lets lms write into academia
// without importing its concrete services at call sites (same spirit as the
// SessionRevoker/PasscodeLookup adapters), keeping the dependency one-way.
type lmsAcademiaSink struct {
	courses     *academia.CourseService
	assessments *academia.AssessmentService
}

var _ lms.AcademiaSink = lmsAcademiaSink{}

func (a lmsAcademiaSink) UpsertCourseFromExternal(ctx context.Context, ext academia.ExternalCourse) (*acadmodels.Course, error) {
	return a.courses.UpsertCourseFromExternal(ctx, ext)
}

func (a lmsAcademiaSink) UpsertAssessmentFromExternal(ctx context.Context, ext academia.ExternalAssessment) (*acadmodels.Assessment, error) {
	return a.assessments.UpsertAssessmentFromExternal(ctx, ext)
}

func (a lmsAcademiaSink) DeleteStaleExternalAssessments(ctx context.Context, courseID uuid.UUID, source string, keep map[string]bool) (int, error) {
	return a.assessments.DeleteStaleExternalAssessments(ctx, courseID, source, keep)
}
