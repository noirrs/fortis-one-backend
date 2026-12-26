package lms

import (
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/core/canvas"
	"github.com/noirrs/fortis-one-backend/internal/modules/academia"
	acadmodels "github.com/noirrs/fortis-one-backend/internal/modules/academia/models"
)

// Projection tuning.
const (
	maxCalendarItems = 20           // course calendar events kept as intel
	dueDateLayout    = "2006-01-02" // academia Assessment date format
	// intelTextMax is a GENEROUS per-note ceiling that exists only to bound the
	// Course document size — not to preview. The full announcement/event body is
	// stored and the client decides how much to show; truncating at sync time is
	// lossy (the operator can't expand what was never stored). Measured in runes.
	intelTextMax = 8000
	// maxIntelBytes bounds the TOTAL stored announcement text per course. Count is
	// unbounded (we pull the full history), so the per-note ceiling alone does not
	// bound the Course document, which has Mongo's 16MB hard limit — exceeding it
	// would fail the whole course's sync write. Generous enough that a real
	// course keeps every announcement; only a pathological history is clipped,
	// newest-first (Canvas order).
	maxIntelBytes = 512 * 1024
)

// --- security helpers: Canvas content is untrusted (instructor- or peer-authored
// HTML and URLs) and the frontend renders it, so we never persist raw HTML and
// never persist a non-http(s) URL. These close the stored-XSS / url-injection
// surface at the projection boundary. ---

var htmlTagRe = regexp.MustCompile(`<[^>]*>`)
var angleRe = regexp.MustCompile(`[<>]`)
var wsRe = regexp.MustCompile(`\s+`)

// htmlToText reduces untrusted HTML to plain text safe to store and render
// verbatim, guaranteeing no '<' or '>' survives into the output.
//
// Order is security-critical. Entities are decoded FIRST, then tags are
// stripped. Decoding last (the previous order) reintroduced live markup into
// already-stripped text: an entity-encoded payload like "&lt;script&gt;…"
// passes the tag stripper untouched (it holds no real tags yet), and the later
// unescape turns it back into a real "<script>…" — a sanitizer-order XSS. By
// decoding first, such a payload becomes a real tag and is caught by the
// stripper. A final angle-bracket sweep removes any residual '<'/'>' left by
// malformed or unbalanced markup (e.g. "<script" with no closing '>', which the
// tag regex cannot match), so nothing can be reparsed as markup downstream.
func htmlToText(s string) string {
	s = html.UnescapeString(s)
	s = htmlTagRe.ReplaceAllString(s, " ")
	s = angleRe.ReplaceAllString(s, " ")
	s = wsRe.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}

// safeURL returns raw only if it is an absolute http/https URL; otherwise "".
// This drops javascript:, data:, vbscript:, and relative/garbage URLs.
func safeURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
		return raw
	default:
		return ""
	}
}

// clampText returns s unchanged unless it exceeds intelTextMax runes, in which
// case it is cut on a RUNE boundary (never mid-rune — bodies carry curly quotes,
// em dashes and emoji) with an ellipsis. The ceiling is a document-size guard,
// not a preview: it almost never fires for a real announcement.
func clampText(s string) string {
	if utf8.RuneCountInString(s) <= intelTextMax {
		return s
	}
	return strings.TrimSpace(string([]rune(s)[:intelTextMax])) + "…"
}

// --- course projection ---

// projectCourse maps a fetched Canvas course and its related resources into the
// academia ExternalCourse the sink upserts. baseURL is the Canvas host, used to
// build the syllabus link (we link to the syllabus page rather than storing its
// HTML body). Every embedded row is tagged SourceLMS by the sink.
func projectCourse(
	c canvas.Course,
	groups []canvas.AssignmentGroup,
	files []canvas.File,
	modules []canvas.Module,
	anns []canvas.Announcement,
	events []canvas.CalendarEvent,
	baseURL string,
	loc *time.Location,
) academia.ExternalCourse {
	term := ""
	if c.Term != nil {
		term = c.Term.Name
	}
	ext := academia.ExternalCourse{
		Source:     acadmodels.SourceLMS,
		ExternalID: fmt.Sprintf("%d", c.ID),
		Name:       strings.TrimSpace(c.Name),
		Code:       strings.TrimSpace(c.CourseCode),
		Term:       term,
		Instructor: joinTeachers(c.Teachers),
		Resources:  projectResources(c, files, modules, baseURL),
		Components: projectComponents(c, groups),
		Intel:      projectIntel(anns, events, loc),
	}
	if ext.Name == "" {
		ext.Name = ext.Code // Canvas occasionally leaves name blank on cross-listed shells
	}
	return ext
}

// joinTeachers renders a course's instructors as a comma-separated string
// (sanitised, deduped-by-order). Empty when Canvas returns no teachers.
func joinTeachers(teachers []canvas.Teacher) string {
	var names []string
	seen := map[string]bool{}
	for _, t := range teachers {
		n := htmlToText(t.DisplayName)
		if n == "" || seen[n] {
			continue
		}
		seen[n] = true
		names = append(names, n)
	}
	return strings.Join(names, ", ")
}

func projectResources(c canvas.Course, files []canvas.File, modules []canvas.Module, baseURL string) []acadmodels.Resource {
	var out []acadmodels.Resource
	if strings.TrimSpace(c.SyllabusBody) != "" {
		if u := safeURL(fmt.Sprintf("%s/courses/%d/assignments/syllabus", strings.TrimRight(baseURL, "/"), c.ID)); u != "" {
			out = append(out, acadmodels.Resource{Title: "Syllabus", URL: u, Kind: "syllabus"})
		}
	}
	for _, f := range files {
		u := safeURL(f.URL)
		if u == "" {
			continue
		}
		title := f.DisplayName
		if title == "" {
			title = f.Filename
		}
		out = append(out, acadmodels.Resource{Title: htmlToText(title), URL: u, Kind: "file"})
	}
	for _, m := range modules {
		for _, it := range m.Items {
			raw := it.ExternalURL
			if raw == "" {
				raw = it.HTMLURL
			}
			u := safeURL(raw)
			if u == "" {
				continue // SubHeader and URL-less items are skipped
			}
			out = append(out, acadmodels.Resource{Title: htmlToText(it.Title), URL: u, Kind: "module"})
		}
	}
	return out
}

// projectComponents builds one GradeComponent per assignment group so the
// academia running-grade is correct in both grading modes:
//   - group-weighted course: component weight = the group's configured weight.
//   - points-based course: component weight = the group's *graded* points, i.e.
//     the same denominator as the group's percentage. This is what makes the
//     weighted average reduce to the grade-so-far Σearned/Σgraded·100 that
//     Canvas displays. Weighting by *total* points (graded + ungraded) would
//     diverge whenever two or more groups are partially graded with different
//     graded/total ratios, so it must be graded points, not total.
//
// Score is the group's earned percentage (Σscore/Σpoints·100) over graded
// assignments, or nil when nothing in the group is graded yet. Groups with no
// usable weight are skipped. Assessments themselves carry no weight, so they
// never double-count against these components.
func projectComponents(c canvas.Course, groups []canvas.AssignmentGroup) []acadmodels.GradeComponent {
	var out []acadmodels.GradeComponent
	for _, g := range groups {
		weight := g.GroupWeight
		if !c.ApplyGroupWeights {
			weight = groupGradedPoints(g)
		}
		if weight <= 0 {
			continue
		}
		name := strings.TrimSpace(g.Name)
		if name == "" {
			name = fmt.Sprintf("Group %d", g.ID)
		}
		out = append(out, acadmodels.GradeComponent{
			Name:   name,
			Weight: weight,
			Score:  groupPercent(g),
		})
	}
	return out
}

// groupGradedPoints sums points_possible over only the GRADED assignments in a
// group (those with a submission score) — the same set groupPercent averages
// over. Using this as the points-based component weight keeps the running grade
// equal to Σearned/Σgraded·100 across any number of partially-graded groups.
func groupGradedPoints(g canvas.AssignmentGroup) float64 {
	var sum float64
	for _, a := range g.Assignments {
		if a.Submission != nil && a.Submission.Score != nil && a.PointsPossible != nil && *a.PointsPossible > 0 {
			sum += *a.PointsPossible
		}
	}
	return sum
}

func groupPercent(g canvas.AssignmentGroup) *float64 {
	var num, den float64
	for _, a := range g.Assignments {
		if a.Submission != nil && a.Submission.Score != nil && a.PointsPossible != nil && *a.PointsPossible > 0 {
			num += *a.Submission.Score
			den += *a.PointsPossible
		}
	}
	if den <= 0 {
		return nil
	}
	v := num / den * 100
	return &v
}

func projectIntel(anns []canvas.Announcement, events []canvas.CalendarEvent, loc *time.Location) []acadmodels.IntelNote {
	var out []acadmodels.IntelNote
	// budget bounds the total announcement text stored on the course (see
	// maxIntelBytes). Announcements arrive newest-first, so stopping when the
	// budget is exhausted keeps the most recent.
	budget := maxIntelBytes
	for _, a := range anns {
		body := htmlToText(a.Message)
		text := strings.TrimSpace("📢 " + htmlToText(a.Title))
		if body != "" {
			text += " — " + clampText(body)
		}
		if len(text) > budget {
			break
		}
		budget -= len(text)
		out = append(out, acadmodels.IntelNote{Text: text, Kind: acadmodels.IntelKindAnnouncement, URL: safeURL(a.HTMLURL)})
	}
	for i, e := range events {
		if i >= maxCalendarItems {
			break
		}
		when := ""
		if e.StartAt != nil {
			if t, err := time.Parse(time.RFC3339, *e.StartAt); err == nil {
				when = t.In(loc).Format(dueDateLayout) + " "
			}
		}
		text := strings.TrimSpace("🗓 " + when + htmlToText(e.Title))
		if d := htmlToText(e.Description); d != "" {
			text += " — " + clampText(d)
		}
		out = append(out, acadmodels.IntelNote{Text: text, Kind: acadmodels.IntelKindEvent, URL: safeURL(e.HTMLURL)})
	}
	return out
}

// --- assessment projection ---

// projectAssessments maps Canvas assignments (across all groups) that have a due
// date into academia ExternalAssessments — the dated milestones. Undated
// assignments are intentionally skipped here (they can't be milestones) but
// still contribute to their group's component score via projectComponents, so
// the grade stays correct. Weight is always nil: the grade comes from
// components, and leaving assessment weight nil prevents double-counting.
func projectAssessments(fortisCourseID uuid.UUID, groups []canvas.AssignmentGroup, loc *time.Location) []academia.ExternalAssessment {
	var out []academia.ExternalAssessment
	for _, g := range groups {
		for _, a := range g.Assignments {
			date, tm := dueDateTime(a, loc)
			if date == "" {
				continue
			}
			ext := academia.ExternalAssessment{
				Source:     acadmodels.SourceLMS,
				ExternalID: fmt.Sprintf("%d", a.ID),
				CourseID:   fortisCourseID,
				Kind:       assessmentKind(a),
				Title:      strings.TrimSpace(htmlToText(a.Name)),
				Date:       date,
				Time:       tm,
			}
			if ext.Title == "" {
				ext.Title = "Untitled assignment"
			}
			if a.PointsPossible != nil && *a.PointsPossible > 0 {
				p := *a.PointsPossible
				ext.ScoreOutOf = &p
			}
			if a.Submission != nil && a.Submission.Score != nil && *a.Submission.Score >= 0 {
				s := *a.Submission.Score
				ext.Score = &s
			}
			out = append(out, ext)
		}
	}
	return out
}

func assessmentKind(a canvas.Assignment) acadmodels.AssessmentKind {
	if a.IsQuiz || a.QuizID != nil {
		return acadmodels.KindQuiz
	}
	return acadmodels.KindAssignment
}

// dueDateTime returns the localised due date ("YYYY-MM-DD") and due time
// ("HH:MM") from a Canvas assignment's due_at. Time is nil when there is no due
// date; both are derived from the same parsed instant so they never disagree.
func dueDateTime(a canvas.Assignment, loc *time.Location) (string, *string) {
	if a.DueAt == nil || strings.TrimSpace(*a.DueAt) == "" {
		return "", nil
	}
	t, err := time.Parse(time.RFC3339, *a.DueAt)
	if err != nil {
		return "", nil
	}
	local := t.In(loc)
	hhmm := local.Format("15:04")
	return local.Format(dueDateLayout), &hhmm
}
