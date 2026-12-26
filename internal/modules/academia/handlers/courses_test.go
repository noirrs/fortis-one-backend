package handlers

import (
	"net/http"
	"testing"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/modules/academia/models"
)

func TestListCourses_Empty_Returns200WithItemsWrapper(t *testing.T) {
	app, _, _ := buildTestApp()

	resp := doJSON(t, app, http.MethodGet, "/api/v1/academia/courses", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusOK)
	}
	var got struct {
		Items []models.Course `json:"items"`
	}
	decodeJSON(t, resp, &got)
	if len(got.Items) != 0 {
		t.Fatalf("items: got %d want 0", len(got.Items))
	}
}

func TestListCourses_WithItems_Returns200WithItemsWrapper(t *testing.T) {
	app, fake, _ := buildTestApp()

	c := &models.Course{Name: "Intro to Algorithms", Code: "CS101", Status: models.CourseActive}
	c.BeforeCreate()
	fake.courses[c.UUID] = c

	resp := doJSON(t, app, http.MethodGet, "/api/v1/academia/courses", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusOK)
	}
	var got struct {
		Items []models.Course `json:"items"`
	}
	decodeJSON(t, resp, &got)
	if len(got.Items) != 1 {
		t.Fatalf("items: got %d want 1", len(got.Items))
	}
}

func TestCreateCourse_MalformedJSON_Returns400(t *testing.T) {
	app, _, _ := buildTestApp()

	resp := doRawBody(t, app, http.MethodPost, "/api/v1/academia/courses", `{"name": "bad json"`)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusBadRequest)
	}
	var got map[string]string
	decodeJSON(t, resp, &got)
	if got["error"] != "invalid input" {
		t.Errorf("body: got %q want %q", got["error"], "invalid input")
	}
}

func TestCreateCourse_Valid_Returns201(t *testing.T) {
	app, fake, _ := buildTestApp()

	body := map[string]any{
		"name":   "Intro to Algorithms",
		"code":   "CS101",
		"term":   "Fall 2026",
		"status": "active",
	}
	resp := doJSON(t, app, http.MethodPost, "/api/v1/academia/courses", body)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusCreated)
	}
	var got models.Course
	decodeJSON(t, resp, &got)
	if got.Name != "Intro to Algorithms" {
		t.Errorf("name: got %q", got.Name)
	}
	if got.Code != "CS101" {
		t.Errorf("code: got %q", got.Code)
	}
	if got.UUID == uuid.Nil {
		t.Errorf("expected a non-nil uuid to be stamped")
	}
	if len(fake.courses) != 1 {
		t.Errorf("expected 1 course stored, got %d", len(fake.courses))
	}
}

func TestGetCourse_BadID_Returns400(t *testing.T) {
	app, _, _ := buildTestApp()

	resp := doJSON(t, app, http.MethodGet, "/api/v1/academia/courses/not-a-uuid", nil)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusBadRequest)
	}
	var got map[string]string
	decodeJSON(t, resp, &got)
	if got["error"] != "invalid id" {
		t.Errorf("body: got %q want %q", got["error"], "invalid id")
	}
}

func TestGetCourse_Missing_Returns404(t *testing.T) {
	app, _, _ := buildTestApp()

	resp := doJSON(t, app, http.MethodGet, "/api/v1/academia/courses/"+uuid.New().String(), nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusNotFound)
	}
	var got map[string]string
	decodeJSON(t, resp, &got)
	if got["error"] != "not found" {
		t.Errorf("body: got %q want %q", got["error"], "not found")
	}
}

func TestGetCourse_Happy_Returns200WithCourseAndAssessments(t *testing.T) {
	app, fakeCourses, fakeAssessments := buildTestApp()

	c := &models.Course{Name: "Intro to Algorithms", Code: "CS101", Status: models.CourseActive}
	c.BeforeCreate()
	fakeCourses.courses[c.UUID] = c

	a := &models.Assessment{CourseID: c.UUID, Kind: models.KindExam}
	a.Title = "Midterm"
	a.Date = "2026-10-01"
	a.BeforeCreate()
	fakeAssessments.assessments[a.UUID] = a

	resp := doJSON(t, app, http.MethodGet, "/api/v1/academia/courses/"+c.UUID.String(), nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusOK)
	}
	var got struct {
		Course      models.Course       `json:"course"`
		Assessments []models.Assessment `json:"assessments"`
	}
	decodeJSON(t, resp, &got)
	if got.Course.UUID != c.UUID {
		t.Errorf("course uuid: got %v want %v", got.Course.UUID, c.UUID)
	}
	if len(got.Assessments) != 1 {
		t.Fatalf("assessments: got %d want 1", len(got.Assessments))
	}
	if got.Assessments[0].UUID != a.UUID {
		t.Errorf("assessment uuid: got %v want %v", got.Assessments[0].UUID, a.UUID)
	}
}

func TestDeleteCourse_Happy_Returns204(t *testing.T) {
	app, fake, _ := buildTestApp()

	c := &models.Course{Name: "Intro to Algorithms", Code: "CS101", Status: models.CourseActive}
	c.BeforeCreate()
	fake.courses[c.UUID] = c

	resp := doJSON(t, app, http.MethodDelete, "/api/v1/academia/courses/"+c.UUID.String(), nil)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusNoContent)
	}
	if _, ok := fake.courses[c.UUID]; ok {
		t.Errorf("course should have been deleted from the fake store")
	}
}

func TestDeleteCourse_Missing_Returns404(t *testing.T) {
	app, _, _ := buildTestApp()

	resp := doJSON(t, app, http.MethodDelete, "/api/v1/academia/courses/"+uuid.New().String(), nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusNotFound)
	}
}

// Wrong method on a real route must 404 (via server.DefaultErrorHandler),
// never 405 — matches app-wide zero-leakage-adjacent policy tested for every
// authenticated module.
func TestWrongMethod_Returns404NotAllowed(t *testing.T) {
	app, _, _ := buildTestApp()

	resp := doJSON(t, app, http.MethodPut, "/api/v1/academia/courses", nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusNotFound)
	}
	if resp.Header.Get("Allow") != "" {
		t.Errorf("Allow header must be stripped, got %q", resp.Header.Get("Allow"))
	}
}
