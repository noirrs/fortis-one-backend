// Package handlers exposes the contacts module over HTTP behind
// authmw.RequireSession. Every route here is authenticated, so unlike the
// auth module's zero-leakage ghost() policy, failures return real status
// codes (400/404/409/500) — see writeServiceError in contacts.go.
package handlers

import (
	"context"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/modules/contacts"
	"github.com/noirrs/fortis-one-backend/internal/modules/contacts/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/logging"
)

// ContactService is the subset of contacts.ContactService used by the HTTP
// handlers. Declared as an interface (rather than depending on the concrete
// *contacts.ContactService) so handlers can be unit-tested with a fake, no
// MongoDB required.
type ContactService interface {
	Create(ctx context.Context, req contacts.CreateContactReq) (*models.Contact, error)
	Get(ctx context.Context, id uuid.UUID) (*models.Contact, error)
	Update(ctx context.Context, id uuid.UUID, req contacts.UpdateContactReq) (*models.Contact, error)
	Delete(ctx context.Context, id uuid.UUID) error
	List(ctx context.Context, f contacts.ContactFilter, limit, offset int) ([]*models.Contact, error)
	AddActivity(ctx context.Context, contactID uuid.UUID, req contacts.AddActivityReq) (*models.ContactActivity, error)
	ListActivities(ctx context.Context, contactID uuid.UUID, limit, offset int) ([]*models.ContactActivity, error)
}

// var _ ContactService ensures *contacts.ContactService keeps satisfying this
// interface at compile time — a signature drift in service.go breaks the
// build here rather than surfacing as a runtime panic on bootstrap wiring.
var _ ContactService = (*contacts.ContactService)(nil)

// Handler holds the dependencies of the contacts HTTP layer. Session auth is
// not among them: the RequireSession middleware is built once in bootstrap and
// injected into RegisterRoutes, so this module depends on neither the auth
// service nor the JWT signer.
type Handler struct {
	Service ContactService
	Logger  *logging.Logger
}
