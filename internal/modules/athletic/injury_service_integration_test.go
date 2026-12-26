//go:build integration

package athletic_test

import (
	"context"
	"errors"
	"testing"

	"github.com/noirrs/fortis-one-backend/internal/modules/athletic"
	"github.com/noirrs/fortis-one-backend/internal/modules/athletic/models"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	"github.com/noirrs/fortis-one-backend/internal/testutil"
)

func newInjurySvc(t *testing.T, db string) *athletic.InjuryService {
	t.Helper()
	d := testutil.StartMongo(t, db)
	return athletic.NewInjuryService(athletic.NewInjuryRepository(d, nil), nil)
}

func TestInjuryService_AppendUpdate_OrderedAndValidated(t *testing.T) {
	ctx := context.Background()
	svc := newInjurySvc(t, "ath_injury")
	i := &models.Injury{Name: "L hamstring", Status: "ACTIVE", StartedAt: "2026-06-01"}
	if err := svc.Create(ctx, i); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := svc.AppendUpdate(ctx, i.UUID, models.InjuryUpdate{Date: "2026-06-03", Note: "walking"}); err != nil {
		t.Fatalf("append 1: %v", err)
	}
	if err := svc.AppendUpdate(ctx, i.UUID, models.InjuryUpdate{Date: "2026-06-07", Note: "jogging"}); err != nil {
		t.Fatalf("append 2: %v", err)
	}
	got, err := svc.Get(ctx, i.UUID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if len(got.Updates) != 2 || got.Updates[0].Note != "walking" || got.Updates[1].Note != "jogging" {
		t.Fatalf("updates not appended in order: %+v", got.Updates)
	}

	if err := svc.AppendUpdate(ctx, i.UUID, models.InjuryUpdate{Date: "bad", Note: "x"}); !errors.Is(err, errs.ErrInvalidInput) {
		t.Fatalf("want ErrInvalidInput for bad update date, got %v", err)
	}
}
