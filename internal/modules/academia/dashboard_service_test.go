package academia

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/modules/academia/models"
)

type fakeCourseLister struct{ courses []*models.Course }

func (f *fakeCourseLister) ListCourses(_ context.Context, _ CourseQuery) ([]*models.Course, error) {
	return f.courses, nil
}

type fakeAssessmentLister struct{ all []*models.Assessment }

func (f *fakeAssessmentLister) List(_ context.Context, _ AssessmentQuery) ([]*models.Assessment, error) {
	return f.all, nil
}

type fakeSessionLister struct{ all []*models.StudySession }

func (f *fakeSessionLister) List(_ context.Context, q StudySessionQuery) ([]*models.StudySession, error) {
	var out []*models.StudySession
	for _, s := range f.all {
		if (q.From == "" || s.Date >= q.From) && (q.To == "" || s.Date <= q.To) {
			out = append(out, s)
		}
	}
	return out, nil
}

func course(credits float64, status models.CourseStatus) *models.Course {
	c := &models.Course{Name: "C", Status: status}
	c.Credits = &credits
	c.BeforeCreate()
	return c
}

func exam(courseID uuid.UUID, weight, score float64, date string) *models.Assessment {
	a := &models.Assessment{CourseID: courseID, Kind: models.KindExam, Weight: &weight, Score: &score}
	a.Date = date
	return a
}

// unscored builds an unscored (not-yet-sat) assessment of the given kind.
func unscored(courseID uuid.UUID, kind models.AssessmentKind, date string) *models.Assessment {
	a := &models.Assessment{CourseID: courseID, Kind: kind}
	a.Date = date
	return a
}

func newDash(courses []*models.Course, assessments []*models.Assessment, sessions []*models.StudySession) *DashboardService {
	d := NewDashboardService(&fakeCourseLister{courses}, &fakeAssessmentLister{assessments}, &fakeSessionLister{sessions}, time.UTC, nil)
	d.SetNow(func() time.Time { return time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC) }) // Monday 2026-06-01
	return d
}

func TestDashboard_GPA_CreditWeighted(t *testing.T) {
	a := course(4, models.CourseActive)
	b := course(2, models.CourseActive)
	assessments := []*models.Assessment{
		exam(a.UUID, 100, 90, "2026-06-10"),             // scored -> GPA only, never upcoming
		exam(b.UUID, 100, 60, "2026-07-15"),             // scored -> GPA only
		unscored(a.UUID, models.KindExam, "2026-06-10"), // within 30d, unscored -> upcoming
	}
	done := &models.StudySession{Title: "s"}
	done.Date = "2026-06-03"
	done.Status = "done"
	h := 2.0
	done.HoursLogged = &h

	d := newDash([]*models.Course{a, b}, assessments, []*models.StudySession{done})
	got, err := d.Build(context.Background())
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	// gpa = (90*4 + 60*2) / 6 = 80
	if got.GPA == nil || *got.GPA != 80 {
		t.Fatalf("gpa: got %v want 80", got.GPA)
	}
	if len(got.UpcomingExams) != 1 || got.UpcomingExams[0].CourseID != a.UUID {
		t.Fatalf("upcoming should be only A's unscored 06-10 exam, got %d", len(got.UpcomingExams))
	}
	if got.LoadMetrics.StudyHoursLogged != 2.0 {
		t.Fatalf("weekly study hours: got %v want 2", got.LoadMetrics.StudyHoursLogged)
	}
	if got.LoadMetrics.ActiveCourses != 2 || got.LoadMetrics.TotalCredits != 6 {
		t.Fatalf("load metrics wrong: %+v", got.LoadMetrics)
	}
}

// GPA reflects standing: a completed course's grade is a real result and
// counts; a dropped course's partial mark is not a result and must not drag it.
func TestDashboard_GPA_CountsCompleted_ExcludesDropped(t *testing.T) {
	completed := course(4, models.CourseCompleted)
	dropped := course(4, models.CourseDropped)
	assessments := []*models.Assessment{
		exam(completed.UUID, 100, 90, "2026-05-10"), // real result -> counts
		exam(dropped.UUID, 100, 20, "2026-05-10"),   // partial mark -> excluded
	}
	d := newDash([]*models.Course{completed, dropped}, assessments, nil)
	got, _ := d.Build(context.Background())
	// If dropped counted, GPA would be (90+20)/2 = 55.
	if got.GPA == nil || *got.GPA != 90 {
		t.Fatalf("GPA must count completed and exclude dropped, got %v want 90", got.GPA)
	}
}

func TestDashboard_GPA_NilWhenNoneGraded(t *testing.T) {
	a := course(4, models.CourseActive)
	d := newDash([]*models.Course{a}, nil, nil)
	got, _ := d.Build(context.Background())
	if got.GPA != nil {
		t.Fatalf("gpa must be nil when no course is graded, got %v", *got.GPA)
	}
}

func TestDashboard_PendingAssignments_UnscoredFuture(t *testing.T) {
	a := course(4, models.CourseActive)
	assign := &models.Assessment{CourseID: a.UUID, Kind: models.KindAssignment} // no score
	assign.Date = "2026-06-20"
	scored := 88.0
	w := 100.0
	assignDone := &models.Assessment{CourseID: a.UUID, Kind: models.KindAssignment, Score: &scored, Weight: &w}
	assignDone.Date = "2026-06-21"

	d := newDash([]*models.Course{a}, []*models.Assessment{assign, assignDone}, nil)
	got, _ := d.Build(context.Background())
	if len(got.PendingAssignments) != 1 {
		t.Fatalf("pending should be only the unscored future assignment, got %d", len(got.PendingAssignments))
	}
}

// Regression: a scored exam within the 30-day window must NOT count down. A mark
// (even 0) means it has been sat — the frontend reported a graded midterm still
// showing in the Exam Countdowns card.
func TestDashboard_ScoredExam_ExcludedFromUpcoming(t *testing.T) {
	a := course(4, models.CourseActive)
	sat := exam(a.UUID, 100, 0, "2026-06-10") // scored 0, within window
	notYet := unscored(a.UUID, models.KindExam, "2026-06-12")

	d := newDash([]*models.Course{a}, []*models.Assessment{sat, notYet}, nil)
	got, _ := d.Build(context.Background())
	if len(got.UpcomingExams) != 1 || got.UpcomingExams[0].Date != "2026-06-12" {
		t.Fatalf("only the unscored exam should count down, got %d", len(got.UpcomingExams))
	}
}

// Regression: overdue unscored work stays in pending (operator-approved
// widening — the date floor was dropped). The card shows "Nothing outstanding"
// only when the pending list is empty, so hiding late work would make that
// claim false exactly when the most urgent work exists.
func TestDashboard_OverdueAssignment_StillPending(t *testing.T) {
	a := course(4, models.CourseActive)
	overdue := unscored(a.UUID, models.KindAssignment, "2026-05-01") // a month before "today" (06-01)

	d := newDash([]*models.Course{a}, []*models.Assessment{overdue}, nil)
	got, _ := d.Build(context.Background())
	if len(got.PendingAssignments) != 1 || got.LoadMetrics.PendingCount != 1 {
		t.Fatalf("overdue unscored assignment must be pending, got %d", len(got.PendingAssignments))
	}
}

// Regression: every valid kind must land in a bucket. Quizzes are sit-down
// assessments (countdown); projects and "other" are submitted work (pending).
// Previously quiz/project/other fell through the switch and were invisible.
func TestDashboard_AllKinds_Bucketed(t *testing.T) {
	a := course(4, models.CourseActive)
	quiz := unscored(a.UUID, models.KindQuiz, "2026-06-15")       // -> upcoming
	project := unscored(a.UUID, models.KindProject, "2026-06-20") // -> pending
	other := unscored(a.UUID, models.KindOther, "2026-06-25")     // -> pending

	d := newDash([]*models.Course{a}, []*models.Assessment{quiz, project, other}, nil)
	got, _ := d.Build(context.Background())
	if len(got.UpcomingExams) != 1 || got.UpcomingExams[0].Kind != models.KindQuiz {
		t.Fatalf("quiz should count down with exams, got %d upcoming", len(got.UpcomingExams))
	}
	if len(got.PendingAssignments) != 2 {
		t.Fatalf("project + other should be pending, got %d", len(got.PendingAssignments))
	}
	if got.LoadMetrics.PendingCount != 2 {
		t.Fatalf("PendingCount should include project + other, got %d", got.LoadMetrics.PendingCount)
	}
}

// Regression: an unscored sitting (exam/quiz) past its date but within the
// mirrored 30-day window still shows on the countdown card — the sat-but-not-
// yet-marked gap, the operator's cue to enter the score. Beyond the window it
// drops (the unbounded ledger is /academia/exams, not this card).
func TestDashboard_OverdueSitting_WithinMirroredWindow(t *testing.T) {
	a := course(4, models.CourseActive)
	recentlySat := unscored(a.UUID, models.KindExam, "2026-05-20") // ~12d before today, in window
	longAgo := unscored(a.UUID, models.KindExam, "2026-04-15")     // >30d before today, out of window

	d := newDash([]*models.Course{a}, []*models.Assessment{recentlySat, longAgo}, nil)
	got, _ := d.Build(context.Background())
	if len(got.UpcomingExams) != 1 || got.UpcomingExams[0].Date != "2026-05-20" {
		t.Fatalf("only the recently-sat unscored exam should appear, got %d", len(got.UpcomingExams))
	}
}

// Regression: unscored work on a completed or dropped course is not outstanding
// — those courses are off every cross-course surface. Without the status scope,
// dropping the pending date floor would pin a never-graded row from a finished
// term to the top of the card (overdue-first sort) forever.
func TestDashboard_FinishedCourse_WorkExcluded(t *testing.T) {
	active := course(4, models.CourseActive)
	done := course(3, models.CourseCompleted)
	dropped := course(3, models.CourseDropped)
	liveWork := unscored(active.UUID, models.KindAssignment, "2026-06-20")
	staleDone := unscored(done.UUID, models.KindAssignment, "2026-01-10")
	staleDropped := unscored(dropped.UUID, models.KindAssignment, "2026-02-10")

	d := newDash([]*models.Course{active, done, dropped}, []*models.Assessment{liveWork, staleDone, staleDropped}, nil)
	got, _ := d.Build(context.Background())
	if len(got.PendingAssignments) != 1 || got.PendingAssignments[0].CourseID != active.UUID {
		t.Fatalf("only the active course's work should be pending, got %d", len(got.PendingAssignments))
	}
	if got.LoadMetrics.PendingCount != 1 {
		t.Fatalf("PendingCount must exclude finished-course work, got %d", got.LoadMetrics.PendingCount)
	}
}
