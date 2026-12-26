package models

import (
	"errors"
	"testing"

	"github.com/google/uuid"

	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
)

func TestCourse_Validate_Waitlisted(t *testing.T) {
	c := validCourse()
	c.Status = CourseWaitlisted
	if err := c.Validate(); err != nil {
		t.Fatalf("waitlisted should be a valid status: %v", err)
	}
}

func TestCourse_Validate_EnrichmentRejections(t *testing.T) {
	bad := map[string]func(*Course){
		"targetGrade >100":     func(c *Course) { g := 101.0; c.TargetGrade = &g },
		"targetGrade <0":       func(c *Course) { g := -1.0; c.TargetGrade = &g },
		"topic empty title":    func(c *Course) { c.Topics = []Topic{{Week: 1, Title: "", Confidence: 3}} },
		"topic confidence 0":   func(c *Course) { c.Topics = []Topic{{Week: 1, Title: "Intro", Confidence: 0}} },
		"topic confidence 6":   func(c *Course) { c.Topics = []Topic{{Week: 1, Title: "Intro", Confidence: 6}} },
		"intel empty text":     func(c *Course) { c.Intel = []IntelNote{{Text: ""}} },
		"tactic empty text":    func(c *Course) { c.Study = &StudyProtocol{Method: "spaced", Tactics: []Tactic{{Text: ""}}} },
		"study negative hours": func(c *Course) { c.Study = &StudyProtocol{WeeklyTargetH: -1} },
	}
	for name, mut := range bad {
		c := validCourse()
		mut(c)
		if err := c.Validate(); !errors.Is(err, errs.ErrInvalidInput) {
			t.Errorf("%s: want ErrInvalidInput, got %v", name, err)
		}
	}
}

func TestCourse_Validate_EnrichmentHappy(t *testing.T) {
	c := validCourse()
	g := 90.0
	c.TargetGrade = &g
	c.Topics = []Topic{{Week: 1, Title: "Intro", Confidence: 4}}
	c.Study = &StudyProtocol{Method: "spaced repetition", WeeklyTargetH: 6, Tactics: []Tactic{{Text: "Anki daily"}}}
	c.Intel = []IntelNote{{Text: "drops lowest PS"}}
	if err := c.Validate(); err != nil {
		t.Fatalf("valid enriched course rejected: %v", err)
	}
}

func TestCourse_EnsureEmbeddedIDs(t *testing.T) {
	c := validCourse()
	c.Components = []GradeComponent{{Name: "Participation", Weight: 10}}
	c.Topics = []Topic{{Week: 1, Title: "Intro", Confidence: 3}}
	c.Study = &StudyProtocol{Tactics: []Tactic{{Text: "Anki"}}}
	c.Intel = []IntelNote{{Text: "open book"}}

	c.EnsureEmbeddedIDs()

	if c.Components[0].UUID == uuid.Nil {
		t.Error("component uuid not assigned")
	}
	if c.Topics[0].UUID == uuid.Nil {
		t.Error("topic uuid not assigned")
	}
	if c.Study.Tactics[0].UUID == uuid.Nil {
		t.Error("tactic uuid not assigned")
	}
	if c.Intel[0].UUID == uuid.Nil {
		t.Error("intel uuid not assigned")
	}

	// Idempotent: a second call must preserve ids assigned by the first.
	existing := c.Topics[0].UUID
	c.EnsureEmbeddedIDs()
	if c.Topics[0].UUID != existing {
		t.Error("EnsureEmbeddedIDs must preserve already-assigned ids")
	}
}
