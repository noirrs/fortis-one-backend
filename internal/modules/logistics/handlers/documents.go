package handlers

import (
	"github.com/gofiber/fiber/v3"

	"github.com/noirrs/fortis-one-backend/internal/modules/logistics"
	"github.com/noirrs/fortis-one-backend/internal/modules/logistics/models"
)

// --- documents -----------------------------------------------------------

// createDocumentRequest carries only the client-controllable fields for a new
// document. Identity fields (uuid, created_at, ...) are never bound from
// client input — models.Document.BaseModel is populated by the repository's
// BeforeCreate(), not by the caller.
type createDocumentRequest struct {
	Title          string              `json:"title"`
	DocumentType   models.DocumentType `json:"documentType"`
	Expiry         string              `json:"expiry"`
	Time           *string             `json:"time,omitempty"`
	IssuingCountry string              `json:"issuingCountry"`
	IssuedDate     string              `json:"issuedDate,omitempty"`
	Notes          string              `json:"notes"`
}

// CreateDocument handles POST /documents.
func (h *Handler) CreateDocument(c fiber.Ctx) error {
	var req createDocumentRequest
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid input"})
	}

	d, err := h.Documents.CreateDocument(c.Context(), logistics.CreateDocumentReq{
		Title:          req.Title,
		DocumentType:   req.DocumentType,
		Expiry:         req.Expiry,
		Time:           req.Time,
		IssuingCountry: req.IssuingCountry,
		IssuedDate:     req.IssuedDate,
		Notes:          req.Notes,
	})
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(d)
}

// ListDocuments handles GET /documents?type=passport.
func (h *Handler) ListDocuments(c fiber.Ctx) error {
	q := logistics.DocumentQuery{Type: models.DocumentType(c.Query("type"))}

	items, err := h.Documents.ListDocuments(c.Context(), q)
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"items": items})
}

// GetDocument handles GET /documents/:id.
func (h *Handler) GetDocument(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}

	d, err := h.Documents.GetDocument(c.Context(), id)
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(d)
}

// updateDocumentRequest is a partial update; nil fields are left unchanged.
type updateDocumentRequest struct {
	Title          *string              `json:"title,omitempty"`
	DocumentType   *models.DocumentType `json:"documentType,omitempty"`
	Expiry         *string              `json:"expiry,omitempty"`
	Time           *string              `json:"time,omitempty"`
	IssuingCountry *string              `json:"issuingCountry,omitempty"`
	IssuedDate     *string              `json:"issuedDate,omitempty"`
	Notes          *string              `json:"notes,omitempty"`
}

// UpdateDocument handles PATCH /documents/:id.
func (h *Handler) UpdateDocument(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}

	var req updateDocumentRequest
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid input"})
	}

	d, err := h.Documents.UpdateDocument(c.Context(), id, logistics.UpdateDocumentReq{
		Title:          req.Title,
		DocumentType:   req.DocumentType,
		Expiry:         req.Expiry,
		Time:           req.Time,
		IssuingCountry: req.IssuingCountry,
		IssuedDate:     req.IssuedDate,
		Notes:          req.Notes,
	})
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(d)
}

// DeleteDocument handles DELETE /documents/:id.
func (h *Handler) DeleteDocument(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}

	if err := h.Documents.DeleteDocument(c.Context(), id); err != nil {
		return h.writeServiceError(c, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

// --- document prep tasks --------------------------------------------------

// addPrepRequest carries the client-controllable fields for a new prep task
// linked to a document. LinkedMilestoneID is never accepted from client
// input — DocumentService.AddPrep always sets it to the document's own id.
type addPrepRequest struct {
	Title    string  `json:"title"`
	Notes    string  `json:"notes"`
	Category string  `json:"category"`
	Date     string  `json:"date"`
	Time     *string `json:"time,omitempty"`
}

// AddPrep handles POST /documents/:id/prep.
func (h *Handler) AddPrep(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}

	var req addPrepRequest
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid input"})
	}

	m, err := h.Documents.AddPrep(c.Context(), id, logistics.AddPrepReq{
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

// ListPrep handles GET /documents/:id/prep.
func (h *Handler) ListPrep(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}

	items, err := h.Documents.ListPrep(c.Context(), id)
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"items": items})
}
