//go:build integration

package logistics_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/modules/logistics"
	"github.com/noirrs/fortis-one-backend/internal/modules/logistics/models"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	"github.com/noirrs/fortis-one-backend/internal/testutil"
)

func mkDoc(title string, typ models.DocumentType, expiry string) *models.Document {
	d := &models.Document{DocumentType: typ, IssuingCountry: "DE"}
	d.Title = title
	d.Date = expiry
	return d
}

func TestDocumentRepo_CRUD(t *testing.T) {
	db := testutil.StartMongo(t, "logi_test")
	repo := logistics.NewDocumentRepository(db, nil)
	ctx := context.Background()

	d := mkDoc("Passport", models.DocPassport, "2027-01-01")
	if err := repo.Create(ctx, d); err != nil {
		t.Fatalf("create: %v", err)
	}
	got, err := repo.GetByUUID(ctx, d.UUID)
	if err != nil || got == nil || got.Title != "Passport" {
		t.Fatalf("get: err=%v got=%v", err, got)
	}
	got.Notes = "renew early"
	if err := repo.Update(ctx, got); err != nil {
		t.Fatalf("update: %v", err)
	}
	again, _ := repo.GetByUUID(ctx, d.UUID)
	if again.Notes != "renew early" {
		t.Errorf("update not persisted: %q", again.Notes)
	}
	if err := repo.Delete(ctx, d.UUID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	gone, err := repo.GetByUUID(ctx, d.UUID)
	if err != nil || gone != nil {
		t.Errorf("expected nil,nil after delete: got %v,%v", gone, err)
	}
}

func TestDocumentRepo_List_FilterByType(t *testing.T) {
	db := testutil.StartMongo(t, "logi_test")
	repo := logistics.NewDocumentRepository(db, nil)
	ctx := context.Background()
	_ = repo.Create(ctx, mkDoc("P", models.DocPassport, "2027-01-01"))
	_ = repo.Create(ctx, mkDoc("V", models.DocVisa, "2026-10-01"))

	all, _ := repo.List(ctx, logistics.DocumentQuery{})
	if len(all) != 2 {
		t.Errorf("unfiltered: got %d want 2", len(all))
	}
	visas, _ := repo.List(ctx, logistics.DocumentQuery{Type: models.DocVisa})
	if len(visas) != 1 || visas[0].Title != "V" {
		t.Errorf("type filter: got %v", visas)
	}
}

func TestDocumentRepo_Update_Missing_ErrNotFound(t *testing.T) {
	db := testutil.StartMongo(t, "logi_test")
	repo := logistics.NewDocumentRepository(db, nil)
	d := mkDoc("X", models.DocOther, "2027-01-01")
	d.BeforeCreate() // uuid without inserting
	if err := repo.Update(context.Background(), d); !errors.Is(err, errs.ErrNotFound) {
		t.Errorf("want ErrNotFound, got %v", err)
	}
	if err := repo.Delete(context.Background(), uuid.New()); !errors.Is(err, errs.ErrNotFound) {
		t.Errorf("delete missing: want ErrNotFound, got %v", err)
	}
}
