//go:build integration

package athletic_test

import (
	"context"
	"testing"

	"github.com/noirrs/fortis-one-backend/internal/modules/athletic"
	"github.com/noirrs/fortis-one-backend/internal/modules/athletic/models"
	"github.com/noirrs/fortis-one-backend/internal/testutil"
)

func TestProgramRepo_CRUD_AndDeactivateAll(t *testing.T) {
	ctx := context.Background()
	db := testutil.StartMongo(t, "ath_prog")
	repo := athletic.NewProgramRepository(db, nil)

	p := &models.TrainingProgram{Name: "A"}
	p.Active = true
	p.BeforeCreate()
	if err := repo.Create(ctx, p); err != nil {
		t.Fatalf("create: %v", err)
	}

	if err := repo.DeactivateAll(ctx); err != nil {
		t.Fatalf("deactivate all: %v", err)
	}
	got, err := repo.GetByUUID(ctx, p.UUID)
	if err != nil || got == nil {
		t.Fatalf("get: %v (got=%v)", err, got)
	}
	if got.Active {
		t.Errorf("DeactivateAll should have cleared Active")
	}

	got.Name = "A2"
	if err := repo.Update(ctx, got); err != nil {
		t.Fatalf("update: %v", err)
	}
	if err := repo.SetHorizon(ctx, p.UUID, "2026-07-01"); err != nil {
		t.Fatalf("set horizon: %v", err)
	}
	reload, _ := repo.GetByUUID(ctx, p.UUID)
	if reload.Name != "A2" || reload.HorizonDate != "2026-07-01" {
		t.Errorf("update/horizon not persisted: %+v", reload)
	}

	if err := repo.Delete(ctx, p.UUID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	gone, _ := repo.GetByUUID(ctx, p.UUID)
	if gone != nil {
		t.Errorf("program should be deleted")
	}
}
