package handlers

import (
	"net/http"
	"testing"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/modules/academia/models"
	logimodels "github.com/noirrs/fortis-one-backend/internal/modules/logistics/models"
)

func TestCreateAssessment_Happy_Returns201WithCourseIDFromPath(t *testing.T) {
	app, fakeCourses, fakeAssessments := buildTestApp()

	c := &models.Course{Name: "Intro to Algorithms", Code: "CS101", Status: models.CourseActive}
	c.BeforeCreate()
	fakeCourses.courses[c.UUID] = c

	// The body deliberately carries a bogus courseId to prove the handler
	// ignores it and takes the course id from the path instead.
	body := map[string]any{
		"courseId": uuid.New().String(),
		"kind":     "exam",
		"title":    "Midterm",
		"date":     "2026-10-01",
	}
	resp := doJSON(t, app, http.MethodPost, "/api/v1/academia/courses/"+c.UUID.String()+"/assessments", body)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusCreated)
	}
	var got models.Assessment
	decodeJSON(t, resp, &got)
	if got.CourseID != c.UUID {
		t.Errorf("courseId: got %v want %v (must come from path, not body)", got.CourseID, c.UUID)
	}
	if got.Title != "Midterm" {
		t.Errorf("title: got %q", got.Title)
	}
	if len(fakeAssessments.assessments) != 1 {
		t.Errorf("expected 1 assessment stored, got %d", len(fakeAssessments.assessments))
	}
}

func TestCreateAssessment_PersistsPriority(t *testing.T) {
	app, fakeCourses, _ := buildTestApp()
	c := &models.Course{Name: "CS101", Code: "CS101", Status: models.CourseActive}
	c.BeforeCreate()
	fakeCourses.courses[c.UUID] = c

	resp := doJSON(t, app, http.MethodPost, "/api/v1/academia/courses/"+c.UUID.String()+"/assessments",
		map[string]any{"kind": "exam", "title": "Final", "date": "2026-12-01", "priority": "high"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("status: got %d want 201", resp.StatusCode)
	}
	var got models.Assessment
	decodeJSON(t, resp, &got)
	if got.Priority != "high" {
		t.Fatalf("priority not persisted: got %q", got.Priority)
	}

	// PATCH changes it; absent priority leaves it unchanged.
	up := doJSON(t, app, http.MethodPatch, "/api/v1/academia/assessments/"+got.UUID.String(),
		map[string]any{"priority": "urgent"})
	if up.StatusCode != http.StatusOK {
		t.Fatalf("patch status: got %d want 200", up.StatusCode)
	}
	var patched models.Assessment
	decodeJSON(t, up, &patched)
	if patched.Priority != "urgent" {
		t.Fatalf("priority not updated: got %q", patched.Priority)
	}

	noop := doJSON(t, app, http.MethodPatch, "/api/v1/academia/assessments/"+got.UUID.String(),
		map[string]any{"notes": "just notes"})
	var after models.Assessment
	decodeJSON(t, noop, &after)
	if after.Priority != "urgent" {
		t.Fatalf("priority must be unchanged when absent from PATCH, got %q", after.Priority)
	}
}

func TestCreateAssessment_InvalidPriority_Returns400(t *testing.T) {
	app, fakeCourses, _ := buildTestApp()
	c := &models.Course{Name: "CS101", Code: "CS101", Status: models.CourseActive}
	c.BeforeCreate()
	fakeCourses.courses[c.UUID] = c

	resp := doJSON(t, app, http.MethodPost, "/api/v1/academia/courses/"+c.UUID.String()+"/assessments",
		map[string]any{"kind": "exam", "title": "Final", "date": "2026-12-01", "priority": "whenever"})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid priority should 400, got %d", resp.StatusCode)
	}
}

func TestCreateAssessment_MalformedJSON_Returns400(t *testing.T) {
	app, fakeCourses, _ := buildTestApp()

	c := &models.Course{Name: "Intro to Algorithms", Code: "CS101", Status: models.CourseActive}
	c.BeforeCreate()
	fakeCourses.courses[c.UUID] = c

	resp := doRawBody(t, app, http.MethodPost, "/api/v1/academia/courses/"+c.UUID.String()+"/assessments", `{"title": "bad`)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusBadRequest)
	}
}

func TestCreateAssessment_BadCourseID_Returns400(t *testing.T) {
	app, _, _ := buildTestApp()

	body := map[string]any{"kind": "exam", "title": "Midterm", "date": "2026-10-01"}
	resp := doJSON(t, app, http.MethodPost, "/api/v1/academia/courses/not-a-uuid/assessments", body)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusBadRequest)
	}
}

func TestListAssessments_ReturnsItemsWrapperScopedToCourse(t *testing.T) {
	app, _, fakeAssessments := buildTestApp()

	courseID := uuid.New()
	otherCourseID := uuid.New()

	a1 := &models.Assessment{CourseID: courseID, Kind: models.KindExam}
	a1.Title = "Midterm"
	a1.Date = "2026-10-01"
	a1.BeforeCreate()
	fakeAssessments.assessments[a1.UUID] = a1

	a2 := &models.Assessment{CourseID: otherCourseID, Kind: models.KindExam}
	a2.Title = "Other course's exam"
	a2.Date = "2026-10-01"
	a2.BeforeCreate()
	fakeAssessments.assessments[a2.UUID] = a2

	resp := doJSON(t, app, http.MethodGet, "/api/v1/academia/courses/"+courseID.String()+"/assessments", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusOK)
	}
	var got struct {
		Items []models.Assessment `json:"items"`
	}
	decodeJSON(t, resp, &got)
	if len(got.Items) != 1 {
		t.Fatalf("items: got %d want 1", len(got.Items))
	}
	if got.Items[0].UUID != a1.UUID {
		t.Errorf("item: got %v want %v", got.Items[0].UUID, a1.UUID)
	}
}

func TestGetAssessment_BadID_Returns400(t *testing.T) {
	app, _, _ := buildTestApp()

	resp := doJSON(t, app, http.MethodGet, "/api/v1/academia/assessments/not-a-uuid", nil)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusBadRequest)
	}
}

func TestGetAssessment_Missing_Returns404(t *testing.T) {
	app, _, _ := buildTestApp()

	resp := doJSON(t, app, http.MethodGet, "/api/v1/academia/assessments/"+uuid.New().String(), nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusNotFound)
	}
}

func TestUpdateAssessment_Happy_Returns200(t *testing.T) {
	app, _, fake := buildTestApp()

	a := &models.Assessment{CourseID: uuid.New(), Kind: models.KindExam}
	a.Title = "Midterm"
	a.Date = "2026-10-01"
	a.BeforeCreate()
	fake.assessments[a.UUID] = a

	resp := doJSON(t, app, http.MethodPatch, "/api/v1/academia/assessments/"+a.UUID.String(),
		map[string]any{"title": "Midterm (updated)"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusOK)
	}
	var got models.Assessment
	decodeJSON(t, resp, &got)
	if got.Title != "Midterm (updated)" {
		t.Errorf("title: got %q", got.Title)
	}
}

func TestDeleteAssessment_Happy_Returns204(t *testing.T) {
	app, _, fake := buildTestApp()

	a := &models.Assessment{CourseID: uuid.New(), Kind: models.KindExam}
	a.Title = "Midterm"
	a.Date = "2026-10-01"
	a.BeforeCreate()
	fake.assessments[a.UUID] = a

	resp := doJSON(t, app, http.MethodDelete, "/api/v1/academia/assessments/"+a.UUID.String(), nil)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusNoContent)
	}
	if _, ok := fake.assessments[a.UUID]; ok {
		t.Errorf("assessment should have been deleted from the fake store")
	}
}

func TestAddPrep_Happy_Returns201WithMission(t *testing.T) {
	app, _, fake := buildTestApp()

	a := &models.Assessment{CourseID: uuid.New(), Kind: models.KindExam}
	a.Title = "Midterm"
	a.Date = "2026-10-01"
	a.BeforeCreate()
	fake.assessments[a.UUID] = a

	body := map[string]any{
		"title":    "Review chapter 4",
		"notes":    "focus on recursion",
		"category": "STUDY",
		"date":     "2026-09-28",
	}
	resp := doJSON(t, app, http.MethodPost, "/api/v1/academia/assessments/"+a.UUID.String()+"/prep", body)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusCreated)
	}
	var got logimodels.GroundOpsMission
	decodeJSON(t, resp, &got)
	if got.Title != "Review chapter 4" {
		t.Errorf("title: got %q", got.Title)
	}
	if got.LinkedMilestoneID == nil || *got.LinkedMilestoneID != a.UUID {
		t.Errorf("linkedMilestoneId: got %v want %v", got.LinkedMilestoneID, a.UUID)
	}
	if len(fake.prep[a.UUID]) != 1 {
		t.Errorf("expected 1 prep mission stored, got %d", len(fake.prep[a.UUID]))
	}
}

func TestAddPrep_MissingAssessment_Returns404(t *testing.T) {
	app, _, _ := buildTestApp()

	body := map[string]any{"title": "Review", "category": "STUDY", "date": "2026-09-28"}
	resp := doJSON(t, app, http.MethodPost, "/api/v1/academia/assessments/"+uuid.New().String()+"/prep", body)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusNotFound)
	}
}

func TestListPrep_ReturnsItemsWrapper(t *testing.T) {
	app, _, fake := buildTestApp()

	a := &models.Assessment{CourseID: uuid.New(), Kind: models.KindExam}
	a.Title = "Midterm"
	a.Date = "2026-10-01"
	a.BeforeCreate()
	fake.assessments[a.UUID] = a

	m := &logimodels.GroundOpsMission{Title: "Review chapter 4", Category: "STUDY"}
	m.Date = "2026-09-28"
	m.LinkedMilestoneID = &a.UUID
	m.BeforeCreate()
	fake.prep[a.UUID] = append(fake.prep[a.UUID], m)

	resp := doJSON(t, app, http.MethodGet, "/api/v1/academia/assessments/"+a.UUID.String()+"/prep", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusOK)
	}
	var got struct {
		Items []logimodels.GroundOpsMission `json:"items"`
	}
	decodeJSON(t, resp, &got)
	if len(got.Items) != 1 {
		t.Fatalf("items: got %d want 1", len(got.Items))
	}
}

func TestListAllAssessments_CrossCourse_AndBadCourseId(t *testing.T) {
	app, _, assess := buildTestApp()
	for _, d := range []string{"2026-10-10", "2026-11-01"} {
		a := &models.Assessment{CourseID: uuid.New(), Kind: models.KindExam}
		a.Title = "X"
		a.Date = d
		a.BeforeCreate()
		assess.assessments[a.UUID] = a
	}

	resp := doJSON(t, app, http.MethodGet, "/api/v1/academia/assessments", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status: got %d want 200", resp.StatusCode)
	}
	var body struct {
		Items []models.Assessment `json:"items"`
	}
	decodeJSON(t, resp, &body)
	if len(body.Items) != 2 {
		t.Errorf("cross-course items: got %d want 2", len(body.Items))
	}

	resp2 := doJSON(t, app, http.MethodGet, "/api/v1/academia/assessments?courseId=not-a-uuid", nil)
	if resp2.StatusCode != http.StatusBadRequest {
		t.Errorf("bad courseId: got %d want 400", resp2.StatusCode)
	}
}

func TestUpdateAssessment_ClearScoreViaNull(t *testing.T) {
	app, _, assess := buildTestApp()
	s := 85.0
	a := &models.Assessment{Kind: models.KindExam, Score: &s}
	a.CourseID = uuid.New()
	a.Title = "Mid"
	a.Date = "2026-10-10"
	a.BeforeCreate()
	assess.assessments[a.UUID] = a
	id := a.UUID.String()

	// score:null → CLEARED
	resp := doJSON(t, app, http.MethodPatch, "/api/v1/academia/assessments/"+id, map[string]any{"score": nil})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status: got %d want 200", resp.StatusCode)
	}
	var g1 struct {
		Score *float64 `json:"score"`
	}
	decodeJSON(t, resp, &g1)
	if g1.Score != nil {
		t.Errorf("score:null must clear, got %v", *g1.Score)
	}

	// score:90 → set
	assess.assessments[a.UUID].Score = &s
	resp2 := doJSON(t, app, http.MethodPatch, "/api/v1/academia/assessments/"+id, map[string]any{"score": 90.0})
	var g2 struct {
		Score *float64 `json:"score"`
	}
	decodeJSON(t, resp2, &g2)
	if g2.Score == nil || *g2.Score != 90 {
		t.Errorf("score:90 must set to 90, got %v", g2.Score)
	}

	// score absent → unchanged (stays 90)
	resp3 := doJSON(t, app, http.MethodPatch, "/api/v1/academia/assessments/"+id, map[string]any{"notes": "x"})
	var g3 struct {
		Score *float64 `json:"score"`
	}
	decodeJSON(t, resp3, &g3)
	if g3.Score == nil || *g3.Score != 90 {
		t.Errorf("absent score must stay 90, got %v", g3.Score)
	}
}
