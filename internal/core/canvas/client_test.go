package canvas

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func testClient(t *testing.T, srv *httptest.Server, sleeps *[]time.Duration) *Client {
	t.Helper()
	sleeper := func(d time.Duration) {
		if sleeps != nil {
			*sleeps = append(*sleeps, d)
		}
	}
	return New(srv.URL, "test-token", WithHTTPClient(srv.Client()), WithSleeper(sleeper))
}

func TestListCourses_SendsAuthAndDecodes(t *testing.T) {
	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		if r.URL.Query().Get("enrollment_state") != "active" {
			t.Errorf("missing enrollment_state=active, got %q", r.URL.RawQuery)
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `[{"id":101,"name":"Algorithms","course_code":"CS301","apply_assignment_group_weights":true,"term":{"id":5,"name":"Fall 2026"}}]`)
	}))
	defer srv.Close()

	got, err := testClient(t, srv, nil).ListCourses(context.Background())
	if err != nil {
		t.Fatalf("ListCourses: %v", err)
	}
	if gotAuth != "Bearer test-token" {
		t.Errorf("auth header = %q, want Bearer test-token", gotAuth)
	}
	if len(got) != 1 || got[0].ID != 101 || got[0].CourseCode != "CS301" || !got[0].ApplyGroupWeights {
		t.Fatalf("decoded wrong: %+v", got)
	}
	if got[0].Term == nil || got[0].Term.Name != "Fall 2026" {
		t.Errorf("term not decoded: %+v", got[0].Term)
	}
}

func TestPagination_FollowsNextLink(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("page") == "2" {
			fmt.Fprint(w, `[{"id":2,"name":"B","course_code":"B"}]`)
			return
		}
		// first page points to page 2 via Link header
		w.Header().Set("Link", fmt.Sprintf(`<%s/api/v1/courses?page=2&per_page=100>; rel="next"`, "http://"+r.Host))
		fmt.Fprint(w, `[{"id":1,"name":"A","course_code":"A"}]`)
	}))
	defer srv.Close()

	got, err := testClient(t, srv, nil).ListCourses(context.Background())
	if err != nil {
		t.Fatalf("ListCourses: %v", err)
	}
	if hits != 2 {
		t.Errorf("expected 2 page fetches, got %d", hits)
	}
	if len(got) != 2 || got[0].ID != 1 || got[1].ID != 2 {
		t.Fatalf("pagination merge wrong: %+v", got)
	}
}

func TestRateLimit_BacksOffThenSucceeds(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if hits == 1 {
			w.Header().Set("X-Rate-Limit-Remaining", "0")
			w.WriteHeader(http.StatusForbidden)
			fmt.Fprint(w, "403 Forbidden (Rate Limit Exceeded)")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `[{"id":1,"name":"A","course_code":"A"}]`)
	}))
	defer srv.Close()

	var sleeps []time.Duration
	got, err := testClient(t, srv, &sleeps).ListCourses(context.Background())
	if err != nil {
		t.Fatalf("expected success after backoff, got %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("want 1 course after retry, got %d", len(got))
	}
	if len(sleeps) == 0 {
		t.Errorf("expected at least one backoff sleep, got none")
	}
}

func TestPagination_RefusesCrossHostNextLink(t *testing.T) {
	// A response whose Link points at a foreign host must NOT be followed (that
	// would leak the Bearer token). The client should error instead.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Link", `<http://169.254.169.254/latest/meta-data/>; rel="next"`)
		fmt.Fprint(w, `[{"id":1,"name":"A","course_code":"A"}]`)
	}))
	defer srv.Close()

	_, err := testClient(t, srv, nil).ListCourses(context.Background())
	if !errors.Is(err, ErrCanvas) {
		t.Fatalf("want ErrCanvas on cross-host next link, got %v", err)
	}
}

func TestUnauthorized_MapsToSentinel(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		fmt.Fprint(w, `{"errors":[{"message":"Invalid access token."}]}`)
	}))
	defer srv.Close()

	_, err := testClient(t, srv, nil).ListCourses(context.Background())
	if !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("want ErrUnauthorized, got %v", err)
	}
}

func TestServerError_MapsToErrCanvas(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		fmt.Fprint(w, "boom")
	}))
	defer srv.Close()

	_, err := testClient(t, srv, nil).ListAssignmentGroups(context.Background(), 1)
	if !errors.Is(err, ErrCanvas) {
		t.Fatalf("want ErrCanvas, got %v", err)
	}
}

func TestListAssignmentGroups_DecodesNestedSubmission(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `[{"id":9,"name":"Problem Sets","group_weight":40,"assignments":[
			{"id":500,"name":"PS1","due_at":"2026-10-20T03:59:00Z","points_possible":20,"submission":{"score":18,"workflow_state":"graded"}},
			{"id":501,"name":"PS2","due_at":null,"points_possible":20,"submission":null}
		]}]`)
	}))
	defer srv.Close()

	got, err := testClient(t, srv, nil).ListAssignmentGroups(context.Background(), 101)
	if err != nil {
		t.Fatalf("ListAssignmentGroups: %v", err)
	}
	if len(got) != 1 || got[0].GroupWeight != 40 || len(got[0].Assignments) != 2 {
		t.Fatalf("group decode wrong: %+v", got)
	}
	a0 := got[0].Assignments[0]
	if a0.Submission == nil || a0.Submission.Score == nil || *a0.Submission.Score != 18 {
		t.Errorf("submission score not decoded: %+v", a0.Submission)
	}
	if got[0].Assignments[1].DueAt != nil {
		t.Errorf("null due_at should decode to nil, got %v", *got[0].Assignments[1].DueAt)
	}
}
