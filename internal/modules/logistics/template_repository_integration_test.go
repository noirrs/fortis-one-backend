//go:build integration

package logistics_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/modules/logistics"
	"github.com/noirrs/fortis-one-backend/internal/modules/logistics/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/recurrence"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	"github.com/noirrs/fortis-one-backend/internal/testutil"
)

func newTemplate(active bool) *models.GroundOpsTemplate {
	t := &models.GroundOpsTemplate{Title: "Laundry", Category: "STANDING", Priority: domain.PriorityMedium}
	t.Recurrence = recurrence.Rule{Freq: recurrence.FreqWeekly, Interval: 1, ByWeekday: []string{"SUN"}, StartDate: "2026-01-04"}
	t.Active = active
	return t
}

func TestTemplateRepo_CRUD(t *testing.T) {
	db := testutil.StartMongo(t, "logi_test")
	repo := logistics.NewTemplateRepository(db, nil)
	ctx := context.Background()

	tmpl := newTemplate(true)
	if err := repo.Create(ctx, tmpl); err != nil {
		t.Fatalf("create: %v", err)
	}
	if tmpl.UUID == uuid.Nil {
		t.Fatal("Create must assign a uuid via BeforeCreate")
	}

	got, err := repo.GetByUUID(ctx, tmpl.UUID)
	if err != nil || got == nil {
		t.Fatalf("get: %v (got=%v)", err, got)
	}
	if got.Title != "Laundry" || !got.Active {
		t.Errorf("round-trip mismatch: %+v", got)
	}

	// inactive template excluded from ListActive
	inactive := newTemplate(false)
	_ = repo.Create(ctx, inactive)
	active, err := repo.ListActive(ctx)
	if err != nil {
		t.Fatalf("list active: %v", err)
	}
	if len(active) != 1 || active[0].UUID != tmpl.UUID {
		t.Errorf("ListActive should return only the active template, got %d", len(active))
	}

	// SetHorizon
	if err := repo.SetHorizon(ctx, tmpl.UUID, "2026-02-03"); err != nil {
		t.Fatalf("set horizon: %v", err)
	}
	got, _ = repo.GetByUUID(ctx, tmpl.UUID)
	if got.HorizonDate != "2026-02-03" {
		t.Errorf("horizon not persisted: %q", got.HorizonDate)
	}

	// Deactivate
	if err := repo.Deactivate(ctx, tmpl.UUID); err != nil {
		t.Fatalf("deactivate: %v", err)
	}
	got, _ = repo.GetByUUID(ctx, tmpl.UUID)
	if got.Active {
		t.Error("Deactivate should set active=false")
	}

	// not-found paths
	if _, err := repo.GetByUUID(ctx, uuid.New()); err != nil {
		t.Errorf("GetByUUID of missing should be (nil,nil), got err %v", err)
	}
	if err := repo.SetHorizon(ctx, uuid.New(), "2026-01-01"); err == nil || !errors.Is(err, errs.ErrNotFound) {
		t.Errorf("SetHorizon on missing should be ErrNotFound, got %v", err)
	}
}
