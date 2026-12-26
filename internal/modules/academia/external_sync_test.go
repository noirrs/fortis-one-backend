package academia

import (
	"testing"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/modules/academia/models"
)

// The merge helpers are the core safety property of the LMS integration:
// a re-sync must replace only synced rows and never disturb operator rows.

func TestMergeSyncedResources_KeepsOperatorRowsReplacesSynced(t *testing.T) {
	existing := []models.Resource{
		{Title: "My note", URL: "u1"},                                 // operator (Source == "")
		{Title: "old syllabus", URL: "old", Source: models.SourceLMS}, // synced, to be replaced
	}
	incoming := []models.Resource{
		{Title: "new syllabus", URL: "new", Source: models.SourceLMS},
	}
	got := mergeSyncedResources(existing, incoming, models.SourceLMS)
	if len(got) != 2 {
		t.Fatalf("want 2 rows, got %d: %+v", len(got), got)
	}
	if got[0].Title != "My note" || got[0].Source != "" {
		t.Errorf("operator row not preserved first: %+v", got[0])
	}
	if got[1].Title != "new syllabus" {
		t.Errorf("synced row not replaced: %+v", got[1])
	}
}

func TestMergeSyncedComponents_ReusesUUIDByName(t *testing.T) {
	stableID := uuid.New()
	existing := []models.GradeComponent{
		{UUID: uuid.New(), Name: "Participation", Weight: 10},                       // operator
		{UUID: stableID, Name: "Assignments", Weight: 40, Source: models.SourceLMS}, // synced, same name next time
	}
	w := 50.0
	incoming := []models.GradeComponent{
		{Name: "Assignments", Weight: w, Source: models.SourceLMS}, // no UUID — should inherit stableID
	}
	got := mergeSyncedComponents(existing, incoming, models.SourceLMS)
	if len(got) != 2 {
		t.Fatalf("want 2 components, got %d", len(got))
	}
	if got[0].Name != "Participation" || got[0].Source != "" {
		t.Errorf("operator component not preserved: %+v", got[0])
	}
	if got[1].UUID != stableID {
		t.Errorf("synced component UUID not reused by name: got %s want %s", got[1].UUID, stableID)
	}
	if got[1].Weight != w {
		t.Errorf("synced component weight not updated: %+v", got[1])
	}
}

func TestMergeSyncedIntel_ReusesUUIDByTextKeepsOperator(t *testing.T) {
	existing := []models.IntelNote{
		{UUID: uuid.New(), Text: "open-book"},                            // operator
		{UUID: uuid.New(), Text: "announce-A", Source: models.SourceLMS}, // synced, vanishes
	}
	incoming := []models.IntelNote{
		{Text: "announce-B", Source: models.SourceLMS},
	}
	got := mergeSyncedIntel(existing, incoming, models.SourceLMS)
	if len(got) != 2 {
		t.Fatalf("want 2 notes, got %d: %+v", len(got), got)
	}
	if got[0].Text != "open-book" || got[0].Source != "" {
		t.Errorf("operator note not preserved: %+v", got[0])
	}
	if got[1].Text != "announce-B" {
		t.Errorf("synced note not replaced: %+v", got[1])
	}
}
