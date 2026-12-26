package academia

import (
	"context"
	"time"

	"github.com/noirrs/fortis-one-backend/internal/modules/academia/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/logging"
)

// reader interfaces (satisfied by *CourseService, AssessmentRepository, StudySessionRepository).
type courseLister interface {
	ListCourses(ctx context.Context, q CourseQuery) ([]*models.Course, error)
}
type assessmentLister interface {
	List(ctx context.Context, q AssessmentQuery) ([]*models.Assessment, error)
}
type sessionLister interface {
	List(ctx context.Context, q StudySessionQuery) ([]*models.StudySession, error)
}

// ScheduleItem is one flattened course meeting for the weekly schedule.
type ScheduleItem struct {
	CourseID   string `json:"courseId"`
	CourseName string `json:"courseName"`
	Kind       string `json:"kind"`
	Day        string `json:"day"`
	Start      string `json:"start"`
	End        string `json:"end"`
	Location   string `json:"location,omitempty"`
}

// LoadMetrics summarizes the academic load.
type LoadMetrics struct {
	ActiveCourses    int     `json:"activeCourses"`
	TotalCredits     float64 `json:"totalCredits"`
	PendingCount     int     `json:"pendingCount"`
	StudyHoursTarget float64 `json:"studyHoursTarget"`
	StudyHoursLogged float64 `json:"studyHoursLogged"`
}

// AcademiaDashboard is the on-demand academia overview.
type AcademiaDashboard struct {
	Courses            []*models.Course     `json:"courses"`
	UpcomingExams      []*models.Assessment `json:"upcomingExams"`
	PendingAssignments []*models.Assessment `json:"pendingAssignments"`
	WeeklySchedule     []ScheduleItem       `json:"weeklySchedule"`
	GPA                *float64             `json:"gpa"`
	LoadMetrics        LoadMetrics          `json:"loadMetrics"`
}

// DashboardService aggregates the academia overview from courses, assessments,
// and study sessions. Read-only; no persistence.
type DashboardService struct {
	courses     courseLister
	assessments assessmentLister
	sessions    sessionLister
	logger      *logging.Logger
	now         func() time.Time
	loc         *time.Location
}

func NewDashboardService(courses courseLister, assessments assessmentLister, sessions sessionLister, loc *time.Location, logger *logging.Logger) *DashboardService {
	if loc == nil {
		loc = time.UTC
	}
	return &DashboardService{courses: courses, assessments: assessments, sessions: sessions, logger: logger, now: time.Now, loc: loc}
}

func (s *DashboardService) SetNow(f func() time.Time) { s.now = f }

// Build computes the academia dashboard as of the service clock's "today".
func (s *DashboardService) Build(ctx context.Context) (*AcademiaDashboard, error) {
	now := s.now().In(s.loc)
	in30 := now.AddDate(0, 0, 30).Format(assessLayout)
	in30Back := now.AddDate(0, 0, -30).Format(assessLayout)
	weekStart, weekEnd := weekBounds(now)

	courses, err := s.courses.ListCourses(ctx, CourseQuery{})
	if err != nil {
		return nil, err
	}
	all, err := s.assessments.List(ctx, AssessmentQuery{})
	if err != nil {
		return nil, err
	}

	byCourse := map[string][]*models.Assessment{}
	for _, a := range all {
		byCourse[a.CourseID.String()] = append(byCourse[a.CourseID.String()], a)
	}

	var gradeNum, gradeDen float64
	load := LoadMetrics{}
	current := map[string]bool{} // courses whose unscored work still counts as outstanding
	for _, c := range courses {
		c.CurrentGrade = computeGrade(c, byCourse[c.UUID.String()])
		if isCurrentStatus(c.Status) {
			current[c.UUID.String()] = true
		}
		if c.Status == models.CourseActive {
			load.ActiveCourses++
			if c.Credits != nil {
				load.TotalCredits += *c.Credits
			}
			if c.Study != nil {
				load.StudyHoursTarget += c.Study.WeeklyTargetH
			}
		}
		// GPA counts a real standing: completed and in-progress courses, but not
		// a dropped course's partial mark (a part-grade off a few components is
		// not a result). Credits must be present and positive to weight by them.
		if c.Status != models.CourseDropped && c.CurrentGrade != nil && c.Credits != nil && *c.Credits > 0 {
			gradeNum += *c.CurrentGrade * *c.Credits
			gradeDen += *c.Credits
		}
	}
	var gpa *float64
	if gradeDen > 0 {
		v := gradeNum / gradeDen
		gpa = &v
	}

	var upcoming, pending []*models.Assessment
	for _, a := range all {
		// A score is proof the work happened (a 0 is a mark, not an absence), so
		// a scored assessment is neither upcoming nor pending — whatever its date.
		// This guard is why a midterm already sat and graded stops counting down.
		if a.Score != nil {
			continue
		}
		// Only courses that are still current (active/waitlisted/planned) have
		// outstanding work. Without this, an unscored row on a dropped or
		// completed course would be pending forever — and, since pending has no
		// date floor and the card sorts overdue-first, would sort above work
		// actually due. These courses are already off every cross-course surface.
		if !current[a.CourseID.String()] {
			continue
		}
		switch a.Kind {
		case models.KindExam, models.KindQuiz:
			// Sit-down assessments feed the countdown card on a mirrored ±30d
			// window. Forward is the countdown; backward surfaces a sitting
			// already sat but not yet marked (the operator's cue to enter the
			// score). The card stays bounded so an exam nobody ever scores can't
			// squat forever — the unbounded ledger is /academia/exams.
			if a.Date >= in30Back && a.Date <= in30 {
				upcoming = append(upcoming, a)
			}
		default:
			// Submitted work — assignment, project, other, and any kind added
			// later. Pending whenever unscored, regardless of date: overdue work
			// is still outstanding (and the most urgent), so the card's "Nothing
			// outstanding" empty state only shows when nothing genuinely remains.
			// The default case means a new kind is never silently dropped.
			pending = append(pending, a)
		}
	}
	load.PendingCount = len(pending)

	var schedule []ScheduleItem
	for _, c := range courses {
		for _, m := range c.Schedule {
			schedule = append(schedule, ScheduleItem{
				CourseID: c.UUID.String(), CourseName: c.Name, Kind: string(m.Kind),
				Day: m.Day, Start: m.Start, End: m.End, Location: m.Location,
			})
		}
	}

	sessions, err := s.sessions.List(ctx, StudySessionQuery{From: weekStart, To: weekEnd})
	if err != nil {
		return nil, err
	}
	for _, sess := range sessions {
		if sess.Status == "done" && sess.HoursLogged != nil {
			load.StudyHoursLogged += *sess.HoursLogged
		}
	}

	return &AcademiaDashboard{
		Courses: courses, UpcomingExams: upcoming, PendingAssignments: pending,
		WeeklySchedule: schedule, GPA: gpa, LoadMetrics: load,
	}, nil
}

// isCurrentStatus reports whether a course's unscored work still counts as
// outstanding on the dashboard. It mirrors the frontend's isCurrent
// (active | waitlisted | planned); completed and dropped courses are excluded.
func isCurrentStatus(s models.CourseStatus) bool {
	switch s {
	case models.CoursePlanned, models.CourseWaitlisted, models.CourseActive:
		return true
	default:
		return false
	}
}

// weekBounds returns the Monday..Sunday (inclusive) YYYY-MM-DD bounds of the
// week containing t.
func weekBounds(t time.Time) (string, string) {
	offset := (int(t.Weekday()) + 6) % 7 // Monday=0 ... Sunday=6
	monday := t.AddDate(0, 0, -offset)
	sunday := monday.AddDate(0, 0, 6)
	return monday.Format(assessLayout), sunday.Format(assessLayout)
}
