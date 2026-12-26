// Package llm is a thin, provider-neutral client for constrained JSON generation.
// It holds no domain knowledge: callers supply a system prompt and user text and
// get back raw JSON bytes to validate themselves. Today only Gemini is
// implemented; the interface keeps Claude/GPT a one-file addition.
package llm

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// Sentinel errors. ErrUnavailable covers anything transient/upstream (network,
// 5xx, timeout, empty candidate); ErrBadKey is an auth rejection from the
// provider. Callers map ErrUnavailable -> 503 and never retry inline.
var (
	ErrUnavailable = errors.New("llm: provider unavailable")
	ErrBadKey      = errors.New("llm: provider rejected the API key")
)

// JSONGenerator produces a JSON document from a system prompt + user text. The
// returned bytes are the model's best effort at valid JSON; the caller is
// responsible for unmarshalling and validating them.
type JSONGenerator interface {
	GenerateJSON(ctx context.Context, systemPrompt, userText string) ([]byte, error)
}

// Provider identifiers.
const (
	ProviderGemini = "gemini"
)

// New builds a JSONGenerator for the named provider. An empty/unknown provider
// or empty key is an error, so bootstrap can decide to disable the feature.
//
// For Gemini the result is a capacity-fallback chain over an ordered model list
// (the configured model first, then the built-in primary and stable models,
// deduped). A per-model 503 is common and recoverable, so a single hardcoded
// model would make a Google capacity spike look like a broken feature.
func New(provider, apiKey, model string) (JSONGenerator, error) {
	if strings.TrimSpace(apiKey) == "" {
		return nil, fmt.Errorf("llm: empty api key")
	}
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case "", ProviderGemini:
		models := geminiModels(model)
		gens := make([]JSONGenerator, len(models))
		for i, m := range models {
			gens[i] = newGemini(apiKey, m)
		}
		return newFallback(gens), nil
	default:
		return nil, fmt.Errorf("llm: unknown provider %q", provider)
	}
}

// geminiModels is the ordered model list the fallback chain tries: the
// configured model (LLM_MODEL) first when set, then the primary and stable
// defaults, deduped and in order. Empty entries are skipped.
func geminiModels(configured string) []string {
	var out []string
	seen := map[string]bool{}
	add := func(m string) {
		m = strings.TrimSpace(m)
		if m == "" || seen[m] {
			return
		}
		seen[m] = true
		out = append(out, m)
	}
	add(configured)
	add(defaultGeminiModel)
	add(geminiStableModel)
	return out
}

// fallback tries each generator in order, moving to the next only on a
// recoverable ErrUnavailable (per-model capacity/transient failure). ErrBadKey
// and context cancellation fail identically on every model, so they stop the
// chain immediately. The error returned when all are exhausted is the last
// attempt's (each names its model), so the cause stays diagnosable.
type fallback struct{ gens []JSONGenerator }

func newFallback(gens []JSONGenerator) JSONGenerator {
	if len(gens) == 1 {
		return gens[0]
	}
	return &fallback{gens: gens}
}

func (f *fallback) GenerateJSON(ctx context.Context, systemPrompt, userText string) ([]byte, error) {
	var lastErr error
	for _, g := range f.gens {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		out, err := g.GenerateJSON(ctx, systemPrompt, userText)
		if err == nil {
			return out, nil
		}
		lastErr = err
		if !errors.Is(err, ErrUnavailable) {
			return nil, err // ErrBadKey, etc. — the same model set won't help.
		}
	}
	return nil, lastErr
}
