//go:build integration

package logistics_test

import (
	"context"
	"testing"
	"time"

	"github.com/noirrs/fortis-one-backend/internal/modules/logistics"
	"github.com/noirrs/fortis-one-backend/internal/modules/logistics/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/recurrence"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
	"github.com/noirrs/fortis-one-backend/internal/testutil"
)

func fixedLoc() *time.Location { l, _ := time.LoadLocation("UTC"); return l }

func newSvc(t *testing.T) (*logistics.GroundOpsService, logistics.MissionRepository) {
	db := testutil.StartMongo(t, "logi_test")
	tr := logistics.NewTemplateRepository(db, nil)
	mr := logistics.NewMissionRepository(db, nil)
	svc := logistics.NewGroundOpsService(tr, mr, 7, fixedLoc(), nil)
	svc.SetNow(func() time.Time { return time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC) }) // today = 2026-06-01
	return svc, mr
}

func TestService_CreateMaterializesWindow(t *testing.T) {
	ctx := context.Background()
	svc, mr := newSvc(t)
	tmpl := &models.GroundOpsTemplate{Title: "Laundry", Category: "STANDING", Priority: domain.PriorityMedium}
	tmpl.Recurrence = recurrence.Rule{Freq: recurrence.FreqDaily, Interval: 1, StartDate: "2026-06-01"}
	tmpl.Active = true
	if err := svc.CreateTemplate(ctx, tmpl); err != nil {
		t.Fatalf("create: %v", err)
	}
	// horizonDays=7 -> today..today+7 = 2026-06-01..2026-06-08 = 8 missions
	got, _ := mr.List(ctx, logistics.MissionQuery{From: "2026-06-01", To: "2026-06-30"})
	if len(got) != 8 {
		t.Errorf("want 8 materialized missions, got %d", len(got))
	}
}

func TestService_RecurrenceChangeRegenerates(t *testing.T) {
	ctx := context.Background()
	svc, mr := newSvc(t)
	tmpl := &models.GroundOpsTemplate{Title: "Gym", Category: "CAMPUS", Priority: domain.PriorityMedium}
	tmpl.Recurrence = recurrence.Rule{Freq: recurrence.FreqDaily, Interval: 1, StartDate: "2026-06-01"}
	tmpl.Active = true
	_ = svc.CreateTemplate(ctx, tmpl)

	// switch to weekly Mondays only
	newRule := recurrence.Rule{Freq: recurrence.FreqWeekly, Interval: 1, ByWeekday: []string{"MON"}, StartDate: "2026-06-01"}
	if _, err := svc.UpdateTemplate(ctx, tmpl.UUID, logistics.UpdateTemplateReq{Recurrence: &newRule}); err != nil {
		t.Fatalf("update recurrence: %v", err)
	}
	got, _ := mr.List(ctx, logistics.MissionQuery{From: "2026-06-01", To: "2026-06-08"})
	// 2026-06-01 is a Monday; 06-08 is the next Monday -> 2 missions in the window
	if len(got) != 2 {
		t.Errorf("want 2 weekly-Monday missions after regen, got %d", len(got))
	}
}

func TestService_ContentUpdateCascadesToFuturePending(t *testing.T) {
	ctx := context.Background()
	svc, mr := newSvc(t)
	tmpl := &models.GroundOpsTemplate{Title: "OldTitle", Category: "ADMIN", Priority: domain.PriorityLow}
	tmpl.Recurrence = recurrence.Rule{Freq: recurrence.FreqDaily, Interval: 1, StartDate: "2026-06-01"}
	tmpl.Active = true
	_ = svc.CreateTemplate(ctx, tmpl)

	newTitle := "NewTitle"
	if _, err := svc.UpdateTemplate(ctx, tmpl.UUID, logistics.UpdateTemplateReq{Title: &newTitle}); err != nil {
		t.Fatalf("content update: %v", err)
	}
	got, _ := mr.List(ctx, logistics.MissionQuery{From: "2026-06-02", To: "2026-06-08"})
	for _, m := range got {
		if m.Title != "NewTitle" {
			t.Errorf("future/pending mission not cascaded: %q", m.Title)
		}
	}
}

// TestService_ContentUpdateIsTemplateScoped is the two-template regression for
// the content-cascade data-corruption bug: editing template A's content must
// only touch A's future/pending missions. Template B's missions and a
// one-time mission must be left completely unchanged.
func TestService_ContentUpdateIsTemplateScoped(t *testing.T) {
	ctx := context.Background()
	svc, mr := newSvc(t)

	tmplA := &models.GroundOpsTemplate{Title: "A-OldTitle", Category: "ADMIN", Priority: domain.PriorityLow}
	tmplA.Recurrence = recurrence.Rule{Freq: recurrence.FreqDaily, Interval: 1, StartDate: "2026-06-01"}
	tmplA.Active = true
	if err := svc.CreateTemplate(ctx, tmplA); err != nil {
		t.Fatalf("create A: %v", err)
	}

	tmplB := &models.GroundOpsTemplate{Title: "B-Title", Category: "CAMPUS", Priority: domain.PriorityMedium}
	tmplB.Recurrence = recurrence.Rule{Freq: recurrence.FreqDaily, Interval: 1, StartDate: "2026-06-01"}
	tmplB.Active = true
	if err := svc.CreateTemplate(ctx, tmplB); err != nil {
		t.Fatalf("create B: %v", err)
	}

	oneTime := &models.GroundOpsMission{Title: "OneTime-Title", Category: "ERRAND", Priority: domain.PriorityLow}
	oneTime.Date = "2026-06-05"
	if err := svc.CreateMission(ctx, oneTime); err != nil {
		t.Fatalf("create one-time: %v", err)
	}

	newTitle := "A-NewTitle"
	if _, err := svc.UpdateTemplate(ctx, tmplA.UUID, logistics.UpdateTemplateReq{Title: &newTitle}); err != nil {
		t.Fatalf("content update A: %v", err)
	}

	// A's future/pending missions must have the new title.
	gotA, _ := mr.List(ctx, logistics.MissionQuery{From: "2026-06-02", To: "2026-06-08"})
	for _, m := range gotA {
		if m.TemplateID != nil && *m.TemplateID == tmplA.UUID && m.Title != newTitle {
			t.Errorf("A mission not cascaded: %q", m.Title)
		}
	}

	// B's future missions must be UNCHANGED.
	gotB, _ := mr.List(ctx, logistics.MissionQuery{From: "2026-06-01", To: "2026-06-30"})
	for _, m := range gotB {
		if m.TemplateID != nil && *m.TemplateID == tmplB.UUID && m.Title != "B-Title" {
			t.Errorf("template B mission was incorrectly cascaded by A's content update: %+v", m)
		}
	}

	// The one-time mission must be UNCHANGED.
	gotOne, err := mr.GetByUUID(ctx, oneTime.UUID)
	if err != nil || gotOne == nil {
		t.Fatalf("get one-time: err=%v got=%v", err, gotOne)
	}
	if gotOne.Title != "OneTime-Title" {
		t.Errorf("one-time mission was incorrectly cascaded by A's content update: %+v", gotOne)
	}
}
