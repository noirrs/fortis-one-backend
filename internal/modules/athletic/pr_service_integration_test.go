//go:build integration

package athletic_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/noirrs/fortis-one-backend/internal/modules/athletic"
	"github.com/noirrs/fortis-one-backend/internal/modules/athletic/models"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	"github.com/noirrs/fortis-one-backend/internal/testutil"
)

func newPRSvc(t *testing.T, db string) *athletic.PRService {
	t.Helper()
	d := testutil.StartMongo(t, db)
	return athletic.NewPRService(athletic.NewPRRepository(d, nil), nil)
}

func TestPRService_StringValueRoundTripsThroughMongo(t *testing.T) {
	ctx := context.Background()
	svc := newPRSvc(t, "ath_pr_rt")
	r := &models.PersonalRecord{Name: "Clean", Value: models.StringValue("+15kg × 8"), Date: "2026-06-01", Kind: "POWER"}
	if err := svc.Create(ctx, r); err != nil {
		t.Fatalf("create: %v", err)
	}
	got, err := svc.Get(ctx, r.UUID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	b, _ := json.Marshal(got.Value)
	if string(b) != `"+15kg × 8"` {
		t.Fatalf("string value did not round-trip through mongo: got %s", b)
	}
}

func TestPRService_FeaturedCapEnforced(t *testing.T) {
	ctx := context.Background()
	svc := newPRSvc(t, "ath_pr_cap")
	for i := 0; i < 3; i++ {
		r := &models.PersonalRecord{Name: "r", Value: models.NumberValue(float64(i)), Date: "2026-06-01", Kind: "LIFT", Featured: true}
		if err := svc.Create(ctx, r); err != nil {
			t.Fatalf("create %d: %v", i, err)
		}
	}
	r4 := &models.PersonalRecord{Name: "r4", Value: models.NumberValue(4), Date: "2026-06-01", Kind: "LIFT", Featured: true}
	if err := svc.Create(ctx, r4); !errors.Is(err, errs.ErrInvalidInput) {
		t.Fatalf("want ErrInvalidInput for 4th featured, got %v", err)
	}

	// a non-featured create still works; then promoting it to featured is also capped
	r5 := &models.PersonalRecord{Name: "r5", Value: models.NumberValue(5), Date: "2026-06-01", Kind: "LIFT"}
	if err := svc.Create(ctx, r5); err != nil {
		t.Fatalf("create non-featured: %v", err)
	}
	feat := true
	if _, err := svc.Update(ctx, r5.UUID, athletic.UpdatePRReq{Featured: &feat}); !errors.Is(err, errs.ErrInvalidInput) {
		t.Fatalf("want ErrInvalidInput promoting 4th featured, got %v", err)
	}
}
