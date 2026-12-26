//go:build integration

package athletic_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/modules/athletic"
	"github.com/noirrs/fortis-one-backend/internal/modules/athletic/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
	"github.com/noirrs/fortis-one-backend/internal/testutil"
)

func newTrainingSvc(t *testing.T, db string) *athletic.TrainingService {
	t.Helper()
	d := testutil.StartMongo(t, db)
	svc := athletic.NewTrainingService(athletic.NewProgramRepository(d, nil), athletic.NewInstanceRepository(d, nil), time.UTC, nil)
	svc.SetNow(func() time.Time { return time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC) }) // Monday
	return svc
}

func monProgram(name string) *models.TrainingProgram {
	sid := uuid.New()
	p := &models.TrainingProgram{Name: name}
	p.Active = true
	p.Sessions = []models.SessionDef{{SessionID: sid, Type: "GYM", Title: "A", Time: "AM", Intensity: "HIGH"}}
	p.Week = []models.DayPlan{{Day: "MON", Load: "HIGH", SessionIDs: []uuid.UUID{sid}}}
	return p
}

func TestTrainingService_CreateActive_Materializes(t *testing.T) {
	ctx := context.Background()
	svc := newTrainingSvc(t, "ath_svc_create")
	p := monProgram("A")
	if err := svc.CreateProgram(ctx, p); err != nil {
		t.Fatalf("create: %v", err)
	}
	got, err := svc.ListInstances(ctx, athletic.InstanceQuery{ProgramID: &p.UUID})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	// Mondays in [2026-06-01 .. 2026-07-01]: 06-01,06-08,06-15,06-22,06-29 = 5
	if len(got) != 5 {
		t.Fatalf("want 5 materialized Monday instances, got %d", len(got))
	}
}

func TestTrainingService_SwitchProgram_DeletesOldFutureKeepsDone(t *testing.T) {
	ctx := context.Background()
	svc := newTrainingSvc(t, "ath_svc_switch")
	a := monProgram("A")
	if err := svc.CreateProgram(ctx, a); err != nil {
		t.Fatalf("create A: %v", err)
	}
	// mark the today (2026-06-01) instance done
	aInst, _ := svc.ListInstances(ctx, athletic.InstanceQuery{ProgramID: &a.UUID})
	var todayID uuid.UUID
	for _, m := range aInst {
		if m.Date == "2026-06-01" {
			todayID = m.UUID
		}
	}
	if todayID == uuid.Nil {
		t.Fatal("no 2026-06-01 instance for A")
	}
	if _, err := svc.SetInstanceStatus(ctx, todayID, domain.StatusDone); err != nil {
		t.Fatalf("set done: %v", err)
	}

	b := monProgram("B")
	if err := svc.CreateProgram(ctx, b); err != nil {
		t.Fatalf("create B: %v", err)
	}

	// A: only the done 2026-06-01 instance survives; future ones gone.
	aAfter, _ := svc.ListInstances(ctx, athletic.InstanceQuery{ProgramID: &a.UUID})
	if len(aAfter) != 1 || aAfter[0].Date != "2026-06-01" || aAfter[0].Status != domain.StatusDone {
		t.Fatalf("A should keep only its done 06-01 instance, got %+v", aAfter)
	}
	// B: active, has future instances.
	bAfter, _ := svc.ListInstances(ctx, athletic.InstanceQuery{ProgramID: &b.UUID})
	if len(bAfter) < 2 {
		t.Fatalf("B should have materialized instances, got %d", len(bAfter))
	}
	// A inactive, B active.
	aProg, _ := svc.GetProgram(ctx, a.UUID)
	bProg, _ := svc.GetProgram(ctx, b.UUID)
	if aProg.Active {
		t.Error("A should be deactivated after switching to B")
	}
	if !bProg.Active {
		t.Error("B should be active")
	}
}

func TestTrainingService_EditActive_RegeneratesFutureKeepsDone(t *testing.T) {
	ctx := context.Background()
	svc := newTrainingSvc(t, "ath_svc_edit")
	p := monProgram("A")
	if err := svc.CreateProgram(ctx, p); err != nil {
		t.Fatalf("create: %v", err)
	}
	// mark today's (2026-06-01) instance done so we can assert it survives the edit
	insts, _ := svc.ListInstances(ctx, athletic.InstanceQuery{ProgramID: &p.UUID})
	var todayID uuid.UUID
	for _, m := range insts {
		if m.Date == "2026-06-01" {
			todayID = m.UUID
		}
	}
	if todayID == uuid.Nil {
		t.Fatal("no 2026-06-01 instance to mark done")
	}
	if _, err := svc.SetInstanceStatus(ctx, todayID, domain.StatusDone); err != nil {
		t.Fatalf("set done: %v", err)
	}

	// PATCH: add a second (TUE) session, keep the program active.
	sid2 := uuid.New()
	newSessions := append([]models.SessionDef{}, p.Sessions...)
	newSessions = append(newSessions, models.SessionDef{SessionID: sid2, Type: "TRACK", Title: "B", Time: "PM", Intensity: "MED"})
	newWeek := []models.DayPlan{
		{Day: "MON", Load: "HIGH", SessionIDs: []uuid.UUID{p.Sessions[0].SessionID}},
		{Day: "TUE", Load: "LOW", SessionIDs: []uuid.UUID{sid2}},
	}
	active := true
	if _, err := svc.UpdateProgram(ctx, p.UUID, athletic.UpdateProgramReq{Sessions: &newSessions, Week: &newWeek, Active: &active}); err != nil {
		t.Fatalf("update: %v", err)
	}

	after, _ := svc.ListInstances(ctx, athletic.InstanceQuery{ProgramID: &p.UUID})
	// must have regenerated the future (MON + TUE occurrences), not just the 1 done row
	if len(after) <= 1 {
		t.Fatalf("active edit must regenerate future instances, got %d", len(after))
	}
	// the done 2026-06-01 instance must be preserved
	var keptDone bool
	var hasTue bool
	for _, m := range after {
		if m.UUID == todayID && m.Status == domain.StatusDone {
			keptDone = true
		}
		if m.SessionID == sid2 {
			hasTue = true
		}
	}
	if !keptDone {
		t.Error("done 2026-06-01 instance must survive the active edit")
	}
	if !hasTue {
		t.Error("newly-added TUE session must be materialized after the edit")
	}
}

func TestTrainingService_Pool_AddAndDelete(t *testing.T) {
	ctx := context.Background()
	svc := newTrainingSvc(t, "ath_svc_pool")
	p := monProgram("A")
	if err := svc.CreateProgram(ctx, p); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := svc.AddPoolCategory(ctx, p.UUID, "lifts", []string{"Squat"}); err != nil {
		t.Fatalf("add category: %v", err)
	}
	if err := svc.AddPoolExercise(ctx, p.UUID, "LIFTS", "Deadlift"); err != nil {
		t.Fatalf("add exercise: %v", err)
	}
	got, _ := svc.GetProgram(ctx, p.UUID)
	if len(got.ExercisePool) != 1 || got.ExercisePool[0].Category != "LIFTS" || len(got.ExercisePool[0].Exercises) != 2 {
		t.Fatalf("pool not updated: %+v", got.ExercisePool)
	}
	if err := svc.DeletePoolCategory(ctx, p.UUID, "lifts"); err != nil {
		t.Fatalf("delete category: %v", err)
	}
	got2, _ := svc.GetProgram(ctx, p.UUID)
	if len(got2.ExercisePool) != 0 {
		t.Fatalf("category should be deleted, got %+v", got2.ExercisePool)
	}
}

func TestTrainingService_LogInstance(t *testing.T) {
	ctx := context.Background()
	svc := newTrainingSvc(t, "ath_svc_log")
	p := monProgram("A")
	if err := svc.CreateProgram(ctx, p); err != nil {
		t.Fatalf("create: %v", err)
	}
	insts, _ := svc.ListInstances(ctx, athletic.InstanceQuery{ProgramID: &p.UUID})
	dur, rpe := 60, 7
	got, err := svc.LogInstance(ctx, insts[0].UUID, &dur, &rpe, "ok")
	if err != nil {
		t.Fatalf("log: %v", err)
	}
	if got.Status != domain.StatusDone || got.RPE == nil || *got.RPE != 7 {
		t.Fatalf("log not applied: %+v", got)
	}
}
