package models

import (
	"errors"
	"testing"

	"github.com/google/uuid"

	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
)

func mustID() uuid.UUID { return uuid.New() }

func validProgram() *TrainingProgram {
	sid := mustID()
	p := &TrainingProgram{Name: "Pre-season"}
	p.Sessions = []SessionDef{{SessionID: sid, Type: "track", Title: "Accel", Time: "AM", Intensity: "HIGH",
		Blocks: []Block{{Name: "Main", Items: []Item{{Name: "Sprint 30m", Sets: "6×30m"}}}}}}
	p.Week = []DayPlan{{Day: "MON", Load: "HIGH", SessionIDs: []uuid.UUID{sid}}}
	return p
}

func TestProgram_Validate_OK_AndNormalizesType(t *testing.T) {
	p := validProgram()
	if err := p.Validate(); err != nil {
		t.Fatalf("valid program rejected: %v", err)
	}
	if p.Sessions[0].Type != "TRACK" {
		t.Errorf("Type not uppercased: %q", p.Sessions[0].Type)
	}
}

func TestProgram_Validate_RejectsUnknownSessionRef(t *testing.T) {
	p := validProgram()
	p.Week[0].SessionIDs = []uuid.UUID{mustID()} // not in Sessions
	if err := p.Validate(); !errors.Is(err, errs.ErrInvalidInput) {
		t.Fatalf("want ErrInvalidInput for dangling session ref, got %v", err)
	}
}

func TestProgram_Validate_RejectsBadLoad(t *testing.T) {
	p := validProgram()
	p.Week[0].Load = "EXTREME"
	if err := p.Validate(); !errors.Is(err, errs.ErrInvalidInput) {
		t.Fatalf("want ErrInvalidInput for bad load, got %v", err)
	}
}

func TestProgram_EnsureIDs_MintsStableIDs(t *testing.T) {
	p := &TrainingProgram{Name: "X", Sessions: []SessionDef{{Type: "GYM", Title: "A", Time: "AM", Intensity: "MED",
		Blocks: []Block{{Name: "Main", Items: []Item{{Name: "Squat"}}}}}}}
	p.EnsureIDs()
	if p.Sessions[0].SessionID == uuid.Nil || p.Sessions[0].Blocks[0].BlockID == uuid.Nil ||
		p.Sessions[0].Blocks[0].Items[0].ItemID == uuid.Nil {
		t.Fatal("EnsureIDs must mint session/block/item ids")
	}
}
