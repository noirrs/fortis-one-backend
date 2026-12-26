package macros

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/noirrs/fortis-one-backend/internal/core/llm"
	"github.com/noirrs/fortis-one-backend/internal/modules/macros/models"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
)

type fakeGen struct {
	out []byte
	err error
}

func (f fakeGen) GenerateJSON(context.Context, string, string) ([]byte, error) {
	return f.out, f.err
}

type fakeToday struct{ inst *models.MacroInstance }

func (f fakeToday) GetTodayInstance(context.Context) (*models.MacroInstance, error) {
	return f.inst, nil
}

func svc(out string, inst *models.MacroInstance) *ParseService {
	return NewParseService(fakeGen{out: []byte(out)}, fakeToday{inst: inst}, nil)
}

func TestParse_AddVsSet_AndCoercion(t *testing.T) {
	inst := &models.MacroInstance{CurrentCalories: 1500, CurrentWeightKg: 80}
	out := `{"ops":{
		"calories":{"op":"add","value":330},
		"sleepHours":{"op":"set","value":7},
		"weightKg":{"op":"add","value":78.4},
		"bedTime":{"op":"set","value":"23:30"}
	},"confidence":0.8}`
	res, err := svc(out, inst).Parse(context.Background(), "food and sleep")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if op := res.Ops["calories"]; op.Op != "add" || op.Value.(int) != 330 {
		t.Errorf("calories op wrong: %+v", op)
	}
	if op := res.Ops["sleepHours"]; op.Op != "set" || op.Value.(float64) != 7 {
		t.Errorf("sleep op wrong: %+v", op)
	}
	// weightKg must be coerced add->set (adding weights is nonsense).
	if op := res.Ops["weightKg"]; op.Op != "set" {
		t.Errorf("weightKg add not coerced to set: %+v", op)
	}
	if op := res.Ops["bedTime"]; op.Op != "set" || op.Value.(string) != "23:30" {
		t.Errorf("bedTime op wrong: %+v", op)
	}
}

func TestParse_ResolvedOutOfRange_Is422(t *testing.T) {
	inst := &models.MacroInstance{CurrentWaterMl: 19800}
	out := `{"ops":{"waterMl":{"op":"add","value":500}}}` // 20300 > 20000
	_, err := svc(out, inst).Parse(context.Background(), "water")
	if !errors.Is(err, errs.ErrInvalidInput) {
		t.Fatalf("want ErrInvalidInput for out-of-range resolve, got %v", err)
	}
}

func TestParse_SupplementsAllowlistedToInstance(t *testing.T) {
	inst := &models.MacroInstance{Supplements: []models.SupplementLog{{Name: "Creatine", Timing: "morning"}}}
	out := `{"ops":{},"supplements":[{"name":" creatine ","taken":true},{"name":"Magnesium","taken":true}]}`
	res, err := svc(out, inst).Parse(context.Background(), "took creatine and magnesium")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(res.Supplements) != 1 || res.Supplements[0].Name != "Creatine" || !res.Supplements[0].Taken {
		t.Fatalf("supplement allowlisting wrong: %+v", res.Supplements)
	}
	if !strings.Contains(strings.ToLower(res.Note), "magnesium") {
		t.Errorf("dropped supplement not explained in note: %q", res.Note)
	}
}

func TestParse_IgnoresUnknownFieldsAndBadOps(t *testing.T) {
	inst := &models.MacroInstance{}
	out := `{"ops":{
		"calories":{"op":"increment","value":10},
		"madeUpField":{"op":"add","value":5},
		"protein":{"op":"add","value":20}
	}}`
	res, err := svc(out, inst).Parse(context.Background(), "x")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if _, ok := res.Ops["calories"]; ok {
		t.Error("bad op value should be dropped")
	}
	if _, ok := res.Ops["madeUpField"]; ok {
		t.Error("unknown field should be dropped")
	}
	if _, ok := res.Ops["protein"]; !ok {
		t.Error("valid op dropped")
	}
}

func TestParse_InputValidation(t *testing.T) {
	inst := &models.MacroInstance{}
	s := svc(`{"ops":{}}`, inst)
	if _, err := s.Parse(context.Background(), "   "); !errors.Is(err, errs.ErrInvalidInput) {
		t.Errorf("empty text should be ErrInvalidInput, got %v", err)
	}
	if _, err := s.Parse(context.Background(), strings.Repeat("a", MaxParseTextLen+1)); !errors.Is(err, errs.ErrInvalidInput) {
		t.Errorf("oversized text should be ErrInvalidInput, got %v", err)
	}
}

func TestParse_UpstreamErrorPassesThrough(t *testing.T) {
	s := NewParseService(fakeGen{err: llm.ErrUnavailable}, fakeToday{inst: &models.MacroInstance{}}, nil)
	if _, err := s.Parse(context.Background(), "food"); !errors.Is(err, llm.ErrUnavailable) {
		t.Fatalf("want ErrUnavailable passthrough, got %v", err)
	}
}

func TestParse_UnparseableModelOutput_Is422(t *testing.T) {
	s := svc(`not json at all`, &models.MacroInstance{})
	if _, err := s.Parse(context.Background(), "food"); !errors.Is(err, errs.ErrInvalidInput) {
		t.Fatalf("want ErrInvalidInput for non-JSON, got %v", err)
	}
}
