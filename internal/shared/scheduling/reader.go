package scheduling

import (
	"context"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
)

// CalendarItem is the module-agnostic projection the dashboard fan-out consumes.
type CalendarItem struct {
	ID       uuid.UUID     `json:"uuid"`
	Date     string        `json:"date"`
	Time     *string       `json:"time,omitempty"` // "HH:MM"; nil = untimed (sort-within-day only)
	Title    string        `json:"title"`
	Subtitle string        `json:"subtitle,omitempty"` // optional second line
	Module   domain.Module `json:"module"`
	Kind     string        `json:"kind"`
	Status   domain.Status `json:"status"`
}

// Filter narrows an Occurrences query. Zero-value fields mean "no filter".
type Filter struct {
	Module domain.Module
	Status domain.Status
}

// OccurrenceReader is implemented by every schedulable collection so the
// dashboard module can fan out over it without knowing its internals.
type OccurrenceReader interface {
	Occurrences(ctx context.Context, from, to string, f Filter) ([]CalendarItem, error)
}
