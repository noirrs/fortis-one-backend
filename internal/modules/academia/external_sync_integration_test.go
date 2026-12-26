//go:build integration

package academia_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/modules/academia"
	"github.com/noirrs/fortis-one-backend/internal/modules/academia/models"
	"github.com/noirrs/fortis-one-backend/internal/testutil"
)

func f64(v float64) *float64 { return &v }

// The whole point of the integration is that a re-sync overwrites Canvas-owned
// data while leaving the operator's layer untouched. This exercises it against
// real Mongo through the service + repo (not just the merge helpers).
func TestUpsertCourseFromExternal_PreservesOperatorLayerAcrossResync(t *testing.T) {
	db := testutil.StartMongo(t, "lms_course_upsert")
	courseRepo := academia.NewCourseRepository(db, nil)
	assessRepo := academia.NewAssessmentRepository(db, nil)
	svc := academia.NewCourseService(courseRepo, assessRepo, nil, nil)
	ctx := context.Background()

	// --- first sync: create ---
	first := academia.ExternalCourse{
		Source: models.SourceLMS, ExternalID: "555",
		Name: "Algorithms", Code: "CS301", Term: "Fall 2026",
		Resources:  []models.Resource{{Title: "Syllabus", URL: "https://canvas.instructure.com/a", Kind: "syllabus"}},
		Components: []models.GradeComponent{{Name: "Problem Sets", Weight: 40}},
		Intel:      []models.IntelNote{{Text: "announce-1"}},
	}
	c1, err := svc.UpsertCourseFromExternal(ctx, first)
	if err != nil {
		t.Fatalf("first upsert: %v", err)
	}
	if c1.Source != models.SourceLMS || c1.ExternalID != "555" || c1.Status != models.CourseActive {
		t.Fatalf("create stamped wrong: %+v", c1)
	}

	// --- operator adds their own layer and saves it (simulating the PATCH path) ---
	c1.Color = "#abcdef"
	c1.Credits = f64(0.5)
	c1.TargetGrade = f64(90)
	c1.Study = &models.StudyProtocol{Method: "spaced repetition"}
	c1.Intel = append(c1.Intel, models.IntelNote{Text: "my own note"})                              // operator row
	c1.Components = append(c1.Components, models.GradeComponent{Name: "Participation", Weight: 10}) // operator row
	c1.EnsureEmbeddedIDs()
	if err := courseRepo.Update(ctx, c1); err != nil {
		t.Fatalf("operator update: %v", err)
	}

	// --- second sync: Canvas changed name/syllabus/announcement/weight ---
	second := academia.ExternalCourse{
		Source: models.SourceLMS, ExternalID: "555",
		Name: "Algorithms II", Code: "CS301", Term: "Fall 2026",
		Resources:  []models.Resource{{Title: "Syllabus v2", URL: "https://canvas.instructure.com/b", Kind: "syllabus"}},
		Components: []models.GradeComponent{{Name: "Problem Sets", Weight: 50}},
		Intel:      []models.IntelNote{{Text: "announce-2"}},
	}
	c2, err := svc.UpsertCourseFromExternal(ctx, second)
	if err != nil {
		t.Fatalf("second upsert: %v", err)
	}

	if c2.UUID != c1.UUID {
		t.Errorf("re-sync created a new course instead of merging: %s vs %s", c2.UUID, c1.UUID)
	}
	// Canvas-owned scalar overwritten.
	if c2.Name != "Algorithms II" {
		t.Errorf("canvas name not overwritten: %q", c2.Name)
	}
	// Operator scalars preserved.
	if c2.Color != "#abcdef" || c2.Credits == nil || *c2.Credits != 0.5 || c2.TargetGrade == nil || *c2.TargetGrade != 90 || c2.Study == nil {
		t.Errorf("operator scalars not preserved: %+v", c2)
	}
	// Intel: operator note kept, old synced note gone, new synced note present.
	assertIntel(t, c2.Intel, map[string]bool{"my own note": true, "announce-2": true}, map[string]bool{"announce-1": true})
	// Components: operator kept, synced weight updated.
	var sawParticipation, sawPS50 bool
	for _, g := range c2.Components {
		if g.Name == "Participation" && g.Source == "" {
			sawParticipation = true
		}
		if g.Name == "Problem Sets" && g.Weight == 50 && g.Source == models.SourceLMS {
			sawPS50 = true
		}
	}
	if !sawParticipation {
		t.Error("operator component 'Participation' not preserved")
	}
	if !sawPS50 {
		t.Error("synced component weight not updated to 50")
	}
}

func assertIntel(t *testing.T, notes []models.IntelNote, wantPresent, wantAbsent map[string]bool) {
	t.Helper()
	seen := map[string]bool{}
	for _, n := range notes {
		seen[n.Text] = true
	}
	for txt := range wantPresent {
		if !seen[txt] {
			t.Errorf("intel note %q should be present", txt)
		}
	}
	for txt := range wantAbsent {
		if seen[txt] {
			t.Errorf("intel note %q should have been replaced", txt)
		}
	}
}

func TestUpsertAssessmentFromExternal_PreservesNotes_AndStaleHandling(t *testing.T) {
	db := testutil.StartMongo(t, "lms_asmt_upsert")
	assessRepo := academia.NewAssessmentRepository(db, nil)
	svc := academia.NewAssessmentService(assessRepo, nil, nil)
	ctx := context.Background()
	cid := uuid.New()

	a1, err := svc.UpsertAssessmentFromExternal(ctx, academia.ExternalAssessment{
		Source: models.SourceLMS, ExternalID: "a1", CourseID: cid, Kind: models.KindAssignment, Title: "PS1", Date: "2026-10-20",
	})
	if err != nil {
		t.Fatalf("create a1: %v", err)
	}
	if _, err := svc.UpsertAssessmentFromExternal(ctx, academia.ExternalAssessment{
		Source: models.SourceLMS, ExternalID: "a2", CourseID: cid, Kind: models.KindQuiz, Title: "Q1", Date: "2026-10-25",
	}); err != nil {
		t.Fatalf("create a2: %v", err)
	}

	// Operator annotates a1 and hand-sets its due time.
	a1.Notes = "study chapter 3"
	operatorTime := "20:00"
	a1.Time = &operatorTime
	if err := assessRepo.Update(ctx, a1); err != nil {
		t.Fatalf("annotate a1: %v", err)
	}

	// Re-sync a1: Canvas fields change (incl. a different Time), operator Notes
	// AND Time must survive — Canvas only seeds Time on create.
	canvasTime := "23:59"
	got, err := svc.UpsertAssessmentFromExternal(ctx, academia.ExternalAssessment{
		Source: models.SourceLMS, ExternalID: "a1", CourseID: cid, Kind: models.KindAssignment,
		Title: "PS1 (updated)", Date: "2026-10-21", Time: &canvasTime, Score: f64(18), ScoreOutOf: f64(20),
	})
	if err != nil {
		t.Fatalf("resync a1: %v", err)
	}
	if got.UUID != a1.UUID || got.Title != "PS1 (updated)" || got.Notes != "study chapter 3" {
		t.Errorf("resync merge wrong: %+v", got)
	}
	if got.Time == nil || *got.Time != "20:00" {
		t.Errorf("operator-set Time wiped by re-sync: %v (want 20:00)", got.Time)
	}

	// Stale prune keeping only a1: a2 vanished and has no operator data -> deleted.
	n, err := svc.DeleteStaleExternalAssessments(ctx, cid, models.SourceLMS, map[string]bool{"a1": true})
	if err != nil || n != 1 {
		t.Fatalf("stale prune: n=%d err=%v (want 1)", n, err)
	}

	// a1 is now stale (keep nothing) but carries operator Notes -> kept, not deleted.
	n, err = svc.DeleteStaleExternalAssessments(ctx, cid, models.SourceLMS, map[string]bool{})
	if err != nil || n != 0 {
		t.Fatalf("annotated stale must be kept: n=%d err=%v (want 0)", n, err)
	}
	remaining, _ := assessRepo.List(ctx, academia.AssessmentQuery{CourseID: &cid})
	if len(remaining) != 1 || remaining[0].ExternalID != "a1" {
		t.Fatalf("expected only annotated a1 to remain: %+v", remaining)
	}
}
