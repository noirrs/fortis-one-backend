package models

import (
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/shared/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/scheduling"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
)

func TrainingProgramCollection() string { return "training_programs" }

type Item struct {
	ItemID uuid.UUID `bson:"itemId" json:"itemId"`
	Name   string    `bson:"name" json:"name"`
	Sets   string    `bson:"sets,omitempty" json:"sets,omitempty"`
	Detail string    `bson:"detail,omitempty" json:"detail,omitempty"`
}
type Block struct {
	BlockID uuid.UUID `bson:"blockId" json:"blockId"`
	Name    string    `bson:"name" json:"name"`
	Items   []Item    `bson:"items" json:"items"`
}
type SessionDef struct {
	SessionID uuid.UUID `bson:"sessionId" json:"sessionId"`
	Type      string    `bson:"type" json:"type"`
	Title     string    `bson:"title" json:"title"`
	Focus     string    `bson:"focus,omitempty" json:"focus,omitempty"`
	Time      string    `bson:"time" json:"time"`         // AM|PM
	Duration  int       `bson:"duration" json:"duration"` // planned minutes
	Intensity string    `bson:"intensity" json:"intensity"`
	Blocks    []Block   `bson:"blocks" json:"blocks"`
}
type DayPlan struct {
	Day        string      `bson:"day" json:"day"`
	Load       string      `bson:"load" json:"load"`
	SessionIDs []uuid.UUID `bson:"sessionIds" json:"sessionIds"`
}
type PoolCategory struct {
	Category  string   `bson:"category" json:"category"`
	Exercises []string `bson:"exercises" json:"exercises"`
}

type TrainingProgram struct {
	models.BaseModel         `bson:",inline"`
	scheduling.RecurringSpec `bson:",inline"` // uses Active + HorizonDate only
	Name                     string           `bson:"name" json:"name"`
	Sessions                 []SessionDef     `bson:"sessions" json:"sessions"`
	Week                     []DayPlan        `bson:"week" json:"week"`
	ExercisePool             []PoolCategory   `bson:"exercisePool" json:"exercisePool"`
}

func NormalizeType(s string) string { return strings.ToUpper(strings.TrimSpace(s)) }

var weekdays = map[string]bool{"MON": true, "TUE": true, "WED": true, "THU": true, "FRI": true, "SAT": true, "SUN": true}

func ValidWeekday(d string) bool { return weekdays[d] }
func ValidLoad(l string) bool    { return l == "HIGH" || l == "MED" || l == "LOW" }

// EnsureIDs mints stable ids for any session/block/item lacking one.
func (p *TrainingProgram) EnsureIDs() {
	for i := range p.Sessions {
		if p.Sessions[i].SessionID == uuid.Nil {
			p.Sessions[i].SessionID = uuid.New()
		}
		for j := range p.Sessions[i].Blocks {
			if p.Sessions[i].Blocks[j].BlockID == uuid.Nil {
				p.Sessions[i].Blocks[j].BlockID = uuid.New()
			}
			for k := range p.Sessions[i].Blocks[j].Items {
				if p.Sessions[i].Blocks[j].Items[k].ItemID == uuid.Nil {
					p.Sessions[i].Blocks[j].Items[k].ItemID = uuid.New()
				}
			}
		}
	}
}

func (p *TrainingProgram) Validate() error {
	if strings.TrimSpace(p.Name) == "" {
		return fmt.Errorf("name required: %w", errs.ErrInvalidInput)
	}
	known := map[uuid.UUID]bool{}
	for i := range p.Sessions {
		p.Sessions[i].Type = NormalizeType(p.Sessions[i].Type)
		s := p.Sessions[i]
		if s.Type == "" || strings.TrimSpace(s.Title) == "" {
			return fmt.Errorf("session type/title required: %w", errs.ErrInvalidInput)
		}
		if s.Time != "AM" && s.Time != "PM" {
			return fmt.Errorf("session time %q must be AM or PM: %w", s.Time, errs.ErrInvalidInput)
		}
		if !ValidLoad(s.Intensity) {
			return fmt.Errorf("session intensity %q invalid: %w", s.Intensity, errs.ErrInvalidInput)
		}
		if s.Duration < 0 {
			return fmt.Errorf("session duration negative: %w", errs.ErrInvalidInput)
		}
		known[s.SessionID] = true
	}
	for _, d := range p.Week {
		if !ValidWeekday(d.Day) {
			return fmt.Errorf("weekday %q invalid: %w", d.Day, errs.ErrInvalidInput)
		}
		if !ValidLoad(d.Load) {
			return fmt.Errorf("day load %q invalid: %w", d.Load, errs.ErrInvalidInput)
		}
		for _, sid := range d.SessionIDs {
			if !known[sid] {
				return fmt.Errorf("day %s references unknown session %s: %w", d.Day, sid, errs.ErrInvalidInput)
			}
		}
	}
	for i := range p.ExercisePool {
		p.ExercisePool[i].Category = NormalizeType(p.ExercisePool[i].Category)
		if p.ExercisePool[i].Category == "" {
			return fmt.Errorf("pool category empty: %w", errs.ErrInvalidInput)
		}
	}
	return nil
}
