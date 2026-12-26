package llm

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func testGemini(t *testing.T, h http.HandlerFunc) *gemini {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	g := newGemini("test-key", "gemini-2.0-flash")
	g.baseURL = srv.URL
	g.http = srv.Client()
	return g
}

func TestGemini_SendsPromptAndExtractsJSON(t *testing.T) {
	var gotBody geminiRequest
	g := testGemini(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-goog-api-key") != "test-key" {
			t.Errorf("api key not in header: %q", r.Header.Get("x-goog-api-key"))
		}
		if strings.Contains(r.URL.RawQuery, "test-key") {
			t.Errorf("api key leaked into URL query: %q", r.URL.RawQuery)
		}
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &gotBody)
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"candidates":[{"content":{"parts":[{"text":"{\"ops\":{}}"}]}}]}`)
	})

	out, err := g.GenerateJSON(context.Background(), "SYS", "200g chicken")
	if err != nil {
		t.Fatalf("GenerateJSON: %v", err)
	}
	if string(out) != `{"ops":{}}` {
		t.Errorf("extracted text wrong: %s", out)
	}
	if gotBody.GenerationConfig.ResponseMIMEType != "application/json" {
		t.Errorf("responseMimeType not set: %+v", gotBody.GenerationConfig)
	}
	if gotBody.GenerationConfig.MaxOutputTokens <= 0 {
		t.Error("maxOutputTokens not capped")
	}
	if gotBody.SystemInstruction == nil || gotBody.SystemInstruction.Parts[0].Text != "SYS" {
		t.Errorf("system instruction not sent: %+v", gotBody.SystemInstruction)
	}
	if len(gotBody.Contents) == 0 || gotBody.Contents[0].Parts[0].Text != "200g chicken" {
		t.Errorf("user text not sent: %+v", gotBody.Contents)
	}
}

func TestGemini_AuthError(t *testing.T) {
	g := testGemini(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	})
	if _, err := g.GenerateJSON(context.Background(), "s", "u"); !errors.Is(err, ErrBadKey) {
		t.Fatalf("want ErrBadKey, got %v", err)
	}
}

func TestGemini_ServerErrorAndEmptyCandidates(t *testing.T) {
	g500 := testGemini(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(500) })
	if _, err := g500.GenerateJSON(context.Background(), "s", "u"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("want ErrUnavailable on 500, got %v", err)
	}
	gEmpty := testGemini(t, func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"candidates":[]}`)
	})
	if _, err := gEmpty.GenerateJSON(context.Background(), "s", "u"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("want ErrUnavailable on no candidates, got %v", err)
	}
}

func TestNew_UnknownProvider(t *testing.T) {
	if _, err := New("grok", "k", ""); err == nil {
		t.Error("unknown provider should error")
	}
	if _, err := New("gemini", "", ""); err == nil {
		t.Error("empty key should error")
	}
}
