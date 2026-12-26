//go:build integration

package logistics_test

import (
	"context"
	"errors"
	"testing"

	"github.com/noirrs/fortis-one-backend/internal/modules/logistics"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	"github.com/noirrs/fortis-one-backend/internal/testutil"
)

func newSideQuestService(t *testing.T) *logistics.SideQuestService {
	db := testutil.StartMongo(t, "logi_test")
	return logistics.NewSideQuestService(logistics.NewSideQuestRepository(db, nil), nil)
}

func TestSideQuestService_Create_RejectsInvalid(t *testing.T) {
	svc := newSideQuestService(t)
	_, err := svc.CreateSideQuest(context.Background(), logistics.CreateSideQuestReq{
		Name: "X", Progress: 0, Total: 0, Unit: "%", Accent: "#00D2BE", // total=0 invalid
	})
	if !errors.Is(err, errs.ErrInvalidInput) {
		t.Fatalf("total=0 must be ErrInvalidInput, got %v", err)
	}
}

func TestSideQuestService_PartialUpdate_PreservesOmitted(t *testing.T) {
	svc := newSideQuestService(t)
	ctx := context.Background()
	sq, err := svc.CreateSideQuest(ctx, logistics.CreateSideQuestReq{
		Name: "Cooking", Progress: 10, Total: 100, Unit: "%", Accent: "#00D2BE",
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	p := 55.0
	updated, err := svc.UpdateSideQuest(ctx, sq.UUID, logistics.UpdateSideQuestReq{Progress: &p})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if updated.Progress != 55 || updated.Name != "Cooking" || updated.Unit != "%" || updated.Accent != "#00D2BE" || updated.Total != 100 {
		t.Errorf("partial update blanked a field: %+v", updated)
	}
}

func TestSideQuestService_Delete(t *testing.T) {
	svc := newSideQuestService(t)
	ctx := context.Background()
	sq, _ := svc.CreateSideQuest(ctx, logistics.CreateSideQuestReq{Name: "X", Progress: 0, Total: 10, Unit: "u", Accent: "#00D2BE"})
	if err := svc.DeleteSideQuest(ctx, sq.UUID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := svc.GetSideQuest(ctx, sq.UUID); !errors.Is(err, errs.ErrNotFound) {
		t.Errorf("get after delete must be ErrNotFound, got %v", err)
	}
}
