package lms

import (
	"context"
	"fmt"
	"time"

	"github.com/noirrs/fortis-one-backend/internal/core/canvas"
	"github.com/noirrs/fortis-one-backend/internal/modules/academia"
	acadmodels "github.com/noirrs/fortis-one-backend/internal/modules/academia/models"
	"github.com/noirrs/fortis-one-backend/internal/modules/lms/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/logging"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	types "github.com/noirrs/fortis-one-backend/internal/shared/types/logging"
)

// SyncService owns approval, removal, and the actual Canvas→academia sync.
type SyncService struct {
	canvas  CanvasAPI
	links   LinkRepository
	sink    AcademiaSink
	baseURL string
	loc     *time.Location
	logger  *logging.Logger
}

func NewSyncService(c CanvasAPI, links LinkRepository, sink AcademiaSink, baseURL string, loc *time.Location, logger *logging.Logger) *SyncService {
	return &SyncService{canvas: c, links: links, sink: sink, baseURL: baseURL, loc: loc, logger: logger}
}

func (s *SyncService) log(msg types.LogMessage, fields map[string]any) {
	if s.logger != nil {
		s.logger.Log(types.Info, msg, fields)
	}
}

// SyncResult is the outcome of syncing one course.
type SyncResult struct {
	CanvasCourseID int64  `json:"canvasCourseId"`
	Name           string `json:"name"`
	OK             bool   `json:"ok"`
	Error          string `json:"error,omitempty"`
}

// SyncSummary aggregates a SyncAll run.
type SyncSummary struct {
	Results []SyncResult `json:"results"`
	Synced  int          `json:"synced"`
	Failed  int          `json:"failed"`
}

// ApproveCourse adds a Canvas course to the allowlist (idempotent) and runs its
// first full sync. Returns the link. If the course is already approved, the
// existing link is returned and a fresh sync is still run.
func (s *SyncService) ApproveCourse(ctx context.Context, canvasID int64) (*models.CourseLink, error) {
	existing, err := s.links.GetByCanvasID(ctx, canvasID)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		if syncErr := s.SyncOne(ctx, existing); syncErr != nil {
			return existing, syncErr
		}
		return existing, nil
	}

	c, err := s.canvas.GetCourse(ctx, canvasID)
	if err != nil {
		return nil, err
	}
	// Seed the Fortis course from minimal info so we have a FortisCourseID to
	// record in the link; SyncOne immediately re-upserts it with full data.
	term := ""
	if c.Term != nil {
		term = c.Term.Name
	}
	seeded, err := s.sink.UpsertCourseFromExternal(ctx, academia.ExternalCourse{
		Source:     acadmodels.SourceLMS,
		ExternalID: fmt.Sprintf("%d", c.ID),
		Name:       firstNonEmpty(c.Name, c.CourseCode, fmt.Sprintf("Canvas course %d", c.ID)),
		Code:       firstNonEmpty(c.CourseCode, c.Name),
		Term:       term,
	})
	if err != nil {
		return nil, err
	}
	link := &models.CourseLink{
		CanvasCourseID: canvasID,
		CanvasName:     c.Name,
		FortisCourseID: seeded.UUID,
	}
	if err := s.links.Create(ctx, link); err != nil {
		return nil, err
	}
	s.log(types.MsgLMSCourseApproved, map[string]any{"canvasCourseId": canvasID, "fortisCourseId": seeded.UUID})
	if syncErr := s.SyncOne(ctx, link); syncErr != nil {
		return link, syncErr
	}
	return link, nil
}

// RemoveCourse un-allowlists a course: the link is deleted so sync stops, but
// the Fortis course and its assessments are intentionally kept (they become a
// now-static course the operator may edit or delete through the academia API).
func (s *SyncService) RemoveCourse(ctx context.Context, canvasID int64) error {
	if err := s.links.DeleteByCanvasID(ctx, canvasID); err != nil {
		return err
	}
	s.log(types.MsgLMSCourseRemoved, map[string]any{"canvasCourseId": canvasID})
	return nil
}

// SyncOne fully syncs one approved course: course + assignments/grades +
// resources (syllabus/files/modules) + intel (announcements/calendar). Critical
// fetches (course, assignment groups) fail the sync; optional fetches (files,
// modules, announcements, calendar) are best-effort and degrade to empty. The
// link's LastSynced* bookkeeping is always recorded, success or failure.
func (s *SyncService) SyncOne(ctx context.Context, link *models.CourseLink) (err error) {
	defer func() { s.recordStatus(ctx, link, err) }()

	c, err := s.canvas.GetCourse(ctx, link.CanvasCourseID)
	if err != nil {
		return err
	}
	groups, err := s.canvas.ListAssignmentGroups(ctx, link.CanvasCourseID)
	if err != nil {
		return err
	}

	// Optional, best-effort fetches: a course may disable files/modules or have
	// no announcements/events, which Canvas may surface as an error. None of
	// these is critical, so we log and degrade to empty rather than fail.
	var files []canvas.File
	if v, ferr := s.canvas.ListFiles(ctx, link.CanvasCourseID); ferr != nil {
		s.logOptional("files", link.CanvasCourseID, ferr)
	} else {
		files = v
	}
	var modules []canvas.Module
	if v, ferr := s.canvas.ListModules(ctx, link.CanvasCourseID); ferr != nil {
		s.logOptional("modules", link.CanvasCourseID, ferr)
	} else {
		modules = v
	}
	var anns []canvas.Announcement
	if v, ferr := s.canvas.ListAnnouncements(ctx, link.CanvasCourseID); ferr != nil {
		s.logOptional("announcements", link.CanvasCourseID, ferr)
	} else {
		anns = v
	}
	var events []canvas.CalendarEvent
	if v, ferr := s.canvas.ListCalendarEvents(ctx, link.CanvasCourseID); ferr != nil {
		s.logOptional("calendar", link.CanvasCourseID, ferr)
	} else {
		events = v
	}

	course, err := s.sink.UpsertCourseFromExternal(ctx, projectCourse(c, groups, files, modules, anns, events, s.baseURL, s.loc))
	if err != nil {
		return err
	}
	// Keep the link's FortisCourseID in step with the course: if the course was
	// deleted via the academia API and re-created here with a fresh UUID, the
	// link would otherwise point at nothing. recordStatus (deferred) persists it.
	link.FortisCourseID = course.UUID

	assessments := projectAssessments(course.UUID, groups, s.loc)
	keep := make(map[string]bool, len(assessments))
	for _, a := range assessments {
		if _, uerr := s.sink.UpsertAssessmentFromExternal(ctx, a); uerr != nil {
			return uerr
		}
		keep[a.ExternalID] = true
	}
	if _, derr := s.sink.DeleteStaleExternalAssessments(ctx, course.UUID, acadmodels.SourceLMS, keep); derr != nil {
		return derr
	}

	s.log(types.MsgLMSSyncCourseOK, map[string]any{"canvasCourseId": link.CanvasCourseID, "assessments": len(assessments)})
	return nil
}

// ListApproved returns the approved courses and their last-sync bookkeeping,
// reading only the link store (no Canvas call) so status is available offline.
func (s *SyncService) ListApproved(ctx context.Context) ([]ApprovedCourse, error) {
	links, err := s.links.List(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]ApprovedCourse, 0, len(links))
	for _, l := range links {
		out = append(out, ApprovedCourse{
			CanvasCourseID: l.CanvasCourseID,
			Name:           l.CanvasName,
			FortisCourseID: l.FortisCourseID,
			LastSyncedAt:   l.LastSyncedAt,
			LastSyncStatus: l.LastSyncStatus,
			LastSyncError:  l.LastSyncError,
		})
	}
	return out, nil
}

// SyncAll syncs every approved course. A per-course failure is recorded and
// skipped — it never aborts the batch (same contract as scheduler.Runner).
func (s *SyncService) SyncAll(ctx context.Context) (*SyncSummary, error) {
	links, err := s.links.List(ctx)
	if err != nil {
		return nil, err
	}
	s.log(types.MsgLMSSyncStarted, map[string]any{"courses": len(links)})
	sum := &SyncSummary{}
	for _, link := range links {
		res := SyncResult{CanvasCourseID: link.CanvasCourseID, Name: link.CanvasName, OK: true}
		if syncErr := s.SyncOne(ctx, link); syncErr != nil {
			res.OK = false
			res.Error = syncErr.Error()
			sum.Failed++
			s.log(types.MsgLMSSyncCourseFail, map[string]any{"canvasCourseId": link.CanvasCourseID, "error": syncErr.Error()})
		} else {
			sum.Synced++
		}
		sum.Results = append(sum.Results, res)
	}
	s.log(types.MsgLMSSyncCompleted, map[string]any{"synced": sum.Synced, "failed": sum.Failed})
	return sum, nil
}

// logOptional records that a best-effort fetch failed, without failing the sync.
func (s *SyncService) logOptional(name string, canvasID int64, err error) {
	s.log(types.MsgLMSSyncCourseFail, map[string]any{"canvasCourseId": canvasID, "optional": name, "error": err.Error()})
}

func (s *SyncService) recordStatus(ctx context.Context, link *models.CourseLink, syncErr error) {
	now := time.Now()
	link.LastSyncedAt = &now
	if syncErr != nil {
		link.LastSyncStatus = models.SyncStatusError
		link.LastSyncError = syncErr.Error()
	} else {
		link.LastSyncStatus = models.SyncStatusOK
		link.LastSyncError = ""
	}
	if uerr := s.links.Update(ctx, link); uerr != nil && uerr != errs.ErrNotFound {
		s.log(types.MsgLMSSyncCourseFail, map[string]any{"canvasCourseId": link.CanvasCourseID, "statusUpdate": uerr.Error()})
	}
}

func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if s != "" {
			return s
		}
	}
	return ""
}
