package bootstrap

import (
	"context"
	"time"

	"github.com/noirrs/fortis-one-backend/internal/modules/academia"
	academiamodels "github.com/noirrs/fortis-one-backend/internal/modules/academia/models"
	athletic "github.com/noirrs/fortis-one-backend/internal/modules/athletic"
	"github.com/noirrs/fortis-one-backend/internal/modules/dashboard"
	"github.com/noirrs/fortis-one-backend/internal/modules/logistics"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
)

// Adapters bridging the dashboard AlertService's narrow per-rule sources to the
// real module repositories. They live in bootstrap (which already imports every
// module) so the dashboard package stays decoupled from the module models — the
// same no-import-cycle pattern as the macros MacroReader adapter.

const adpLayout = "2006-01-02"

func adpShift(d string, days int) string {
	t, err := time.Parse(adpLayout, d)
	if err != nil {
		return d
	}
	return t.AddDate(0, 0, days).Format(adpLayout)
}

type missionAlertSource struct{ repo logistics.MissionRepository }

func (a missionAlertSource) OverdueMissions(ctx context.Context, today string) ([]dashboard.MissionRef, error) {
	// pending missions dated on/before yesterday = overdue. No lower bound by
	// design: a task stays "overdue" until it's done or rescheduled, however old.
	ms, err := a.repo.List(ctx, logistics.MissionQuery{Status: domain.StatusPending, To: adpShift(today, -1)})
	if err != nil {
		return nil, err
	}
	out := make([]dashboard.MissionRef, 0, len(ms))
	for _, m := range ms {
		out = append(out, dashboard.MissionRef{UUID: m.UUID, Title: m.Title, Date: m.Date})
	}
	return out, nil
}

type docAlertSource struct{ repo logistics.DocumentRepository }

func (a docAlertSource) ExpiringDocuments(ctx context.Context, today string, withinDays int) ([]dashboard.DocRef, error) {
	ds, err := a.repo.List(ctx, logistics.DocumentQuery{})
	if err != nil {
		return nil, err
	}
	cutoff := adpShift(today, withinDays)
	var out []dashboard.DocRef
	for _, d := range ds {
		if d.Date != "" && d.Date <= cutoff { // expiry on/before today+within (includes already expired)
			out = append(out, dashboard.DocRef{UUID: d.UUID, Title: d.Title, Expiry: d.Date})
		}
	}
	return out, nil
}

type examAlertSource struct{ repo academia.AssessmentRepository }

func (a examAlertSource) UpcomingExams(ctx context.Context, from, to string) ([]dashboard.ExamRef, error) {
	as, err := a.repo.List(ctx, academia.AssessmentQuery{Kind: academiamodels.KindExam, From: from, To: to})
	if err != nil {
		return nil, err
	}
	out := make([]dashboard.ExamRef, 0, len(as))
	for _, e := range as {
		out = append(out, dashboard.ExamRef{UUID: e.UUID, CourseID: e.CourseID, Title: e.Title, Date: e.Date})
	}
	return out, nil
}

// courseMeetingSource reads straight from the course REPOSITORY (not the
// service) so it skips the per-course grade N+1 the calendar never needs, and
// filters active courses in Mongo.
type courseMeetingSource struct{ repo academia.CourseRepository }

func (a courseMeetingSource) CourseMeetings(ctx context.Context) ([]dashboard.CourseMeetings, error) {
	cs, err := a.repo.List(ctx, academia.CourseQuery{Status: academiamodels.CourseActive})
	if err != nil {
		return nil, err
	}
	var out []dashboard.CourseMeetings
	for _, c := range cs {
		if len(c.Schedule) == 0 {
			continue
		}
		label := c.Code
		if label == "" {
			label = c.Name
		}
		ms := make([]dashboard.ClassMeeting, 0, len(c.Schedule))
		for _, m := range c.Schedule {
			ms = append(ms, dashboard.ClassMeeting{Kind: string(m.Kind), Day: m.Day, Start: m.Start, Location: m.Location})
		}
		out = append(out, dashboard.CourseMeetings{CourseID: c.UUID, Label: label, Meetings: ms})
	}
	return out, nil
}

type injuryAlertSource struct{ repo athletic.InjuryRepository }

func (a injuryAlertSource) ActiveInjuries(ctx context.Context) ([]dashboard.InjuryRef, error) {
	is, err := a.repo.List(ctx, "ACTIVE")
	if err != nil {
		return nil, err
	}
	out := make([]dashboard.InjuryRef, 0, len(is))
	for _, i := range is {
		out = append(out, dashboard.InjuryRef{UUID: i.UUID, Name: i.Name, StartedAt: i.StartedAt})
	}
	return out, nil
}
