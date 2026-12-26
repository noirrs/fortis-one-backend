package dashboard

import (
	"context"
	"sort"
	"time"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/shared/logging"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
)

// Derivation windows (hardcoded fallbacks; the future Settings module owns these).
const (
	docExpiringWithinDays  = 30
	examUpcomingWithinDays = 14
	examHighWithinDays     = 7
)

// Alert is a derived, non-persisted cross-module alert. Shape matches the
// frontend contract: id/severity/module/title/detail/action/dueDate. DueDate is
// nullable and has NO omitempty so nil marshals to explicit JSON null.
type Alert struct {
	ID       string        `json:"id"`
	Severity string        `json:"severity"` // CRITICAL | HIGH | MED | LOW
	Module   domain.Module `json:"module"`
	Title    string        `json:"title"`
	Detail   string        `json:"detail"`
	Action   string        `json:"action"`
	DueDate  *string       `json:"dueDate"`
	// CourseID is set only on exam alerts, so the frontend can render the
	// course code and deep-link without a name lookup here. Absent otherwise.
	CourseID *string `json:"courseId,omitempty"`
}

// --- neutral DTOs returned by the per-module sources (adapters live in bootstrap) ---

type MissionRef struct {
	UUID  uuid.UUID
	Title string
	Date  string // "YYYY-MM-DD"
}
type DocRef struct {
	UUID   uuid.UUID
	Title  string
	Expiry string // "YYYY-MM-DD"
}
type ExamRef struct {
	UUID     uuid.UUID
	CourseID uuid.UUID
	Title    string
	Date     string // "YYYY-MM-DD"
}
type InjuryRef struct {
	UUID      uuid.UUID
	Name      string
	StartedAt string
}

// --- per-rule sources (narrow interfaces; satisfied by bootstrap adapters over the module repos) ---

type MissionSource interface {
	OverdueMissions(ctx context.Context, today string) ([]MissionRef, error)
}
type DocumentSource interface {
	ExpiringDocuments(ctx context.Context, today string, withinDays int) ([]DocRef, error)
}
type ExamSource interface {
	UpcomingExams(ctx context.Context, from, to string) ([]ExamRef, error)
}
type InjurySource interface {
	ActiveInjuries(ctx context.Context) ([]InjuryRef, error)
}

// AlertService derives alerts on demand from the four sources. Read-only; no storage.
type AlertService struct {
	missions MissionSource
	docs     DocumentSource
	exams    ExamSource
	injuries InjurySource
	logger   *logging.Logger
	now      func() time.Time
	loc      *time.Location
}

func NewAlertService(missions MissionSource, docs DocumentSource, exams ExamSource, injuries InjurySource, loc *time.Location, logger *logging.Logger) *AlertService {
	if loc == nil {
		loc = time.UTC
	}
	return &AlertService{missions: missions, docs: docs, exams: exams, injuries: injuries, logger: logger, now: time.Now, loc: loc}
}

func (s *AlertService) SetNow(f func() time.Time) { s.now = f }

var severityRank = map[string]int{"CRITICAL": 0, "HIGH": 1, "MED": 2, "LOW": 3}

// Build derives the current alert list, most-severe first. nil when nothing is
// urgent (→ JSON null).
func (s *AlertService) Build(ctx context.Context) ([]Alert, error) {
	now := s.now().In(s.loc) // computed once so today/to/high can't straddle midnight
	today := now.Format(alertLayout)
	var out []Alert

	// 1. Overdue Ground Ops missions.
	missions, err := s.missions.OverdueMissions(ctx, today)
	if err != nil {
		return nil, err
	}
	for _, m := range missions {
		d := m.Date
		out = append(out, Alert{
			ID: "mission-overdue:" + m.UUID.String(), Severity: "HIGH", Module: domain.ModuleLogistics,
			Title: "Overdue: " + m.Title, Detail: "A pending task is past its date.", Action: "Complete or reschedule", DueDate: &d,
		})
	}

	// 2. Documents expiring / expired.
	docs, err := s.docs.ExpiringDocuments(ctx, today, docExpiringWithinDays)
	if err != nil {
		return nil, err
	}
	for _, d := range docs {
		sev := "HIGH"
		detail := "Expires soon."
		if d.Expiry < today {
			sev, detail = "CRITICAL", "Already expired."
		}
		exp := d.Expiry
		out = append(out, Alert{
			ID: "doc-expiring:" + d.UUID.String(), Severity: sev, Module: domain.ModuleLogistics,
			Title: "Document: " + d.Title, Detail: detail, Action: "Renew", DueDate: &exp,
		})
	}

	// 3. Upcoming exams/assessments.
	to := now.AddDate(0, 0, examUpcomingWithinDays).Format(alertLayout)
	high := now.AddDate(0, 0, examHighWithinDays).Format(alertLayout)
	exams, err := s.exams.UpcomingExams(ctx, today, to)
	if err != nil {
		return nil, err
	}
	for _, e := range exams {
		sev := "MED"
		if e.Date <= high {
			sev = "HIGH"
		}
		date := e.Date
		var courseID *string
		if e.CourseID != uuid.Nil {
			cid := e.CourseID.String()
			courseID = &cid
		}
		out = append(out, Alert{
			ID: "exam-upcoming:" + e.UUID.String(), Severity: sev, Module: domain.ModuleAcademia,
			Title: e.Title, Detail: "Assessment approaching.", Action: "Study / prepare", DueDate: &date, CourseID: courseID,
		})
	}

	// 4. Active injuries.
	injuries, err := s.injuries.ActiveInjuries(ctx)
	if err != nil {
		return nil, err
	}
	for _, i := range injuries {
		out = append(out, Alert{
			ID: "injury-active:" + i.UUID.String(), Severity: "MED", Module: domain.ModuleAthletic,
			Title: "Active injury: " + i.Name, Detail: "An injury is still active.", Action: "Log recovery / rest", DueDate: nil,
		})
	}

	sort.SliceStable(out, func(i, j int) bool {
		return severityRank[out[i].Severity] < severityRank[out[j].Severity]
	})
	return out, nil
}

const alertLayout = "2006-01-02"
