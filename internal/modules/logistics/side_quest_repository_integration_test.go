//go:build integration

package logistics_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/modules/logistics"
	"github.com/noirrs/fortis-one-backend/internal/modules/logistics/models"
	"github.com/noirrs/fortis-one-backend/internal/testutil"
)

func TestSideQuestRepo_CRUD(t *testing.T) {
	db := testutil.StartMongo(t, "logi_test")
	repo := logistics.NewSideQuestRepository(db, nil)
	ctx := context.Background()

	sq := &models.SideQuest{Name: "Cooking", Progress: 10, Total: 100, Unit: "%", Accent: "#00D2BE"}
	if err := repo.Create(ctx, sq); err != nil {
		t.Fatalf("create: %v", err)
	}
	got, err := repo.GetByUUID(ctx, sq.UUID)
	if err != nil || got == nil || got.Name != "Cooking" {
		t.Fatalf("get: err=%v got=%v", err, got)
	}
	if miss, err := repo.GetByUUID(ctx, uuid.New()); err != nil || miss != nil {
		t.Fatalf("missing get must be (nil,nil): %v %v", miss, err)
	}

	sq.Progress = 55
	if err := repo.Update(ctx, sq); err != nil {
		t.Fatalf("update: %v", err)
	}
	got, _ = repo.GetByUUID(ctx, sq.UUID)
	if got.Progress != 55 {
		t.Errorf("update not applied: %v", got.Progress)
	}

	list, err := repo.List(ctx)
	if err != nil || len(list) != 1 {
		t.Fatalf("list: err=%v n=%d", err, len(list))
	}

	if err := repo.Delete(ctx, sq.UUID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	gone, _ := repo.GetByUUID(ctx, sq.UUID)
	if gone != nil {
		t.Errorf("expected deleted, got %v", gone)
	}
	if err := repo.Delete(ctx, sq.UUID); err == nil {
		t.Errorf("delete of missing should return ErrNotFound")
	}
}
