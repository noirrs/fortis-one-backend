package academia

import (
	"context"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/modules/academia/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/logging"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	types "github.com/noirrs/fortis-one-backend/internal/shared/types/logging"
)

// CreateCourseReq carries the client-controllable fields of a new course.
type CreateCourseReq struct {
	Name        string
	Code        string
	Term        string
	Instructor  string
	Credits     *float64
	Color       string
	Status      models.CourseStatus
	Schedule    []models.Meeting
	Resources   []models.Resource
	Components  []models.GradeComponent
	TargetGrade *float64
	Topics      []models.Topic
	Study       *models.StudyProtocol
	Intel       []models.IntelNote
}

// UpdateCourseReq is a partial update; nil fields are left unchanged.
type UpdateCourseReq struct {
	Name        *string
	Code        *string
	Term        *string
	Instructor  *string
	Credits     *float64
	Color       *string
	Status      *models.CourseStatus
	Schedule    *[]models.Meeting
	Resources   *[]models.Resource
	Components  *[]models.GradeComponent
	TargetGrade *float64
	Topics      *[]models.Topic
	Study       *models.StudyProtocol
	Intel       *[]models.IntelNote
}

// CourseService owns the Course lifecycle: CRUD, running-grade computation, and
// delete cascade to the course's assessments (unlinking their prep).
type CourseService struct {
	courses     CourseRepository
	assessments AssessmentRepository
	prep        PrepStore
	logger      *logging.Logger
}

func NewCourseService(courses CourseRepository, assessments AssessmentRepository, prep PrepStore, logger *logging.Logger) *CourseService {
	return &CourseService{courses: courses, assessments: assessments, prep: prep, logger: logger}
}

func (s *CourseService) log(msg types.LogMessage, fields map[string]any) {
	if s.logger != nil {
		s.logger.Log(types.Info, msg, fields)
	}
}

func (s *CourseService) CreateCourse(ctx context.Context, req CreateCourseReq) (*models.Course, error) {
	c := &models.Course{
		Name: req.Name, Code: req.Code, Term: req.Term, Instructor: req.Instructor,
		Credits: req.Credits, Color: req.Color, Status: req.Status,
		Schedule: req.Schedule, Resources: req.Resources, Components: req.Components,
		TargetGrade: req.TargetGrade, Topics: req.Topics, Study: req.Study, Intel: req.Intel,
	}
	if err := c.Validate(); err != nil {
		return nil, err
	}
	c.EnsureEmbeddedIDs()
	if err := s.courses.Create(ctx, c); err != nil {
		return nil, err
	}
	s.log(types.MsgCourseCreated, map[string]any{"courseId": c.UUID})
	return c, nil
}

// GetCourse returns the course with CurrentGrade stamped, plus its assessments.
func (s *CourseService) GetCourse(ctx context.Context, id uuid.UUID) (*models.Course, []*models.Assessment, error) {
	c, err := s.courses.GetByUUID(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	if c == nil {
		return nil, nil, errs.ErrNotFound
	}
	as, err := s.assessments.List(ctx, AssessmentQuery{CourseID: &id})
	if err != nil {
		return nil, nil, err
	}
	c.CurrentGrade = computeGrade(c, as)
	return c, as, nil
}

func (s *CourseService) ListCourses(ctx context.Context, q CourseQuery) ([]*models.Course, error) {
	cs, err := s.courses.List(ctx, q)
	if err != nil {
		return nil, err
	}
	for _, c := range cs {
		as, err := s.assessments.List(ctx, AssessmentQuery{CourseID: &c.UUID})
		if err != nil {
			return nil, err
		}
		c.CurrentGrade = computeGrade(c, as)
	}
	return cs, nil
}

func (s *CourseService) UpdateCourse(ctx context.Context, id uuid.UUID, req UpdateCourseReq) (*models.Course, error) {
	c, err := s.courses.GetByUUID(ctx, id)
	if err != nil {
		return nil, err
	}
	if c == nil {
		return nil, errs.ErrNotFound
	}
	if req.Name != nil {
		c.Name = *req.Name
	}
	if req.Code != nil {
		c.Code = *req.Code
	}
	if req.Term != nil {
		c.Term = *req.Term
	}
	if req.Instructor != nil {
		c.Instructor = *req.Instructor
	}
	if req.Credits != nil {
		c.Credits = req.Credits
	}
	if req.Color != nil {
		c.Color = *req.Color
	}
	if req.Status != nil {
		c.Status = *req.Status
	}
	if req.Schedule != nil {
		c.Schedule = *req.Schedule
	}
	if req.Resources != nil {
		c.Resources = *req.Resources
	}
	if req.Components != nil {
		c.Components = *req.Components
	}
	if req.TargetGrade != nil {
		c.TargetGrade = req.TargetGrade
	}
	if req.Topics != nil {
		c.Topics = *req.Topics
	}
	if req.Study != nil {
		c.Study = req.Study
	}
	if req.Intel != nil {
		c.Intel = *req.Intel
	}
	if err := c.Validate(); err != nil {
		return nil, err
	}
	c.EnsureEmbeddedIDs()
	if err := s.courses.Update(ctx, c); err != nil {
		return nil, err
	}
	s.log(types.MsgCourseUpdated, map[string]any{"courseId": c.UUID})
	// stamp grade for the response
	as, err := s.assessments.List(ctx, AssessmentQuery{CourseID: &id})
	if err != nil {
		return nil, err
	}
	c.CurrentGrade = computeGrade(c, as)
	return c, nil
}

// DeleteCourse deletes the course and cascades: unlink each assessment's prep,
// bulk-delete the assessments, then delete the course. The 404 gate is the
// final course delete. A cascade failure returns ErrInternal.
func (s *CourseService) DeleteCourse(ctx context.Context, id uuid.UUID) error {
	as, err := s.assessments.List(ctx, AssessmentQuery{CourseID: &id})
	if err != nil {
		return err
	}
	for _, a := range as {
		if err := s.prep.UnlinkByMilestone(ctx, a.UUID); err != nil {
			return err
		}
	}
	if _, err := s.assessments.DeleteByCourse(ctx, id); err != nil {
		return err
	}
	if err := s.courses.Delete(ctx, id); err != nil {
		return err
	}
	s.log(types.MsgCourseCascade, map[string]any{"courseId": id, "assessmentsDeleted": len(as)})
	s.log(types.MsgCourseDeleted, map[string]any{"courseId": id})
	return nil
}

// computeGrade is the weighted average over scored contributors (assessments
// with both Weight and Score, plus components with a Score), normalized by the
// sum of their weights. Returns nil when nothing is scored.
func computeGrade(c *models.Course, as []*models.Assessment) *float64 {
	var num, den float64
	for _, a := range as {
		if a.Weight != nil && a.Score != nil {
			score := *a.Score
			// A raw mark (score out of scoreOutOf) is normalized to a percentage
			// before weighting; without scoreOutOf, score is already a percentage.
			if a.ScoreOutOf != nil && *a.ScoreOutOf > 0 {
				score = (*a.Score / *a.ScoreOutOf) * 100
			}
			num += score * (*a.Weight)
			den += *a.Weight
		}
	}
	for _, g := range c.Components {
		if g.Score != nil {
			num += (*g.Score) * g.Weight
			den += g.Weight
		}
	}
	if den <= 0 {
		return nil
	}
	v := num / den
	return &v
}
