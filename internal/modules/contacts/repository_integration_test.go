//go:build integration

package contacts_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/noirrs/fortis-one-backend/internal/modules/contacts"
	"github.com/noirrs/fortis-one-backend/internal/modules/contacts/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	"github.com/noirrs/fortis-one-backend/internal/testutil"
)

func newRepo(t *testing.T) contacts.ContactRepository {
	db := testutil.StartMongo(t, "fortis_test")
	return contacts.NewContactRepository(db, nil)
}

func mkContact(name string, cat models.ContactCategory, mod domain.Module, st models.ContactStatus) *models.Contact {
	return &models.Contact{Name: name, Category: cat, Module: mod, Status: st, Organization: "Acme FC"}
}

func TestContactRepo_CreateGetUpdateDelete(t *testing.T) {
	repo := newRepo(t)
	ctx := context.Background()

	c := mkContact("Jane", models.CategoryRecruiter, domain.ModuleAthletic, models.StatusActive)
	require.NoError(t, repo.Create(ctx, c))

	got, err := repo.GetByUUID(ctx, c.UUID)
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, "Jane", got.Name)

	got.NextAction = "call back"
	require.NoError(t, repo.Update(ctx, got))
	reread, _ := repo.GetByUUID(ctx, c.UUID)
	assert.Equal(t, "call back", reread.NextAction)

	require.NoError(t, repo.Delete(ctx, c.UUID))
	gone, err := repo.GetByUUID(ctx, c.UUID)
	require.NoError(t, err)
	assert.Nil(t, gone)
}

func TestContactRepo_Update_Missing_ReturnsErrNotFound(t *testing.T) {
	repo := newRepo(t)
	c := mkContact("Ghost", models.CategoryNetwork, domain.ModuleCareer, models.StatusCold)
	c.BeforeCreate() // give it a uuid without inserting
	assert.ErrorIs(t, repo.Update(context.Background(), c), errs.ErrNotFound)
}

func TestContactRepo_Delete_Missing_ReturnsErrNotFound(t *testing.T) {
	repo := newRepo(t)
	assert.ErrorIs(t, repo.Delete(context.Background(), uuid.New()), errs.ErrNotFound)
}

func TestContactRepo_List_FiltersAndTextSearch(t *testing.T) {
	repo := newRepo(t)
	ctx := context.Background()

	require.NoError(t, repo.Create(ctx, mkContact("Scout Alpha", models.CategoryRecruiter, domain.ModuleAthletic, models.StatusActive)))
	require.NoError(t, repo.Create(ctx, mkContact("Mentor Beta", models.CategoryMentor, domain.ModuleCareer, models.StatusActive)))
	require.NoError(t, repo.Create(ctx, mkContact("Cold Gamma", models.CategoryRecruiter, domain.ModuleAthletic, models.StatusCold)))

	// filter by category+module+status
	got, err := repo.List(ctx, contacts.ContactFilter{
		Category: models.CategoryRecruiter, Module: domain.ModuleAthletic, Status: models.StatusActive,
	}, 100, 0)
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, "Scout Alpha", got[0].Name)

	// text search hits the name field
	hits, err := repo.List(ctx, contacts.ContactFilter{Search: "Mentor"}, 100, 0)
	require.NoError(t, err)
	require.Len(t, hits, 1)
	assert.Equal(t, "Mentor Beta", hits[0].Name)
}

func TestContactRepo_Activities_AddAndListNewestFirst(t *testing.T) {
	repo := newRepo(t)
	ctx := context.Background()

	c := mkContact("Jane", models.CategoryRecruiter, domain.ModuleAthletic, models.StatusActive)
	require.NoError(t, repo.Create(ctx, c))

	require.NoError(t, repo.AddActivity(ctx, &models.ContactActivity{ContactID: c.UUID, Type: models.ActivityEmail, Date: "2026-07-10", Note: "intro"}))
	require.NoError(t, repo.AddActivity(ctx, &models.ContactActivity{ContactID: c.UUID, Type: models.ActivityCall, Date: "2026-07-20", Note: "follow-up"}))
	// different contact — must not leak
	require.NoError(t, repo.AddActivity(ctx, &models.ContactActivity{ContactID: uuid.New(), Type: models.ActivityNote, Date: "2026-07-21", Note: "other"}))

	acts, err := repo.ListActivities(ctx, c.UUID, 100, 0)
	require.NoError(t, err)
	require.Len(t, acts, 2)
	assert.Equal(t, "2026-07-20", acts[0].Date) // newest first
	assert.Equal(t, "2026-07-10", acts[1].Date)
}

func TestContactRepo_DeleteActivitiesByContact_RemovesOnlyThatContacts(t *testing.T) {
	repo := newRepo(t)
	ctx := context.Background()

	target := mkContact("Target", models.CategoryRecruiter, domain.ModuleAthletic, models.StatusActive)
	require.NoError(t, repo.Create(ctx, target))
	other := mkContact("Other", models.CategoryMentor, domain.ModuleCareer, models.StatusActive)
	require.NoError(t, repo.Create(ctx, other))

	require.NoError(t, repo.AddActivity(ctx, &models.ContactActivity{ContactID: target.UUID, Type: models.ActivityEmail, Date: "2026-07-10"}))
	require.NoError(t, repo.AddActivity(ctx, &models.ContactActivity{ContactID: target.UUID, Type: models.ActivityCall, Date: "2026-07-20"}))
	require.NoError(t, repo.AddActivity(ctx, &models.ContactActivity{ContactID: other.UUID, Type: models.ActivityNote, Date: "2026-07-21"}))

	require.NoError(t, repo.DeleteActivitiesByContact(ctx, target.UUID))

	gone, err := repo.ListActivities(ctx, target.UUID, 100, 0)
	require.NoError(t, err)
	assert.Empty(t, gone, "target contact's activities must all be removed")

	kept, err := repo.ListActivities(ctx, other.UUID, 100, 0)
	require.NoError(t, err)
	require.Len(t, kept, 1, "another contact's activities must be untouched")
}

// TestContactRepo_Delete_CascadesActivities is the service-visible end state:
// deleting a contact via the service path leaves no orphaned activity rows.
func TestContactRepo_DeleteActivitiesByContact_NoRows_NoError(t *testing.T) {
	repo := newRepo(t)
	// No activities for this contact — DeleteMany matches nothing, must not error.
	require.NoError(t, repo.DeleteActivitiesByContact(context.Background(), uuid.New()))
}
