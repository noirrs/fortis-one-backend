package logistics

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/bson"

	"github.com/noirrs/fortis-one-backend/internal/modules/logistics/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/logging"
	"github.com/noirrs/fortis-one-backend/internal/shared/recurrence"
	"github.com/noirrs/fortis-one-backend/internal/shared/scheduling"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	types "github.com/noirrs/fortis-one-backend/internal/shared/types/logging"
)

const dateLayout = "2006-01-02"

// UpdateTemplateReq carries a partial update to a GroundOpsTemplate. A nil
// field means "leave unchanged".
type UpdateTemplateReq struct {
	Title      *string
	Notes      *string
	Category   *string
	Priority   *domain.Priority
	Recurrence *recurrence.Rule
	Active     *bool
}

// PatchMissionReq carries a partial update to a one-off/materialized
// GroundOpsMission's content fields. A nil field means "leave unchanged".
// Applying any non-nil field detaches the mission from template cascades
// (see MissionRepository.PatchContent).
type PatchMissionReq struct {
	Title    *string
	Notes    *string
	Category *string
	Time     *string
	Priority *domain.Priority
	Date     *string
}

// GroundOpsService owns the GroundOps template lifecycle: CRUD over
// templates, synchronous materialization into missions on create/update, and
// the nightly re-materialization sweep (MaterializeAll).
type GroundOpsService struct {
	templates   TemplateRepository
	missions    MissionRepository
	horizonDays int
	loc         *time.Location
	logger      *logging.Logger
	now         func() time.Time
}

// NewGroundOpsService wires a GroundOpsService over the given repositories.
func NewGroundOpsService(templates TemplateRepository, missions MissionRepository, horizonDays int, loc *time.Location, logger *logging.Logger) *GroundOpsService {
	return &GroundOpsService{
		templates:   templates,
		missions:    missions,
		horizonDays: horizonDays,
		loc:         loc,
		logger:      logger,
		now:         time.Now,
	}
}

// SetNow overrides the service's clock. Intended for tests only.
func (s *GroundOpsService) SetNow(now func() time.Time) { s.now = now }

// today returns the current calendar date ("YYYY-MM-DD") in the service's
// base timezone.
func (s *GroundOpsService) today() string {
	return s.now().In(s.loc).Format(dateLayout)
}

// dayBefore returns the calendar date immediately preceding date. Callers
// must pass a well-formed "YYYY-MM-DD" date (e.g. the result of s.today()).
func dayBefore(date string) string {
	t, err := time.Parse(dateLayout, date)
	if err != nil {
		return date
	}
	return t.AddDate(0, 0, -1).Format(dateLayout)
}

// buildMission returns a mission constructor closed over the template's
// stable identity fields. tmpl's UUID is captured into a local before its
// address is taken, so every mission built from this closure points at a
// single stable id regardless of what happens to tmpl afterward.
func (s *GroundOpsService) buildMission(tmpl *models.GroundOpsTemplate) func(date string) *models.GroundOpsMission {
	templateID := tmpl.UUID
	title := tmpl.Title
	notes := tmpl.Notes
	category := tmpl.Category
	priority := tmpl.Priority
	return func(date string) *models.GroundOpsMission {
		m := &models.GroundOpsMission{
			Title:    title,
			Notes:    notes,
			Category: category,
			Priority: priority,
		}
		m.BeforeCreate()
		m.TemplateID = &templateID // embedded Occurrence.TemplateID — provenance for the cascade
		m.Date = date
		m.Status = domain.StatusPending
		return m
	}
}

// CreateTemplate validates and persists a new template, then synchronously
// materializes its occurrence window [today, today+horizonDays].
func (s *GroundOpsService) CreateTemplate(ctx context.Context, t *models.GroundOpsTemplate) error {
	if t.Priority == "" {
		t.Priority = domain.PriorityMedium
	}
	t.Category = models.NormalizeCategory(t.Category)
	if err := t.Validate(); err != nil {
		return err
	}
	if err := s.templates.Create(ctx, t); err != nil {
		return err
	}

	newHorizon, err := scheduling.Materialize(
		ctx, s.missions, t.RecurringSpec, t.UUID, s.today(), s.horizonDays, s.buildMission(t))
	if err != nil {
		return err
	}
	if err := s.templates.SetHorizon(ctx, t.UUID, newHorizon); err != nil {
		return err
	}
	t.HorizonDate = newHorizon

	s.log(types.MsgGroundOpsTemplateCreated, map[string]any{"templateId": t.UUID, "horizonDate": newHorizon})
	return nil
}

// ListTemplates returns all templates, optionally filtered to active-only.
func (s *GroundOpsService) ListTemplates(ctx context.Context, activeOnly bool) ([]*models.GroundOpsTemplate, error) {
	return s.templates.List(ctx, activeOnly)
}

// GetTemplate fetches a single template by id, returning ErrNotFound if absent.
func (s *GroundOpsService) GetTemplate(ctx context.Context, id uuid.UUID) (*models.GroundOpsTemplate, error) {
	t, err := s.templates.GetByUUID(ctx, id)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, errs.ErrNotFound
	}
	return t, nil
}

// UpdateTemplate applies a partial update to a template. If the recurrence
// rule changes, future/pending missions are wiped and re-materialized from
// today; otherwise, changed content fields are cascaded onto future/pending
// missions in place.
//
// Setting Active=false via UpdateTemplate PAUSES the template: it stops
// generating new missions but retains existing future missions (re-activating
// resumes generation). Use DeleteTemplate to also wipe future missions.
func (s *GroundOpsService) UpdateTemplate(ctx context.Context, id uuid.UUID, req UpdateTemplateReq) (*models.GroundOpsTemplate, error) {
	t, err := s.templates.GetByUUID(ctx, id)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, errs.ErrNotFound
	}

	today := s.today()

	contentPatch := scheduling.Patch{}
	if req.Title != nil {
		t.Title = *req.Title
		contentPatch["title"] = *req.Title
	}
	if req.Notes != nil {
		t.Notes = *req.Notes
		contentPatch["notes"] = *req.Notes
	}
	if req.Category != nil {
		t.Category = models.NormalizeCategory(*req.Category)
		contentPatch["category"] = t.Category
	}
	if req.Priority != nil {
		t.Priority = *req.Priority
		contentPatch["priority"] = *req.Priority
	}
	if req.Active != nil {
		t.Active = *req.Active
	}

	recurrenceChanged := req.Recurrence != nil && !t.Recurrence.Equal(*req.Recurrence)
	if recurrenceChanged {
		t.Recurrence = *req.Recurrence

		if err := t.Validate(); err != nil {
			return nil, err
		}
		if err := s.templates.Update(ctx, t); err != nil {
			return nil, err
		}
		if err := s.missions.DeleteFutureUnprotected(ctx, id, today); err != nil {
			return nil, err
		}
		if err := s.templates.SetHorizon(ctx, id, dayBefore(today)); err != nil {
			return nil, err
		}
		t.HorizonDate = dayBefore(today)

		newHorizon, err := scheduling.Materialize(
			ctx, s.missions, t.RecurringSpec, t.UUID, today, s.horizonDays, s.buildMission(t))
		if err != nil {
			return nil, err
		}
		if err := s.templates.SetHorizon(ctx, id, newHorizon); err != nil {
			return nil, err
		}
		t.HorizonDate = newHorizon

		s.log(types.MsgGroundOpsTemplateUpdated, map[string]any{"templateId": id, "recurrenceChanged": true})
		return t, nil
	}

	if err := t.Validate(); err != nil {
		return nil, err
	}
	if err := s.templates.Update(ctx, t); err != nil {
		return nil, err
	}
	if len(contentPatch) > 0 {
		if err := s.missions.UpdateFutureUnprotected(ctx, id, today, contentPatch); err != nil {
			return nil, err
		}
		s.log(types.MsgGroundOpsCascade, map[string]any{"templateId": id, "fields": len(contentPatch)})
	}
	s.log(types.MsgGroundOpsTemplateUpdated, map[string]any{"templateId": id, "recurrenceChanged": false})
	return t, nil
}

// DeleteTemplate deactivates a template and wipes its future/pending
// missions. Past or already-completed missions are left intact. Unlike
// UpdateTemplate(Active=false), which only pauses generation and keeps
// existing future missions, DeleteTemplate also wipes them.
func (s *GroundOpsService) DeleteTemplate(ctx context.Context, id uuid.UUID) error {
	if err := s.templates.Deactivate(ctx, id); err != nil {
		return err
	}
	if err := s.missions.DeleteFutureUnprotected(ctx, id, s.today()); err != nil {
		return err
	}
	s.log(types.MsgGroundOpsTemplateDeleted, map[string]any{"templateId": id})
	return nil
}

// MaterializeAll re-materializes every active template's occurrence window.
// A failure on one template is logged and skipped; it never stops the rest.
func (s *GroundOpsService) MaterializeAll(ctx context.Context, today string) error {
	active, err := s.templates.ListActive(ctx)
	if err != nil {
		return err
	}

	failed := 0
	for _, t := range active {
		newHorizon, err := scheduling.Materialize(
			ctx, s.missions, t.RecurringSpec, t.UUID, today, s.horizonDays, s.buildMission(t))
		if err != nil {
			failed++
			s.log(types.MsgGroundOpsMaterializeFailed, map[string]any{"templateId": t.UUID, "error": err.Error()})
			continue
		}
		if err := s.templates.SetHorizon(ctx, t.UUID, newHorizon); err != nil {
			failed++
			s.log(types.MsgGroundOpsMaterializeFailed, map[string]any{"templateId": t.UUID, "error": err.Error()})
			continue
		}
	}

	s.log(types.MsgGroundOpsMaterializeRun, map[string]any{"today": today, "templates": len(active), "failed": failed})
	return nil
}

// CreateMission validates and persists a one-time mission (TemplateID nil).
// A pending mission's Date must be a well-formed "YYYY-MM-DD" that is not
// before today; past dates are only rejected while the mission is pending —
// this lets a caller backfill an already-completed one-off.
func (s *GroundOpsService) CreateMission(ctx context.Context, m *models.GroundOpsMission) error {
	if _, err := time.Parse(dateLayout, m.Date); err != nil {
		return fmt.Errorf("invalid date %q: want YYYY-MM-DD: %w", m.Date, errs.ErrInvalidInput)
	}
	if m.Status == "" {
		m.Status = domain.StatusPending
	}
	if m.Priority == "" {
		m.Priority = domain.PriorityMedium
	}
	m.Category = models.NormalizeCategory(m.Category)
	if err := m.Validate(); err != nil {
		return err
	}
	if m.Status == domain.StatusPending && m.Date < s.today() {
		return fmt.Errorf("date %q is in the past (today %s); a pending mission cannot be backdated: %w", m.Date, s.today(), errs.ErrInvalidInput)
	}

	if err := s.missions.InsertOneTime(ctx, m); err != nil {
		return err
	}

	s.log(types.MsgGroundOpsMissionCreated, map[string]any{"missionId": m.UUID, "date": m.Date})
	return nil
}

// ListMissions returns missions matching q. The category filter is normalized
// so a query for "first-call" matches the stored "FIRST-CALL".
func (s *GroundOpsService) ListMissions(ctx context.Context, q MissionQuery) ([]*models.GroundOpsMission, error) {
	if q.Category != "" {
		q.Category = models.NormalizeCategory(q.Category)
	}
	return s.missions.List(ctx, q)
}

// GetMission fetches a single mission by id, returning ErrNotFound if absent.
func (s *GroundOpsService) GetMission(ctx context.Context, id uuid.UUID) (*models.GroundOpsMission, error) {
	m, err := s.missions.GetByUUID(ctx, id)
	if err != nil {
		return nil, err
	}
	if m == nil {
		return nil, errs.ErrNotFound
	}
	return m, nil
}

// PatchMission applies a partial content update to a single mission. Any
// non-nil field detaches the mission from its template (if any) via
// MissionRepository.PatchContent, so future template-level cascades no
// longer touch it. A past Date is only rejected while the mission is still
// pending, mirroring CreateMission.
func (s *GroundOpsService) PatchMission(ctx context.Context, id uuid.UUID, req PatchMissionReq) (*models.GroundOpsMission, error) {
	existing, err := s.GetMission(ctx, id)
	if err != nil {
		return nil, err
	}

	set := bson.M{}
	if req.Title != nil {
		set["title"] = *req.Title
	}
	if req.Notes != nil {
		set["notes"] = *req.Notes
	}
	if req.Category != nil {
		cat := models.NormalizeCategory(*req.Category)
		if !models.ValidCategory(cat) {
			return nil, fmt.Errorf("invalid category %q: %w", cat, errs.ErrInvalidInput)
		}
		set["category"] = cat
	}
	if req.Time != nil {
		if _, err := time.Parse("15:04", *req.Time); err != nil {
			return nil, fmt.Errorf("invalid time %q: want HH:MM: %w", *req.Time, errs.ErrInvalidInput)
		}
		set["time"] = *req.Time
	}
	if req.Priority != nil {
		if !req.Priority.Valid() {
			return nil, fmt.Errorf("invalid priority %q: %w", *req.Priority, errs.ErrInvalidInput)
		}
		set["priority"] = *req.Priority
	}
	if req.Date != nil {
		if _, err := time.Parse(dateLayout, *req.Date); err != nil {
			return nil, fmt.Errorf("invalid date %q: want YYYY-MM-DD: %w", *req.Date, errs.ErrInvalidInput)
		}
		if existing.Status == domain.StatusPending && *req.Date < s.today() {
			return nil, fmt.Errorf("date %q is in the past (today %s); a pending mission cannot be backdated: %w", *req.Date, s.today(), errs.ErrInvalidInput)
		}
		set["date"] = *req.Date
	}

	if err := s.missions.PatchContent(ctx, id, set); err != nil {
		return nil, err
	}
	return s.GetMission(ctx, id)
}

// SetMissionStatus transitions a mission's status. Marking it done stamps
// CompletedAt with the service clock; any other status clears it. Unlike
// PatchMission, this never detaches the mission from its template.
func (s *GroundOpsService) SetMissionStatus(ctx context.Context, id uuid.UUID, status domain.Status) (*models.GroundOpsMission, error) {
	if !status.Valid() {
		return nil, fmt.Errorf("invalid status %q: %w", status, errs.ErrInvalidInput)
	}

	var completedAt *time.Time
	if status == domain.StatusDone {
		now := s.now().In(s.loc)
		completedAt = &now
	}

	if err := s.missions.SetStatus(ctx, id, status, completedAt); err != nil {
		return nil, err
	}
	return s.GetMission(ctx, id)
}

// DeleteMission hard-deletes a single standalone mission. A one-time mission
// (TemplateID nil) that is not prep-linked, or one already detached from its
// template, is removed outright. Two cases are refused with an actionable 400
// (wrapping ErrInvalidInput) because a hard delete would be wrong or futile:
//
//   - A still-attached recurring instance (TemplateID set, not detached): the
//     materializer would re-create it from its template on the next run, so
//     the caller should skip it (SetMissionStatus status=skipped) instead.
//     (Caveat: a *future-dated* detached mission can still reappear if the
//     template's recurrence is later changed — UpdateTemplate wipes and
//     regenerates the future window — but that is the documented
//     recurrence-change semantics, not this path's concern.)
//   - A prep-linked mission (LinkedMilestoneID set): its parent Milestone /
//     Document / Assessment still references this id in LinkedTaskIDs, and
//     there is no type discriminator to unlink it safely (the parent may even
//     live in another module). Deleting its parent unlinks it first, after
//     which it is an ordinary one-time mission and becomes deletable.
func (s *GroundOpsService) DeleteMission(ctx context.Context, id uuid.UUID) error {
	m, err := s.missions.GetByUUID(ctx, id)
	if err != nil {
		return err
	}
	if m == nil {
		return errs.ErrNotFound
	}
	if m.TemplateID != nil && !m.Detached {
		return fmt.Errorf("mission %s is a recurring instance; skip it (status=skipped) instead of deleting: %w", id, errs.ErrInvalidInput)
	}
	if m.LinkedMilestoneID != nil {
		return fmt.Errorf("mission %s is prep linked to another item; remove it via that item (or skip it) instead of deleting: %w", id, errs.ErrInvalidInput)
	}
	if err := s.missions.DeleteByUUID(ctx, id); err != nil {
		return err
	}
	s.log(types.MsgGroundOpsMissionDeleted, map[string]any{"missionId": id})
	return nil
}

func (s *GroundOpsService) log(msg types.LogMessage, fields map[string]any) {
	if s.logger == nil {
		return
	}
	if msg == types.MsgGroundOpsMaterializeFailed {
		s.logger.Error(msg, fields)
		return
	}
	s.logger.Info(msg, fields)
}
