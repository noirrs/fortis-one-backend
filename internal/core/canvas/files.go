package canvas

import (
	"context"
	"fmt"
	"net/url"
)

// File is a course file. URL is a (usually time-limited) download link.
type File struct {
	ID          int64  `json:"id"`
	DisplayName string `json:"display_name"`
	Filename    string `json:"filename"`
	URL         string `json:"url"`
}

// ListFiles returns a course's files. Note: a course may disable file access
// for students, in which case Canvas returns 403 and the caller gets ErrCanvas;
// the sync treats that as "no files" rather than a fatal error.
func (c *Client) ListFiles(ctx context.Context, courseID int64) ([]File, error) {
	return getPaginated[File](ctx, c, fmt.Sprintf("/api/v1/courses/%d/files", courseID), url.Values{})
}
