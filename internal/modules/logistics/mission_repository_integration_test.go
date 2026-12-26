//go:build integration

package logistics_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/modules/logistics"
	"github.com/noirrs/fortis-one-backend/internal/modules/logistics/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/scheduling"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
	"github.com/noirrs/fortis-one-backend/internal/testutil"
)

func newMission(templateID *uuid.UUID, date string, status domain.Status) *models.GroundOpsMission {
	m := &models.GroundOpsMission{Title: "t", Category: "ERRAND", Priority: domain.PriorityLow}
	m.BeforeCreate()
	m.TemplateID = templateID // embedded Occurrence.TemplateID
	m.Date = date
	m.Status = status
	return m
}

func TestMissionRepo_OneTimeAndReads(t *testing.T) {
	db := testutil.StartMongo(t, "logi_test")
	repo := logistics.NewMissionRepository(db, nil)
	ctx := context.Background()

	one := newMission(nil, "2026-05-01", domain.StatusPending)
	if err := repo.InsertOneTime(ctx, one); err != nil {
		t.Fatalf("insert one-time: %v", err)
	}
	got, err := repo.GetByUUID(ctx, one.UUID)
	if err != nil || got == nil || got.TemplateID != nil {
		t.Fatalf("get one-time: err=%v got=%v", err, got)
	}

	// range + status filter
	_ = repo.InsertOneTime(ctx, newMission(nil, "2026-05-10", domain.StatusDone))
	pending, err := repo.List(ctx, logistics.MissionQuery{From: "2026-05-01", To: "2026-05-31", Status: domain.StatusPending})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(pending) != 1 || pending[0].UUID != one.UUID {
		t.Errorf("status filter wrong: got %d", len(pending))
	}

	// PatchContent detaches
	if err := repo.PatchContent(ctx, one.UUID, map[string]any{"title": "renamed"}); err != nil {
		t.Fatalf("patch: %v", err)
	}
	got, _ = repo.GetByUUID(ctx, one.UUID)
	if got.Title != "renamed" || !got.Detached {
		t.Errorf("PatchContent must set fields and detached=true: %+v", got)
	}

	// SetStatus sets completedAt when done
	now := time.Now().UTC()
	if err := repo.SetStatus(ctx, one.UUID, domain.StatusDone, &now); err != nil {
		t.Fatalf("set status: %v", err)
	}
	got, _ = repo.GetByUUID(ctx, one.UUID)
	if got.Status != domain.StatusDone || got.CompletedAt == nil {
		t.Errorf("SetStatus done must set CompletedAt: %+v", got)
	}

	// OccurrenceReader projection
	items, err := repo.Occurrences(ctx, "2026-05-01", "2026-05-31", scheduling.Filter{})
	if err != nil {
		t.Fatalf("occurrences: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("want 2 calendar items, got %d", len(items))
	}
	for _, it := range items {
		if it.Module != domain.ModuleLogistics || it.Kind != "mission" {
			t.Errorf("bad projection: %+v", it)
		}
	}
}

func TestMissionRepo_LinkFilterAndUnlink(t *testing.T) {
	db := testutil.StartMongo(t, "logi_test")
	repo := logistics.NewMissionRepository(db, nil)
	ctx := context.Background()
	milestone := uuid.New()

	linked := newMission(nil, "2026-06-01", domain.StatusPending)
	linked.LinkedMilestoneID = &milestone
	if err := repo.InsertOneTime(ctx, linked); err != nil {
		t.Fatalf("insert linked: %v", err)
	}
	free := newMission(nil, "2026-06-02", domain.StatusPending) // no link
	if err := repo.InsertOneTime(ctx, free); err != nil {
		t.Fatalf("insert free: %v", err)
	}

	got, err := repo.List(ctx, logistics.MissionQuery{LinkedMilestoneID: &milestone})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(got) != 1 || got[0].UUID != linked.UUID {
		t.Errorf("link filter: got %v", got)
	}

	if err := repo.UnlinkByMilestone(ctx, milestone); err != nil {
		t.Fatalf("unlink: %v", err)
	}
	after, _ := repo.List(ctx, logistics.MissionQuery{LinkedMilestoneID: &milestone})
	if len(after) != 0 {
		t.Errorf("after unlink, link filter should be empty: got %v", after)
	}
	// the mission itself survives, just unlinked
	still, _ := repo.GetByUUID(ctx, linked.UUID)
	if still == nil || still.LinkedMilestoneID != nil {
		t.Errorf("mission should survive unlinked: %v", still)
	}
}
