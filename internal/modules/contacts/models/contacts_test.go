package models_test

import (
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/noirrs/fortis-one-backend/internal/modules/contacts/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
)

func validContact() *models.Contact {
	return &models.Contact{
		Name:     "Jane Scout",
		Email:    "jane@club.example",
		Category: models.CategoryRecruiter,
		Module:   domain.ModuleAthletic,
		Status:   models.StatusActive,
	}
}

func TestContact_Validate_OK(t *testing.T) {
	require.NoError(t, validContact().Validate())
}

func TestContact_Validate_RejectsBadEnums(t *testing.T) {
	c := validContact()
	c.Category = "wizard"
	assert.ErrorIs(t, c.Validate(), errs.ErrInvalidInput)

	c = validContact()
	c.Status = "sideways"
	assert.ErrorIs(t, c.Validate(), errs.ErrInvalidInput)

	c = validContact()
	c.Module = "sideways"
	assert.ErrorIs(t, c.Validate(), errs.ErrInvalidInput)
}

func TestContact_Validate_RejectsEmptyName(t *testing.T) {
	c := validContact()
	c.Name = "   "
	assert.ErrorIs(t, c.Validate(), errs.ErrInvalidInput)
}

func TestContact_Validate_RejectsBadLastContactDate(t *testing.T) {
	c := validContact()
	c.LastContact = "07/01/2026"
	assert.ErrorIs(t, c.Validate(), errs.ErrInvalidInput)

	c = validContact()
	c.LastContact = "2026-07-01" // valid
	assert.NoError(t, c.Validate())
}

func TestContact_Validate_RejectsOverlongName(t *testing.T) {
	c := validContact()
	c.Name = strings.Repeat("x", 201)
	assert.ErrorIs(t, c.Validate(), errs.ErrInvalidInput)
}

func TestContactActivity_Validate_OK(t *testing.T) {
	a := &models.ContactActivity{
		ContactID: uuid.New(),
		Type:      models.ActivityEmail,
		Note:      "sent intro email",
		Date:      "2026-07-20",
	}
	require.NoError(t, a.Validate())
}

func TestContactActivity_Validate_Rejects(t *testing.T) {
	base := func() *models.ContactActivity {
		return &models.ContactActivity{ContactID: uuid.New(), Type: models.ActivityNote, Date: "2026-07-20"}
	}
	a := base()
	a.ContactID = uuid.Nil
	assert.ErrorIs(t, a.Validate(), errs.ErrInvalidInput)

	a = base()
	a.Type = "smoke-signal"
	assert.ErrorIs(t, a.Validate(), errs.ErrInvalidInput)

	a = base()
	a.Date = "nope"
	assert.ErrorIs(t, a.Validate(), errs.ErrInvalidInput)
}
