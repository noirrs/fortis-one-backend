package models

import (
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/shared/models"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
)

func CourseCollection() string { return "courses" }

const courseTimeLayout = "15:04"

// SourceLMS tags a Course, Assessment, or embedded row (Resource,
// GradeComponent, IntelNote) that originated from a Canvas LMS sync. The
// zero value ("") means operator-authored. Sync overwrites/replaces only
// SourceLMS data and never touches operator-authored data — this is what
// lets a re-sync preserve the operator's study protocol, intel, priorities,
// and hand-added components/resources. See the lms module.
const SourceLMS = "lms"

// CourseStatus is the enrollment lifecycle of a course.
type CourseStatus string

const (
	CoursePlanned    CourseStatus = "planned"
	CourseWaitlisted CourseStatus = "waitlisted"
	CourseActive     CourseStatus = "active"
	CourseCompleted  CourseStatus = "completed"
	CourseDropped    CourseStatus = "dropped"
)

func ValidCourseStatus(s CourseStatus) bool {
	switch s {
	case CoursePlanned, CourseWaitlisted, CourseActive, CourseCompleted, CourseDropped:
		return true
	default:
		return false
	}
}

var validDays = map[string]bool{
	"monday": true, "tuesday": true, "wednesday": true, "thursday": true,
	"friday": true, "saturday": true, "sunday": true,
}

// MeetingKind names what a weekly class meeting is. Self-study sessions
// (StudyBlock) and non-class team meetings (GroundOps) are separate concepts —
// this enum covers only scheduled class contact types.
type MeetingKind string

const (
	MeetingLecture   MeetingKind = "lecture"
	MeetingTutorial  MeetingKind = "tutorial"
	MeetingPractical MeetingKind = "practical"
	MeetingSeminar   MeetingKind = "seminar"
	MeetingOther     MeetingKind = "other"
)

func ValidMeetingKind(k MeetingKind) bool {
	switch k {
	case MeetingLecture, MeetingTutorial, MeetingPractical, MeetingSeminar, MeetingOther:
		return true
	default:
		return false
	}
}

// Meeting is a static weekly class meeting (display-only; not materialized).
type Meeting struct {
	Kind     MeetingKind `bson:"kind" json:"kind"`   // lecture|tutorial|practical|seminar|other
	Day      string      `bson:"day" json:"day"`     // "monday".."sunday"
	Start    string      `bson:"start" json:"start"` // "HH:MM" 24h
	End      string      `bson:"end" json:"end"`     // "HH:MM" 24h
	Location string      `bson:"location,omitempty" json:"location,omitempty"`
}

// Resource is a course link/material. Source is "" for operator-authored rows
// and SourceLMS for synced ones (see SourceLMS).
type Resource struct {
	Title  string `bson:"title" json:"title"`
	URL    string `bson:"url" json:"url"`
	Kind   string `bson:"kind,omitempty" json:"kind,omitempty"` // syllabus|link|textbook|file|module|other
	Source string `bson:"source,omitempty" json:"source,omitempty"`
}

// GradeComponent is a non-dated graded item (participation, quiz average) that
// contributes to the course's running grade. Weight is a relative percentage.
// UUID is a stable per-row id assigned server-side (see Course.EnsureEmbeddedIDs)
// so clients can key/edit/delete rows without relying on array position.
type GradeComponent struct {
	UUID   uuid.UUID `bson:"uuid" json:"uuid"`
	Name   string    `bson:"name" json:"name"`
	Weight float64   `bson:"weight" json:"weight"`
	Score  *float64  `bson:"score,omitempty" json:"score,omitempty"` // nil = ungraded
	// Source is "" for operator-authored rows and SourceLMS for rows synced
	// from a Canvas assignment group (recomputed every sync).
	Source string `bson:"source,omitempty" json:"source,omitempty"`
}

// Topic is one entry in a course's syllabus/confidence tracker. Confidence is 1-5.
type Topic struct {
	UUID       uuid.UUID `bson:"uuid" json:"uuid"`
	Week       int       `bson:"week" json:"week"`
	Title      string    `bson:"title" json:"title"`
	Confidence int       `bson:"confidence" json:"confidence"` // 1-5
}

// Tactic is one actionable study tactic inside a StudyProtocol.
type Tactic struct {
	UUID uuid.UUID `bson:"uuid" json:"uuid"`
	Text string    `bson:"text" json:"text"`
}

// StudyProtocol is the per-course "how to study" plan.
type StudyProtocol struct {
	Method        string   `bson:"method,omitempty" json:"method,omitempty"`
	WeeklyTargetH float64  `bson:"weeklyTargetH,omitempty" json:"weeklyTargetH,omitempty"`
	Tactics       []Tactic `bson:"tactics,omitempty" json:"tactics,omitempty"`
}

// IntelKind is what an IntelNote *is*, distinct from Source (who owns it). It
// lets a consumer split a synced feed by type — announcements vs. calendar
// events — without selecting on the note's text (a "📢 " prefix is a label, not
// a flag). "" means an unclassified operator note, treated as IntelKindNote.
type IntelKind string

const (
	IntelKindNote         IntelKind = "note"         // operator-authored freeform note
	IntelKindAnnouncement IntelKind = "announcement" // synced Canvas announcement
	IntelKindEvent        IntelKind = "event"        // synced Canvas calendar event
)

// ValidIntelKind accepts the known kinds and "" (an unclassified note), so
// existing rows and operator notes that omit the field stay valid.
func ValidIntelKind(k IntelKind) bool {
	switch k {
	case "", IntelKindNote, IntelKindAnnouncement, IntelKindEvent:
		return true
	default:
		return false
	}
}

// IntelNote is a freeform note about a course ("drops lowest PS", "open-book midterm").
// Source is "" for operator-authored notes and SourceLMS for synced ones
// (announcements, calendar events). Kind says which it is (see IntelKind).
type IntelNote struct {
	UUID uuid.UUID `bson:"uuid" json:"uuid"`
	Text string    `bson:"text" json:"text"`
	Kind IntelKind `bson:"kind,omitempty" json:"kind,omitempty"`
	// URL links a synced note back to its source (the Canvas announcement/event).
	// Empty for operator notes. Stored only when it is an http(s) URL.
	URL    string `bson:"url,omitempty" json:"url,omitempty"`
	Source string `bson:"source,omitempty" json:"source,omitempty"`
}

// Course is a catalog entry. Exams/assignments are separate Assessment
// milestone documents referencing this course by uuid. CurrentGrade is derived
// at read time (weighted avg over scored assessments + scored components) and
// never persisted.
type Course struct {
	models.BaseModel `bson:",inline"`
	Name             string           `bson:"name" json:"name"`
	Code             string           `bson:"code" json:"code"`
	Term             string           `bson:"term" json:"term"`
	Instructor       string           `bson:"instructor,omitempty" json:"instructor,omitempty"`
	Credits          *float64         `bson:"credits,omitempty" json:"credits,omitempty"`
	Color            string           `bson:"color,omitempty" json:"color,omitempty"`
	Status           CourseStatus     `bson:"status" json:"status"`
	Schedule         []Meeting        `bson:"schedule,omitempty" json:"schedule,omitempty"`
	Resources        []Resource       `bson:"resources,omitempty" json:"resources,omitempty"`
	Components       []GradeComponent `bson:"components,omitempty" json:"components,omitempty"`

	// TargetGrade (0-100) is the goal the grade-scenario solver back-solves against.
	TargetGrade *float64 `bson:"targetGrade,omitempty" json:"targetGrade,omitempty"`
	// Topics is the per-course syllabus/confidence tracker.
	Topics []Topic `bson:"topics,omitempty" json:"topics,omitempty"`
	// Study is the per-course study protocol.
	Study *StudyProtocol `bson:"study,omitempty" json:"study,omitempty"`
	// Intel holds freeform course notes.
	Intel []IntelNote `bson:"intel,omitempty" json:"intel,omitempty"`

	// Source/ExternalID tie this course to an external system. Source is ""
	// for an operator-created course and SourceLMS when it was imported from
	// Canvas; ExternalID is then the Canvas course id (as a string). Together
	// they are the upsert key for sync. See SourceLMS.
	Source     string `bson:"source,omitempty" json:"source,omitempty"`
	ExternalID string `bson:"externalId,omitempty" json:"externalId,omitempty"`

	// CurrentGrade is derived at read time and never persisted.
	CurrentGrade *float64 `bson:"-" json:"currentGrade,omitempty"`
}

// EnsureEmbeddedIDs assigns a fresh UUID to any embedded row that lacks one
// (Components, Topics, Study.Tactics, Intel). Existing ids are preserved, so it
// is safe to call on every create and update: new rows get ids, kept rows keep
// theirs across a wholesale array replace.
func (c *Course) EnsureEmbeddedIDs() {
	for i := range c.Components {
		if c.Components[i].UUID == uuid.Nil {
			c.Components[i].UUID = uuid.New()
		}
	}
	for i := range c.Topics {
		if c.Topics[i].UUID == uuid.Nil {
			c.Topics[i].UUID = uuid.New()
		}
	}
	if c.Study != nil {
		for i := range c.Study.Tactics {
			if c.Study.Tactics[i].UUID == uuid.Nil {
				c.Study.Tactics[i].UUID = uuid.New()
			}
		}
	}
	for i := range c.Intel {
		if c.Intel[i].UUID == uuid.Nil {
			c.Intel[i].UUID = uuid.New()
		}
	}
}

func (c *Course) Validate() error {
	if strings.TrimSpace(c.Name) == "" {
		return fmt.Errorf("name required: %w", errs.ErrInvalidInput)
	}
	if strings.TrimSpace(c.Code) == "" {
		return fmt.Errorf("code required: %w", errs.ErrInvalidInput)
	}
	if !ValidCourseStatus(c.Status) {
		return fmt.Errorf("status %q: %w", c.Status, errs.ErrInvalidInput)
	}
	for _, m := range c.Schedule {
		if !ValidMeetingKind(m.Kind) {
			return fmt.Errorf("meeting kind %q: %w", m.Kind, errs.ErrInvalidInput)
		}
		if !validDays[m.Day] {
			return fmt.Errorf("meeting day %q: %w", m.Day, errs.ErrInvalidInput)
		}
		st, err := time.Parse(courseTimeLayout, m.Start)
		if err != nil {
			return fmt.Errorf("meeting start %q: %w", m.Start, errs.ErrInvalidInput)
		}
		en, err := time.Parse(courseTimeLayout, m.End)
		if err != nil {
			return fmt.Errorf("meeting end %q: %w", m.End, errs.ErrInvalidInput)
		}
		if !st.Before(en) {
			return fmt.Errorf("meeting end %q must be after start %q: %w", m.End, m.Start, errs.ErrInvalidInput)
		}
	}
	for _, g := range c.Components {
		if strings.TrimSpace(g.Name) == "" {
			return fmt.Errorf("component name required: %w", errs.ErrInvalidInput)
		}
		if g.Weight <= 0 {
			return fmt.Errorf("component weight must be > 0: %w", errs.ErrInvalidInput)
		}
		if g.Score != nil && *g.Score < 0 {
			return fmt.Errorf("component score must be >= 0: %w", errs.ErrInvalidInput)
		}
	}
	if c.TargetGrade != nil && (*c.TargetGrade < 0 || *c.TargetGrade > 100) {
		return fmt.Errorf("targetGrade must be in 0..100: %w", errs.ErrInvalidInput)
	}
	for _, tp := range c.Topics {
		if strings.TrimSpace(tp.Title) == "" {
			return fmt.Errorf("topic title required: %w", errs.ErrInvalidInput)
		}
		if tp.Confidence < 1 || tp.Confidence > 5 {
			return fmt.Errorf("topic confidence must be in 1..5: %w", errs.ErrInvalidInput)
		}
	}
	if c.Study != nil {
		if c.Study.WeeklyTargetH < 0 {
			return fmt.Errorf("study weeklyTargetH must be >= 0: %w", errs.ErrInvalidInput)
		}
		for _, tac := range c.Study.Tactics {
			if strings.TrimSpace(tac.Text) == "" {
				return fmt.Errorf("study tactic text required: %w", errs.ErrInvalidInput)
			}
		}
	}
	for _, in := range c.Intel {
		if strings.TrimSpace(in.Text) == "" {
			return fmt.Errorf("intel text required: %w", errs.ErrInvalidInput)
		}
		if !ValidIntelKind(in.Kind) {
			return fmt.Errorf("intel kind %q invalid: %w", in.Kind, errs.ErrInvalidInput)
		}
	}
	return nil
}
