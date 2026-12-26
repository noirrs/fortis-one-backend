package dashboard

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/shared/scheduling"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
)

// ClassMeeting is one weekly course meeting (a day-of-week recurrence, not a
// dated event). Day is lowercase "monday".."sunday".
type ClassMeeting struct {
	Kind     string
	Day      string
	Start    string // "HH:MM"
	Location string
}

// CourseMeetings is one course's weekly meeting pattern. Label is the course
// code (or name); CourseID is the link target for the calendar item.
type CourseMeetings struct {
	CourseID uuid.UUID
	Label    string
	Meetings []ClassMeeting
}

// CourseMeetingSource supplies active courses' weekly meetings (adapter over
// the academia course repo, wired in bootstrap — no import cycle).
type CourseMeetingSource interface {
	CourseMeetings(ctx context.Context) ([]CourseMeetings, error)
}

// CourseMeetingReader projects weekly course meetings into dated calendar items
// (kind "class") within the query window, so lectures/tutorials/practicals show
// on the unified calendar. Implements scheduling.OccurrenceReader.
type CourseMeetingReader struct{ src CourseMeetingSource }

func NewCourseMeetingReader(src CourseMeetingSource) *CourseMeetingReader {
	return &CourseMeetingReader{src: src}
}

func (r *CourseMeetingReader) Occurrences(ctx context.Context, from, to string, _ scheduling.Filter) ([]scheduling.CalendarItem, error) {
	start, err := time.Parse(calLayout, from)
	if err != nil {
		return nil, err
	}
	end, err := time.Parse(calLayout, to)
	if err != nil {
		return nil, err
	}
	courses, err := r.src.CourseMeetings(ctx)
	if err != nil {
		return nil, err
	}
	var out []scheduling.CalendarItem
	for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
		weekday := strings.ToLower(d.Weekday().String()) // "monday".."sunday"
		date := d.Format(calLayout)
		for _, c := range courses {
			for _, m := range c.Meetings {
				if !strings.EqualFold(m.Day, weekday) {
					continue
				}
				subtitle := m.Kind
				if m.Location != "" {
					subtitle = m.Kind + " · " + m.Location
				}
				var tm *string
				if m.Start != "" {
					s := m.Start
					tm = &s
				}
				out = append(out, scheduling.CalendarItem{
					ID: c.CourseID, Date: date, Time: tm, Title: c.Label, Subtitle: subtitle,
					Module: domain.ModuleAcademia, Kind: "class",
				})
			}
		}
	}
	return out, nil
}
