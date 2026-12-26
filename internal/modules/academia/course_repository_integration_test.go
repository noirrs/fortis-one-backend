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

func TestCourseRepo_CRUD(t *testing.T) {
	db := testutil.StartMongo(t, "acad_test")
	repo := academia.NewCourseRepository(db, nil)
	ctx := context.Background()

	c := &models.Course{Name: "Algorithms", Code: "CS 301", Term: "F26", Status: models.CourseActive}
	if err := repo.Create(ctx, c); err != nil {
		t.Fatalf("create: %v", err)
	}
	got, err := repo.GetByUUID(ctx, c.UUID)
	if err != nil || got == nil || got.Code != "CS 301" {
		t.Fatalf("get: err=%v got=%v", err, got)
	}
	// not-found returns (nil,nil)
	if miss, err := repo.GetByUUID(ctx, uuid.New()); err != nil || miss != nil {
		t.Fatalf("missing get must be (nil,nil): %v %v", miss, err)
	}
	_ = repo // status filter
	c2 := &models.Course{Name: "Databases", Code: "CS 305", Term: "F26", Status: models.CourseCompleted}
	_ = repo.Create(ctx, c2)
	active, err := repo.List(ctx, academia.CourseQuery{Status: models.CourseActive})
	if err != nil || len(active) != 1 || active[0].UUID != c.UUID {
		t.Fatalf("status filter: err=%v got=%v", err, active)
	}

	c.Name = "Algorithms II"
	if err := repo.Update(ctx, c); err != nil {
		t.Fatalf("update: %v", err)
	}
	got, _ = repo.GetByUUID(ctx, c.UUID)
	if got.Name != "Algorithms II" {
		t.Errorf("update not applied: %q", got.Name)
	}
	if err := repo.Delete(ctx, c.UUID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	gone, _ := repo.GetByUUID(ctx, c.UUID)
	if gone != nil {
		t.Errorf("expected deleted, got %v", gone)
	}
}
