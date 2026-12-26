// Package handlers exposes the Logistics GroundOps HTTP layer: template and
// mission CRUD behind RequireSession. Unlike the auth module's unauthenticated
// flow, every failure here returns a real HTTP status code (400/404/409/500) —
// the caller has already proven identity via a valid session cookie, so there
// is nothing left to hide by collapsing every error into a 404.
package handlers

import (
	"context"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/modules/logistics"
	"github.com/noirrs/fortis-one-backend/internal/modules/logistics/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/logging"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
)

// GroundOpsService is the subset of *logistics.GroundOpsService the HTTP
// layer depends on. Declaring it as an interface here (rather than importing
// the concrete type directly into handler signatures) lets tests substitute a
// fakeService without spinning up Mongo.
type GroundOpsService interface {
	CreateTemplate(ctx context.Context, t *models.GroundOpsTemplate) error
	ListTemplates(ctx context.Context, activeOnly bool) ([]*models.GroundOpsTemplate, error)
	GetTemplate(ctx context.Context, id uuid.UUID) (*models.GroundOpsTemplate, error)
	UpdateTemplate(ctx context.Context, id uuid.UUID, req logistics.UpdateTemplateReq) (*models.GroundOpsTemplate, error)
	DeleteTemplate(ctx context.Context, id uuid.UUID) error
	CreateMission(ctx context.Context, m *models.GroundOpsMission) error
	ListMissions(ctx context.Context, q logistics.MissionQuery) ([]*models.GroundOpsMission, error)
	GetMission(ctx context.Context, id uuid.UUID) (*models.GroundOpsMission, error)
	PatchMission(ctx context.Context, id uuid.UUID, req logistics.PatchMissionReq) (*models.GroundOpsMission, error)
	SetMissionStatus(ctx context.Context, id uuid.UUID, status domain.Status) (*models.GroundOpsMission, error)
	DeleteMission(ctx context.Context, id uuid.UUID) error
}

// compile-time assertion that the real service satisfies the interface above.
var _ GroundOpsService = (*logistics.GroundOpsService)(nil)

// DocumentService is the subset of *logistics.DocumentService the HTTP layer
// needs.
type DocumentService interface {
	CreateDocument(ctx context.Context, req logistics.CreateDocumentReq) (*models.Document, error)
	GetDocument(ctx context.Context, id uuid.UUID) (*models.Document, error)
	ListDocuments(ctx context.Context, q logistics.DocumentQuery) ([]*models.Document, error)
	UpdateDocument(ctx context.Context, id uuid.UUID, req logistics.UpdateDocumentReq) (*models.Document, error)
	DeleteDocument(ctx context.Context, id uuid.UUID) error
	AddPrep(ctx context.Context, docID uuid.UUID, req logistics.AddPrepReq) (*models.GroundOpsMission, error)
	ListPrep(ctx context.Context, docID uuid.UUID) ([]*models.GroundOpsMission, error)
}

// compile-time assertion that the real service satisfies the interface above.
var _ DocumentService = (*logistics.DocumentService)(nil)

// MilestoneService is the subset of *logistics.MilestoneService the HTTP layer
// needs: a fixed-date logistics event (e.g. move-out day) with linked prep.
type MilestoneService interface {
	CreateMilestone(ctx context.Context, req logistics.CreateMilestoneReq) (*models.Milestone, error)
	GetMilestone(ctx context.Context, id uuid.UUID) (*models.Milestone, error)
	ListMilestones(ctx context.Context, q logistics.MilestoneQuery) ([]*models.Milestone, error)
	UpdateMilestone(ctx context.Context, id uuid.UUID, req logistics.UpdateMilestoneReq) (*models.Milestone, error)
	DeleteMilestone(ctx context.Context, id uuid.UUID) error
	AddPrep(ctx context.Context, milestoneID uuid.UUID, req logistics.AddPrepReq) (*models.GroundOpsMission, error)
	ListPrep(ctx context.Context, milestoneID uuid.UUID) ([]*models.GroundOpsMission, error)
}

// compile-time assertion that the real service satisfies the interface above.
var _ MilestoneService = (*logistics.MilestoneService)(nil)

// SideQuestService is the subset of *logistics.SideQuestService the HTTP layer
// needs.
type SideQuestService interface {
	CreateSideQuest(ctx context.Context, req logistics.CreateSideQuestReq) (*models.SideQuest, error)
	GetSideQuest(ctx context.Context, id uuid.UUID) (*models.SideQuest, error)
	ListSideQuests(ctx context.Context) ([]*models.SideQuest, error)
	UpdateSideQuest(ctx context.Context, id uuid.UUID, req logistics.UpdateSideQuestReq) (*models.SideQuest, error)
	DeleteSideQuest(ctx context.Context, id uuid.UUID) error
}

// compile-time assertion that the real service satisfies the interface above.
var _ SideQuestService = (*logistics.SideQuestService)(nil)

// Handler holds the dependencies for the GroundOps HTTP layer. Session auth is
// not among them: the RequireSession middleware is built once in bootstrap and
// injected into RegisterRoutes, so this module depends on neither the auth
// service nor the JWT signer.
type Handler struct {
	Service    GroundOpsService
	Documents  DocumentService
	SideQuests SideQuestService
	Milestones MilestoneService
	Logger     *logging.Logger
}
