package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	// defaultGeminiModel is the primary generateContent-capable flash model.
	// (gemini-2.0-flash and the *-latest aliases 404 on this API tier; 3.8-flash
	// is what Google's retirement notice points to.) Override with LLM_MODEL.
	defaultGeminiModel = "gemini-3.8-flash"
	// geminiStableModel is the capacity fallback. A per-model 503 ("high demand")
	// is recoverable by trying a different model, and 2.5-flash has proven
	// available when 3.8-flash is saturated. See geminiModels / fallback in llm.go.
	geminiStableModel = "gemini-2.5-flash"
	geminiBaseURL     = "https://generativelanguage.googleapis.com/v1beta"
	// maxOutputTokens bounds output cost. A macro parse is tiny, but flash is a
	// reasoning model whose thinking tokens count here too, so we leave headroom
	// above the JSON so the response is never truncated mid-object.
	geminiMaxOutputTokens = 4096
)

type gemini struct {
	apiKey  string
	model   string
	baseURL string
	http    *http.Client
}

func newGemini(apiKey, model string) *gemini {
	if strings.TrimSpace(model) == "" {
		model = defaultGeminiModel
	}
	return &gemini{
		apiKey:  apiKey,
		model:   model,
		baseURL: geminiBaseURL,
		http:    &http.Client{Timeout: 20 * time.Second},
	}
}

// --- request/response DTOs (the subset we use of Gemini's generateContent) ---

type geminiPart struct {
	Text string `json:"text"`
}
type geminiContent struct {
	Parts []geminiPart `json:"parts"`
}
type geminiRequest struct {
	Contents          []geminiContent `json:"contents"`
	SystemInstruction *geminiContent  `json:"systemInstruction,omitempty"`
	GenerationConfig  geminiGenConfig `json:"generationConfig"`
}
type geminiGenConfig struct {
	ResponseMIMEType string  `json:"responseMimeType"`
	MaxOutputTokens  int     `json:"maxOutputTokens"`
	Temperature      float64 `json:"temperature"`
}
type geminiResponse struct {
	Candidates []struct {
		Content      geminiContent `json:"content"`
		FinishReason string        `json:"finishReason"`
	} `json:"candidates"`
}

// GenerateJSON asks Gemini for a JSON response (responseMimeType=application/json)
// and returns the first candidate's text verbatim for the caller to validate.
func (g *gemini) GenerateJSON(ctx context.Context, systemPrompt, userText string) ([]byte, error) {
	reqBody := geminiRequest{
		Contents:          []geminiContent{{Parts: []geminiPart{{Text: userText}}}},
		SystemInstruction: &geminiContent{Parts: []geminiPart{{Text: systemPrompt}}},
		GenerationConfig: geminiGenConfig{
			ResponseMIMEType: "application/json",
			MaxOutputTokens:  geminiMaxOutputTokens,
			Temperature:      0.2, // low — this is extraction, not creativity
		},
	}
	raw, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("%w: marshal: %v", ErrUnavailable, err)
	}

	// The API key goes in a header, never the URL: a URL with the key in its
	// query string leaks into logs and, crucially, into *url.Error strings that
	// http.Do returns on failure. We also unwrap that *url.Error below so the
	// request URL never reaches an error message.
	endpoint := fmt.Sprintf("%s/models/%s:generateContent", g.baseURL, url.PathEscape(g.model))
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("%w: build request: %v", ErrUnavailable, err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("x-goog-api-key", g.apiKey)

	resp, err := g.http.Do(httpReq)
	if err != nil {
		// Strip the *url.Error wrapper so the endpoint URL never appears in the
		// error string (defensive even though the key is no longer in the URL).
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return nil, fmt.Errorf("%w: model %s: %v", ErrUnavailable, g.model, err)
	}
	defer resp.Body.Close()

	switch {
	case resp.StatusCode == http.StatusUnauthorized, resp.StatusCode == http.StatusForbidden:
		drain(resp.Body)
		return nil, fmt.Errorf("%w: model %s", ErrBadKey, g.model)
	case resp.StatusCode >= 400:
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("%w: model %s: status %d: %s", ErrUnavailable, g.model, resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var out geminiResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, fmt.Errorf("%w: model %s: decode: %v", ErrUnavailable, g.model, err)
	}
	if len(out.Candidates) == 0 || len(out.Candidates[0].Content.Parts) == 0 {
		return nil, fmt.Errorf("%w: model %s: no candidate text", ErrUnavailable, g.model)
	}
	text := strings.TrimSpace(out.Candidates[0].Content.Parts[0].Text)
	if text == "" {
		return nil, fmt.Errorf("%w: model %s: empty candidate text", ErrUnavailable, g.model)
	}
	return []byte(text), nil
}

func drain(r io.Reader) { _, _ = io.Copy(io.Discard, io.LimitReader(r, 512)) }
