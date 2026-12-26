//go:build integration

package logistics_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/noirrs/fortis-one-backend/internal/modules/logistics"
	"github.com/noirrs/fortis-one-backend/internal/modules/logistics/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	"github.com/noirrs/fortis-one-backend/internal/testutil"
)

func newDocService(t *testing.T) (*logistics.DocumentService, logistics.MissionRepository) {
	db := testutil.StartMongo(t, "logi_test")
	missions := logistics.NewMissionRepository(db, nil)
	svc := logistics.NewDocumentService(logistics.NewDocumentRepository(db, nil), missions, time.UTC, nil)
	svc.SetNow(func() time.Time { return time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC) })
	return svc, missions
}

// AddPrep bypasses CreateMission, so it must normalize the category itself —
// otherwise a lowercase prep category would land in a different bucket than a
// template/mission with the same intended category.
func TestDocumentService_AddPrep_NormalizesCategory(t *testing.T) {
	svc, _ := newDocService(t)
	ctx := context.Background()
	doc, err := svc.CreateDocument(ctx, logistics.CreateDocumentReq{
		Title: "Passport", DocumentType: models.DocPassport, Expiry: "2026-08-01",
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	prep, err := svc.AddPrep(ctx, doc.UUID, logistics.AddPrepReq{Title: "book appt", Date: "2026-07-20", Category: "first-call"})
	if err != nil {
		t.Fatalf("addprep: %v", err)
	}
	if prep.Category != "FIRST-CALL" {
		t.Errorf("prep category must be normalized uppercase, got %q", prep.Category)
	}
}

func TestDocumentService_ExpiryMove_RecomputesOpenPrep(t *testing.T) {
	svc, missions := newDocService(t)
	ctx := context.Background()

	doc, err := svc.CreateDocument(ctx, logistics.CreateDocumentReq{
		Title: "Passport", DocumentType: models.DocPassport, Expiry: "2026-08-01",
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	// two prep tasks; one will be completed
	openPrep, _ := svc.AddPrep(ctx, doc.UUID, logistics.AddPrepReq{Title: "book appt", Date: "2026-07-20", Category: "ADMIN"})
	donePrep, _ := svc.AddPrep(ctx, doc.UUID, logistics.AddPrepReq{Title: "photos", Date: "2026-07-10", Category: "ERRAND"})
	_ = missions.SetStatus(ctx, donePrep.UUID, domain.StatusDone, ptrTime(time.Now()))

	// move expiry +10 days
	newExpiry := "2026-08-11"
	if _, err := svc.UpdateDocument(ctx, doc.UUID, logistics.UpdateDocumentReq{Expiry: &newExpiry}); err != nil {
		t.Fatalf("update: %v", err)
	}

	got, _ := missions.GetByUUID(ctx, openPrep.UUID)
	if got.Date != "2026-07-30" { // 07-20 + 10d
		t.Errorf("open prep should shift +10d: got %q want 2026-07-30", got.Date)
	}
	gotDone, _ := missions.GetByUUID(ctx, donePrep.UUID)
	if gotDone.Date != "2026-07-10" {
		t.Errorf("done prep must not shift: got %q", gotDone.Date)
	}
}

// TestDocumentService_ExpiryMove_Earlier_RecomputesOpenPrep proves the
// negative-delta path (renewing earlier than originally planned): moving
// expiry -10 days must shift open prep tasks -10 days too, while a done prep
// stays put. ShiftLinkedOpenOccurrences relies on Mongo's $dateAdd, which
// accepts negative amounts, but this path was untested until now.
func TestDocumentService_ExpiryMove_Earlier_RecomputesOpenPrep(t *testing.T) {
	svc, missions := newDocService(t)
	ctx := context.Background()

	doc, err := svc.CreateDocument(ctx, logistics.CreateDocumentReq{
		Title: "Passport", DocumentType: models.DocPassport, Expiry: "2026-08-01",
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	openPrep, _ := svc.AddPrep(ctx, doc.UUID, logistics.AddPrepReq{Title: "book appt", Date: "2026-07-20", Category: "ADMIN"})
	donePrep, _ := svc.AddPrep(ctx, doc.UUID, logistics.AddPrepReq{Title: "photos", Date: "2026-07-10", Category: "ERRAND"})
	_ = missions.SetStatus(ctx, donePrep.UUID, domain.StatusDone, ptrTime(time.Now()))

	// move expiry -10 days (renewing earlier than planned)
	newExpiry := "2026-07-22"
	if _, err := svc.UpdateDocument(ctx, doc.UUID, logistics.UpdateDocumentReq{Expiry: &newExpiry}); err != nil {
		t.Fatalf("update: %v", err)
	}

	got, _ := missions.GetByUUID(ctx, openPrep.UUID)
	if got.Date != "2026-07-10" { // 07-20 - 10d
		t.Errorf("open prep should shift -10d: got %q want 2026-07-10", got.Date)
	}
	gotDone, _ := missions.GetByUUID(ctx, donePrep.UUID)
	if gotDone.Date != "2026-07-10" {
		t.Errorf("done prep must not shift: got %q", gotDone.Date)
	}
}

func TestDocumentService_Delete_UnlinksPrep(t *testing.T) {
	svc, missions := newDocService(t)
	ctx := context.Background()
	doc, _ := svc.CreateDocument(ctx, logistics.CreateDocumentReq{Title: "Visa", DocumentType: models.DocVisa, Expiry: "2026-12-01"})
	prep, _ := svc.AddPrep(ctx, doc.UUID, logistics.AddPrepReq{Title: "renew", Date: "2026-11-01", Category: "ADMIN"})

	if err := svc.DeleteDocument(ctx, doc.UUID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	m, _ := missions.GetByUUID(ctx, prep.UUID)
	if m == nil || m.LinkedMilestoneID != nil {
		t.Errorf("prep must survive unlinked: %v", m)
	}
}

// TestDocumentService_AddPrep_RejectsMalformedDate guards the whole-branch
// review's finding: AddPrep must reject a non-"YYYY-MM-DD" date with
// ErrInvalidInput and persist nothing. Without this guard a poisoned prep row
// would later break the $dateFromString shift pipeline on every expiry edit of
// the document.
func TestDocumentService_AddPrep_RejectsMalformedDate(t *testing.T) {
	svc, missions := newDocService(t)
	ctx := context.Background()
	doc, _ := svc.CreateDocument(ctx, logistics.CreateDocumentReq{Title: "Passport", DocumentType: models.DocPassport, Expiry: "2026-08-01"})

	_, err := svc.AddPrep(ctx, doc.UUID, logistics.AddPrepReq{Title: "bad", Date: "not-a-date", Category: "ADMIN"})
	if !errors.Is(err, errs.ErrInvalidInput) {
		t.Fatalf("malformed prep date must be ErrInvalidInput, got %v", err)
	}
	// nothing persisted, and the document is still safely editable afterward
	prep, _ := missions.List(ctx, logistics.MissionQuery{LinkedMilestoneID: &doc.UUID})
	if len(prep) != 0 {
		t.Errorf("no prep mission should be persisted on bad date, got %d", len(prep))
	}
	newExpiry := "2026-08-11"
	if _, err := svc.UpdateDocument(ctx, doc.UUID, logistics.UpdateDocumentReq{Expiry: &newExpiry}); err != nil {
		t.Errorf("expiry edit must still succeed after a rejected prep: %v", err)
	}
}

func TestDocumentService_DerivedStatus(t *testing.T) {
	svc, _ := newDocService(t) // now = 2026-06-01
	ctx := context.Background()
	exp, _ := svc.CreateDocument(ctx, logistics.CreateDocumentReq{Title: "Old", DocumentType: models.DocOther, Expiry: "2026-05-01"})
	got, _ := svc.GetDocument(ctx, exp.UUID)
	if got.Status != models.StatusExpired {
		t.Errorf("got %q want expired", got.Status)
	}
}

func ptrTime(t time.Time) *time.Time { return &t }
