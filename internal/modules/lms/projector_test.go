package lms

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/core/canvas"
	acadmodels "github.com/noirrs/fortis-one-backend/internal/modules/academia/models"
)

func fptr(f float64) *float64 { return &f }
func sptr(s string) *string   { return &s }

func TestHTMLToText_StripsTagsAndEntities(t *testing.T) {
	in := `<p>Hello <b>world</b> &amp; <script>alert(1)</script></p>`
	got := htmlToText(in)
	// No angle brackets may survive — that is the stored-XSS guarantee.
	for _, r := range got {
		if r == '<' || r == '>' {
			t.Fatalf("tag char survived sanitization: %q", got)
		}
	}
	if got != "Hello world & alert(1)" {
		t.Errorf("unexpected text: %q", got)
	}
}

// Regression for the sanitizer-order XSS: an entity-encoded tag must not be
// reconstituted into live markup. The old order (strip tags, THEN unescape)
// turned "&lt;script&gt;…" back into "<script>…" in the stored output.
func TestHTMLToText_EntityEncodedMarkupNeverReconstituted(t *testing.T) {
	cases := []string{
		`&lt;script&gt;alert(1)&lt;/script&gt;`,          // entity-encoded tag
		`&lt;img src=x onerror=alert(1)&gt;`,             // entity-encoded handler
		`&lt;script`,                                     // unbalanced: no closing '>'
		`&amp;lt;script&amp;gt;`,                         // double-encoded
		`<svg/onload=alert(1)>`,                          // literal tag with no space
		`click &lt;a href="javascript:alert(1)"&gt;here`, // encoded anchor
	}
	for _, in := range cases {
		got := htmlToText(in)
		for _, r := range got {
			if r == '<' || r == '>' {
				t.Errorf("angle bracket survived for input %q: got %q", in, got)
			}
		}
	}
	// And the common decoded tag collapses to its inner text.
	if got := htmlToText(`&lt;script&gt;alert(1)&lt;/script&gt;`); got != "alert(1)" {
		t.Errorf("want inner text alert(1), got %q", got)
	}
}

func TestSafeURL_DropsDangerousSchemes(t *testing.T) {
	cases := map[string]string{
		"https://canvas.instructure.com/files/1": "https://canvas.instructure.com/files/1",
		"http://example.com":                     "http://example.com",
		"javascript:alert(1)":                    "",
		"data:text/html;base64,AAAA":             "",
		"vbscript:msgbox":                        "",
		"/relative/path":                         "",
		"":                                       "",
	}
	for in, want := range cases {
		if got := safeURL(in); got != want {
			t.Errorf("safeURL(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestProjectComponents_PointsBased_WeightIsGradedPoints(t *testing.T) {
	c := canvas.Course{ID: 1, ApplyGroupWeights: false}
	groups := []canvas.AssignmentGroup{{
		ID: 9, Name: "Problem Sets", GroupWeight: 0, // ignored in points mode
		Assignments: []canvas.Assignment{
			{ID: 1, PointsPossible: fptr(20), Submission: &canvas.Submission{Score: fptr(18)}},
			{ID: 2, PointsPossible: fptr(30), Submission: &canvas.Submission{Score: fptr(15)}},
		},
	}}
	got := projectComponents(c, groups)
	if len(got) != 1 {
		t.Fatalf("want 1 component, got %d", len(got))
	}
	if got[0].Weight != 50 { // both graded ⇒ graded points == total points here
		t.Errorf("points-mode weight = %v, want 50 (graded points)", got[0].Weight)
	}
	// (18+15)/(20+30)*100 = 66
	if got[0].Score == nil || *got[0].Score != 66 {
		t.Errorf("group percent = %v, want 66", got[0].Score)
	}
}

// Regression for the grade-weighting fix: across two partially-graded groups,
// the component weight must be each group's GRADED points, so the weighted
// average equals the grade-so-far (Σearned/Σgraded·100) — not total points,
// which would diverge.
func TestProjectComponents_PointsBased_PartialGrading_WeightsByGradedPoints(t *testing.T) {
	c := canvas.Course{ID: 1, ApplyGroupWeights: false}
	groups := []canvas.AssignmentGroup{
		{ID: 1, Name: "A", Assignments: []canvas.Assignment{
			{ID: 10, PointsPossible: fptr(50), Submission: &canvas.Submission{Score: fptr(45)}}, // graded
			{ID: 11, PointsPossible: fptr(50)},                                                  // ungraded
		}},
		{ID: 2, Name: "B", Assignments: []canvas.Assignment{
			{ID: 20, PointsPossible: fptr(100), Submission: &canvas.Submission{Score: fptr(80)}}, // graded
		}},
	}
	got := projectComponents(c, groups)
	if len(got) != 2 {
		t.Fatalf("want 2 components, got %d", len(got))
	}
	byName := map[string]acadmodels.GradeComponent{}
	for _, g := range got {
		byName[g.Name] = g
	}
	// A: graded points 50 (not 100), pct 90.
	if a := byName["A"]; a.Weight != 50 || a.Score == nil || *a.Score != 90 {
		t.Errorf("group A wrong: weight=%v score=%v (want 50 / 90)", a.Weight, a.Score)
	}
	// B: graded points 100, pct 80.
	if b := byName["B"]; b.Weight != 100 || b.Score == nil || *b.Score != 80 {
		t.Errorf("group B wrong: weight=%v score=%v (want 100 / 80)", b.Weight, b.Score)
	}
	// Weighted avg reproduces grade-so-far: (90*50 + 80*100)/150 = 83.33… = 125/150.
	num := (*byName["A"].Score)*byName["A"].Weight + (*byName["B"].Score)*byName["B"].Weight
	den := byName["A"].Weight + byName["B"].Weight
	if got := num / den; got < 83.3 || got > 83.4 {
		t.Errorf("weighted grade-so-far = %.4f, want ≈83.33 (125/150)", got)
	}
}

func TestProjectComponents_GroupWeighted_UsesGroupWeight_NilWhenUngraded(t *testing.T) {
	c := canvas.Course{ID: 1, ApplyGroupWeights: true}
	groups := []canvas.AssignmentGroup{
		{ID: 9, Name: "Midterm", GroupWeight: 30, Assignments: []canvas.Assignment{
			{ID: 1, PointsPossible: fptr(100)}, // ungraded (no submission)
		}},
		{ID: 10, Name: "Zero", GroupWeight: 0}, // skipped
	}
	got := projectComponents(c, groups)
	if len(got) != 1 {
		t.Fatalf("want 1 component (zero-weight skipped), got %d", len(got))
	}
	if got[0].Weight != 30 {
		t.Errorf("weight = %v, want 30 (group weight)", got[0].Weight)
	}
	if got[0].Score != nil {
		t.Errorf("ungraded group score should be nil, got %v", *got[0].Score)
	}
}

func TestProjectAssessments_SkipsUndated_WeightNil_KindAndDate(t *testing.T) {
	loc := time.UTC
	groups := []canvas.AssignmentGroup{{
		ID: 9, Assignments: []canvas.Assignment{
			{ID: 100, Name: "PS1", DueAt: sptr("2026-10-20T03:59:00Z"), PointsPossible: fptr(20), Submission: &canvas.Submission{Score: fptr(18)}},
			{ID: 101, Name: "No due date", DueAt: nil, PointsPossible: fptr(20)},
			{ID: 102, Name: "Quiz 1", DueAt: sptr("2026-11-01T05:00:00Z"), IsQuiz: true, PointsPossible: fptr(10)},
		},
	}}
	cid := uuid.New()
	got := projectAssessments(cid, groups, loc)
	if len(got) != 2 {
		t.Fatalf("want 2 dated assessments, got %d", len(got))
	}
	for _, a := range got {
		if a.Weight != nil {
			t.Errorf("assessment weight must be nil (grade comes from components): %+v", a)
		}
		if a.CourseID != cid {
			t.Errorf("courseId not threaded: %+v", a)
		}
		if a.Source != acadmodels.SourceLMS {
			t.Errorf("source not tagged: %+v", a)
		}
	}
	if got[0].Date != "2026-10-20" {
		t.Errorf("due date not localised to date: %q", got[0].Date)
	}
	if got[0].Time == nil || *got[0].Time != "03:59" {
		t.Errorf("due time not captured from due_at: %v", got[0].Time)
	}
	if got[0].ScoreOutOf == nil || *got[0].ScoreOutOf != 20 || got[0].Score == nil || *got[0].Score != 18 {
		t.Errorf("score/scoreOutOf wrong: %+v", got[0])
	}
	if got[1].Kind != acadmodels.KindQuiz {
		t.Errorf("quiz kind not detected: %+v", got[1])
	}
}

func TestProjectIntel_KeepsAllAnnouncementsAndSanitizes(t *testing.T) {
	anns := make([]canvas.Announcement, 15)
	for i := range anns {
		anns[i] = canvas.Announcement{Title: "A", Message: "<b>body</b>"}
	}
	events := []canvas.CalendarEvent{{Title: "<i>Lecture</i>", StartAt: sptr("2026-10-18T14:00:00Z")}}
	got := projectIntel(anns, events, time.UTC)
	// All announcements are kept (no cap) + 1 event.
	if len(got) != len(anns)+1 {
		t.Fatalf("want %d intel notes (all announcements + event), got %d", len(anns)+1, len(got))
	}
	for _, n := range got {
		for _, r := range n.Text {
			if r == '<' || r == '>' {
				t.Fatalf("unsanitized HTML in intel: %q", n.Text)
			}
		}
	}
	if last := got[len(got)-1]; !strings.Contains(last.Text, "2026-10-18") {
		t.Errorf("event intel missing date: %q", last.Text)
	}
	// Kind discriminates type without sniffing the text: announcements first,
	// then the event. This is what lets the frontend split the feed by flag.
	for i := 0; i < len(anns); i++ {
		if got[i].Kind != acadmodels.IntelKindAnnouncement {
			t.Errorf("announcement %d kind = %q, want announcement", i, got[i].Kind)
		}
	}
	if ev := got[len(got)-1]; ev.Kind != acadmodels.IntelKindEvent {
		t.Errorf("event kind = %q, want event", ev.Kind)
	}
}

// The full announcement body must be stored, not a preview — the operator
// reported "…" with no way to expand because the rest was never persisted.
func TestProjectIntel_StoresFullBodyAndSourceURL(t *testing.T) {
	longBody := strings.Repeat("word ", 400) // ~2000 chars, well over the old 240 cap, under 8000 runes
	anns := []canvas.Announcement{
		{Title: "Update", Message: "<p>" + longBody + "</p>", HTMLURL: "https://canvas.instructure.com/courses/1/discussion_topics/5"},
		{Title: "Bad link", Message: "hi", HTMLURL: "javascript:alert(1)"},
	}
	got := projectIntel(anns, nil, time.UTC)
	if len(got) != 2 {
		t.Fatalf("want 2 notes, got %d", len(got))
	}
	// Full body survives: no ellipsis, and the stored text contains the tail.
	if strings.Contains(got[0].Text, "…") {
		t.Errorf("body was truncated: %q", got[0].Text[:80])
	}
	if !strings.HasSuffix(strings.TrimSpace(got[0].Text), "word") {
		t.Errorf("tail of body missing from stored note")
	}
	// safeURL gate: http(s) kept, javascript: dropped.
	if got[0].URL != "https://canvas.instructure.com/courses/1/discussion_topics/5" {
		t.Errorf("announcement URL not stored: %q", got[0].URL)
	}
	if got[1].URL != "" {
		t.Errorf("dangerous URL must be dropped, got %q", got[1].URL)
	}
}

// A pathological announcement history must not grow the Course document without
// bound: total stored announcement text is capped at maxIntelBytes (newest-first
// kept), even though the per-note ceiling alone wouldn't bound an unbounded count.
func TestProjectIntel_BoundsTotalAnnouncementBytes(t *testing.T) {
	big := strings.Repeat("x", 20000) // > intelTextMax, so each note clamps near the ceiling
	n := (maxIntelBytes / 8000) + 50  // comfortably more notes than the budget can hold
	anns := make([]canvas.Announcement, n)
	for i := range anns {
		anns[i] = canvas.Announcement{Title: "A", Message: big}
	}
	got := projectIntel(anns, nil, time.UTC)
	if len(got) >= n {
		t.Fatalf("aggregate budget did not clip the tail: kept all %d", len(got))
	}
	total := 0
	for _, note := range got {
		total += len(note.Text)
	}
	if total > maxIntelBytes {
		t.Fatalf("stored intel %d bytes exceeds budget %d", total, maxIntelBytes)
	}
}

// clampText is the generous document-size ceiling and must cut on a rune
// boundary — never leave an invalid UTF-8 fragment.
func TestClampText_RuneSafe(t *testing.T) {
	if got := clampText("short"); got != "short" {
		t.Errorf("short text must be unchanged, got %q", got)
	}
	over := strings.Repeat("界", intelTextMax+100) // 3-byte runes, over the ceiling
	got := clampText(over)
	if !utf8.ValidString(got) {
		t.Fatal("clamp produced invalid UTF-8 (cut mid-rune)")
	}
	if !strings.HasSuffix(got, "…") {
		t.Error("clamped text must end with the ellipsis")
	}
	if n := utf8.RuneCountInString(got); n != intelTextMax+1 { // ceiling + ellipsis
		t.Errorf("clamped rune count = %d, want %d", n, intelTextMax+1)
	}
}
