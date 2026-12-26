package academia

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/modules/academia/models"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	types "github.com/noirrs/fortis-one-backend/internal/shared/types/logging"
)

// ExternalCourse is the projected, source-agnostic shape an external sync
// (e.g. the lms module) feeds into UpsertCourseFromExternal. It carries
// only the fields the external system owns; the operator's own layer (Color,
// Credits, Status, TargetGrade, Study, Topics, and any operator-authored
// Resources/Components/Intel rows) is never represented here and never touched.
type ExternalCourse struct {
	Source     string // e.g. models.SourceLMS
	ExternalID string // external id (Canvas course id as string)
	Name       string
	Code       string
	Term       string
	Instructor string
	// Canvas-owned embedded rows. UpsertCourseFromExternal force-tags each with
	// Source before merging, so the caller need not set it.
	Resources  []models.Resource
	Components []models.GradeComponent
	Intel      []models.IntelNote
}

// ExternalAssessment is the projected shape fed into
// UpsertAssessmentFromExternal. Canvas owns every field here; the operator's
// Priority and Notes on an existing row are preserved across upsert.
type ExternalAssessment struct {
	Source     string
	ExternalID string
	CourseID   uuid.UUID // the Fortis course UUID this assessment belongs to
	Kind       models.AssessmentKind
	Title      string
	Date       string  // "YYYY-MM-DD"
	Time       *string // "HH:MM" due time, nil when Canvas gave none; seeded on create only
	Weight     *float64
	Score      *float64
	ScoreOutOf *float64
}

// UpsertCourseFromExternal creates or merges a course identified by
// (Source, ExternalID). On create it stamps Status=active (an imported
// enrollment is active; the operator owns Status thereafter). On merge it
// overwrites the Canvas-owned scalars (Name/Code/Term/Instructor) and replaces
// only the Source-tagged rows inside Resources/Components/Intel, leaving every
// operator-authored row and operator-owned scalar intact. This preservation is
// the core safety property of the whole integration.
func (s *CourseService) UpsertCourseFromExternal(ctx context.Context, ext ExternalCourse) (*models.Course, error) {
	if ext.Source == "" || ext.ExternalID == "" {
		return nil, fmt.Errorf("source and externalId required: %w", errs.ErrInvalidInput)
	}
	// Defence in depth: external resources carry untrusted URLs (the projector
	// already scheme-checks, but this sink serves every external integration, so
	// it refuses to persist a non-http(s) URL regardless of caller). This closes
	// the url-injection / stored-XSS surface at the persistence boundary.
	ext.Resources = dropUnsafeResourceURLs(ext.Resources)

	// Force the source tag on every incoming row so merges are unambiguous
	// regardless of what the caller set.
	for i := range ext.Resources {
		ext.Resources[i].Source = ext.Source
	}
	for i := range ext.Components {
		ext.Components[i].Source = ext.Source
	}
	for i := range ext.Intel {
		ext.Intel[i].Source = ext.Source
	}

	existing, err := s.courses.GetByExternal(ctx, ext.Source, ext.ExternalID)
	if err != nil {
		return nil, err
	}

	if existing == nil {
		c := &models.Course{
			Name:       ext.Name,
			Code:       ext.Code,
			Term:       ext.Term,
			Instructor: ext.Instructor,
			Status:     models.CourseActive,
			Source:     ext.Source,
			ExternalID: ext.ExternalID,
			Resources:  ext.Resources,
			Components: ext.Components,
			Intel:      ext.Intel,
		}
		if err := c.Validate(); err != nil {
			return nil, err
		}
		c.EnsureEmbeddedIDs()
		if err := s.courses.Create(ctx, c); err != nil {
			return nil, err
		}
		s.log(types.MsgCourseCreated, map[string]any{"courseId": c.UUID, "source": ext.Source})
		return c, nil
	}

	existing.Name = ext.Name
	existing.Code = ext.Code
	existing.Term = ext.Term
	existing.Instructor = ext.Instructor
	existing.Resources = mergeSyncedResources(existing.Resources, ext.Resources, ext.Source)
	existing.Components = mergeSyncedComponents(existing.Components, ext.Components, ext.Source)
	existing.Intel = mergeSyncedIntel(existing.Intel, ext.Intel, ext.Source)
	if err := existing.Validate(); err != nil {
		return nil, err
	}
	existing.EnsureEmbeddedIDs()
	if err := s.courses.Update(ctx, existing); err != nil {
		return nil, err
	}
	s.log(types.MsgCourseUpdated, map[string]any{"courseId": existing.UUID, "source": ext.Source})
	return existing, nil
}

// UpsertAssessmentFromExternal creates or merges one assessment identified by
// (Source, ExternalID). Canvas owns Title/Date/Kind/Weight/Score/ScoreOutOf;
// the operator's Priority and Notes on an existing row survive the merge.
func (s *AssessmentService) UpsertAssessmentFromExternal(ctx context.Context, ext ExternalAssessment) (*models.Assessment, error) {
	if ext.Source == "" || ext.ExternalID == "" {
		return nil, fmt.Errorf("source and externalId required: %w", errs.ErrInvalidInput)
	}
	if ext.CourseID == uuid.Nil {
		return nil, fmt.Errorf("courseId required: %w", errs.ErrInvalidInput)
	}

	existing, err := s.assessments.GetByExternal(ctx, ext.Source, ext.ExternalID)
	if err != nil {
		return nil, err
	}

	if existing == nil {
		a := &models.Assessment{
			CourseID:   ext.CourseID,
			Kind:       ext.Kind,
			Weight:     ext.Weight,
			Score:      ext.Score,
			ScoreOutOf: ext.ScoreOutOf,
			Source:     ext.Source,
			ExternalID: ext.ExternalID,
		}
		a.Title = ext.Title
		a.Type = string(ext.Kind)
		a.Date = ext.Date
		a.Time = ext.Time // seeded from Canvas on create; operator-owned thereafter
		if err := a.Validate(); err != nil {
			return nil, err
		}
		if err := s.assessments.Create(ctx, a); err != nil {
			return nil, err
		}
		s.log(types.MsgAssessmentCreated, map[string]any{"assessmentId": a.UUID, "courseId": a.CourseID, "source": ext.Source})
		return a, nil
	}

	// Preserve operator fields (Priority, Notes, and Time — Canvas seeds Time on
	// create but the operator owns it after, so an all-day assignment or a
	// hand-corrected deadline is never wiped on re-sync); overwrite the rest.
	existing.CourseID = ext.CourseID
	existing.Kind = ext.Kind
	existing.Title = ext.Title
	existing.Type = string(ext.Kind)
	existing.Date = ext.Date
	existing.Weight = ext.Weight
	existing.Score = ext.Score
	existing.ScoreOutOf = ext.ScoreOutOf
	if err := existing.Validate(); err != nil {
		return nil, err
	}
	if err := s.assessments.Update(ctx, existing); err != nil {
		return nil, err
	}
	s.log(types.MsgAssessmentUpdated, map[string]any{"assessmentId": existing.UUID, "courseId": existing.CourseID, "source": ext.Source})
	return existing, nil
}

// DeleteStaleExternalAssessments removes synced assessments of the given source
// on courseID whose ExternalID is no longer present in Canvas (not in keep),
// but only when they carry no operator data — a stale row the operator has
// prioritised, annotated, or attached prep to is kept and reported, never
// silently destroyed. Returns the number deleted.
func (s *AssessmentService) DeleteStaleExternalAssessments(ctx context.Context, courseID uuid.UUID, source string, keep map[string]bool) (int, error) {
	as, err := s.assessments.List(ctx, AssessmentQuery{CourseID: &courseID})
	if err != nil {
		return 0, err
	}
	deleted := 0
	for _, a := range as {
		if a.Source != source || keep[a.ExternalID] {
			continue
		}
		if a.Priority != "" || a.Notes != "" || len(a.LinkedTaskIDs) > 0 {
			s.log(types.MsgAssessmentUpdated, map[string]any{"assessmentId": a.UUID, "staleKept": true})
			continue
		}
		if err := s.assessments.Delete(ctx, a.UUID); err != nil {
			return deleted, err
		}
		deleted++
		s.log(types.MsgAssessmentDeleted, map[string]any{"assessmentId": a.UUID, "staleDeleted": true})
	}
	return deleted, nil
}

// dropUnsafeResourceURLs removes resources whose URL is not an absolute
// http/https URL (e.g. javascript:, data:, relative, or unparseable), which a
// frontend might otherwise turn into a clickable link or injection vector.
func dropUnsafeResourceURLs(in []models.Resource) []models.Resource {
	out := in[:0:0]
	for _, r := range in {
		u, err := url.Parse(strings.TrimSpace(r.URL))
		if err != nil {
			continue
		}
		switch strings.ToLower(u.Scheme) {
		case "http", "https":
			out = append(out, r)
		}
	}
	return out
}

// mergeSyncedResources keeps every operator-authored resource (Source != source)
// and replaces all synced ones with the incoming set.
func mergeSyncedResources(existing, incoming []models.Resource, source string) []models.Resource {
	out := make([]models.Resource, 0, len(existing)+len(incoming))
	for _, r := range existing {
		if r.Source != source {
			out = append(out, r)
		}
	}
	return append(out, incoming...)
}

// mergeSyncedComponents preserves operator components and swaps synced ones for
// the incoming set, reusing a prior synced row's UUID when the Name matches so a
// synced component keeps a stable id across nightly syncs.
func mergeSyncedComponents(existing, incoming []models.GradeComponent, source string) []models.GradeComponent {
	priorIDs := make(map[string]uuid.UUID)
	out := make([]models.GradeComponent, 0, len(existing)+len(incoming))
	for _, g := range existing {
		if g.Source == source {
			priorIDs[g.Name] = g.UUID
		} else {
			out = append(out, g)
		}
	}
	for _, g := range incoming {
		if id, ok := priorIDs[g.Name]; ok {
			g.UUID = id
		}
		out = append(out, g)
	}
	return out
}

// mergeSyncedIntel preserves operator notes and swaps synced ones, reusing a
// prior synced note's UUID when the Text matches.
func mergeSyncedIntel(existing, incoming []models.IntelNote, source string) []models.IntelNote {
	priorIDs := make(map[string]uuid.UUID)
	out := make([]models.IntelNote, 0, len(existing)+len(incoming))
	for _, n := range existing {
		if n.Source == source {
			priorIDs[n.Text] = n.UUID
		} else {
			out = append(out, n)
		}
	}
	for _, n := range incoming {
		if id, ok := priorIDs[n.Text]; ok {
			n.UUID = id
		}
		out = append(out, n)
	}
	return out
}
