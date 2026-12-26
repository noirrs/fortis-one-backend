//go:build integration

package logistics_test

import (
	"context"
	"testing"
	"time"

	"github.com/noirrs/fortis-one-backend/internal/modules/logistics"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
	"github.com/noirrs/fortis-one-backend/internal/testutil"
)

func newMilestoneSvc(t *testing.T) (*logistics.MilestoneService, logistics.MissionRepository) {
	db := testutil.StartMongo(t, "logi_test")
	missions := logistics.NewMissionRepository(db, nil)
	svc := logistics.NewMilestoneService(logistics.NewMilestoneRepository(db, nil), missions, nil)
	return svc, missions
}

func TestMilestoneService_Create_NormalizesCategory(t *testing.T) {
	svc, _ := newMilestoneSvc(t)
	m, err := svc.CreateMilestone(context.Background(), logistics.CreateMilestoneReq{
		Title: "Move-out day", Date: "2027-03-15", Category: "relocation",
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if m.Category != "RELOCATION" {
		t.Errorf("category should be uppercased, got %q", m.Category)
	}
	if m.Title != "Move-out day" || m.Date != "2027-03-15" {
		t.Errorf("unexpected stored milestone: %+v", m)
	}
}

// Moving a milestone's date shifts its OPEN prep by the same delta; a prep task
// already marked done is left in place.
func TestMilestoneService_DateMove_ShiftsOpenPrep_LeavesDone(t *testing.T) {
	svc, missions := newMilestoneSvc(t)
	ctx := context.Background()

	m, err := svc.CreateMilestone(ctx, logistics.CreateMilestoneReq{Title: "Move-out", Date: "2027-03-15", Category: "RELOCATION"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	openPrep, _ := svc.AddPrep(ctx, m.UUID, logistics.AddPrepReq{Title: "notify landlord", Date: "2027-02-13", Category: "RELOCATION"})
	donePrep, _ := svc.AddPrep(ctx, m.UUID, logistics.AddPrepReq{Title: "photos", Date: "2027-02-01", Category: "RELOCATION"})
	if err := missions.SetStatus(ctx, donePrep.UUID, domain.StatusDone, ptrTime(time.Now())); err != nil {
		t.Fatalf("set done: %v", err)
	}

	newDate := "2027-03-25" // +10 days
	if _, err := svc.UpdateMilestone(ctx, m.UUID, logistics.UpdateMilestoneReq{Date: &newDate}); err != nil {
		t.Fatalf("update: %v", err)
	}

	prep, err := svc.ListPrep(ctx, m.UUID)
	if err != nil {
		t.Fatalf("list prep: %v", err)
	}
	for _, p := range prep {
		switch p.UUID {
		case openPrep.UUID:
			if p.Date != "2027-02-23" {
				t.Errorf("open prep must shift +10 to 2027-02-23, got %q", p.Date)
			}
		case donePrep.UUID:
			if p.Date != "2027-02-01" {
				t.Errorf("done prep must NOT move, got %q", p.Date)
			}
		}
	}
}

func TestMilestoneService_Delete_UnlinksPrep(t *testing.T) {
	svc, missions := newMilestoneSvc(t)
	ctx := context.Background()
	m, _ := svc.CreateMilestone(ctx, logistics.CreateMilestoneReq{Title: "Move-out", Date: "2027-03-15", Category: "RELOCATION"})
	prep, _ := svc.AddPrep(ctx, m.UUID, logistics.AddPrepReq{Title: "find truck", Date: "2027-03-01", Category: "RELOCATION"})

	if err := svc.DeleteMilestone(ctx, m.UUID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	// the prep mission survives, unlinked
	got, err := missions.GetByUUID(ctx, prep.UUID)
	if err != nil {
		t.Fatalf("get mission: %v", err)
	}
	if got == nil {
		t.Fatal("prep mission should survive milestone delete")
	}
	if got.LinkedMilestoneID != nil {
		t.Errorf("prep mission should be unlinked, got linkedMilestoneId %v", got.LinkedMilestoneID)
	}
}
