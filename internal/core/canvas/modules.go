package canvas

import (
	"context"
	"fmt"
	"net/url"
)

// Module is a course module (a syllabus-outline section grouping items).
type Module struct {
	ID    int64        `json:"id"`
	Name  string       `json:"name"`
	Items []ModuleItem `json:"items"`
}

// ModuleItem is one entry in a module. Type is one of File, Page, Discussion,
// Assignment, Quiz, SubHeader, ExternalUrl, ExternalTool. HTMLURL points at the
// item in Canvas; ExternalURL is set only for ExternalUrl items.
type ModuleItem struct {
	ID          int64  `json:"id"`
	Title       string `json:"title"`
	Type        string `json:"type"`
	HTMLURL     string `json:"html_url"`
	ExternalURL string `json:"external_url"`
}

// ListModules returns a course's modules with their items embedded.
func (c *Client) ListModules(ctx context.Context, courseID int64) ([]Module, error) {
	q := url.Values{}
	q.Add("include[]", "items")
	return getPaginated[Module](ctx, c, fmt.Sprintf("/api/v1/courses/%d/modules", courseID), q)
}
