package scheduling

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/shared/recurrence"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
)

// Materialize expands the template's recurrence for the *new* window between its
// current HorizonDate and (today + horizonDays), upserting one occurrence per
// date via build(date). It is idempotent: if the horizon already reaches the
// target it does nothing. Returns the new horizon date the caller should persist
// on the template.
func Materialize[T any](
	ctx context.Context,
	store OccurrenceStore[T],
	spec RecurringSpec,
	templateID uuid.UUID,
	today string,
	horizonDays int,
	build func(date string) T, // build is a domain-specific func that returns a new occurrence of type T for the given date. It is called once per date in the materialization window. Provided by the caller so the engine can be generic over T.
) (newHorizon string, err error) {
	if !spec.Active { // inactive templates (aka recurring specs) don't materialize, but we still return the current horizonDate so the caller can persist it if needed.
		return spec.HorizonDate, nil
	}
	if spec.HorizonDate != "" { // check that the existing horizonDate is valid, otherwise we can't trust it
		if _, err := time.Parse(recurrence.DateLayout, spec.HorizonDate); err != nil {
			return spec.HorizonDate, fmt.Errorf("materialize: invalid horizonDate %q: %w", spec.HorizonDate, errs.ErrInvalidInput)
		}
	}

	target := addDays(today, horizonDays)
	if target == "" {
		return spec.HorizonDate, fmt.Errorf("materialize: invalid today %q: %w", today, errs.ErrInvalidInput)
	}
	if spec.HorizonDate != "" && spec.HorizonDate >= target { // already materialized to the target
		return spec.HorizonDate, nil // idempotent no-op
	}

	from := spec.Recurrence.StartDate // if we have a horizonDate, start from the next day after it, otherwise start from the recurrence's startDate.
	if spec.HorizonDate != "" {       // This is safe because we already checked that the horizonDate is valid and < target. if = target, we would have returned above.
		from = nextDay(spec.HorizonDate)
	}
	// from startdata (no previous horizon) / from next day after horizon (previous horizon exists) to target (today + horizonDays), expand the recurrence and upsert one occurrence per date.
	dates := spec.Recurrence.Expand(from, target)
	if dates == nil {
		// Expand returns a nil slice (never an empty-but-allocated one) ONLY when it
		// cannot evaluate the recurrence at all: an unparseable from/to bound or an
		// invalid rule (toRRule failure). Surface that as invalid input and leave the
		// horizon un-advanced — otherwise we would silently materialize zero
		// occurrences yet move the horizon to target, permanently hiding the bad spec
		// and skipping the window it should have covered. A valid rule that simply has
		// no matches in-window returns a non-nil empty slice and proceeds normally.
		return spec.HorizonDate, fmt.Errorf("materialize: recurrence expand failed (from %q to %q; invalid rule or bounds): %w", from, target, errs.ErrInvalidInput)
	}
	for _, d := range dates {
		if err := store.UpsertOccurrence(ctx, OccurrenceKey{TemplateID: templateID, Date: d}, build(d)); err != nil {
			return spec.HorizonDate, err
		}
	}
	return target, nil
}

func addDays(date string, n int) string {
	t, err := time.Parse(recurrence.DateLayout, date)
	if err != nil {
		return ""
	}
	return t.AddDate(0, 0, n).Format(recurrence.DateLayout)
}

func nextDay(date string) string { return addDays(date, 1) }
