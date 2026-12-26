package macros

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/noirrs/fortis-one-backend/internal/core/llm"
	"github.com/noirrs/fortis-one-backend/internal/modules/macros/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/logging"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	types "github.com/noirrs/fortis-one-backend/internal/shared/types/logging"
)

// MaxParseTextLen caps the natural-language input. Every character is prompt
// tokens and the caller is authenticated, so rate limiting alone isn't the cost
// control — a hard length cap is. 500 is far beyond any real utterance.
const MaxParseTextLen = 500

const maxNoteLen = 500

// TodayReader is the narrow slice of MacroService the parser needs: the
// authoritative current instance to disambiguate increment vs. correction.
type TodayReader interface {
	GetTodayInstance(ctx context.Context) (*models.MacroInstance, error)
}

var _ TodayReader = (*MacroService)(nil)

// Item is the display-only food breakdown.
type Item struct {
	Label    string  `json:"label"`
	Qty      string  `json:"qty"`
	Calories float64 `json:"calories"`
	Protein  float64 `json:"protein"`
	Carbs    float64 `json:"carbs"`
	Fat      float64 `json:"fat"`
}

// Op is one field operation: op is "add" or "set", value is a number for macro
// fields and an "HH:MM" string for bedTime/wakeTime.
type Op struct {
	Op    string `json:"op"`
	Value any    `json:"value"`
}

// SuppToggle flips a known supplement by name.
type SuppToggle struct {
	Name  string `json:"name"`
	Taken bool   `json:"taken"`
}

// ParseResult is the endpoint's response. ops is load-bearing (applied client
// side against fresh values); items/confidence/note are advisory.
type ParseResult struct {
	Items       []Item        `json:"items"`
	Ops         map[string]Op `json:"ops"`
	Supplements []SuppToggle  `json:"supplements"`
	Confidence  float64       `json:"confidence"`
	Note        string        `json:"note"`
}

// ParseService turns free text into a validated ParseResult via an LLM, never
// writing anything.
type ParseService struct {
	gen    llm.JSONGenerator
	today  TodayReader
	logger *logging.Logger
}

func NewParseService(gen llm.JSONGenerator, today TodayReader, logger *logging.Logger) *ParseService {
	return &ParseService{gen: gen, today: today, logger: logger}
}

type fieldKind int

const (
	kindInt fieldKind = iota
	kindFloat
	kindTime
)

type fieldSpec struct {
	kind     fieldKind
	allowAdd bool
	max      float64
	current  func(*models.MacroInstance) float64
}

// opFields is the closed set of targetable instance fields, 1:1 with the
// frontend's hard-coded keys. add is allowed only where it is physically
// sensible (never for a weight or a clock time).
var opFields = map[string]fieldSpec{
	"calories":   {kindInt, true, 15000, func(m *models.MacroInstance) float64 { return float64(m.CurrentCalories) }},
	"protein":    {kindInt, true, 2000, func(m *models.MacroInstance) float64 { return float64(m.CurrentProtein) }},
	"carbs":      {kindInt, true, 2000, func(m *models.MacroInstance) float64 { return float64(m.CurrentCarbs) }},
	"fat":        {kindInt, true, 2000, func(m *models.MacroInstance) float64 { return float64(m.CurrentFat) }},
	"waterMl":    {kindInt, true, 20000, func(m *models.MacroInstance) float64 { return float64(m.CurrentWaterMl) }},
	"sleepHours": {kindFloat, true, 24, func(m *models.MacroInstance) float64 { return m.CurrentSleepHours }},
	"weightKg":   {kindFloat, false, 1000, func(m *models.MacroInstance) float64 { return m.CurrentWeightKg }},
	"bedTime":    {kindTime, false, 0, nil},
	"wakeTime":   {kindTime, false, 0, nil},
}

// llmResponse mirrors ParseResult but with untyped op values, as the model emits.
type llmResponse struct {
	Items []Item `json:"items"`
	Ops   map[string]struct {
		Op    string          `json:"op"`
		Value json.RawMessage `json:"value"`
	} `json:"ops"`
	Supplements []SuppToggle `json:"supplements"`
	Confidence  float64      `json:"confidence"`
	Note        string       `json:"note"`
}

// Parse validates input, reads today's instance, asks the model, then sanitises
// and bounds-checks the result. Errors are ErrInvalidInput (bad input / parse /
// out-of-range → 422 at the handler) or llm.ErrUnavailable/ErrBadKey (→ 503).
func (s *ParseService) Parse(ctx context.Context, text string) (*ParseResult, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil, fmt.Errorf("empty text: %w", errs.ErrInvalidInput)
	}
	if utf8.RuneCountInString(text) > MaxParseTextLen {
		return nil, fmt.Errorf("text exceeds %d chars: %w", MaxParseTextLen, errs.ErrInvalidInput)
	}

	inst, err := s.today.GetTodayInstance(ctx)
	if err != nil {
		return nil, err
	}

	raw, err := s.gen.GenerateJSON(ctx, s.systemPrompt(inst), text)
	if err != nil {
		return nil, err // llm.ErrUnavailable / ErrBadKey pass through
	}

	var resp llmResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		s.log(map[string]any{"parseError": err.Error()})
		return nil, fmt.Errorf("model output not valid JSON: %w", errs.ErrInvalidInput)
	}

	return s.sanitise(resp, inst)
}

func (s *ParseService) sanitise(resp llmResponse, inst *models.MacroInstance) (*ParseResult, error) {
	out := &ParseResult{
		Items:      resp.Items,
		Ops:        map[string]Op{},
		Confidence: clampConfidence(resp.Confidence),
		Note:       resp.Note,
	}

	for key, raw := range resp.Ops {
		spec, ok := opFields[key]
		if !ok {
			continue // unknown field — ignore
		}
		op := strings.ToLower(strings.TrimSpace(raw.Op))
		if op != "add" && op != "set" {
			continue
		}
		if op == "add" && !spec.allowAdd {
			op = "set" // adding a weight or a clock time is nonsense; coerce
		}

		if spec.kind == kindTime {
			var hhmm string
			if json.Unmarshal(raw.Value, &hhmm) != nil || !validTime(hhmm) {
				continue
			}
			out.Ops[key] = Op{Op: "set", Value: hhmm}
			continue
		}

		var v float64
		if json.Unmarshal(raw.Value, &v) != nil {
			continue
		}
		resolved := v
		if op == "add" {
			resolved += spec.current(inst)
		}
		if resolved < 0 || resolved > spec.max {
			return nil, fmt.Errorf("%s resolves out of range (%.2f): %w", key, resolved, errs.ErrInvalidInput)
		}
		if spec.kind == kindInt {
			out.Ops[key] = Op{Op: op, Value: int(v + 0.5)}
		} else {
			out.Ops[key] = Op{Op: op, Value: v}
		}
	}

	out.Supplements, out.Note = s.resolveSupplements(resp.Supplements, inst, out.Note)
	if utf8.RuneCountInString(out.Note) > maxNoteLen {
		out.Note = string([]rune(out.Note)[:maxNoteLen])
	}
	return out, nil
}

// resolveSupplements keeps only toggles whose name matches a supplement already
// on the instance (case/space-insensitive), mapping to the stored spelling.
// Unknown names are dropped and explained in the note — the parser cannot invent
// a supplement row.
func (s *ParseService) resolveSupplements(in []SuppToggle, inst *models.MacroInstance, note string) ([]SuppToggle, string) {
	known := make(map[string]string, len(inst.Supplements))
	for _, sup := range inst.Supplements {
		known[normalizeName(sup.Name)] = sup.Name
	}
	var out []SuppToggle
	var dropped []string
	for _, t := range in {
		if stored, ok := known[normalizeName(t.Name)]; ok {
			out = append(out, SuppToggle{Name: stored, Taken: t.Taken})
		} else {
			dropped = append(dropped, t.Name)
		}
	}
	if len(dropped) > 0 {
		msg := "ignored supplements not on today's list: " + strings.Join(dropped, ", ")
		if strings.TrimSpace(note) == "" {
			note = msg
		} else {
			note = note + "; " + msg
		}
	}
	return out, note
}

func (s *ParseService) log(fields map[string]any) {
	if s.logger != nil {
		s.logger.Log(types.Info, types.MsgMacroParseFailed, fields)
	}
}

func normalizeName(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

func validTime(s string) bool { _, err := time.Parse("15:04", s); return err == nil }

func clampConfidence(c float64) float64 {
	if c < 0 {
		return 0
	}
	if c > 1 {
		return 1
	}
	return c
}
