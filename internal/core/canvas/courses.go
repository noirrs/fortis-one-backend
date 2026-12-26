package canvas

import (
	"context"
	"fmt"
	"net/url"
)

// Course mirrors the subset of a Canvas course object Fortis consumes.
type Course struct {
	ID                int64     `json:"id"`
	Name              string    `json:"name"`
	CourseCode        string    `json:"course_code"`
	WorkflowState     string    `json:"workflow_state"`
	ApplyGroupWeights bool      `json:"apply_assignment_group_weights"`
	SyllabusBody      string    `json:"syllabus_body"` // populated only by GetCourse (include[]=syllabus_body)
	Term              *Term     `json:"term"`
	Teachers          []Teacher `json:"teachers"` // populated by GetCourse (include[]=teachers)
}

// Term is the enrollment term a course belongs to.
type Term struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// Teacher is a course instructor (from include[]=teachers).
type Teacher struct {
	DisplayName string `json:"display_name"`
}

// ListCourses returns the caller's active-enrollment courses. This is the raw
// list the lms discovery step diffs against the allowlist — it includes
// non-course shells (orientation, clubs) which the operator chooses to ignore.
func (c *Client) ListCourses(ctx context.Context) ([]Course, error) {
	q := url.Values{}
	q.Set("enrollment_state", "active")
	q.Add("include[]", "term")
	return getPaginated[Course](ctx, c, "/api/v1/courses", q)
}

// GetCourse fetches one course including its syllabus body and teachers.
func (c *Client) GetCourse(ctx context.Context, courseID int64) (Course, error) {
	q := url.Values{}
	q.Add("include[]", "syllabus_body")
	q.Add("include[]", "teachers")
	return getOne[Course](ctx, c, fmt.Sprintf("/api/v1/courses/%d", courseID), q)
}
