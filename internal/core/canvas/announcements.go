package canvas

import (
	"context"
	"fmt"
	"net/url"
)

// Announcement is a course announcement (a special discussion topic).
type Announcement struct {
	ID       int64   `json:"id"`
	Title    string  `json:"title"`
	Message  string  `json:"message"`  // HTML body
	HTMLURL  string  `json:"html_url"` // link to the announcement in Canvas
	PostedAt *string `json:"posted_at"`
}

// ListAnnouncements returns ALL of a course's announcements, newest first as
// Canvas orders them.
//
// It reads the course's discussion topics filtered to announcements rather than
// the /api/v1/announcements index: that index silently defaults to only the
// last 14 days (its start_date default), so it cannot return a course's full
// history. only_announcements=true on discussion_topics has no such window, and
// getPaginated walks every page. The response objects carry the same id/title/
// message/posted_at fields, so Announcement unmarshals unchanged.
func (c *Client) ListAnnouncements(ctx context.Context, courseID int64) ([]Announcement, error) {
	q := url.Values{}
	q.Add("only_announcements", "true")
	return getPaginated[Announcement](ctx, c, fmt.Sprintf("/api/v1/courses/%d/discussion_topics", courseID), q)
}
