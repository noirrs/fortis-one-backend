package handlers

import (
	"github.com/gofiber/fiber/v3"

	"github.com/noirrs/fortis-one-backend/internal/modules/academia"
	"github.com/noirrs/fortis-one-backend/internal/modules/academia/models"
)

// --- courses ---------------------------------------------------------------

// createCourseRequest carries only the client-controllable fields for a new
// course. Identity fields (uuid, created_at, ...) are never bound from client
// input — models.Course.BaseModel is populated by the repository's
// BeforeCreate(), not by the caller.
type createCourseRequest struct {
	Name        string                  `json:"name"`
	Code        string                  `json:"code"`
	Term        string                  `json:"term"`
	Instructor  string                  `json:"instructor"`
	Credits     *float64                `json:"credits,omitempty"`
	Color       string                  `json:"color"`
	Status      models.CourseStatus     `json:"status"`
	Schedule    []models.Meeting        `json:"schedule,omitempty"`
	Resources   []models.Resource       `json:"resources,omitempty"`
	Components  []models.GradeComponent `json:"components,omitempty"`
	TargetGrade *float64                `json:"targetGrade,omitempty"`
	Topics      []models.Topic          `json:"topics,omitempty"`
	Study       *models.StudyProtocol   `json:"study,omitempty"`
	Intel       []models.IntelNote      `json:"intel,omitempty"`
}

// CreateCourse handles POST /courses.
func (h *Handler) CreateCourse(c fiber.Ctx) error {
	var req createCourseRequest
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid input"})
	}

	course, err := h.Courses.CreateCourse(c.Context(), academia.CreateCourseReq{
		Name:        req.Name,
		Code:        req.Code,
		Term:        req.Term,
		Instructor:  req.Instructor,
		Credits:     req.Credits,
		Color:       req.Color,
		Status:      req.Status,
		Schedule:    req.Schedule,
		Resources:   req.Resources,
		Components:  req.Components,
		TargetGrade: req.TargetGrade,
		Topics:      req.Topics,
		Study:       req.Study,
		Intel:       req.Intel,
	})
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(course)
}

// ListCourses handles GET /courses?status=active.
func (h *Handler) ListCourses(c fiber.Ctx) error {
	q := academia.CourseQuery{Status: models.CourseStatus(c.Query("status"))}

	items, err := h.Courses.ListCourses(c.Context(), q)
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"items": items})
}

// GetCourse handles GET /courses/:id.
func (h *Handler) GetCourse(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}

	course, assessments, err := h.Courses.GetCourse(c.Context(), id)
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"course": course, "assessments": assessments})
}

// updateCourseRequest is a partial update; nil fields are left unchanged.
type updateCourseRequest struct {
	Name        *string                  `json:"name,omitempty"`
	Code        *string                  `json:"code,omitempty"`
	Term        *string                  `json:"term,omitempty"`
	Instructor  *string                  `json:"instructor,omitempty"`
	Credits     *float64                 `json:"credits,omitempty"`
	Color       *string                  `json:"color,omitempty"`
	Status      *models.CourseStatus     `json:"status,omitempty"`
	Schedule    *[]models.Meeting        `json:"schedule,omitempty"`
	Resources   *[]models.Resource       `json:"resources,omitempty"`
	Components  *[]models.GradeComponent `json:"components,omitempty"`
	TargetGrade *float64                 `json:"targetGrade,omitempty"`
	Topics      *[]models.Topic          `json:"topics,omitempty"`
	Study       *models.StudyProtocol    `json:"study,omitempty"`
	Intel       *[]models.IntelNote      `json:"intel,omitempty"`
}

// UpdateCourse handles PATCH /courses/:id.
func (h *Handler) UpdateCourse(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}

	var req updateCourseRequest
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid input"})
	}

	course, err := h.Courses.UpdateCourse(c.Context(), id, academia.UpdateCourseReq{
		Name:        req.Name,
		Code:        req.Code,
		Term:        req.Term,
		Instructor:  req.Instructor,
		Credits:     req.Credits,
		Color:       req.Color,
		Status:      req.Status,
		Schedule:    req.Schedule,
		Resources:   req.Resources,
		Components:  req.Components,
		TargetGrade: req.TargetGrade,
		Topics:      req.Topics,
		Study:       req.Study,
		Intel:       req.Intel,
	})
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(course)
}

// DeleteCourse handles DELETE /courses/:id.
func (h *Handler) DeleteCourse(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}

	if err := h.Courses.DeleteCourse(c.Context(), id); err != nil {
		return h.writeServiceError(c, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}
