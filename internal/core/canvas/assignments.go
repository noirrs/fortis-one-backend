package canvas

import (
	"context"
	"fmt"
	"net/url"
)

// AssignmentGroup is a weighted bucket of assignments (e.g. "Problem Sets",
// "Midterm"). GroupWeight is meaningful only when the course has
// apply_assignment_group_weights == true.
type AssignmentGroup struct {
	ID          int64        `json:"id"`
	Name        string       `json:"name"`
	GroupWeight float64      `json:"group_weight"`
	Assignments []Assignment `json:"assignments"`
}

// Assignment is one graded item. DueAt/PointsPossible/Submission are pointers
// because Canvas omits or nulls them freely (no due date, ungraded, etc.).
type Assignment struct {
	ID              int64       `json:"id"`
	Name            string      `json:"name"`
	DueAt           *string     `json:"due_at"` // RFC3339 UTC, or null
	PointsPossible  *float64    `json:"points_possible"`
	SubmissionTypes []string    `json:"submission_types"`
	IsQuiz          bool        `json:"is_quiz_assignment"`
	QuizID          *int64      `json:"quiz_id"`
	Submission      *Submission `json:"submission"` // present with include[]=submission
}

// Submission is the caller's own submission for an assignment.
type Submission struct {
	Score         *float64 `json:"score"`
	WorkflowState string   `json:"workflow_state"` // submitted|graded|unsubmitted|pending_review
	SubmittedAt   *string  `json:"submitted_at"`
}

// ListAssignmentGroups returns every assignment group for a course with its
// assignments and the caller's submission embedded on each — one call yields
// structure (group weights), items (due dates/points), and grades together.
func (c *Client) ListAssignmentGroups(ctx context.Context, courseID int64) ([]AssignmentGroup, error) {
	q := url.Values{}
	q.Add("include[]", "assignments")
	q.Add("include[]", "submission")
	return getPaginated[AssignmentGroup](ctx, c, fmt.Sprintf("/api/v1/courses/%d/assignment_groups", courseID), q)
}
