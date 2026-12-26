package handlers

import (
	"errors"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/core/llm"
	ipmw "github.com/noirrs/fortis-one-backend/internal/core/server/middleware"
	authmw "github.com/noirrs/fortis-one-backend/internal/modules/auth/middleware"
	"github.com/noirrs/fortis-one-backend/internal/modules/macros"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	types "github.com/noirrs/fortis-one-backend/internal/shared/types/logging"
)

// ParseMacro turns a natural-language note into a confirm-before-write estimate.
// It never writes — the frontend applies the returned ops via PATCH log. This
// is an authenticated endpoint, so it returns real codes: 422 bad/oversized
// input or unparseable, 503 when the model is down or unconfigured, 500 otherwise.
// POST /api/v1/macros/parse
func (h *Handler) ParseMacro(c fiber.Ctx) error {
	if h.Parser == nil {
		return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{"error": "ai parsing is not configured"})
	}
	var body struct {
		Text string `json:"text"`
	}
	if err := c.Bind().JSON(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid request body"})
	}
	text := strings.TrimSpace(body.Text)
	if text == "" {
		return c.Status(fiber.StatusUnprocessableEntity).JSON(fiber.Map{"error": "text is required"})
	}
	if utf8.RuneCountInString(text) > macros.MaxParseTextLen {
		return c.Status(fiber.StatusUnprocessableEntity).JSON(fiber.Map{"error": "text too long (max 500 characters)"})
	}

	res, err := h.Parser.Parse(c.Context(), text)
	if err != nil {
		switch {
		case errors.Is(err, llm.ErrUnavailable), errors.Is(err, llm.ErrBadKey):
			// Expected in normal operation (provider capacity 503 / bad key), so
			// it's the one failure the handler must still record — otherwise the
			// only trace of "why is /parse 503ing" is outside the process. The
			// wrapped err already carries the model name and the upstream status
			// + body (gemini's "%w: model %s: status %d: %s").
			if h.Logger != nil {
				h.Logger.WithField("error", err.Error()).Warn(types.MsgMacroParseUnavailable)
			}
			return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{"error": "ai service unavailable; try again shortly"})
		case errors.Is(err, errs.ErrInvalidInput):
			return c.Status(fiber.StatusUnprocessableEntity).JSON(fiber.Map{"error": "could not parse that — try rephrasing"})
		default:
			if h.Logger != nil {
				h.Logger.WithField("error", err.Error()).Error(types.MsgMacroParseFailed)
			}
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "internal server error"})
		}
	}
	return c.JSON(res)
}

// --- dedicated per-session rate limiter for /parse ---
//
// LLM calls cost money, and the caller is already authenticated, so the global
// per-IP limiter isn't the right control here. This is a small in-memory,
// per-process limiter keyed by session (falling back to IP) with both a
// per-minute and a per-day cap, returning 429 + Retry-After. Single-instance
// assumption, same as the app's other in-memory limiter.
type parseLimiter struct {
	mu      sync.Mutex
	perMin  int
	perDay  int
	entries map[string]*plEntry
	now     func() time.Time
}

type plEntry struct {
	minStart time.Time
	minCount int
	dayStart time.Time
	dayCount int
}

func newParseLimiter(perMin, perDay int) *parseLimiter {
	return &parseLimiter{perMin: perMin, perDay: perDay, entries: map[string]*plEntry{}, now: time.Now}
}

// allow reports whether the key may proceed; when not, it returns seconds until
// the binding window resets (for Retry-After).
func (l *parseLimiter) allow(key string) (retryAfter int, ok bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	e := l.entries[key]
	if e == nil {
		// A new key is a cheap, rare moment to drop fully-expired entries so the
		// map can't grow unbounded over long uptime with rotating sessions.
		for k, en := range l.entries {
			if now.Sub(en.dayStart) >= 24*time.Hour {
				delete(l.entries, k)
			}
		}
		e = &plEntry{minStart: now, dayStart: now}
		l.entries[key] = e
	}
	if now.Sub(e.minStart) >= time.Minute {
		e.minStart = now
		e.minCount = 0
	}
	if now.Sub(e.dayStart) >= 24*time.Hour {
		e.dayStart = now
		e.dayCount = 0
	}
	if e.dayCount >= l.perDay {
		return int((e.dayStart.Add(24 * time.Hour).Sub(now)).Seconds()) + 1, false
	}
	if e.minCount >= l.perMin {
		return int((e.minStart.Add(time.Minute).Sub(now)).Seconds()) + 1, false
	}
	e.minCount++
	e.dayCount++
	return 0, true
}

func (l *parseLimiter) middleware() fiber.Handler {
	return func(c fiber.Ctx) error {
		key := parseLimitKey(c)
		if retryAfter, ok := l.allow(key); !ok {
			c.Set("Retry-After", strconv.Itoa(retryAfter))
			return c.Status(fiber.StatusTooManyRequests).JSON(fiber.Map{"error": "rate_limited", "retryAfter": retryAfter})
		}
		return c.Next()
	}
}

// parseLimitKey keys on the session UUID (one operator identity) when present,
// else the Cloudflare-aware client IP.
func parseLimitKey(c fiber.Ctx) string {
	if sid := authmw.GetSessionID(c); sid != uuid.Nil {
		return "s:" + sid.String()
	}
	return "ip:" + ipmw.GetIP(c)
}
