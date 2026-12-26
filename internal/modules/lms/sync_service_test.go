package lms

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/core/canvas"
	"github.com/noirrs/fortis-one-backend/internal/modules/academia"
	acadmodels "github.com/noirrs/fortis-one-backend/internal/modules/academia/models"
	"github.com/noirrs/fortis-one-backend/internal/modules/lms/models"
)

// --- fakes ---

type fakeCanvas struct {
	courses    []canvas.Course
	groups     map[int64][]canvas.AssignmentGroup
	groupsErr  map[int64]error
	getCourseE map[int64]error
}

func (f *fakeCanvas) ListCourses(context.Context) ([]canvas.Course, error) { return f.courses, nil }
func (f *fakeCanvas) GetCourse(_ context.Context, id int64) (canvas.Course, error) {
	if e := f.getCourseE[id]; e != nil {
		return canvas.Course{}, e
	}
	for _, c := range f.courses {
		if c.ID == id {
			return c, nil
		}
	}
	return canvas.Course{ID: id, Name: "Course", CourseCode: "C"}, nil
}
func (f *fakeCanvas) ListAssignmentGroups(_ context.Context, id int64) ([]canvas.AssignmentGroup, error) {
	if e := f.groupsErr[id]; e != nil {
		return nil, e
	}
	return f.groups[id], nil
}
func (f *fakeCanvas) ListCalendarEvents(context.Context, int64) ([]canvas.CalendarEvent, error) {
	return nil, nil
}
func (f *fakeCanvas) ListAnnouncements(context.Context, int64) ([]canvas.Announcement, error) {
	return nil, nil
}
func (f *fakeCanvas) ListFiles(context.Context, int64) ([]canvas.File, error)     { return nil, nil }
func (f *fakeCanvas) ListModules(context.Context, int64) ([]canvas.Module, error) { return nil, nil }

type fakeSink struct {
	courseIDs    map[string]uuid.UUID // externalID -> fortis uuid
	upsertedAsmt []academia.ExternalAssessment
	lastCourse   *academia.ExternalCourse
	staleCalls   int
}

func newFakeSink() *fakeSink { return &fakeSink{courseIDs: map[string]uuid.UUID{}} }

func (f *fakeSink) UpsertCourseFromExternal(_ context.Context, ext academia.ExternalCourse) (*acadmodels.Course, error) {
	id, ok := f.courseIDs[ext.ExternalID]
	if !ok {
		id = uuid.New()
		f.courseIDs[ext.ExternalID] = id
	}
	f.lastCourse = &ext
	c := &acadmodels.Course{Name: ext.Name, Code: ext.Code}
	c.UUID = id
	return c, nil
}
func (f *fakeSink) UpsertAssessmentFromExternal(_ context.Context, ext academia.ExternalAssessment) (*acadmodels.Assessment, error) {
	f.upsertedAsmt = append(f.upsertedAsmt, ext)
	return &acadmodels.Assessment{}, nil
}
func (f *fakeSink) DeleteStaleExternalAssessments(context.Context, uuid.UUID, string, map[string]bool) (int, error) {
	f.staleCalls++
	return 0, nil
}

type fakeLinkRepo struct {
	byCanvas map[int64]*models.CourseLink
}

func newFakeLinkRepo() *fakeLinkRepo { return &fakeLinkRepo{byCanvas: map[int64]*models.CourseLink{}} }
func (r *fakeLinkRepo) Create(_ context.Context, l *models.CourseLink) error {
	l.UUID = uuid.New()
	r.byCanvas[l.CanvasCourseID] = l
	return nil
}
func (r *fakeLinkRepo) GetByCanvasID(_ context.Context, id int64) (*models.CourseLink, error) {
	return r.byCanvas[id], nil
}
func (r *fakeLinkRepo) List(context.Context) ([]*models.CourseLink, error) {
	var out []*models.CourseLink
	for _, l := range r.byCanvas {
		out = append(out, l)
	}
	return out, nil
}
func (r *fakeLinkRepo) Update(_ context.Context, l *models.CourseLink) error {
	r.byCanvas[l.CanvasCourseID] = l
	return nil
}
func (r *fakeLinkRepo) DeleteByCanvasID(_ context.Context, id int64) error {
	if _, ok := r.byCanvas[id]; !ok {
		return errorsNotFound()
	}
	delete(r.byCanvas, id)
	return nil
}

func errorsNotFound() error { return errors.New("not found") }

func svcWith(fc *fakeCanvas, fs *fakeSink, fr *fakeLinkRepo) *SyncService {
	return NewSyncService(fc, fr, fs, "https://canvas.instructure.com", time.UTC, nil)
}

// --- tests ---

func TestApproveCourse_CreatesLinkAndSyncs(t *testing.T) {
	fc := &fakeCanvas{
		courses: []canvas.Course{{ID: 42, Name: "Algorithms", CourseCode: "CS301", ApplyGroupWeights: true}},
		groups: map[int64][]canvas.AssignmentGroup{42: {{ID: 1, Name: "PS", GroupWeight: 50, Assignments: []canvas.Assignment{
			{ID: 900, Name: "PS1", DueAt: sptr("2026-10-20T03:59:00Z"), PointsPossible: fptr(20), Submission: &canvas.Submission{Score: fptr(18)}},
		}}}},
	}
	fs := newFakeSink()
	fr := newFakeLinkRepo()
	svc := svcWith(fc, fs, fr)

	link, err := svc.ApproveCourse(context.Background(), 42)
	if err != nil {
		t.Fatalf("ApproveCourse: %v", err)
	}
	if link == nil || fr.byCanvas[42] == nil {
		t.Fatal("link not created")
	}
	if fs.lastCourse == nil || fs.lastCourse.Code != "CS301" {
		t.Errorf("sink did not receive projected course: %+v", fs.lastCourse)
	}
	if len(fs.lastCourse.Components) != 1 || fs.lastCourse.Components[0].Weight != 50 {
		t.Errorf("component weight not projected (group-weighted): %+v", fs.lastCourse.Components)
	}
	if len(fs.upsertedAsmt) != 1 || fs.upsertedAsmt[0].ExternalID != "900" {
		t.Errorf("assessment not upserted: %+v", fs.upsertedAsmt)
	}
	if fr.byCanvas[42].LastSyncStatus != models.SyncStatusOK {
		t.Errorf("link status not recorded ok: %q", fr.byCanvas[42].LastSyncStatus)
	}
}

func TestSyncAll_IsolatesPerCourseFailure(t *testing.T) {
	fc := &fakeCanvas{
		groups:    map[int64][]canvas.AssignmentGroup{1: {}, 2: {}},
		groupsErr: map[int64]error{1: canvas.ErrCanvas}, // course 1's critical fetch fails
	}
	fs := newFakeSink()
	fr := newFakeLinkRepo()
	fr.byCanvas[1] = &models.CourseLink{CanvasCourseID: 1, CanvasName: "Bad", FortisCourseID: uuid.New()}
	fr.byCanvas[1].UUID = uuid.New()
	fr.byCanvas[2] = &models.CourseLink{CanvasCourseID: 2, CanvasName: "Good", FortisCourseID: uuid.New()}
	fr.byCanvas[2].UUID = uuid.New()
	svc := svcWith(fc, fs, fr)

	sum, err := svc.SyncAll(context.Background())
	if err != nil {
		t.Fatalf("SyncAll returned error (should isolate): %v", err)
	}
	if sum.Synced != 1 || sum.Failed != 1 {
		t.Errorf("want 1 synced / 1 failed, got %d / %d", sum.Synced, sum.Failed)
	}
	if fr.byCanvas[1].LastSyncStatus != models.SyncStatusError {
		t.Errorf("failed course status not recorded: %q", fr.byCanvas[1].LastSyncStatus)
	}
	if fr.byCanvas[2].LastSyncStatus != models.SyncStatusOK {
		t.Errorf("good course status not ok: %q", fr.byCanvas[2].LastSyncStatus)
	}
}

func TestRemoveCourse_DeletesLink(t *testing.T) {
	fr := newFakeLinkRepo()
	fr.byCanvas[7] = &models.CourseLink{CanvasCourseID: 7}
	svc := svcWith(&fakeCanvas{}, newFakeSink(), fr)
	if err := svc.RemoveCourse(context.Background(), 7); err != nil {
		t.Fatalf("RemoveCourse: %v", err)
	}
	if _, ok := fr.byCanvas[7]; ok {
		t.Error("link not deleted")
	}
}
