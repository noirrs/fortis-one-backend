// Package dashboard holds read-only cross-module fan-out surfaces: the unified
// calendar (and, later, derived alerts). No writes, no persistence — it reads
// through the shared OccurrenceReader interface each schedulable module exposes.
package dashboard

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/noirrs/fortis-one-backend/internal/shared/logging"
	"github.com/noirrs/fortis-one-backend/internal/shared/scheduling"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
)

const calLayout = "2006-01-02"

// maxCalendarDays bounds the [from,to] window so a single call can't scan an
// unbounded span across every module's collection.
const maxCalendarDays = 400

// CalendarResult is the unified-calendar response. Items is nil (→ JSON null)
// when empty. Kinds declares which kinds this service SCANNED (its coverage),
// so the frontend can client-merge exactly the kinds not listed here and drop
// that duplicate fetch as coverage grows.
type CalendarResult struct {
	Items []scheduling.CalendarItem `json:"items"`
	Kinds []string                  `json:"kinds"`
}

// CalendarService fans out over a fixed set of OccurrenceReaders and merges
// their CalendarItems into one date-sorted list.
type CalendarService struct {
	readers []scheduling.OccurrenceReader
	kinds   []string
	logger  *logging.Logger
}

// NewCalendarService wires the fan-out. kinds is the coverage list this service
// reports (e.g. ["mission","training","study"]) — the caller declares it to
// match the readers it passes.
func NewCalendarService(kinds []string, logger *logging.Logger, readers ...scheduling.OccurrenceReader) *CalendarService {
	return &CalendarService{readers: readers, kinds: kinds, logger: logger}
}

// Calendar returns the merged, date-then-time sorted items across all readers
// for the inclusive [from,to] window, plus the declared coverage kinds.
func (s *CalendarService) Calendar(ctx context.Context, from, to string) (*CalendarResult, error) {
	start, err := time.Parse(calLayout, from)
	if err != nil {
		return nil, fmt.Errorf("from %q must be YYYY-MM-DD: %w", from, errs.ErrInvalidInput)
	}
	end, err := time.Parse(calLayout, to)
	if err != nil {
		return nil, fmt.Errorf("to %q must be YYYY-MM-DD: %w", to, errs.ErrInvalidInput)
	}
	if end.Before(start) {
		return nil, fmt.Errorf("'to' %q is before 'from' %q: %w", to, from, errs.ErrInvalidInput)
	}
	if days := int(end.Sub(start).Hours()/24) + 1; days > maxCalendarDays {
		return nil, fmt.Errorf("date window %d days exceeds max %d: %w", days, maxCalendarDays, errs.ErrInvalidInput)
	}

	var items []scheduling.CalendarItem
	for _, r := range s.readers {
		got, err := r.Occurrences(ctx, from, to, scheduling.Filter{})
		if err != nil {
			return nil, err
		}
		items = append(items, got...)
	}

	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Date != items[j].Date {
			return items[i].Date < items[j].Date
		}
		return timeKey(items[i].Time) < timeKey(items[j].Time)
	})

	return &CalendarResult{Items: items, Kinds: s.kinds}, nil
}

// timeKey makes an untimed item sort before timed ones on the same day.
func timeKey(t *string) string {
	if t == nil {
		return ""
	}
	return *t
}
