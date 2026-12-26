package canvas

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
)

// maxPages bounds how many pages getPaginated will follow, a safety net against
// a pathological Link chain. Canvas courses rarely exceed a handful of pages.
const maxPages = 50

// linkNextRe extracts the rel="next" URL from a Canvas Link header, e.g.
//
//	<https://canvas.instructure.com/api/v1/courses?page=2&per_page=100>; rel="next", <…>; rel="last"
var linkNextRe = regexp.MustCompile(`<([^>]+)>\s*;\s*rel="next"`)

// nextLink returns the rel="next" URL from a Link header, or "" when there is none.
func nextLink(linkHeader string) string {
	m := linkNextRe.FindStringSubmatch(linkHeader)
	if len(m) == 2 {
		return m[1]
	}
	return ""
}

// getPaginated fetches every page of a Canvas list endpoint (each page a JSON
// array of T) and concatenates them, following the Link header's rel="next".
// per_page is forced to 100 to minimise round trips.
func getPaginated[T any](ctx context.Context, c *Client, path string, query url.Values) ([]T, error) {
	if query == nil {
		query = url.Values{}
	}
	if query.Get("per_page") == "" {
		query.Set("per_page", "100")
	}

	resp, err := c.do(ctx, path, query)
	if err != nil {
		return nil, err
	}

	var out []T
	for page := 0; page < maxPages; page++ {
		var batch []T
		decErr := json.NewDecoder(resp.Body).Decode(&batch)
		link := resp.Header.Get("Link")
		resp.Body.Close()
		if decErr != nil {
			return nil, fmt.Errorf("%w: decode page %d: %v", ErrCanvas, page, decErr)
		}
		out = append(out, batch...)

		next := nextLink(link)
		if next == "" {
			return out, nil
		}
		resp, err = c.doURL(ctx, next)
		if err != nil {
			return nil, err
		}
	}
	resp.Body.Close()
	return out, nil
}
