package dashboard

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
)

type fakeMissions struct{ items []MissionRef }

func (f fakeMissions) OverdueMissions(_ context.Context, _ string) ([]MissionRef, error) {
	return f.items, nil
}

type fakeDocs struct{ items []DocRef }

func (f fakeDocs) ExpiringDocuments(_ context.Context, _ string, _ int) ([]DocRef, error) {
	return f.items, nil
}

type fakeExams struct{ items []ExamRef }

func (f fakeExams) UpcomingExams(_ context.Context, _, _ string) ([]ExamRef, error) {
	return f.items, nil
}

type fakeInjuries struct{ items []InjuryRef }

func (f fakeInjuries) ActiveInjuries(_ context.Context) ([]InjuryRef, error) { return f.items, nil }

func newAlertSvc(m []MissionRef, d []DocRef, e []ExamRef, i []InjuryRef) *AlertService {
	s := NewAlertService(fakeMissions{m}, fakeDocs{d}, fakeExams{e}, fakeInjuries{i}, time.UTC, nil)
	s.SetNow(func() time.Time { return time.Date(2026, 6, 10, 12, 0, 0, 0, time.UTC) }) // today = 2026-06-10
	return s
}

func TestAlerts_DerivesAllFourRulesWithSeverityAndSort(t *testing.T) {
	alerts, err := newAlertSvc(
		[]MissionRef{{UUID: uuid.New(), Title: "Pay rent", Date: "2026-06-01"}},
		[]DocRef{
			{UUID: uuid.New(), Title: "Passport", Expiry: "2026-05-01"}, // expired -> CRITICAL
			{UUID: uuid.New(), Title: "Visa", Expiry: "2026-06-20"},     // expiring soon -> HIGH
		},
		[]ExamRef{{UUID: uuid.New(), Title: "Midterm", Date: "2026-06-15"}},           // 5d -> HIGH
		[]InjuryRef{{UUID: uuid.New(), Name: "L hamstring", StartedAt: "2026-06-01"}}, // MED
	).Build(context.Background())
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if len(alerts) != 5 {
		t.Fatalf("want 5 alerts (1 mission + 2 docs + 1 exam + 1 injury), got %d", len(alerts))
	}
	// most severe first
	if alerts[0].Severity != "CRITICAL" || alerts[0].Module != "logistics" {
		t.Fatalf("expired doc must sort first as CRITICAL/logistics, got %+v", alerts[0])
	}
	// the last should be the only MED (injury)
	last := alerts[len(alerts)-1]
	if last.Severity != "MED" || last.Module != "athletic" {
		t.Fatalf("injury must be the MED/athletic alert last, got %+v", last)
	}
	// overdue mission carries its date as dueDate; injury has none
	var sawMissionDue, sawInjuryNilDue bool
	for _, a := range alerts {
		if a.Module == "logistics" && a.DueDate != nil && *a.DueDate == "2026-06-01" {
			sawMissionDue = true
		}
		if a.Module == "athletic" && a.DueDate == nil {
			sawInjuryNilDue = true
		}
	}
	if !sawMissionDue {
		t.Error("overdue mission alert must carry dueDate = mission date")
	}
	if !sawInjuryNilDue {
		t.Error("injury alert must have null dueDate")
	}
}

func TestAlerts_ExamSeverityBoundary(t *testing.T) {
	// today = 2026-06-10; high cutoff = today+7 = 2026-06-17 (inclusive).
	exams := []ExamRef{
		{UUID: uuid.New(), Title: "boundary", Date: "2026-06-17"}, // exactly 7d -> HIGH
		{UUID: uuid.New(), Title: "beyond", Date: "2026-06-18"},   // 8d -> MED
	}
	alerts, _ := newAlertSvc(nil, nil, exams, nil).Build(context.Background())
	got := map[string]string{}
	for _, a := range alerts {
		got[a.Title] = a.Severity
	}
	if got["boundary"] != "HIGH" {
		t.Errorf("exam exactly 7d out must be HIGH, got %q", got["boundary"])
	}
	if got["beyond"] != "MED" {
		t.Errorf("exam 8d out must be MED, got %q", got["beyond"])
	}
}

func TestAlerts_DocExpiredVsExpiringBoundary(t *testing.T) {
	// today = 2026-06-10.
	docs := []DocRef{
		{UUID: uuid.New(), Title: "today", Expiry: "2026-06-10"},     // expiring today, not yet past -> HIGH
		{UUID: uuid.New(), Title: "yesterday", Expiry: "2026-06-09"}, // already expired -> CRITICAL
	}
	alerts, _ := newAlertSvc(nil, docs, nil, nil).Build(context.Background())
	got := map[string]string{}
	for _, a := range alerts {
		// strip the "Document: " prefix
		got[a.Title] = a.Severity
	}
	if got["Document: today"] != "HIGH" {
		t.Errorf("doc expiring exactly today must be HIGH (not yet expired), got %q", got["Document: today"])
	}
	if got["Document: yesterday"] != "CRITICAL" {
		t.Errorf("doc expired before today must be CRITICAL, got %q", got["Document: yesterday"])
	}
}

func TestAlerts_ExamCarriesCourseID(t *testing.T) {
	course := uuid.New()
	exams := []ExamRef{{UUID: uuid.New(), CourseID: course, Title: "Midterm", Date: "2026-06-15"}}
	alerts, _ := newAlertSvc(nil, nil, exams, nil).Build(context.Background())
	if len(alerts) != 1 {
		t.Fatalf("want 1 exam alert, got %d", len(alerts))
	}
	if alerts[0].CourseID == nil || *alerts[0].CourseID != course.String() {
		t.Fatalf("exam alert must carry courseId %s, got %v", course, alerts[0].CourseID)
	}
}

func TestAlerts_NonExamHasNoCourseID(t *testing.T) {
	alerts, _ := newAlertSvc(
		[]MissionRef{{UUID: uuid.New(), Title: "rent", Date: "2026-06-01"}}, nil, nil,
		[]InjuryRef{{UUID: uuid.New(), Name: "knee", StartedAt: "2026-06-01"}},
	).Build(context.Background())
	if len(alerts) == 0 {
		t.Fatal("expected mission + injury alerts to be produced")
	}
	for _, a := range alerts {
		if a.CourseID != nil {
			t.Errorf("non-exam alert %q must not carry courseId, got %v", a.Title, *a.CourseID)
		}
	}
}

func TestAlerts_EmptyWhenNothingUrgent(t *testing.T) {
	alerts, err := newAlertSvc(nil, nil, nil, nil).Build(context.Background())
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if alerts != nil {
		t.Fatalf("no urgent conditions -> nil alerts (marshals to null), got %#v", alerts)
	}
}
