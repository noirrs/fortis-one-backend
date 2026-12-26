//go:build integration

package scheduling_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/bson"

	"github.com/noirrs/fortis-one-backend/internal/shared/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/scheduling"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
	"github.com/noirrs/fortis-one-backend/internal/testutil"
)

// testMission mirrors a real GroundOpsMission: BaseModel + embedded Occurrence
// (which now carries templateId) + domain fields.
type testMission struct {
	models.BaseModel      `bson:",inline"`
	scheduling.Occurrence `bson:",inline"`
	Title                 string `bson:"title"`
}

func newMission(tid uuid.UUID, date string, status domain.Status, detached bool) *testMission {
	m := &testMission{Title: "t"}
	m.BeforeCreate()
	m.TemplateID = &tid
	m.Date = date
	m.Status = status
	m.Detached = detached
	return m
}

func TestOccurrenceRepo_UpsertIsIdempotent(t *testing.T) {
	db := testutil.StartMongo(t, "sched_test")
	repo := scheduling.NewOccurrenceRepo[*testMission](db, "missions_idem", nil)
	ctx := context.Background()
	tid := uuid.New()
	key := scheduling.OccurrenceKey{TemplateID: tid, Date: "2026-03-01"}

	if err := repo.UpsertOccurrence(ctx, key, newMission(tid, "2026-03-01", domain.StatusPending, false)); err != nil {
		t.Fatalf("first upsert: %v", err)
	}
	if err := repo.UpsertOccurrence(ctx, key, newMission(tid, "2026-03-01", domain.StatusPending, false)); err != nil {
		t.Fatalf("second upsert: %v", err)
	}

	count, err := db.Collection("missions_idem").CountDocuments(ctx, bson.M{"templateId": tid, "date": "2026-03-01"})
	if err != nil {
		t.Fatalf("count: %v", err)
	}
	if count != 1 {
		t.Errorf("upsert must be idempotent: got %d docs, want 1", count)
	}
}

func TestOccurrenceRepo_ProtectedFilter_FourQuadrant(t *testing.T) {
	db := testutil.StartMongo(t, "sched_test")
	repo := scheduling.NewOccurrenceRepo[*testMission](db, "missions_quad", nil)
	ctx := context.Background()
	tid := uuid.New()
	today := "2026-03-10"

	// four quadrants
	seed := []*testMission{
		newMission(tid, "2026-03-01", domain.StatusPending, false), // past/pending      -> KEEP
		newMission(tid, "2026-03-20", domain.StatusPending, false), // future/pending    -> AFFECTED
		newMission(tid, "2026-03-21", domain.StatusPending, true),  // future/detached   -> KEEP
		newMission(tid, "2026-03-22", domain.StatusDone, false),    // future/done       -> KEEP
	}
	for i, m := range seed {
		if err := repo.UpsertOccurrence(ctx, scheduling.OccurrenceKey{TemplateID: tid, Date: m.Date}, m); err != nil {
			t.Fatalf("seed %d: %v", i, err)
		}
	}

	// UpdateFutureUnprotected should touch ONLY future/pending.
	if err := repo.UpdateFutureUnprotected(ctx, tid, today, scheduling.Patch{"title": "changed"}); err != nil {
		t.Fatalf("update: %v", err)
	}
	changed, _ := db.Collection("missions_quad").CountDocuments(ctx, bson.M{"title": "changed"})
	if changed != 1 {
		t.Errorf("update touched %d docs, want exactly 1 (future/pending)", changed)
	}

	// DeleteFutureUnprotected should delete ONLY future/pending, leaving 3.
	if err := repo.DeleteFutureUnprotected(ctx, tid, today); err != nil {
		t.Fatalf("delete: %v", err)
	}
	remaining, _ := db.Collection("missions_quad").CountDocuments(ctx, bson.M{})
	if remaining != 3 {
		t.Errorf("after delete: %d docs remain, want 3 (past/pending, future/detached, future/done)", remaining)
	}
}

// TestOccurrenceRepo_CascadeIsTemplateScoped proves the cascade only touches the
// named template's occurrences — a second template's occurrence in the same
// collection is left untouched by both the update and delete cascades. This is
// the base-level guarantee that replaces per-domain workarounds.
func TestOccurrenceRepo_CascadeIsTemplateScoped(t *testing.T) {
	db := testutil.StartMongo(t, "sched_test")
	repo := scheduling.NewOccurrenceRepo[*testMission](db, "missions_scope", nil)
	ctx := context.Background()
	tidA := uuid.New()
	tidB := uuid.New()
	today := "2026-03-10"

	// One future/pending occurrence for each template, same date.
	for _, tid := range []uuid.UUID{tidA, tidB} {
		m := newMission(tid, "2026-03-20", domain.StatusPending, false)
		if err := repo.UpsertOccurrence(ctx, scheduling.OccurrenceKey{TemplateID: tid, Date: "2026-03-20"}, m); err != nil {
			t.Fatalf("seed %v: %v", tid, err)
		}
	}

	// Update cascade for template A only.
	if err := repo.UpdateFutureUnprotected(ctx, tidA, today, scheduling.Patch{"title": "changed"}); err != nil {
		t.Fatalf("update: %v", err)
	}
	if n, _ := db.Collection("missions_scope").CountDocuments(ctx, bson.M{"templateId": tidA, "title": "changed"}); n != 1 {
		t.Errorf("template A update: got %d changed, want 1", n)
	}
	if n, _ := db.Collection("missions_scope").CountDocuments(ctx, bson.M{"templateId": tidB, "title": "changed"}); n != 0 {
		t.Errorf("template B must be untouched by A's update: got %d changed, want 0", n)
	}

	// Delete cascade for template A only; B's occurrence must survive.
	if err := repo.DeleteFutureUnprotected(ctx, tidA, today); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if n, _ := db.Collection("missions_scope").CountDocuments(ctx, bson.M{"templateId": tidA}); n != 0 {
		t.Errorf("template A occurrences: got %d, want 0 after delete", n)
	}
	if n, _ := db.Collection("missions_scope").CountDocuments(ctx, bson.M{"templateId": tidB}); n != 1 {
		t.Errorf("template B occurrence must survive A's delete: got %d, want 1", n)
	}
}

// oneTimeMission mirrors a real GroundOpsMission with no template: it relies on
// the embedded Occurrence.TemplateID staying nil, so the field is omitted from
// the document. It exercises the PARTIAL unique index — many one-offs may share
// a date because the (templateId, date) unique index only covers docs that have
// a templateId.
type oneTimeMission struct {
	models.BaseModel      `bson:",inline"`
	scheduling.Occurrence `bson:",inline"`
	Title                 string `bson:"title"`
}

func TestOccurrenceRepo_OneTimeMissionsShareDate(t *testing.T) {
	db := testutil.StartMongo(t, "sched_test")
	// Constructing the repo creates the (partial) unique index.
	_ = scheduling.NewOccurrenceRepo[*oneTimeMission](db, "missions_onetime", nil)
	ctx := context.Background()
	coll := db.Collection("missions_onetime")

	mk := func() *oneTimeMission {
		m := &oneTimeMission{Title: "errand"}
		m.BeforeCreate()
		m.Date = "2026-04-01"
		m.Status = domain.StatusPending
		return m // TemplateID nil -> field omitted
	}
	if _, err := coll.InsertOne(ctx, mk()); err != nil {
		t.Fatalf("first one-time insert: %v", err)
	}
	if _, err := coll.InsertOne(ctx, mk()); err != nil {
		t.Fatalf("second one-time insert on same date must be allowed (partial unique index): %v", err)
	}
	n, _ := coll.CountDocuments(ctx, bson.M{"date": "2026-04-01"})
	if n != 2 {
		t.Errorf("want 2 one-time missions on the same date, got %d", n)
	}
}

func TestOccurrenceRepo_ShiftLinkedOpenOccurrences(t *testing.T) {
	db := testutil.StartMongo(t, "sched_test")
	repo := scheduling.NewOccurrenceRepo[*testMission](db, "missions_shift", nil)
	ctx := context.Background()
	milestone := uuid.New()
	other := uuid.New()

	seed := func(m *testMission, linked *uuid.UUID) {
		m.LinkedMilestoneID = linked
		if err := repo.UpsertOccurrence(ctx, scheduling.OccurrenceKey{TemplateID: m.UUID, Date: m.Date}, m); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	// linked+open -> MOVE; linked+done -> KEEP; linked+detached -> KEEP; other milestone -> KEEP
	openM := newMission(uuid.New(), "2026-05-10", domain.StatusPending, false)
	doneM := newMission(uuid.New(), "2026-05-11", domain.StatusDone, false)
	detM := newMission(uuid.New(), "2026-05-12", domain.StatusPending, true)
	otherM := newMission(uuid.New(), "2026-05-13", domain.StatusPending, false)
	seed(openM, &milestone)
	seed(doneM, &milestone)
	seed(detM, &milestone)
	seed(otherM, &other)

	moved, err := repo.ShiftLinkedOpenOccurrences(ctx, milestone, 14)
	if err != nil {
		t.Fatalf("shift: %v", err)
	}
	if moved != 1 {
		t.Errorf("moved = %d, want 1 (only the linked+open one)", moved)
	}
	dateOf := func(id uuid.UUID) string {
		var m testMission
		_ = db.Collection("missions_shift").FindOne(ctx, bson.M{"uuid": id}).Decode(&m)
		return m.Date
	}
	if got := dateOf(openM.UUID); got != "2026-05-24" { // 05-10 + 14d
		t.Errorf("open moved to %q, want 2026-05-24", got)
	}
	if got := dateOf(doneM.UUID); got != "2026-05-11" {
		t.Errorf("done must not move: %q", got)
	}
	if got := dateOf(detM.UUID); got != "2026-05-12" {
		t.Errorf("detached must not move: %q", got)
	}
	if got := dateOf(otherM.UUID); got != "2026-05-13" {
		t.Errorf("other milestone must not move: %q", got)
	}

	// zero delta is a no-op
	if n, err := repo.ShiftLinkedOpenOccurrences(ctx, milestone, 0); err != nil || n != 0 {
		t.Errorf("zero-delta: n=%d err=%v, want 0,nil", n, err)
	}
}
