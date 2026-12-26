//go:build integration

package macros_test

import (
	"context"
	"testing"
	"time"

	"github.com/noirrs/fortis-one-backend/internal/modules/macros"
	"github.com/noirrs/fortis-one-backend/internal/modules/macros/models"
	"github.com/noirrs/fortis-one-backend/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newService(t *testing.T) *macros.MacroService {
	t.Helper()
	db := testutil.StartMongo(t, "fortis_test")
	repo := macros.NewMacroRepository(db, nil)
	return macros.NewMacroService(repo, time.UTC, nil)
}

func TestMacroService_GetTemplate_AutoCreatesDefault_ThenStable(t *testing.T) {
	svc := newService(t)
	ctx := context.Background()

	t1, err := svc.GetTemplate(ctx)
	require.NoError(t, err)
	require.NotNil(t, t1)
	assert.True(t, t1.Active)
	assert.Equal(t, 0, t1.TargetCalories)
	assert.Empty(t, t1.Supplements)

	t2, err := svc.GetTemplate(ctx)
	require.NoError(t, err)
	require.NotNil(t, t2)
	assert.Equal(t, t1.UUID, t2.UUID, "second call must return the same singleton, not create another")
}

func TestMacroService_GetTodayInstance_SnapshotsTemplate_ThenStable(t *testing.T) {
	svc := newService(t)
	svc.SetNow(func() time.Time { return time.Date(2026, 8, 15, 12, 0, 0, 0, time.UTC) })
	ctx := context.Background()

	_, err := svc.UpdateTemplate(ctx, macros.UpdateTemplateReq{
		TargetCalories: intPtr(2400),
		TargetProtein:  intPtr(180),
		TargetCarbs:    intPtr(250),
		TargetFat:      intPtr(70),
		TargetWaterMl:  intPtr(3000),
		Supplements: &[]models.Supplement{
			{Name: "Creatine", Timing: "morning"},
			{Name: "Fish Oil", Timing: "evening"},
		},
	})
	require.NoError(t, err)

	inst1, err := svc.GetTodayInstance(ctx)
	require.NoError(t, err)
	require.NotNil(t, inst1)
	assert.Equal(t, "2026-08-15", inst1.Date)
	assert.Equal(t, 2400, inst1.TargetCalories)
	assert.Equal(t, 180, inst1.TargetProtein)
	require.Len(t, inst1.Supplements, 2)
	for _, sup := range inst1.Supplements {
		assert.False(t, sup.Taken, "snapshotted supplements must start untaken")
	}
	assert.False(t, inst1.IsLogged())

	inst2, err := svc.GetTodayInstance(ctx)
	require.NoError(t, err)
	require.NotNil(t, inst2)
	assert.Equal(t, inst1.UUID, inst2.UUID, "second call must not create a duplicate")
}

func TestMacroService_LogInstance_SetsCurrentAndTogglesSupplement(t *testing.T) {
	svc := newService(t)
	svc.SetNow(func() time.Time { return time.Date(2026, 8, 16, 9, 0, 0, 0, time.UTC) })
	ctx := context.Background()

	_, err := svc.UpdateTemplate(ctx, macros.UpdateTemplateReq{
		TargetCalories: intPtr(2200),
		Supplements: &[]models.Supplement{
			{Name: "Creatine", Timing: "morning"},
		},
	})
	require.NoError(t, err)

	inst, err := svc.GetTodayInstance(ctx)
	require.NoError(t, err)
	require.False(t, inst.IsLogged())

	logged, err := svc.LogInstance(ctx, inst.UUID, macros.LogReq{
		CurrentCalories: intPtr(1500),
		Supplements: []macros.SupplementToggle{
			{Name: "Creatine", Taken: true},
		},
	})
	require.NoError(t, err)
	require.NotNil(t, logged)
	assert.Equal(t, 1500, logged.CurrentCalories)
	require.Len(t, logged.Supplements, 1)
	assert.True(t, logged.Supplements[0].Taken)
	assert.True(t, logged.IsLogged())
}

func TestMacroService_UpdateTemplate_CascadesToUnloggedInstance_NotToLogged(t *testing.T) {
	ctx := context.Background()

	t.Run("unlogged instance receives the cascade", func(t *testing.T) {
		svc := newService(t)
		svc.SetNow(func() time.Time { return time.Date(2026, 8, 17, 8, 0, 0, 0, time.UTC) })

		_, err := svc.UpdateTemplate(ctx, macros.UpdateTemplateReq{TargetCalories: intPtr(2000)})
		require.NoError(t, err)

		inst, err := svc.GetTodayInstance(ctx)
		require.NoError(t, err)
		require.Equal(t, 2000, inst.TargetCalories)
		require.False(t, inst.IsLogged())

		_, err = svc.UpdateTemplate(ctx, macros.UpdateTemplateReq{TargetCalories: intPtr(2900)})
		require.NoError(t, err)

		updated, err := svc.GetTodayInstance(ctx)
		require.NoError(t, err)
		assert.Equal(t, 2900, updated.TargetCalories, "un-logged today's instance must pick up the new target")
	})

	t.Run("logged instance is protected from the cascade", func(t *testing.T) {
		svc := newService(t)
		svc.SetNow(func() time.Time { return time.Date(2026, 8, 18, 8, 0, 0, 0, time.UTC) })

		_, err := svc.UpdateTemplate(ctx, macros.UpdateTemplateReq{TargetCalories: intPtr(2000)})
		require.NoError(t, err)

		inst, err := svc.GetTodayInstance(ctx)
		require.NoError(t, err)
		require.Equal(t, 2000, inst.TargetCalories)

		_, err = svc.LogInstance(ctx, inst.UUID, macros.LogReq{CurrentCalories: intPtr(500)})
		require.NoError(t, err)

		_, err = svc.UpdateTemplate(ctx, macros.UpdateTemplateReq{TargetCalories: intPtr(2900)})
		require.NoError(t, err)

		afterCascade, err := svc.GetTodayInstance(ctx)
		require.NoError(t, err)
		assert.Equal(t, 2000, afterCascade.TargetCalories, "logged instance's target must not change")
	})
}

func intPtr(v int) *int { return &v }
