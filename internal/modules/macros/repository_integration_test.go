//go:build integration

package macros_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/noirrs/fortis-one-backend/internal/modules/macros"
	"github.com/noirrs/fortis-one-backend/internal/modules/macros/models"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	"github.com/noirrs/fortis-one-backend/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/bson"
)

func newRepo(t *testing.T) macros.MacroRepository {
	t.Helper()
	db := testutil.StartMongo(t, "fortis_test")
	return macros.NewMacroRepository(db, nil)
}

func makeTemplate(active bool) *models.MacroTemplate {
	return &models.MacroTemplate{
		Active:           active,
		TargetCalories:   2400,
		TargetProtein:    180,
		TargetCarbs:      250,
		TargetFat:        70,
		TargetWaterMl:    3000,
		TargetSleepHours: 8,
		Supplements:      []models.Supplement{{Name: "Creatine", Timing: "morning"}},
	}
}

func makeInstance(date string) *models.MacroInstance {
	return &models.MacroInstance{
		Date:             date,
		TargetCalories:   2400,
		TargetProtein:    180,
		TargetCarbs:      250,
		TargetFat:        70,
		TargetWaterMl:    3000,
		TargetSleepHours: 8,
	}
}

// ── Template (singleton) ────────────────────────────────────────────────────

func TestMacroRepo_Template_GetOrNilThenCreateThenUpdate(t *testing.T) {
	repo := newRepo(t)
	ctx := context.Background()

	got, err := repo.GetActiveTemplate(ctx)
	require.NoError(t, err)
	assert.Nil(t, got, "no active template should exist yet")

	tmpl := makeTemplate(true)
	require.NoError(t, repo.CreateTemplate(ctx, tmpl))

	got, err = repo.GetActiveTemplate(ctx)
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, tmpl.UUID, got.UUID)
	assert.Equal(t, 2400, got.TargetCalories)

	got.TargetCalories = 2600
	require.NoError(t, repo.UpdateTemplate(ctx, got))

	got2, err := repo.GetActiveTemplate(ctx)
	require.NoError(t, err)
	require.NotNil(t, got2)
	assert.Equal(t, 2600, got2.TargetCalories)
}

// TestMacroRepo_Template_GetActiveTemplate_MostRecentActiveWins exercises the
// `created_at desc` tiebreaker in GetActiveTemplate. Since FIX 1's partial
// unique index on `active:true` now guarantees at most one active document
// through any normal insert path (including CreateTemplate, which maps the
// resulting duplicate-key error to ErrConflict), a legitimate multi-active
// state can no longer arise via the repository API. The sort remains a
// defensive fallback for legacy data written before the index existed, so
// this test constructs that scenario directly against the collection with
// the index temporarily dropped.
func TestMacroRepo_Template_GetActiveTemplate_MostRecentActiveWins(t *testing.T) {
	db := testutil.StartMongo(t, "fortis_test")
	repo := macros.NewMacroRepository(db, nil)
	ctx := context.Background()

	coll := db.Collection("macrotemplates")
	_, err := coll.Indexes().DropOne(ctx, "active_unique_index")
	require.NoError(t, err)

	older := makeTemplate(true)
	older.CreatedAt = time.Now().UTC().Add(-1 * time.Hour)
	older.BeforeCreate()
	_, err = coll.InsertOne(ctx, older)
	require.NoError(t, err)

	newer := makeTemplate(true)
	newer.TargetCalories = 3000
	newer.BeforeCreate()
	_, err = coll.InsertOne(ctx, newer)
	require.NoError(t, err)

	got, err := repo.GetActiveTemplate(ctx)
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, newer.UUID, got.UUID)
}

func TestMacroRepo_CreateTemplate_SecondActive_ReturnsErrConflict(t *testing.T) {
	repo := newRepo(t)
	ctx := context.Background()

	first := makeTemplate(true)
	require.NoError(t, repo.CreateTemplate(ctx, first))

	second := makeTemplate(true)
	err := repo.CreateTemplate(ctx, second)
	assert.True(t, errors.Is(err, errs.ErrConflict))
}

func TestMacroRepo_UpdateTemplate_Missing_ReturnsErrNotFound(t *testing.T) {
	repo := newRepo(t)
	ctx := context.Background()

	tmpl := makeTemplate(true)
	tmpl.BeforeCreate() // assign a UUID that was never inserted

	err := repo.UpdateTemplate(ctx, tmpl)
	assert.True(t, errors.Is(err, errs.ErrNotFound))
}

// ── Instances (lazy) ─────────────────────────────────────────────────────────

func TestMacroRepo_Instance_InsertAndGetByDate(t *testing.T) {
	repo := newRepo(t)
	ctx := context.Background()

	inst := makeInstance("2026-08-01")
	require.NoError(t, repo.InsertInstance(ctx, inst))

	got, err := repo.GetInstanceByDate(ctx, "2026-08-01")
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, inst.UUID, got.UUID)

	gotByUUID, err := repo.GetInstanceByUUID(ctx, inst.UUID)
	require.NoError(t, err)
	require.NotNil(t, gotByUUID)
	assert.Equal(t, inst.UUID, gotByUUID.UUID)

	none, err := repo.GetInstanceByDate(ctx, "2026-08-02")
	require.NoError(t, err)
	assert.Nil(t, none)
}

func TestMacroRepo_InsertInstance_DuplicateDate_ReturnsErrConflict(t *testing.T) {
	repo := newRepo(t)
	ctx := context.Background()

	first := makeInstance("2026-08-03")
	require.NoError(t, repo.InsertInstance(ctx, first))

	second := makeInstance("2026-08-03")
	err := repo.InsertInstance(ctx, second)
	assert.True(t, errors.Is(err, errs.ErrConflict))
}

func TestMacroRepo_UpdateInstance_Missing_ReturnsErrNotFound(t *testing.T) {
	repo := newRepo(t)
	ctx := context.Background()

	inst := makeInstance("2026-08-04")
	inst.BeforeCreate() // never inserted

	err := repo.UpdateInstance(ctx, inst)
	assert.True(t, errors.Is(err, errs.ErrNotFound))
}

func TestMacroRepo_ListInstances_Range(t *testing.T) {
	repo := newRepo(t)
	ctx := context.Background()

	for _, d := range []string{"2026-08-01", "2026-08-02", "2026-08-03", "2026-08-04", "2026-08-10"} {
		require.NoError(t, repo.InsertInstance(ctx, makeInstance(d)))
	}

	got, err := repo.ListInstances(ctx, "2026-08-02", "2026-08-04", 0, 0)
	require.NoError(t, err)
	require.Len(t, got, 3)
	assert.Equal(t, "2026-08-02", got[0].Date)
	assert.Equal(t, "2026-08-03", got[1].Date)
	assert.Equal(t, "2026-08-04", got[2].Date)
}

func TestMacroRepo_ListInstances_LimitOffset(t *testing.T) {
	repo := newRepo(t)
	ctx := context.Background()

	for _, d := range []string{"2026-09-01", "2026-09-02", "2026-09-03"} {
		require.NoError(t, repo.InsertInstance(ctx, makeInstance(d)))
	}

	got, err := repo.ListInstances(ctx, "2026-09-01", "2026-09-30", 1, 1)
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, "2026-09-02", got[0].Date)
}

// ── Unlogged-future cascade ──────────────────────────────────────────────────

func TestMacroRepo_UpdateFutureUnloggedTargets_OnlyTouchesUnloggedFutureDays(t *testing.T) {
	repo := newRepo(t)
	ctx := context.Background()

	unlogged := makeInstance("2026-10-01")
	require.NoError(t, repo.InsertInstance(ctx, unlogged))

	logged := makeInstance("2026-10-02")
	logged.CurrentCalories = 1200 // makes IsLogged() true
	require.NoError(t, repo.InsertInstance(ctx, logged))

	past := makeInstance("2026-09-30") // before `from`, must not be touched even if unlogged
	require.NoError(t, repo.InsertInstance(ctx, past))

	snapshot := bson.M{
		"targetCalories": 2800,
		"targetProtein":  200,
		"updated_at":     time.Now().UTC(),
	}
	require.NoError(t, repo.UpdateFutureUnloggedTargets(ctx, "2026-10-01", snapshot))

	gotUnlogged, err := repo.GetInstanceByDate(ctx, "2026-10-01")
	require.NoError(t, err)
	require.NotNil(t, gotUnlogged)
	assert.Equal(t, 2800, gotUnlogged.TargetCalories, "unlogged future day must receive the new target")
	assert.Equal(t, 200, gotUnlogged.TargetProtein)

	gotLogged, err := repo.GetInstanceByDate(ctx, "2026-10-02")
	require.NoError(t, err)
	require.NotNil(t, gotLogged)
	assert.Equal(t, 2400, gotLogged.TargetCalories, "logged day must be protected from the cascade")

	gotPast, err := repo.GetInstanceByDate(ctx, "2026-09-30")
	require.NoError(t, err)
	require.NotNil(t, gotPast)
	assert.Equal(t, 2400, gotPast.TargetCalories, "day before `from` must not be touched")
}

// A day on which the operator logged ONLY a morning weigh-in (currentWeightKg
// > 0, everything else still zero) is "logged" per IsLogged() and must be
// protected from the template cascade — the unloggedFilter must exclude it.
func TestMacroRepo_UpdateFutureUnloggedTargets_ProtectsWeighInOnlyDay(t *testing.T) {
	repo := newRepo(t)
	ctx := context.Background()

	weighIn := makeInstance("2026-10-01")
	weighIn.CurrentWeightKg = 81.4 // only a weigh-in; makes IsLogged() true
	require.NoError(t, repo.InsertInstance(ctx, weighIn))

	snapshot := bson.M{
		"targetCalories": 2800,
		"updated_at":     time.Now().UTC(),
	}
	require.NoError(t, repo.UpdateFutureUnloggedTargets(ctx, "2026-10-01", snapshot))

	got, err := repo.GetInstanceByDate(ctx, "2026-10-01")
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, 2400, got.TargetCalories,
		"a weigh-in-only day is logged and must be protected from the cascade")
}

func TestMacroRepo_UpdateFutureUnloggedTargets_EmptySnapshot_NoOp(t *testing.T) {
	repo := newRepo(t)
	ctx := context.Background()

	inst := makeInstance("2026-11-01")
	require.NoError(t, repo.InsertInstance(ctx, inst))

	err := repo.UpdateFutureUnloggedTargets(ctx, "2026-11-01", bson.M{})
	assert.NoError(t, err)

	got, err := repo.GetInstanceByDate(ctx, "2026-11-01")
	require.NoError(t, err)
	assert.Equal(t, 2400, got.TargetCalories, "empty snapshot must be a no-op")
}
