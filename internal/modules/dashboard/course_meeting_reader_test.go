package dashboard

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/shared/scheduling"
)

type fakeCourseMeetings struct{ courses []CourseMeetings }

func (f fakeCourseMeetings) CourseMeetings(_ context.Context) ([]CourseMeetings, error) {
	return f.courses, nil
}

func TestCourseMeetingReader_ExpandsWeekdayToDates(t *testing.T) {
	course := uuid.New()
	src := fakeCourseMeetings{courses: []CourseMeetings{{
		CourseID: course, Label: "CS101",
		Meetings: []ClassMeeting{
			{Kind: "lecture", Day: "monday", Start: "10:00", Location: "HALL1"},
			{Kind: "tutorial", Day: "wednesday", Start: "14:00"},
		},
	}}}
	r := NewCourseMeetingReader(src)
	// 2026-06-01 is a Monday; window covers Mon 06-01, Wed 06-03, Mon 06-08.
	items, err := r.Occurrences(context.Background(), "2026-06-01", "2026-06-08", scheduling.Filter{})
	if err != nil {
		t.Fatalf("occurrences: %v", err)
	}
	// lectures on 06-01 and 06-08 (Mondays), tutorial on 06-03 (Wednesday) = 3
	if len(items) != 3 {
		t.Fatalf("want 3 class items, got %d: %+v", len(items), items)
	}
	for _, it := range items {
		if it.Kind != "class" || it.Module != "academia" || it.ID != course {
			t.Fatalf("bad class item (kind/module/id): %+v", it)
		}
	}
	// the Monday lecture carries its start time + location, dated on a Monday
	var sawMonLecture bool
	for _, it := range items {
		if it.Date == "2026-06-01" {
			if it.Time == nil || *it.Time != "10:00" {
				t.Errorf("Monday lecture must carry start time, got %v", it.Time)
			}
			sawMonLecture = true
		}
	}
	if !sawMonLecture {
		t.Error("expected a class item on Monday 2026-06-01")
	}
}

func TestCourseMeetingReader_MultiWeek_CaseInsensitive_SubtitleAndFilter(t *testing.T) {
	course := uuid.New()
	src := fakeCourseMeetings{courses: []CourseMeetings{{
		CourseID: course, Label: "CS101",
		Meetings: []ClassMeeting{
			{Kind: "lecture", Day: "Monday", Start: "10:00", Location: "HALL1"}, // mixed-case day
			{Kind: "tutorial", Day: "wednesday"},                                // no location, no start
		},
	}}}
	r := NewCourseMeetingReader(src)
	// 4-week span: Mondays 06-01,08,15,22,29 (5) + Wednesdays 06-03,10,17,24 (4) = 9
	items, err := r.Occurrences(context.Background(), "2026-06-01", "2026-06-29", scheduling.Filter{})
	if err != nil {
		t.Fatalf("occurrences: %v", err)
	}
	mondays, weds := 0, 0
	for _, it := range items {
		if it.Title != "CS101" {
			t.Fatalf("title must be the course label, got %q", it.Title)
		}
		switch it.Subtitle {
		case "lecture · HALL1":
			mondays++
			if it.Time == nil || *it.Time != "10:00" {
				t.Errorf("lecture must carry start time")
			}
		case "tutorial":
			weds++
			if it.Time != nil {
				t.Errorf("no-start tutorial must have nil time, got %v", *it.Time)
			}
		default:
			t.Fatalf("unexpected subtitle %q", it.Subtitle)
		}
	}
	if mondays != 5 || weds != 4 {
		t.Fatalf("multi-week expansion wrong: mondays=%d weds=%d (want 5,4)", mondays, weds)
	}
}

func TestCourseMeetingReader_WrongWeekdayProducesNoItem(t *testing.T) {
	src := fakeCourseMeetings{courses: []CourseMeetings{{
		CourseID: uuid.New(), Label: "X",
		Meetings: []ClassMeeting{{Kind: "lecture", Day: "friday", Start: "09:00"}},
	}}}
	r := NewCourseMeetingReader(src)
	// 2026-06-01..06-04 is Mon..Thu — no Friday in range
	items, _ := r.Occurrences(context.Background(), "2026-06-01", "2026-06-04", scheduling.Filter{})
	if items != nil {
		t.Fatalf("no matching weekday -> nil, got %+v", items)
	}
}

func TestCourseMeetingReader_NoMeetingsNoItems(t *testing.T) {
	r := NewCourseMeetingReader(fakeCourseMeetings{})
	items, err := r.Occurrences(context.Background(), "2026-06-01", "2026-06-30", scheduling.Filter{})
	if err != nil {
		t.Fatalf("occurrences: %v", err)
	}
	if items != nil {
		t.Fatalf("no courses -> nil items, got %+v", items)
	}
}
