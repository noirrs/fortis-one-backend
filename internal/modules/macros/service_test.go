package macros_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/bson"

	"github.com/noirrs/fortis-one-backend/internal/modules/macros"
	"github.com/noirrs/fortis-one-backend/internal/modules/macros/models"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
)

// fakeMacroRepo is a minimal Docker-free stand-in for macros.MacroRepository.
// Only the methods exercised by the guard tests below need real behavior;
// everything else returns zero values, which is fine since those paths are
// never reached (the guards under test reject before touching the repo).
type fakeMacroRepo struct {
	instance *models.MacroInstance

	listInstancesCalled  bool
	updateInstanceCalled bool
}

func (f *fakeMacroRepo) GetActiveTemplate(ctx context.Context) (*models.MacroTemplate, error) {
	return nil, nil
}

func (f *fakeMacroRepo) CreateTemplate(ctx context.Context, t *models.MacroTemplate) error {
	return nil
}

func (f *fakeMacroRepo) UpdateTemplate(ctx context.Context, t *models.MacroTemplate) error {
	return nil
}

func (f *fakeMacroRepo) GetInstanceByUUID(ctx context.Context, id uuid.UUID) (*models.MacroInstance, error) {
	return f.instance, nil
}

func (f *fakeMacroRepo) GetInstanceByDate(ctx context.Context, date string) (*models.MacroInstance, error) {
	return nil, nil
}

func (f *fakeMacroRepo) InsertInstance(ctx context.Context, m *models.MacroInstance) error {
	return nil
}

func (f *fakeMacroRepo) UpdateInstance(ctx context.Context, m *models.MacroInstance) error {
	f.updateInstanceCalled = true
	return nil
}

func (f *fakeMacroRepo) ListInstances(ctx context.Context, from, to string, limit, offset int) ([]*models.MacroInstance, error) {
	f.listInstancesCalled = true
	return nil, nil
}

func (f *fakeMacroRepo) UpdateFutureUnloggedTargets(ctx context.Context, from string, snapshot bson.M) error {
	return nil
}

func newFakeService(repo *fakeMacroRepo) *macros.MacroService {
	return macros.NewMacroService(repo, time.UTC, nil)
}

// ── Fix 3: ListInstances date validation ────────────────────────────────────

func TestMacroService_ListInstances_InvalidDates_ReturnsErrInvalidInput(t *testing.T) {
	cases := []struct {
		name     string
		from, to string
	}{
		{"empty from", "", "2026-08-01"},
		{"empty to", "2026-08-01", ""},
		{"malformed from", "not-a-date", "2026-08-01"},
		{"malformed to", "2026-08-01", "08/01/2026"},
		{"both empty", "", ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &fakeMacroRepo{}
			svc := newFakeService(repo)

			got, err := svc.ListInstances(context.Background(), tc.from, tc.to, 0, 0)
			require.Error(t, err)
			assert.True(t, errors.Is(err, errs.ErrInvalidInput))
			assert.Nil(t, got)
			assert.False(t, repo.listInstancesCalled, "repo must not be touched when date validation fails")
		})
	}
}

func TestMacroService_ListInstances_ValidDates_ReachesRepo(t *testing.T) {
	repo := &fakeMacroRepo{}
	svc := newFakeService(repo)

	_, err := svc.ListInstances(context.Background(), "2026-08-01", "2026-08-31", 0, 0)
	require.NoError(t, err)
	assert.True(t, repo.listInstancesCalled)
}

// ── Fix 4: LogInstance unknown supplement rejection ─────────────────────────

func knownInstance() *models.MacroInstance {
	inst := &models.MacroInstance{
		Date: "2026-08-01",
		Supplements: []models.SupplementLog{
			{Name: "Creatine", Timing: "morning", Taken: false},
		},
	}
	inst.BeforeCreate()
	return inst
}

func TestMacroService_LogInstance_UnknownSupplement_ReturnsErrInvalidInput(t *testing.T) {
	repo := &fakeMacroRepo{instance: knownInstance()}
	svc := newFakeService(repo)

	got, err := svc.LogInstance(context.Background(), repo.instance.UUID, macros.LogReq{
		Supplements: []macros.SupplementToggle{
			{Name: "NotOnTheList", Taken: true},
		},
	})

	require.Error(t, err)
	assert.True(t, errors.Is(err, errs.ErrInvalidInput))
	assert.Nil(t, got)
	assert.False(t, repo.updateInstanceCalled, "an unmatched toggle must abort before persisting")
}

func TestMacroService_LogInstance_KnownSupplement_Succeeds(t *testing.T) {
	repo := &fakeMacroRepo{instance: knownInstance()}
	svc := newFakeService(repo)

	got, err := svc.LogInstance(context.Background(), repo.instance.UUID, macros.LogReq{
		Supplements: []macros.SupplementToggle{
			{Name: "Creatine", Taken: true},
		},
	})

	require.NoError(t, err)
	require.NotNil(t, got)
	require.Len(t, got.Supplements, 1)
	assert.True(t, got.Supplements[0].Taken)
	assert.True(t, repo.updateInstanceCalled)
}

func TestMacroService_LogInstance_Weight_Persists(t *testing.T) {
	repo := &fakeMacroRepo{instance: knownInstance()}
	svc := newFakeService(repo)

	w := 81.4
	got, err := svc.LogInstance(context.Background(), repo.instance.UUID, macros.LogReq{
		CurrentWeightKg: &w,
	})

	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, 81.4, got.CurrentWeightKg)
	assert.True(t, repo.updateInstanceCalled)
}
