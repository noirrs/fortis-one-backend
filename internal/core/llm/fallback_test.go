package llm

import (
	"context"
	"errors"
	"fmt"
	"testing"
)

// fakeGen records calls and returns a scripted result per invocation.
type fakeGen struct {
	name  string
	err   error
	calls *[]string
}

func (f fakeGen) GenerateJSON(_ context.Context, _, _ string) ([]byte, error) {
	*f.calls = append(*f.calls, f.name)
	if f.err != nil {
		return nil, f.err
	}
	return []byte(`{"ok":true}`), nil
}

func TestGeminiModels_OrderAndDedup(t *testing.T) {
	cases := []struct {
		configured string
		want       []string
	}{
		{"", []string{defaultGeminiModel, geminiStableModel}},
		{geminiStableModel, []string{geminiStableModel, defaultGeminiModel}}, // configured wins first slot
		{"custom-model", []string{"custom-model", defaultGeminiModel, geminiStableModel}},
		{"  " + defaultGeminiModel + "  ", []string{defaultGeminiModel, geminiStableModel}}, // trimmed + deduped
	}
	for _, c := range cases {
		got := geminiModels(c.configured)
		if len(got) != len(c.want) {
			t.Fatalf("geminiModels(%q) = %v, want %v", c.configured, got, c.want)
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Fatalf("geminiModels(%q) = %v, want %v", c.configured, got, c.want)
			}
		}
	}
}

func TestFallback_MovesPastUnavailable(t *testing.T) {
	var calls []string
	f := newFallback([]JSONGenerator{
		fakeGen{name: "a", err: fmt.Errorf("%w: busy", ErrUnavailable), calls: &calls},
		fakeGen{name: "b", err: nil, calls: &calls},
	})
	out, err := f.GenerateJSON(context.Background(), "", "")
	if err != nil {
		t.Fatalf("want success from second model, got %v", err)
	}
	if string(out) != `{"ok":true}` {
		t.Fatalf("unexpected output %s", out)
	}
	if len(calls) != 2 || calls[0] != "a" || calls[1] != "b" {
		t.Fatalf("want a then b, got %v", calls)
	}
}

func TestFallback_StopsOnBadKey(t *testing.T) {
	var calls []string
	f := newFallback([]JSONGenerator{
		fakeGen{name: "a", err: fmt.Errorf("%w: model x", ErrBadKey), calls: &calls},
		fakeGen{name: "b", err: nil, calls: &calls},
	})
	_, err := f.GenerateJSON(context.Background(), "", "")
	if !errors.Is(err, ErrBadKey) {
		t.Fatalf("want ErrBadKey, got %v", err)
	}
	if len(calls) != 1 || calls[0] != "a" {
		t.Fatalf("bad key must not fall through to other models, calls=%v", calls)
	}
}

func TestFallback_AllUnavailableReturnsLast(t *testing.T) {
	var calls []string
	f := newFallback([]JSONGenerator{
		fakeGen{name: "a", err: fmt.Errorf("%w: model a 503", ErrUnavailable), calls: &calls},
		fakeGen{name: "b", err: fmt.Errorf("%w: model b 503", ErrUnavailable), calls: &calls},
	})
	_, err := f.GenerateJSON(context.Background(), "", "")
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("want ErrUnavailable, got %v", err)
	}
	if err.Error() != "llm: provider unavailable: model b 503" { // the LAST attempt, naming its model
		t.Fatalf("want last attempt's error, got %q", err.Error())
	}
	if len(calls) != 2 {
		t.Fatalf("want both tried, got %v", calls)
	}
}

func TestFallback_StopsOnCanceledContext(t *testing.T) {
	var calls []string
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	f := newFallback([]JSONGenerator{
		fakeGen{name: "a", err: nil, calls: &calls},
		fakeGen{name: "b", err: nil, calls: &calls},
	})
	if _, err := f.GenerateJSON(ctx, "", ""); !errors.Is(err, context.Canceled) {
		t.Fatalf("want context.Canceled, got %v", err)
	}
	if len(calls) != 0 {
		t.Fatalf("canceled context must not call any model, calls=%v", calls)
	}
}

func TestNewFallback_SingleGenNotWrapped(t *testing.T) {
	var calls []string
	only := fakeGen{name: "a", calls: &calls}
	if g := newFallback([]JSONGenerator{only}); g != JSONGenerator(only) {
		t.Fatal("a single generator should be returned bare, not wrapped in fallback")
	}
}

func TestNew_Gemini_BuildsFallbackChain(t *testing.T) {
	// Gemini always has a primary + distinct stable model, so New yields a chain.
	g, err := New(ProviderGemini, "k", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := g.(*fallback); !ok {
		t.Fatalf("expected a fallback chain for gemini, got %T", g)
	}
}
