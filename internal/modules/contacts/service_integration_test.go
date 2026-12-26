//go:build integration

package contacts_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/noirrs/fortis-one-backend/internal/modules/contacts"
	"github.com/noirrs/fortis-one-backend/internal/modules/contacts/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	"github.com/noirrs/fortis-one-backend/internal/testutil"
)

func realService(t *testing.T) *contacts.ContactService {
	db := testutil.StartMongo(t, "fortis_test")
	return contacts.NewContactService(contacts.NewContactRepository(db, nil), nil)
}

func TestServiceIntegration_Create_Get_Update_Delete(t *testing.T) {
	s := realService(t)
	ctx := context.Background()

	c, err := s.Create(ctx, contacts.CreateContactReq{
		Name: "Jane Scout", Category: models.CategoryRecruiter, Module: domain.ModuleAthletic, Status: models.StatusActive,
	})
	require.NoError(t, err)

	got, err := s.Get(ctx, c.UUID)
	require.NoError(t, err)
	assert.Equal(t, "Jane Scout", got.Name)

	newStatus := models.StatusPending
	upd, err := s.Update(ctx, c.UUID, contacts.UpdateContactReq{Status: &newStatus})
	require.NoError(t, err)
	assert.Equal(t, models.StatusPending, upd.Status)

	require.NoError(t, s.Delete(ctx, c.UUID))
	_, err = s.Get(ctx, c.UUID)
	assert.ErrorIs(t, err, errs.ErrNotFound)
}

func TestServiceIntegration_Activity_RoundTrip(t *testing.T) {
	s := realService(t)
	ctx := context.Background()

	c, err := s.Create(ctx, contacts.CreateContactReq{
		Name: "Jane", Category: models.CategoryMentor, Module: domain.ModuleCareer, Status: models.StatusActive,
	})
	require.NoError(t, err)

	_, err = s.AddActivity(ctx, c.UUID, contacts.AddActivityReq{Type: models.ActivityCall, Date: "2026-07-20", Note: "call"})
	require.NoError(t, err)

	acts, err := s.ListActivities(ctx, c.UUID, 100, 0)
	require.NoError(t, err)
	require.Len(t, acts, 1)
	assert.Equal(t, models.ActivityCall, acts[0].Type)
}
