package canvas

import (
	"context"
	"fmt"
	"net/url"
)

// CalendarEvent is a non-assignment course event (lecture, office hours, etc.).
// Assignment due dates come through the assignments endpoint, not here.
type CalendarEvent struct {
	ID          int64   `json:"id"`
	Title       string  `json:"title"`
	StartAt     *string `json:"start_at"` // RFC3339 UTC, or null for all-day/undated
	Description string  `json:"description"`
	HTMLURL     string  `json:"html_url"` // link to the event in Canvas
}

// ListCalendarEvents returns a course's calendar events (type=event, excluding
// assignment-backed entries). all_events=true lifts the default date window.
func (c *Client) ListCalendarEvents(ctx context.Context, courseID int64) ([]CalendarEvent, error) {
	q := url.Values{}
	q.Add("context_codes[]", fmt.Sprintf("course_%d", courseID))
	q.Set("type", "event")
	q.Set("all_events", "true")
	return getPaginated[CalendarEvent](ctx, c, "/api/v1/calendar_events", q)
}
