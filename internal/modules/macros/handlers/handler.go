// Package handlers exposes the macros module over HTTP behind
// authmw.RequireSession. Every route here is authenticated, so unlike the
// auth module's zero-leakage ghost() policy, failures return real status
// codes (400/404/409/500) — see writeServiceError in macros.go.
package handlers

import (
	"context"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/modules/macros"
	"github.com/noirrs/fortis-one-backend/internal/modules/macros/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/logging"
)

// MacroService is the subset of macros.MacroService used by the HTTP
// handlers. Declared as an interface (rather than depending on the concrete
// *macros.MacroService) so handlers can be unit-tested with a fake, no
// MongoDB required.
type MacroService interface {
	GetTemplate(ctx context.Context) (*models.MacroTemplate, error)
	UpdateTemplate(ctx context.Context, req macros.UpdateTemplateReq) (*models.MacroTemplate, error)
	GetTodayInstance(ctx context.Context) (*models.MacroInstance, error)
	ListInstances(ctx context.Context, from, to string, limit, offset int) ([]*models.MacroInstance, error)
	LogInstance(ctx context.Context, id uuid.UUID, req macros.LogReq) (*models.MacroInstance, error)
}

// var _ MacroService ensures *macros.MacroService keeps satisfying this
// interface at compile time — a signature drift in service.go breaks the
// build here rather than surfacing as a runtime panic on bootstrap wiring.
var _ MacroService = (*macros.MacroService)(nil)

// ParseSvc is the natural-language parse backend. It is optional: when the LLM
// key is unset, bootstrap leaves Handler.Parser nil and /parse returns 503.
type ParseSvc interface {
	Parse(ctx context.Context, text string) (*macros.ParseResult, error)
}

var _ ParseSvc = (*macros.ParseService)(nil)

// Handler holds the dependencies of the macros HTTP layer. Session auth is not
// among them: the RequireSession middleware is built once in bootstrap and
// injected into RegisterRoutes, so this module depends on neither the auth
// service nor the JWT signer.
type Handler struct {
	Service MacroService
	Parser  ParseSvc // nil when the LLM key is unconfigured; /parse then 503s
	Logger  *logging.Logger
}
