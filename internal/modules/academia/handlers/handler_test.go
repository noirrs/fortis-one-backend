package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/core/server"
	"github.com/noirrs/fortis-one-backend/internal/modules/academia"
	"github.com/noirrs/fortis-one-backend/internal/modules/academia/models"
	logimodels "github.com/noirrs/fortis-one-backend/internal/modules/logistics/models"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
)

// fakeCourseService is an in-memory implementation of CourseService for
// handler unit tests. No Docker, no Mongo — just enough behavior to exercise
// the handler logic (input validation, error mapping, JSON shapes).
type fakeCourseService struct {
	courses     map[uuid.UUID]*models.Course
	assessments *fakeAssessmentService // shared store so GetCourse can list assessments
}

func newFakeCourseService(assessments *fakeAssessmentService) *fakeCourseService {
	return &fakeCourseService{
		courses:     map[uuid.UUID]*models.Course{},
		assessments: assessments,
	}
}

func (f *fakeCourseService) CreateCourse(_ context.Context, req academia.CreateCourseReq) (*models.Course, error) {
	c := &models.Course{
		Name: req.Name, Code: req.Code, Term: req.Term, Instructor: req.Instructor,
		Credits: req.Credits, Color: req.Color, Status: req.Status,
		Schedule: req.Schedule, Resources: req.Resources, Components: req.Components,
	}
	if err := c.Validate(); err != nil {
		return nil, errs.ErrInvalidInput
	}
	c.BeforeCreate()
	f.courses[c.UUID] = c
	return c, nil
}

func (f *fakeCourseService) GetCourse(_ context.Context, id uuid.UUID) (*models.Course, []*models.Assessment, error) {
	c, ok := f.courses[id]
	if !ok {
		return nil, nil, errs.ErrNotFound
	}
	var as []*models.Assessment
	if f.assessments != nil {
		for _, a := range f.assessments.assessments {
			if a.CourseID == id {
				as = append(as, a)
			}
		}
	}
	return c, as, nil
}

func (f *fakeCourseService) ListCourses(_ context.Context, q academia.CourseQuery) ([]*models.Course, error) {
	var out []*models.Course
	for _, c := range f.courses {
		if q.Status != "" && c.Status != q.Status {
			continue
		}
		out = append(out, c)
	}
	return out, nil
}

func (f *fakeCourseService) UpdateCourse(_ context.Context, id uuid.UUID, req academia.UpdateCourseReq) (*models.Course, error) {
	c, ok := f.courses[id]
	if !ok {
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
	if err := c.Validate(); err != nil {
		return nil, errs.ErrInvalidInput
	}
	return c, nil
}

func (f *fakeCourseService) DeleteCourse(_ context.Context, id uuid.UUID) error {
	if _, ok := f.courses[id]; !ok {
		return errs.ErrNotFound
	}
	delete(f.courses, id)
	return nil
}

var _ CourseService = (*fakeCourseService)(nil)

// fakeAssessmentService is an in-memory implementation of AssessmentService
// for handler unit tests.
type fakeAssessmentService struct {
	assessments map[uuid.UUID]*models.Assessment
	prep        map[uuid.UUID][]*logimodels.GroundOpsMission
}

func newFakeAssessmentService() *fakeAssessmentService {
	return &fakeAssessmentService{
		assessments: map[uuid.UUID]*models.Assessment{},
		prep:        map[uuid.UUID][]*logimodels.GroundOpsMission{},
	}
}

func (f *fakeAssessmentService) CreateAssessment(_ context.Context, req academia.CreateAssessmentReq) (*models.Assessment, error) {
	a := &models.Assessment{
		CourseID: req.CourseID,
		Kind:     req.Kind,
		Weight:   req.Weight,
		Score:    req.Score,
		Notes:    req.Notes,
		Priority: req.Priority,
	}
	a.Title = req.Title
	a.Type = string(req.Kind)
	a.Date = req.Date
	a.Time = req.Time
	if err := a.Validate(); err != nil {
		return nil, errs.ErrInvalidInput
	}
	a.BeforeCreate()
	f.assessments[a.UUID] = a
	return a, nil
}

func (f *fakeAssessmentService) GetAssessment(_ context.Context, id uuid.UUID) (*models.Assessment, error) {
	a, ok := f.assessments[id]
	if !ok {
		return nil, errs.ErrNotFound
	}
	return a, nil
}

func (f *fakeAssessmentService) ListAssessments(_ context.Context, q academia.AssessmentQuery) ([]*models.Assessment, error) {
	var out []*models.Assessment
	for _, a := range f.assessments {
		if q.CourseID != nil && a.CourseID != *q.CourseID {
			continue
		}
		if q.Kind != "" && a.Kind != q.Kind {
			continue
		}
		out = append(out, a)
	}
	return out, nil
}

func (f *fakeAssessmentService) UpdateAssessment(_ context.Context, id uuid.UUID, req academia.UpdateAssessmentReq) (*models.Assessment, error) {
	a, ok := f.assessments[id]
	if !ok {
		return nil, errs.ErrNotFound
	}
	if req.Kind != nil {
		a.Kind = *req.Kind
		a.Type = string(*req.Kind)
	}
	if req.Title != nil {
		a.Title = *req.Title
	}
	if req.Date != nil {
		a.Date = *req.Date
	}
	if req.Time != nil {
		a.Time = req.Time
	} else if req.ClearTime {
		a.Time = nil
	}
	if req.Weight != nil {
		a.Weight = req.Weight
	} else if req.ClearWeight {
		a.Weight = nil
	}
	if req.Score != nil {
		a.Score = req.Score
	} else if req.ClearScore {
		a.Score = nil
	}
	if req.ScoreOutOf != nil {
		a.ScoreOutOf = req.ScoreOutOf
	} else if req.ClearScoreOutOf {
		a.ScoreOutOf = nil
	}
	if req.Notes != nil {
		a.Notes = *req.Notes
	}
	if req.Priority != nil {
		a.Priority = *req.Priority
	}
	if err := a.Validate(); err != nil {
		return nil, errs.ErrInvalidInput
	}
	return a, nil
}

func (f *fakeAssessmentService) DeleteAssessment(_ context.Context, id uuid.UUID) error {
	if _, ok := f.assessments[id]; !ok {
		return errs.ErrNotFound
	}
	delete(f.assessments, id)
	return nil
}

func (f *fakeAssessmentService) AddPrep(_ context.Context, assessmentID uuid.UUID, req academia.AddPrepReq) (*logimodels.GroundOpsMission, error) {
	if _, ok := f.assessments[assessmentID]; !ok {
		return nil, errs.ErrNotFound
	}
	m := &logimodels.GroundOpsMission{Title: req.Title, Notes: req.Notes, Category: req.Category}
	m.Date = req.Date
	m.Time = req.Time
	m.LinkedMilestoneID = &assessmentID
	m.BeforeCreate()
	f.prep[assessmentID] = append(f.prep[assessmentID], m)
	return m, nil
}

func (f *fakeAssessmentService) ListPrep(_ context.Context, assessmentID uuid.UUID) ([]*logimodels.GroundOpsMission, error) {
	if _, ok := f.assessments[assessmentID]; !ok {
		return nil, errs.ErrNotFound
	}
	return f.prep[assessmentID], nil
}

var _ AssessmentService = (*fakeAssessmentService)(nil)

// buildTestApp wires a standalone fiber.App with the production error handler
// (so 405->404 and error body shapes match production) and mounts the
// Academia handlers directly, WITHOUT RequireSession — session auth is
// exercised by the auth module's own tests; here we test handler logic only.
func buildTestApp() (*fiber.App, *fakeCourseService, *fakeAssessmentService) {
	fakeAssessments := newFakeAssessmentService()
	fakeCourses := newFakeCourseService(fakeAssessments)
	h := &Handler{Courses: fakeCourses, Assessments: fakeAssessments}

	app := fiber.New(fiber.Config{ErrorHandler: server.DefaultErrorHandler})
	g := app.Group("/api/v1/academia")

	g.Post("/courses", h.CreateCourse)
	g.Get("/courses", h.ListCourses)
	g.Get("/courses/:id", h.GetCourse)
	g.Patch("/courses/:id", h.UpdateCourse)
	g.Delete("/courses/:id", h.DeleteCourse)

	g.Post("/courses/:id/assessments", h.CreateAssessment)
	g.Get("/courses/:id/assessments", h.ListAssessments)
	g.Get("/assessments", h.ListAllAssessments)
	g.Get("/assessments/:id", h.GetAssessment)
	g.Patch("/assessments/:id", h.UpdateAssessment)
	g.Delete("/assessments/:id", h.DeleteAssessment)
	g.Post("/assessments/:id/prep", h.AddPrep)
	g.Get("/assessments/:id/prep", h.ListPrep)

	return app, fakeCourses, fakeAssessments
}

func doJSON(t *testing.T, app *fiber.App, method, path string, body any) *http.Response {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode request body: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	return resp
}

func doRawBody(t *testing.T, app *fiber.App, method, path string, raw string) *http.Response {
	t.Helper()
	req := httptest.NewRequest(method, path, bytes.NewBufferString(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	return resp
}

func decodeJSON(t *testing.T, resp *http.Response, out any) {
	t.Helper()
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		t.Fatalf("decode response body: %v", err)
	}
}
