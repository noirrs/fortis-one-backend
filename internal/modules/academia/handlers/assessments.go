package handlers

import (
	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/modules/academia"
	"github.com/noirrs/fortis-one-backend/internal/modules/academia/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
)

// ListAllAssessments handles GET /assessments?from=&to=&courseId=&kind= — a
// flat, cross-course list for the launcher grid, /exams, countdowns and
// /calendar. Omitting courseId spans all courses; from/to window by date.
func (h *Handler) ListAllAssessments(c fiber.Ctx) error {
	q := academia.AssessmentQuery{
		Kind: models.AssessmentKind(c.Query("kind")),
		From: c.Query("from"),
		To:   c.Query("to"),
	}
	if cid := c.Query("courseId"); cid != "" {
		id, err := uuid.Parse(cid)
		if err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid courseId"})
		}
		q.CourseID = &id
	}
	items, err := h.Assessments.ListAssessments(c.Context(), q)
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"items": items})
}

// --- assessments -------------------------------------------------------------

// createAssessmentRequest carries only the client-controllable fields for a
// new assessment. CourseID is never accepted from client input — it always
// comes from the ":id" path segment of POST /courses/:id/assessments.
type createAssessmentRequest struct {
	Kind       models.AssessmentKind `json:"kind"`
	Title      string                `json:"title"`
	Date       string                `json:"date"`
	Time       *string               `json:"time,omitempty"`
	Weight     *float64              `json:"weight,omitempty"`
	Score      *float64              `json:"score,omitempty"`
	ScoreOutOf *float64              `json:"scoreOutOf,omitempty"`
	Notes      string                `json:"notes"`
	Priority   domain.Priority       `json:"priority,omitempty"`
}

// CreateAssessment handles POST /courses/:id/assessments.
func (h *Handler) CreateAssessment(c fiber.Ctx) error {
	courseID, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}

	var req createAssessmentRequest
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid input"})
	}

	a, err := h.Assessments.CreateAssessment(c.Context(), academia.CreateAssessmentReq{
		CourseID:   courseID,
		Kind:       req.Kind,
		Title:      req.Title,
		Date:       req.Date,
		Time:       req.Time,
		Weight:     req.Weight,
		Score:      req.Score,
		ScoreOutOf: req.ScoreOutOf,
		Notes:      req.Notes,
		Priority:   req.Priority,
	})
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(a)
}

// ListAssessments handles GET /courses/:id/assessments?kind=exam.
func (h *Handler) ListAssessments(c fiber.Ctx) error {
	courseID, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}

	q := academia.AssessmentQuery{CourseID: &courseID, Kind: models.AssessmentKind(c.Query("kind"))}

	items, err := h.Assessments.ListAssessments(c.Context(), q)
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"items": items})
}

// GetAssessment handles GET /assessments/:id.
func (h *Handler) GetAssessment(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}

	a, err := h.Assessments.GetAssessment(c.Context(), id)
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(a)
}

// updateAssessmentRequest is a partial update; nil fields are left unchanged.
type updateAssessmentRequest struct {
	Kind     *models.AssessmentKind `json:"kind,omitempty"`
	Title    *string                `json:"title,omitempty"`
	Date     *string                `json:"date,omitempty"`
	Notes    *string                `json:"notes,omitempty"`
	Priority *domain.Priority       `json:"priority,omitempty"`
	// These four are clearable: absent = unchanged, null = clear, value = set.
	Time       Nullable[string]  `json:"time"`
	Weight     Nullable[float64] `json:"weight"`
	Score      Nullable[float64] `json:"score"`
	ScoreOutOf Nullable[float64] `json:"scoreOutOf"`
}

// UpdateAssessment handles PATCH /assessments/:id.
func (h *Handler) UpdateAssessment(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}

	var req updateAssessmentRequest
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid input"})
	}

	areq := academia.UpdateAssessmentReq{
		Kind:     req.Kind,
		Title:    req.Title,
		Date:     req.Date,
		Notes:    req.Notes,
		Priority: req.Priority,
	}
	// present+value → set; present+null → clear; absent → leave unchanged.
	if req.Time.Present {
		if req.Time.Value != nil {
			areq.Time = req.Time.Value
		} else {
			areq.ClearTime = true
		}
	}
	if req.Weight.Present {
		if req.Weight.Value != nil {
			areq.Weight = req.Weight.Value
		} else {
			areq.ClearWeight = true
		}
	}
	if req.Score.Present {
		if req.Score.Value != nil {
			areq.Score = req.Score.Value
		} else {
			areq.ClearScore = true
		}
	}
	if req.ScoreOutOf.Present {
		if req.ScoreOutOf.Value != nil {
			areq.ScoreOutOf = req.ScoreOutOf.Value
		} else {
			areq.ClearScoreOutOf = true
		}
	}

	a, err := h.Assessments.UpdateAssessment(c.Context(), id, areq)
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(a)
}

// DeleteAssessment handles DELETE /assessments/:id.
func (h *Handler) DeleteAssessment(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}

	if err := h.Assessments.DeleteAssessment(c.Context(), id); err != nil {
		return h.writeServiceError(c, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

// --- assessment prep tasks ---------------------------------------------------

// addPrepRequest carries the client-controllable fields for a new prep task
// linked to an assessment. LinkedMilestoneID is never accepted from client
// input — AssessmentService.AddPrep always sets it to the assessment's own id.
type addPrepRequest struct {
	Title    string  `json:"title"`
	Notes    string  `json:"notes"`
	Category string  `json:"category"`
	Date     string  `json:"date"`
	Time     *string `json:"time,omitempty"`
}

// AddPrep handles POST /assessments/:id/prep.
func (h *Handler) AddPrep(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}

	var req addPrepRequest
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid input"})
	}

	m, err := h.Assessments.AddPrep(c.Context(), id, academia.AddPrepReq{
		Title:    req.Title,
		Notes:    req.Notes,
		Category: req.Category,
		Date:     req.Date,
		Time:     req.Time,
	})
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(m)
}

// ListPrep handles GET /assessments/:id/prep.
func (h *Handler) ListPrep(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}

	items, err := h.Assessments.ListPrep(c.Context(), id)
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"items": items})
}
