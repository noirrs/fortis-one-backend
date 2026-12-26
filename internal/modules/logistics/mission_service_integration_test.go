//go:build integration

package logistics_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/modules/logistics"
	"github.com/noirrs/fortis-one-backend/internal/modules/logistics/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/recurrence"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
)

func TestMissionService_CreateOneTime_RejectsPastDate(t *testing.T) {
	ctx := context.Background()
	svc, _ := newSvc(t)

	m := &models.GroundOpsMission{Title: "Pick up package", Category: "ERRAND", Priority: domain.PriorityLow}
	m.Date = "2026-05-31" // before fixed "today" of 2026-06-01
	err := svc.CreateMission(ctx, m)
	if !errors.Is(err, errs.ErrInvalidInput) {
		t.Fatalf("want ErrInvalidInput for past date, got %v", err)
	}
	// the rejection must carry an actionable message (surfaced as the 400 body),
	// not a bare ErrInvalidInput
	if !strings.Contains(err.Error(), "past") {
		t.Errorf("past-date rejection must name the problem, got %q", err.Error())
	}
}

func TestMissionService_CreateOneTime_RejectsEmptyCategory(t *testing.T) {
	ctx := context.Background()
	svc, _ := newSvc(t)

	// Categories are open-ended now; only an empty label is rejected.
	m := &models.GroundOpsMission{Title: "Mystery task", Category: "   ", Priority: domain.PriorityLow}
	m.Date = "2026-06-15"
	err := svc.CreateMission(ctx, m)
	if !errors.Is(err, errs.ErrInvalidInput) {
		t.Fatalf("want ErrInvalidInput for empty category, got %v", err)
	}
}

func TestMissionService_CreateOneTime_AcceptsArbitraryCategory_Uppercased(t *testing.T) {
	ctx := context.Background()
	svc, _ := newSvc(t)

	// An operator-defined category not in any old fixed set is accepted and
	// stored uppercased.
	m := &models.GroundOpsMission{Title: "Water plants", Category: "first-call", Priority: domain.PriorityLow}
	m.Date = "2026-06-15"
	if err := svc.CreateMission(ctx, m); err != nil {
		t.Fatalf("arbitrary category should be accepted, got %v", err)
	}
	if m.Category != "FIRST-CALL" {
		t.Errorf("category should be stored uppercased, got %q", m.Category)
	}
	// And it is queryable case-insensitively.
	got, err := svc.ListMissions(ctx, logistics.MissionQuery{From: "2026-06-15", To: "2026-06-15", Category: "first-call"})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("want 1 mission for category query, got %d", len(got))
	}
}

func TestMissionService_CreateOneTime_RejectsBadStatus(t *testing.T) {
	ctx := context.Background()
	svc, _ := newSvc(t)

	m := &models.GroundOpsMission{Title: "Mystery task", Category: "ERRAND", Priority: domain.PriorityLow}
	m.Date = "2026-06-15"
	m.Status = domain.Status("garbage")
	err := svc.CreateMission(ctx, m)
	if !errors.Is(err, errs.ErrInvalidInput) {
		t.Fatalf("want ErrInvalidInput for bad status, got %v", err)
	}
}

func TestMissionService_CreateOneTime_RejectsBadPriority(t *testing.T) {
	ctx := context.Background()
	svc, _ := newSvc(t)

	m := &models.GroundOpsMission{Title: "Mystery task", Category: "ERRAND", Priority: domain.Priority("garbage")}
	m.Date = "2026-06-15"
	err := svc.CreateMission(ctx, m)
	if !errors.Is(err, errs.ErrInvalidInput) {
		t.Fatalf("want ErrInvalidInput for bad priority, got %v", err)
	}
}

func TestMissionService_CreateOneTime_Succeeds(t *testing.T) {
	ctx := context.Background()
	svc, mr := newSvc(t)

	m := &models.GroundOpsMission{Title: "Book flight", Category: "ARRIVAL", Priority: domain.PriorityHigh}
	m.Date = "2026-06-01" // == today, must be allowed
	if err := svc.CreateMission(ctx, m); err != nil {
		t.Fatalf("create: %v", err)
	}
	if m.Status != domain.StatusPending {
		t.Errorf("want default status pending, got %q", m.Status)
	}

	got, err := mr.GetByUUID(ctx, m.UUID)
	if err != nil || got == nil {
		t.Fatalf("get: err=%v got=%v", err, got)
	}
	if got.TemplateID != nil {
		t.Errorf("one-time mission must have nil TemplateID, got %v", got.TemplateID)
	}
}

func TestMissionService_GetMission_NotFound(t *testing.T) {
	ctx := context.Background()
	svc, _ := newSvc(t)

	_, err := svc.GetMission(ctx, uuid.New())
	if !errors.Is(err, errs.ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}

func TestMissionService_Patch_EditsFieldsAndDetaches(t *testing.T) {
	ctx := context.Background()
	svc, _ := newSvc(t)

	m := &models.GroundOpsMission{Title: "Old title", Category: "ADMIN", Priority: domain.PriorityLow}
	m.Date = "2026-06-10"
	if err := svc.CreateMission(ctx, m); err != nil {
		t.Fatalf("create: %v", err)
	}

	newTitle := "New title"
	newCategory := "CAMPUS"
	newDate := "2026-06-20"
	req := logistics.PatchMissionReq{Title: &newTitle, Category: &newCategory, Date: &newDate}
	updated, err := svc.PatchMission(ctx, m.UUID, req)
	if err != nil {
		t.Fatalf("patch: %v", err)
	}
	if updated.Title != newTitle || updated.Category != newCategory || updated.Date != newDate {
		t.Errorf("patch did not apply fields: %+v", updated)
	}
	if !updated.Detached {
		t.Errorf("patch must set detached=true, got %+v", updated)
	}
}

func TestMissionService_Patch_RejectsEmptyCategory(t *testing.T) {
	ctx := context.Background()
	svc, _ := newSvc(t)

	m := &models.GroundOpsMission{Title: "T", Category: "ADMIN", Priority: domain.PriorityLow}
	m.Date = "2026-06-10"
	_ = svc.CreateMission(ctx, m)

	// Open-ended categories: only an empty label is rejected on patch.
	emptyCategory := "   "
	_, err := svc.PatchMission(ctx, m.UUID, logistics.PatchMissionReq{Category: &emptyCategory})
	if !errors.Is(err, errs.ErrInvalidInput) {
		t.Fatalf("want ErrInvalidInput for empty category, got %v", err)
	}
}

func TestMissionService_Patch_RejectsPastDateOnPendingMission(t *testing.T) {
	ctx := context.Background()
	svc, _ := newSvc(t)

	m := &models.GroundOpsMission{Title: "T", Category: "ADMIN", Priority: domain.PriorityLow}
	m.Date = "2026-06-10"
	_ = svc.CreateMission(ctx, m)

	pastDate := "2026-05-01"
	_, err := svc.PatchMission(ctx, m.UUID, logistics.PatchMissionReq{Date: &pastDate})
	if !errors.Is(err, errs.ErrInvalidInput) {
		t.Fatalf("want ErrInvalidInput for past date, got %v", err)
	}
}

func TestMissionService_Patch_NotFound(t *testing.T) {
	ctx := context.Background()
	svc, _ := newSvc(t)

	title := "x"
	_, err := svc.PatchMission(ctx, uuid.New(), logistics.PatchMissionReq{Title: &title})
	if !errors.Is(err, errs.ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}

func TestMissionService_SetStatus_DoneSetsCompletedAtWithoutDetaching(t *testing.T) {
	ctx := context.Background()
	svc, _ := newSvc(t)

	m := &models.GroundOpsMission{Title: "T", Category: "ADMIN", Priority: domain.PriorityLow}
	m.Date = "2026-06-10"
	_ = svc.CreateMission(ctx, m)

	updated, err := svc.SetMissionStatus(ctx, m.UUID, domain.StatusDone)
	if err != nil {
		t.Fatalf("set status done: %v", err)
	}
	if updated.Status != domain.StatusDone {
		t.Errorf("want status done, got %q", updated.Status)
	}
	if updated.CompletedAt == nil {
		t.Errorf("want CompletedAt set, got nil")
	}
	if updated.Detached {
		t.Errorf("SetMissionStatus must never detach, got detached=true")
	}
}

func TestMissionService_SetStatus_InProgress(t *testing.T) {
	ctx := context.Background()
	svc, _ := newSvc(t)

	m := &models.GroundOpsMission{Title: "T", Category: "ADMIN", Priority: domain.PriorityLow}
	m.Date = "2026-06-10"
	_ = svc.CreateMission(ctx, m)

	// pending -> in_progress: accepted, no completion stamp, not detached.
	up, err := svc.SetMissionStatus(ctx, m.UUID, domain.StatusInProgress)
	if err != nil {
		t.Fatalf("set in_progress: %v", err)
	}
	if up.Status != domain.StatusInProgress {
		t.Errorf("want in_progress, got %q", up.Status)
	}
	if up.CompletedAt != nil {
		t.Errorf("in_progress must not set CompletedAt")
	}
	if up.Detached {
		t.Errorf("SetMissionStatus must never detach")
	}

	// done -> in_progress (reopen): CompletedAt must be cleared.
	if _, err := svc.SetMissionStatus(ctx, m.UUID, domain.StatusDone); err != nil {
		t.Fatalf("set done: %v", err)
	}
	reopened, err := svc.SetMissionStatus(ctx, m.UUID, domain.StatusInProgress)
	if err != nil {
		t.Fatalf("reopen to in_progress: %v", err)
	}
	if reopened.CompletedAt != nil {
		t.Errorf("reopening a done task to in_progress must clear CompletedAt, got %v", reopened.CompletedAt)
	}
}

func TestMissionService_SetStatus_BackToPendingClearsCompletedAt(t *testing.T) {
	ctx := context.Background()
	svc, _ := newSvc(t)

	m := &models.GroundOpsMission{Title: "T", Category: "ADMIN", Priority: domain.PriorityLow}
	m.Date = "2026-06-10"
	_ = svc.CreateMission(ctx, m)

	if _, err := svc.SetMissionStatus(ctx, m.UUID, domain.StatusDone); err != nil {
		t.Fatalf("set status done: %v", err)
	}
	updated, err := svc.SetMissionStatus(ctx, m.UUID, domain.StatusPending)
	if err != nil {
		t.Fatalf("set status pending: %v", err)
	}
	if updated.Status != domain.StatusPending {
		t.Errorf("want status pending, got %q", updated.Status)
	}
	if updated.CompletedAt != nil {
		t.Errorf("want CompletedAt cleared, got %v", updated.CompletedAt)
	}
	if updated.Detached {
		t.Errorf("SetMissionStatus must never detach, got detached=true")
	}
}

func TestMissionService_SetStatus_RejectsInvalidStatus(t *testing.T) {
	ctx := context.Background()
	svc, _ := newSvc(t)

	m := &models.GroundOpsMission{Title: "T", Category: "ADMIN", Priority: domain.PriorityLow}
	m.Date = "2026-06-10"
	_ = svc.CreateMission(ctx, m)

	_, err := svc.SetMissionStatus(ctx, m.UUID, domain.Status("bogus"))
	if !errors.Is(err, errs.ErrInvalidInput) {
		t.Fatalf("want ErrInvalidInput for invalid status, got %v", err)
	}
}

func TestMissionService_SetStatus_NotFound(t *testing.T) {
	ctx := context.Background()
	svc, _ := newSvc(t)

	_, err := svc.SetMissionStatus(ctx, uuid.New(), domain.StatusDone)
	if !errors.Is(err, errs.ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}

func TestMissionService_ListMissions_Delegates(t *testing.T) {
	ctx := context.Background()
	svc, _ := newSvc(t)

	a := &models.GroundOpsMission{Title: "A", Category: "ADMIN", Priority: domain.PriorityLow}
	a.Date = "2026-06-05"
	_ = svc.CreateMission(ctx, a)
	b := &models.GroundOpsMission{Title: "B", Category: "ERRAND", Priority: domain.PriorityLow}
	b.Date = "2026-06-06"
	_ = svc.CreateMission(ctx, b)

	got, err := svc.ListMissions(ctx, logistics.MissionQuery{From: "2026-06-01", To: "2026-06-30"})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(got) != 2 {
		t.Errorf("want 2 missions, got %d", len(got))
	}
}

func TestMissionService_Delete_OneTime_Removes(t *testing.T) {
	ctx := context.Background()
	svc, _ := newSvc(t)

	m := &models.GroundOpsMission{Title: "Renew passport", Category: "ADMIN", Priority: domain.PriorityLow}
	m.Date = "2026-06-15"
	if err := svc.CreateMission(ctx, m); err != nil { // one-time: TemplateID nil
		t.Fatalf("create: %v", err)
	}
	if err := svc.DeleteMission(ctx, m.UUID); err != nil {
		t.Fatalf("delete one-time: %v", err)
	}
	if _, err := svc.GetMission(ctx, m.UUID); !errors.Is(err, errs.ErrNotFound) {
		t.Fatalf("want ErrNotFound after delete, got %v", err)
	}
}

func TestMissionService_Delete_Missing_ReturnsNotFound(t *testing.T) {
	ctx := context.Background()
	svc, _ := newSvc(t)

	if err := svc.DeleteMission(ctx, uuid.New()); !errors.Is(err, errs.ErrNotFound) {
		t.Fatalf("want ErrNotFound for missing mission, got %v", err)
	}
}

// A still-attached recurring instance must be refused: hard-deleting it is
// futile (the materializer would recreate it), so the service returns
// ErrInvalidInput and the row survives.
func TestMissionService_Delete_AttachedRecurring_Refused(t *testing.T) {
	ctx := context.Background()
	svc, mr := newSvc(t)

	tmpl := &models.GroundOpsTemplate{Title: "Laundry", Category: "STANDING", Priority: domain.PriorityMedium}
	tmpl.Recurrence = recurrence.Rule{Freq: recurrence.FreqDaily, Interval: 1, StartDate: "2026-06-01"}
	tmpl.Active = true
	if err := svc.CreateTemplate(ctx, tmpl); err != nil {
		t.Fatalf("create template: %v", err)
	}
	got, _ := mr.List(ctx, logistics.MissionQuery{From: "2026-06-02", To: "2026-06-02"})
	if len(got) != 1 {
		t.Fatalf("want 1 materialized mission on 2026-06-02, got %d", len(got))
	}
	inst := got[0]

	err := svc.DeleteMission(ctx, inst.UUID)
	if !errors.Is(err, errs.ErrInvalidInput) {
		t.Fatalf("want ErrInvalidInput for attached recurring instance, got %v", err)
	}
	if !strings.Contains(err.Error(), "skip") {
		t.Errorf("refusal must carry an actionable message mentioning skip, got %q", err.Error())
	}
	if _, err := svc.GetMission(ctx, inst.UUID); err != nil {
		t.Fatalf("attached recurring instance must survive the refused delete, got %v", err)
	}
}

// A one-time mission that is prep-linked to a parent (milestone/document/
// assessment) is refused: its parent still references it in LinkedTaskIDs and
// there is no safe cross-module unlink here. It becomes deletable once its
// parent is deleted (which unlinks it).
func TestMissionService_Delete_PrepLinked_Refused(t *testing.T) {
	ctx := context.Background()
	svc, mr := newSvc(t)

	parent := uuid.New()
	m := &models.GroundOpsMission{Title: "Find housing", Category: "ADMIN", Priority: domain.PriorityLow}
	m.Date = "2026-06-15"
	m.LinkedMilestoneID = &parent
	if err := mr.InsertOneTime(ctx, m); err != nil { // TemplateID stays nil; LinkedMilestoneID kept
		t.Fatalf("insert prep mission: %v", err)
	}
	err := svc.DeleteMission(ctx, m.UUID)
	if !errors.Is(err, errs.ErrInvalidInput) {
		t.Fatalf("want ErrInvalidInput for prep-linked mission, got %v", err)
	}
	if _, gerr := svc.GetMission(ctx, m.UUID); gerr != nil {
		t.Fatalf("prep-linked mission must survive the refused delete, got %v", gerr)
	}
}

// Once detached (e.g. the operator edited it), a former recurring instance is
// deletable — it will no longer be recreated by the materializer.
func TestMissionService_Delete_Detached_Removes(t *testing.T) {
	ctx := context.Background()
	svc, mr := newSvc(t)

	tmpl := &models.GroundOpsTemplate{Title: "Gym", Category: "CAMPUS", Priority: domain.PriorityMedium}
	tmpl.Recurrence = recurrence.Rule{Freq: recurrence.FreqDaily, Interval: 1, StartDate: "2026-06-01"}
	tmpl.Active = true
	if err := svc.CreateTemplate(ctx, tmpl); err != nil {
		t.Fatalf("create template: %v", err)
	}
	got, _ := mr.List(ctx, logistics.MissionQuery{From: "2026-06-03", To: "2026-06-03"})
	if len(got) != 1 {
		t.Fatalf("want 1 materialized mission on 2026-06-03, got %d", len(got))
	}
	id := got[0].UUID
	newNotes := "went solo"
	if _, err := svc.PatchMission(ctx, id, logistics.PatchMissionReq{Notes: &newNotes}); err != nil {
		t.Fatalf("detach via patch: %v", err)
	}
	if err := svc.DeleteMission(ctx, id); err != nil {
		t.Fatalf("delete detached: %v", err)
	}
	if _, err := svc.GetMission(ctx, id); !errors.Is(err, errs.ErrNotFound) {
		t.Fatalf("want ErrNotFound after deleting detached mission, got %v", err)
	}
	// A subsequent materialize must not resurrect the deleted instance — the
	// whole justification for allowing detached deletion.
	if err := svc.MaterializeAll(ctx, "2026-06-01"); err != nil {
		t.Fatalf("re-materialize: %v", err)
	}
	if _, err := svc.GetMission(ctx, id); !errors.Is(err, errs.ErrNotFound) {
		t.Fatalf("deleted detached mission must not reappear after materialize, got %v", err)
	}
}
