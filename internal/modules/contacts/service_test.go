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
)

// fakeRepo is a minimal in-memory ContactRepository for Docker-free tests.
type fakeRepo struct {
	contact        *models.Contact
	createErr      error
	listCalled     bool
	addActivityErr error

	updated                 *models.Contact // last contact passed to Update
	deleteCalled            bool
	deleteActivitiesForUUID *uuid.UUID // contactID passed to DeleteActivitiesByContact
}

func (f *fakeRepo) Create(ctx context.Context, c *models.Contact) error { return f.createErr }
func (f *fakeRepo) GetByUUID(ctx context.Context, id uuid.UUID) (*models.Contact, error) {
	return f.contact, nil
}
func (f *fakeRepo) Update(ctx context.Context, c *models.Contact) error { f.updated = c; return nil }
func (f *fakeRepo) Delete(ctx context.Context, id uuid.UUID) error      { f.deleteCalled = true; return nil }
func (f *fakeRepo) List(ctx context.Context, ff contacts.ContactFilter, limit, offset int) ([]*models.Contact, error) {
	f.listCalled = true
	return nil, nil
}
func (f *fakeRepo) AddActivity(ctx context.Context, a *models.ContactActivity) error {
	return f.addActivityErr
}
func (f *fakeRepo) ListActivities(ctx context.Context, id uuid.UUID, limit, offset int) ([]*models.ContactActivity, error) {
	return nil, nil
}
func (f *fakeRepo) DeleteActivitiesByContact(ctx context.Context, contactID uuid.UUID) error {
	f.deleteActivitiesForUUID = &contactID
	return nil
}

func svc(r contacts.ContactRepository) *contacts.ContactService {
	return contacts.NewContactService(r, nil)
}

func TestService_Create_ValidatesBeforePersist(t *testing.T) {
	f := &fakeRepo{}
	_, err := svc(f).Create(context.Background(), contacts.CreateContactReq{Name: ""}) // invalid
	assert.ErrorIs(t, err, errs.ErrInvalidInput)
}

func TestService_List_ShortSearch_ReturnsErrInvalidInput(t *testing.T) {
	f := &fakeRepo{}
	_, err := svc(f).List(context.Background(), contacts.ContactFilter{Search: "ab"}, 0, 0)
	assert.ErrorIs(t, err, errs.ErrInvalidInput)
	assert.False(t, f.listCalled, "repo must not be hit on invalid search")
}

func TestService_List_EmptySearch_OK(t *testing.T) {
	f := &fakeRepo{}
	_, err := svc(f).List(context.Background(), contacts.ContactFilter{}, 0, 0)
	require.NoError(t, err)
	assert.True(t, f.listCalled)
}

func TestService_AddActivity_MissingContact_Returns404(t *testing.T) {
	f := &fakeRepo{contact: nil} // GetByUUID → nil
	_, err := svc(f).AddActivity(context.Background(), uuid.New(),
		contacts.AddActivityReq{Type: models.ActivityEmail, Date: "2026-07-20"})
	assert.ErrorIs(t, err, errs.ErrNotFound)
}

func TestService_AddActivity_BadType_ReturnsInvalid(t *testing.T) {
	f := &fakeRepo{contact: &models.Contact{Name: "Jane", Category: models.CategoryMentor, Module: domain.ModuleCareer, Status: models.StatusActive}}
	_, err := svc(f).AddActivity(context.Background(), uuid.New(),
		contacts.AddActivityReq{Type: "smoke", Date: "2026-07-20"})
	assert.ErrorIs(t, err, errs.ErrInvalidInput)
}

func existingContact() *models.Contact {
	c := &models.Contact{
		Name: "Old Name", Organization: "Acme",
		Category: models.CategoryRecruiter, Module: domain.ModuleAthletic, Status: models.StatusActive,
	}
	c.BeforeCreate()
	return c
}

// TestService_Update_PreservesOmittedFields proves PATCH semantics end to end:
// a nil request field leaves the stored value untouched, while a non-nil field
// is applied. Guards against a DTO/req mapping regression that would blank
// omitted fields.
func TestService_Update_PreservesOmittedFields(t *testing.T) {
	f := &fakeRepo{contact: existingContact()}
	newStatus := models.StatusPending

	got, err := svc(f).Update(context.Background(), f.contact.UUID, contacts.UpdateContactReq{
		Status: &newStatus, // only status is set; Name/Organization omitted (nil)
	})
	require.NoError(t, err)
	require.NotNil(t, f.updated, "repo.Update must have been called")
	assert.Equal(t, "Old Name", f.updated.Name, "omitted Name must be preserved")
	assert.Equal(t, "Acme", f.updated.Organization, "omitted Organization must be preserved")
	assert.Equal(t, models.StatusPending, f.updated.Status, "set Status must be applied")
	assert.Equal(t, models.StatusPending, got.Status)
}

func TestService_Update_MissingContact_Returns404(t *testing.T) {
	f := &fakeRepo{contact: nil}
	_, err := svc(f).Update(context.Background(), uuid.New(), contacts.UpdateContactReq{})
	assert.ErrorIs(t, err, errs.ErrNotFound)
	assert.Nil(t, f.updated, "repo.Update must not run on a missing contact")
}

func TestService_Get_MissingContact_Returns404(t *testing.T) {
	f := &fakeRepo{contact: nil}
	_, err := svc(f).Get(context.Background(), uuid.New())
	assert.ErrorIs(t, err, errs.ErrNotFound)
}

func TestService_ListActivities_MissingContact_Returns404(t *testing.T) {
	f := &fakeRepo{contact: nil}
	_, err := svc(f).ListActivities(context.Background(), uuid.New(), 100, 0)
	assert.ErrorIs(t, err, errs.ErrNotFound)
}

// TestService_Delete_CascadesActivityDeletion proves deleting a contact also
// clears its interaction log, so no orphaned ContactActivity rows remain.
func TestService_Delete_CascadesActivityDeletion(t *testing.T) {
	f := &fakeRepo{contact: existingContact()}
	id := f.contact.UUID

	require.NoError(t, svc(f).Delete(context.Background(), id))
	assert.True(t, f.deleteCalled, "contact itself must be deleted")
	require.NotNil(t, f.deleteActivitiesForUUID, "activity cascade must run")
	assert.Equal(t, id, *f.deleteActivitiesForUUID, "cascade must target the deleted contact's id")
}
