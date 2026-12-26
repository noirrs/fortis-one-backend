package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/core/server"
	"github.com/noirrs/fortis-one-backend/internal/modules/logistics"
	"github.com/noirrs/fortis-one-backend/internal/modules/logistics/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
)

// fakeDocService is an in-memory implementation of DocumentService for
// handler unit tests. No Docker, no Mongo — just enough behavior to exercise
// the handler logic (input validation, error mapping, JSON shapes).
type fakeDocService struct {
	docs     map[uuid.UUID]*models.Document
	missions map[uuid.UUID]*models.GroundOpsMission
}

func newFakeDocService() *fakeDocService {
	return &fakeDocService{
		docs:     map[uuid.UUID]*models.Document{},
		missions: map[uuid.UUID]*models.GroundOpsMission{},
	}
}

func (f *fakeDocService) CreateDocument(_ context.Context, req logistics.CreateDocumentReq) (*models.Document, error) {
	d := &models.Document{
		DocumentType:   req.DocumentType,
		IssuingCountry: req.IssuingCountry,
		IssuedDate:     req.IssuedDate,
		Notes:          req.Notes,
	}
	d.Title = req.Title
	d.Type = string(req.DocumentType)
	d.Date = req.Expiry
	d.Time = req.Time
	if err := d.Validate(); err != nil {
		return nil, err
	}
	d.BeforeCreate()
	d.Status = d.DeriveStatus(time.Now().Format("2006-01-02"))
	f.docs[d.UUID] = d
	return d, nil
}

func (f *fakeDocService) GetDocument(_ context.Context, id uuid.UUID) (*models.Document, error) {
	d, ok := f.docs[id]
	if !ok {
		return nil, errs.ErrNotFound
	}
	return d, nil
}

func (f *fakeDocService) ListDocuments(_ context.Context, q logistics.DocumentQuery) ([]*models.Document, error) {
	var out []*models.Document
	for _, d := range f.docs {
		if q.Type != "" && d.DocumentType != q.Type {
			continue
		}
		out = append(out, d)
	}
	return out, nil
}

func (f *fakeDocService) UpdateDocument(_ context.Context, id uuid.UUID, req logistics.UpdateDocumentReq) (*models.Document, error) {
	d, ok := f.docs[id]
	if !ok {
		return nil, errs.ErrNotFound
	}
	if req.Title != nil {
		d.Title = *req.Title
	}
	if req.DocumentType != nil {
		d.DocumentType = *req.DocumentType
		d.Type = string(*req.DocumentType)
	}
	if req.Expiry != nil {
		d.Date = *req.Expiry
	}
	if req.Time != nil {
		d.Time = req.Time
	}
	if req.IssuingCountry != nil {
		d.IssuingCountry = *req.IssuingCountry
	}
	if req.IssuedDate != nil {
		d.IssuedDate = *req.IssuedDate
	}
	if req.Notes != nil {
		d.Notes = *req.Notes
	}
	if err := d.Validate(); err != nil {
		return nil, err
	}
	d.Status = d.DeriveStatus(time.Now().Format("2006-01-02"))
	return d, nil
}

func (f *fakeDocService) DeleteDocument(_ context.Context, id uuid.UUID) error {
	if _, ok := f.docs[id]; !ok {
		return errs.ErrNotFound
	}
	delete(f.docs, id)
	return nil
}

func (f *fakeDocService) AddPrep(_ context.Context, docID uuid.UUID, req logistics.AddPrepReq) (*models.GroundOpsMission, error) {
	d, ok := f.docs[docID]
	if !ok {
		return nil, errs.ErrNotFound
	}
	m := &models.GroundOpsMission{Title: req.Title, Notes: req.Notes, Category: req.Category, Priority: domain.PriorityMedium}
	m.Date = req.Date
	m.Time = req.Time
	m.Status = domain.StatusPending
	m.LinkedMilestoneID = &docID
	if err := m.Validate(); err != nil {
		return nil, err
	}
	m.BeforeCreate()
	f.missions[m.UUID] = m
	d.LinkedTaskIDs = append(d.LinkedTaskIDs, m.UUID)
	return m, nil
}

func (f *fakeDocService) ListPrep(_ context.Context, docID uuid.UUID) ([]*models.GroundOpsMission, error) {
	if _, ok := f.docs[docID]; !ok {
		return nil, errs.ErrNotFound
	}
	var out []*models.GroundOpsMission
	for _, m := range f.missions {
		if m.LinkedMilestoneID != nil && *m.LinkedMilestoneID == docID {
			out = append(out, m)
		}
	}
	return out, nil
}

var _ DocumentService = (*fakeDocService)(nil)

// buildDocTestApp wires a standalone fiber.App with the production error
// handler (so 405->404 and error body shapes match production) and mounts
// only the Documents handlers directly, WITHOUT RequireSession — session auth
// is exercised by the auth module's own tests; here we test handler logic
// only.
func buildDocTestApp() (*fiber.App, *fakeDocService) {
	fake := newFakeDocService()
	h := &Handler{Documents: fake}

	app := fiber.New(fiber.Config{ErrorHandler: server.DefaultErrorHandler})
	g := app.Group("/api/v1/logistics")

	g.Post("/documents", h.CreateDocument)
	g.Get("/documents", h.ListDocuments)
	g.Get("/documents/:id", h.GetDocument)
	g.Patch("/documents/:id", h.UpdateDocument)
	g.Delete("/documents/:id", h.DeleteDocument)
	g.Post("/documents/:id/prep", h.AddPrep)
	g.Get("/documents/:id/prep", h.ListPrep)

	return app, fake
}

func validDocumentBody() map[string]any {
	return map[string]any{
		"title":          "Passport",
		"documentType":   "passport",
		"expiry":         "2030-01-01",
		"issuingCountry": "US",
		"issuedDate":     "2020-01-01",
		"notes":          "renew before travel",
	}
}

func TestListDocuments_ReturnsItemsWrapper(t *testing.T) {
	app, fake := buildDocTestApp()

	d := &models.Document{DocumentType: models.DocPassport, IssuingCountry: "US"}
	d.Title = "Passport"
	d.Type = string(models.DocPassport)
	d.Date = "2030-01-01"
	d.BeforeCreate()
	fake.docs[d.UUID] = d

	resp := doJSON(t, app, http.MethodGet, "/api/v1/logistics/documents", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusOK)
	}
	var got struct {
		Items []models.Document `json:"items"`
	}
	decodeJSON(t, resp, &got)
	if len(got.Items) != 1 {
		t.Fatalf("items: got %d want 1", len(got.Items))
	}
}

func TestCreateDocument_MalformedJSON_Returns400(t *testing.T) {
	app, _ := buildDocTestApp()

	req := httptest.NewRequest(http.MethodPost, "/api/v1/logistics/documents", strings.NewReader("{not-json"))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusBadRequest)
	}
}

func TestGetDocument_BadID_Returns400(t *testing.T) {
	app, _ := buildDocTestApp()

	resp := doJSON(t, app, http.MethodGet, "/api/v1/logistics/documents/not-a-uuid", nil)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusBadRequest)
	}
}

func TestGetDocument_Missing_Returns404(t *testing.T) {
	app, _ := buildDocTestApp()

	resp := doJSON(t, app, http.MethodGet, "/api/v1/logistics/documents/"+uuid.New().String(), nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusNotFound)
	}
}

func TestCreateDocument_Valid_Returns201(t *testing.T) {
	app, fake := buildDocTestApp()

	resp := doJSON(t, app, http.MethodPost, "/api/v1/logistics/documents", validDocumentBody())
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusCreated)
	}
	var got models.Document
	decodeJSON(t, resp, &got)
	if got.Title != "Passport" {
		t.Errorf("title: got %q", got.Title)
	}
	if got.Status == "" {
		t.Errorf("status: expected a derived status in response body, got empty")
	}
	if len(fake.docs) != 1 {
		t.Errorf("expected 1 document stored, got %d", len(fake.docs))
	}
}

func TestCreateDocument_InvalidType_Returns400(t *testing.T) {
	app, _ := buildDocTestApp()

	body := validDocumentBody()
	body["documentType"] = "not-a-type"
	resp := doJSON(t, app, http.MethodPost, "/api/v1/logistics/documents", body)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusBadRequest)
	}
}

func TestDeleteDocument_Returns204(t *testing.T) {
	app, fake := buildDocTestApp()

	d := &models.Document{DocumentType: models.DocPassport, IssuingCountry: "US"}
	d.Title = "Passport"
	d.Type = string(models.DocPassport)
	d.Date = "2030-01-01"
	d.BeforeCreate()
	fake.docs[d.UUID] = d

	resp := doJSON(t, app, http.MethodDelete, "/api/v1/logistics/documents/"+d.UUID.String(), nil)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusNoContent)
	}
	if len(fake.docs) != 0 {
		t.Errorf("expected document to be deleted, got %d remaining", len(fake.docs))
	}
}

func TestDeleteDocument_BadID_Returns400(t *testing.T) {
	app, _ := buildDocTestApp()

	resp := doJSON(t, app, http.MethodDelete, "/api/v1/logistics/documents/not-a-uuid", nil)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusBadRequest)
	}
}

func TestDeleteDocument_Missing_Returns404(t *testing.T) {
	app, _ := buildDocTestApp()

	resp := doJSON(t, app, http.MethodDelete, "/api/v1/logistics/documents/"+uuid.New().String(), nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusNotFound)
	}
}

func TestUpdateDocument_PartialFields_Returns200(t *testing.T) {
	app, fake := buildDocTestApp()

	d := &models.Document{DocumentType: models.DocPassport, IssuingCountry: "US"}
	d.Title = "Passport"
	d.Type = string(models.DocPassport)
	d.Date = "2030-01-01"
	d.Notes = "original"
	d.BeforeCreate()
	fake.docs[d.UUID] = d

	resp := doJSON(t, app, http.MethodPatch, "/api/v1/logistics/documents/"+d.UUID.String(),
		map[string]any{"notes": "updated notes"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusOK)
	}
	var got models.Document
	decodeJSON(t, resp, &got)
	if got.Notes != "updated notes" {
		t.Errorf("notes: got %q want %q", got.Notes, "updated notes")
	}
	if got.Title != "Passport" {
		t.Errorf("title should be unchanged, got %q", got.Title)
	}
}

func TestUpdateDocument_Missing_Returns404(t *testing.T) {
	app, _ := buildDocTestApp()

	resp := doJSON(t, app, http.MethodPatch, "/api/v1/logistics/documents/"+uuid.New().String(),
		map[string]any{"notes": "updated notes"})
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusNotFound)
	}
}

func TestAddPrep_Valid_Returns201(t *testing.T) {
	app, fake := buildDocTestApp()

	d := &models.Document{DocumentType: models.DocPassport, IssuingCountry: "US"}
	d.Title = "Passport"
	d.Type = string(models.DocPassport)
	d.Date = "2030-01-01"
	d.BeforeCreate()
	fake.docs[d.UUID] = d

	body := map[string]any{
		"title":    "Renew passport photos",
		"notes":    "bring 2 photos",
		"category": "ADMIN",
		"date":     "2029-11-01",
	}
	resp := doJSON(t, app, http.MethodPost, "/api/v1/logistics/documents/"+d.UUID.String()+"/prep", body)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusCreated)
	}
	var got models.GroundOpsMission
	decodeJSON(t, resp, &got)
	if got.Title != "Renew passport photos" {
		t.Errorf("title: got %q", got.Title)
	}
	if got.LinkedMilestoneID == nil || *got.LinkedMilestoneID != d.UUID {
		t.Errorf("expected mission linked to document %s, got %v", d.UUID, got.LinkedMilestoneID)
	}
	if len(fake.missions) != 1 {
		t.Errorf("expected 1 mission stored, got %d", len(fake.missions))
	}
}

func TestAddPrep_DocumentMissing_Returns404(t *testing.T) {
	app, _ := buildDocTestApp()

	body := map[string]any{
		"title":    "Renew passport photos",
		"category": "ADMIN",
		"date":     "2029-11-01",
	}
	resp := doJSON(t, app, http.MethodPost, "/api/v1/logistics/documents/"+uuid.New().String()+"/prep", body)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusNotFound)
	}
}

func TestListPrep_ReturnsItemsWrapper(t *testing.T) {
	app, fake := buildDocTestApp()

	d := &models.Document{DocumentType: models.DocPassport, IssuingCountry: "US"}
	d.Title = "Passport"
	d.Type = string(models.DocPassport)
	d.Date = "2030-01-01"
	d.BeforeCreate()
	fake.docs[d.UUID] = d

	m := &models.GroundOpsMission{Title: "Renew photos", Category: "ADMIN"}
	m.Date = "2029-11-01"
	m.Status = domain.StatusPending
	m.LinkedMilestoneID = &d.UUID
	m.BeforeCreate()
	fake.missions[m.UUID] = m

	resp := doJSON(t, app, http.MethodGet, "/api/v1/logistics/documents/"+d.UUID.String()+"/prep", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusOK)
	}
	var got struct {
		Items []models.GroundOpsMission `json:"items"`
	}
	decodeJSON(t, resp, &got)
	if len(got.Items) != 1 {
		t.Fatalf("items: got %d want 1", len(got.Items))
	}
}

// MethodNotAllowed on a real route must 404, not 405 — matches app-wide policy.
func TestDocumentsWrongMethod_Returns404NotAllowed(t *testing.T) {
	app, _ := buildDocTestApp()

	resp := doJSON(t, app, http.MethodPut, "/api/v1/logistics/documents", nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusNotFound)
	}
	if resp.Header.Get("Allow") != "" {
		t.Errorf("Allow header must be stripped, got %q", resp.Header.Get("Allow"))
	}
}
