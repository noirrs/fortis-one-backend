# Frontend Integration Guide — Auth & Setup

The contract between the backend auth system (`internal/modules/auth`, `internal/modules/setup`)
and the UI.

Read `docs/auth-design.md` first for *why* the system is shaped this way. This doc is the *what to
call and what you get back*.

---

## 0. The one thing that shapes every screen: zero information leakage

Every unauthenticated endpoint (`/knock`, `/np-knock`, `/matrix-verify`, `/passcode-login`) returns
**exactly** `404 Not Found` — same status, same (empty) body, same headers — for every failure:
wrong passcode, expired window, malformed body, internal error, wrong grid, replayed knock,
everything. This is intentional (see `ghost()` in `handler.go`) and there is no way to get a more
specific error out of these endpoints, ever.

**Design consequence:** your UI cannot say "wrong passcode" vs "session expired" vs "server error."
Every failure on these routes must render the same generic message, e.g. *"Something went wrong.
Try again."* Don't build error-code branching for these endpoints — there's only one branch:
success or generic failure.

The only routes that return real, specific errors are:
- `/api/v1/setup/*` (exempt — one-time first-boot flow, relaxed rules, real 400/403/409/500s)
- Endpoints behind `RequireSession` (e.g. `/logout`) — the caller already proved identity

## 0.1 Timing: every unauthenticated response takes ≥500ms

`MinResponseTime(500ms)` middleware pads every response on `/knock`, `/np-knock`,
`/matrix-verify`, `/passcode-login` (success or failure) to at least 500ms, specifically so
response time can't be used to distinguish outcomes. `/passcode-login` additionally runs a real
argon2id verification (or a dummy one on unknown names, same cost) which itself takes a couple
hundred ms. **Expect responses in the ~500ms–1s range as normal** — show a loading state, don't
treat a delay as a hung request, and don't build any "fast fail = bad input" affordance.

## 0.2 CORS is enabled for local dev — different ports

`SameSite` is scoped
to *site* (scheme + registrable domain), and **port is not part of that comparison**. A page on
`http://localhost:3000` calling `http://localhost:3001` is cross-*origin* but same-*site*, so a
`SameSite=Strict` cookie is still attached. The actual blocker for different ports is plain CORS:
without the right response headers, the browser withholds the response from JS entirely,
regardless of what the cookie does.

That's now solved with Fiber's `cors` middleware (`internal/core/server/server.go`), enabled via
the `CORS_ALLOWED_ORIGINS` env var (comma-separated, default `http://localhost:3000`) and wired
with `AllowCredentials: true`. **Your `fetch`/`axios` calls must set `credentials: 'include'`** (or
equivalent) or the browser won't send/store `FORTIS_SESSION` even with CORS configured correctly —
this is a separate opt-in from the CORS headers themselves.

The API listens on `SERVER_PORT` (default `3001`), so a frontend dev server on `3000` works with the
defaults. If the frontend runs elsewhere, set `CORS_ALLOWED_ORIGINS` to its origin.

If a same-origin reverse proxy (Caddy, nginx, or your frontend tool's own dev-server proxy) is ever
preferred over CORS — e.g. for production, where CORS is more surface area than necessary — that
remains a valid alternative; it just isn't the path this backend is configured for today.

## 0.2.1 Rate limiting: rapid retries will start returning the generic 404 too

Every route under `/api/v1/auth/*` and `/api/v1/setup/*` is rate-limited per IP (fixed window,
default 100 requests/minute, `cfg.RateLimit.RequestsPerMinuteGlobal`). Once the limit is hit within
the window, **every further request — including ones with perfectly valid credentials — gets the
same generic `404`** described in §0. There is no `429` and no distinguishing header; a rate-limited
request is byte-for-byte identical to a wrong-passcode or malformed-body request.

**Design consequence:** don't build aggressive auto-retry logic on `/knock`, `/np-knock`, or
`/passcode-login` — a tight retry loop (e.g. resubmitting on every keystroke, or retrying instantly
on a transient network blip) can burn through the window and lock the operator out of their own
login attempt for up to a minute, with a failure screen indistinguishable from "wrong passcode."
Debounce form submissions and avoid automatic retries; if you must retry, back off by at least a
few seconds.

## 0.3 The session cookie's `Secure` flag — no HTTPS needed locally, as long as it's literally `localhost`

`FORTIS_SESSION` is set with `Secure: true`, `HttpOnly: true`, `SameSite: Strict`
(`passcode_login.go`). Normally a `Secure` cookie requires HTTPS — but every major browser treats
`http://localhost` and `http://127.0.0.1` specifically as a "potentially trustworthy origin" (a
carve-out in the secure-contexts spec), so `Secure` cookies are set and sent over plain HTTP for
these two hosts, no TLS required. This only applies to those exact hostnames — a LAN IP
(`192.168.x.x`), a custom `.local`/`.test` domain, or your machine's real IP all fall back to
needing real HTTPS.

**Practical rule for local dev:** run both the frontend dev server and the API bound to
`localhost` (not `0.0.0.0`, not your LAN IP), and the `Secure` cookie works with zero extra
infrastructure. If you later stand up a same-origin reverse proxy for other reasons (see §0.2),
terminating TLS there works too and is what you'd want in prod regardless.

---

## 1. Mental model

There are two independent trust gates before the app is usable at all:

1. **First boot**: no root passcode exists yet → only `/api/v1/setup/*` works. You build a
   one-time enrollment wizard.
2. **Normal operation**: root passcode exists → Cloudflare drops everything except `/knock`,
   `/np-knock`, and requests carrying a valid `FORTIS_SESSION` cookie. Every other route
   (including the app's real pages) is unreachable without a session cookie. You build a
   login flow with two paths (phone available / phone unavailable) that converge on one
   passcode-entry screen.

```
No root passcode  ──► Setup wizard (one-time)
Root passcode exists ──► Login:
    Flow A (has phone)  ──► POST /knock          ──► wait for Telegram tap ──► POST /passcode-login
    Flow B (no phone)   ──► POST /np-knock (grid) ──► POST /matrix-verify   ──► POST /passcode-login
                                                                                        │
                                                                                        ▼
                                                                          FORTIS_SESSION cookie set
                                                                          → app pages become reachable
```

---

## 2. Setup flow (first boot only)

Base path: `/api/v1/setup`. These are the only endpoints reachable before a root passcode exists.

### `GET /setup/status` — always open, no gate

Call this on app load to decide whether to show the setup wizard or the login screen.

Response `200`:
```json
{ "rootExists": false }
```

### Enrollment UI — the grid generates the password

`/setup/generate-grid` is how the root passcode itself gets generated:

1. **`POST /setup/generate-grid`** (guarded by `RequireNoRoot`) → `200` with a fresh 5×5 grid:
   ```json
   { "id": "<gridID>", "rows": 5, "cols": 5, "cells": [["K","7","R","N","2"], ...] }
   ```
   Render it with A–E / 1–5 labels over the returned `cells` array.
2. The operator picks a sequence of **at least 4** cells on this grid — order matters. This single
   choice does double duty:
   - **Reading the characters at those positions off *this* grid, in order, and concatenating them
     is the raw passcode.** Do this client-side (index into `cells` for each `{row, col}` you
     collected) and that concatenated string is what you send as `passcode`.
   - **The positions themselves** (not the characters) are what gets stored permanently as
     `GridPositions` — the operator's memorized coordinate sequence for future Flow B logins,
     which will show a *different* random grid each time. The operator writes the **positions**
     (e.g. `A2, C5, D1, B3`) on their physical wallet card, not the characters — the characters
     shown here are one-time and never repeat.
3. Submit `POST /setup/create-root` with the derived passcode string and the same positions (see
   below). Note the request does **not** include the `gridId` — the server does not re-validate
   the passcode against the grid it came from; it just stores whatever string you send, hashed.
   The grid is purely a client-side password-generation aid, not a server-verified source. This
   means there's no server-side enforcement that the submitted passcode actually came from a real
   grid — trust the operator's client to do this correctly, and don't skip it for convenience,
   since skipping it would desync their physical card from their actual passcode.

The generated grid has a 5-minute TTL server-side (`matrix.GridTTL`), but since `create-root`
never references the `gridId`, there's no failure mode if the operator takes longer than 5 minutes
— they just need to have read the characters off the grid before it visually disappears from your
UI (you don't need to keep polling or re-fetching it).

### `POST /setup/create-root` — the actual enrollment submission

Guarded by `RequireNoRoot` — returns `403` if a root passcode already exists (also enforced at the
DB level, so this can never succeed twice).

Request:
```json
{
  "name": "operator-name",
  "passcode": "7PMB",
  "positions": [
    { "row": 0, "col": 1 },
    { "row": 2, "col": 4 },
    { "row": 3, "col": 0 },
    { "row": 1, "col": 2 }
  ]
}
```
- `passcode` is the string you derived in step 2 above (characters read off the generated grid at
  the chosen positions, concatenated in order) — not something the operator types separately.
- `row`/`col` are **0-indexed** (`A1` = `{row:0, col:0}`, `E5` = `{row:4, col:4}`). Convert your
  A–E / 1–5 labels to 0-indexed ints before submitting.
- `positions` needs at least 4 entries; each must be within `0..4` for both row and col.
- Order matters — it's both the order characters were read (for deriving `passcode`) and the order
  the operator will read their card in during future Flow B logins.

Responses:
| Status | Body | Meaning |
|---|---|---|
| `201` | `{ "message": "root passcode created" }` | Success — WAF setup window closes automatically. Redirect to login. |
| `400` | `{ "error": "name, passcode, and positions are required" }` | Missing fields in the request itself |
| `400` | `{ "error": "invalid positions or passcode" }` | Fewer than 4 positions, or out-of-bounds row/col |
| `403` | `{ "error": "root passcode already exists" }` (or `"setup already complete"` from the guard) | Enrollment already done — someone hit this twice |
| `409` | `{ "error": "a passcode with this name already exists" }` | Name collision (shouldn't happen on first boot, but handle it) |
| `500` | `{ "error": "internal server error" }` | Generic failure |

**Time pressure:** on first boot the backend opens the Cloudflare WAF to `/api/v1/setup/*` for a
hard 5-minute window (a safety timer force-closes it regardless of progress). If the wizard is
abandoned past 5 minutes, the operator must restart the backend process to reopen the window —
the frontend can't recover from this itself. Consider a visible countdown/warning if enrollment is
taking a while, though the backend does not expose the remaining time via any endpoint today.

---

## 3. Login — Flow A (operator has their phone)

Base path: `/api/v1/auth`.

### Step 1 — `POST /knock`

This request is normally fired by the operator's own trusted device (an iOS Shortcut that knows
the knock HMAC key), not typed into your UI. If the frontend needs to trigger it directly, the
body is:
```json
{ "signature": "<hex hmac>", "timestamp": "<unix seconds as string>" }
```
Realistically, your login screen's "I have my phone" path is just: *tell the operator to trigger
their Shortcut*, then move to step 2. There's no passcode field yet.

Response: `202 Accepted`, empty body, on a valid knock. Any problem → the generic `404` (§0).

### Step 2 — wait for Telegram confirmation, then submit passcode

After the knock, the backend messages the operator on Telegram with a "✅ Confirm Login" button.
There is **no push/webhook to the frontend** telling you when that's tapped — the only signal is
whether `/passcode-login` succeeds. The window is 30 seconds from the knock.

Recommended UX: show a "Waiting for confirmation — check Telegram" screen with a countdown from
30s, with a passcode entry form usable immediately. If the operator submits before the Telegram
tap lands, `/passcode-login` will 404 (indistinguishable from wrong password — see §0); just let
them retry within the 30s window. After the window closes, tell them to knock again.

### Step 3 — `POST /passcode-login` (shared with Flow B — see §5)

---

## 4. Login — Flow B (no phone / matrix card)

### Step 1 — `POST /np-knock`

No request body needed. Response `200`:
```json
{
  "id": "<gridID>",
  "rows": 5,
  "cols": 5,
  "cells": [["K","7","R","N","2"], ["4","H","9","A","M"], ...]
}
```
Render this 5×5 grid on screen exactly as returned (row 0 = A, row 4 = E in display terms, but the
API gives you a plain 2D array — you choose the display labels). The operator overlays their
physical wallet card over your rendered grid and reads the characters at their memorized
positions, in the order they memorized them.

This opens a 30-second window scoped to `/matrix-verify` only.

### Step 2 — `POST /matrix-verify`

```json
{ "grid_id": "<gridID from step 1>", "response": "X7K2" }
```
`response` is the concatenated characters the operator read off the grid at their positions, in
order — no separators.

**This is a single-attempt endpoint.** Any wrong answer immediately tears down the WAF window and
wipes all state server-side — there is no retry on the same grid. On failure your only recourse is
telling the user to restart from `/np-knock` (a fresh grid). Make this very clear in the UI before
they submit — don't let them "try again" against the same grid, because the server will reject it
either way (401→ghost 404) and the window is likely already closed.

Response on success: `200`
```json
{ "message": "proceed to passcode login" }
```
This opens a 15-second window scoped to `/passcode-login`.

### Step 3 — `POST /passcode-login` (shared — see §5)

---

## 5. Passcode login (convergence point for both flows)

```json
{ "name": "operator-name", "passcode": "the raw text passcode" }
```

Preconditions enforced server-side, all collapsing to the generic `404`:
- A valid `passcode_pending` state must exist for the caller's IP (set by step 2/3 of Flow A/B) —
  submitting this without having knocked first always 404s.
- Passcode name/hash must match.
- For non-root passcodes, the resolved GeoIP country of the request must match the passcode's
  `location` field — a correct passcode from the wrong country still 404s, with zero indication
  that's what happened.

**Local dev gotcha: only the root passcode will ever log in from `localhost`.** GeoIP
(`geoip2.Reader.Country`) returns `ErrUnknownCountry` for any private/loopback address —
`127.0.0.1`, `192.168.x.x`, `10.x.x.x` all fail to resolve to a country. Since the location check
only applies to non-root passcodes, any non-root passcode you create for testing will **always**
404 at `/passcode-login` when you're developing locally, with no indication why — it looks
identical to a wrong password. Use the root passcode for all local frontend development. Testing
non-root passcodes (and their country lock) requires either a public IP (e.g. a Cloudflare
Tunnel/ngrok pointed at your dev box) or a backend-side dev bypass — raise this with backend before
you sink time debugging a "wrong passcode" that's actually this.

Response on success: `200`, `Set-Cookie: FORTIS_SESSION=...` (see §0.3 for cookie caveats), plus:
```json
{ "message": "authenticated" }
```
Treat the cookie as the actual signal of success — check for a 200 status, not the body content,
and rely on the browser to have stored the cookie (assuming HTTPS is in place per §0.3).

At this point the app's real pages are reachable — build your router to redirect to the
authenticated app shell.

---

## 6. Session lifecycle

### `GET /auth/session` — requires a valid session

Use this on app load to decide whether to show the app shell or the login screen, instead of
probing an unrelated authenticated route.

| Status | Body | Meaning |
|---|---|---|
| `200` | `{"authenticated": true}` | Session valid |
| `404` | ghost (§0) | No/invalid/expired cookie, IP change, UA change, or expired backing passcode — same as everything else |

That's the entire contract — no passcode name, access level, or expiry is returned. Treat any
non-`200` as "not logged in" and redirect to `/login`; don't branch on response body beyond the
status code.

**Important:** a session is bound to IP **and** User-Agent (`RequireSession` /
`ValidateSession`), and is also re-checked against its backing passcode on every call — if the
passcode that opened the session has since expired or been deleted, the session dies immediately
even if its own cookie/TTL hasn't expired yet. If the operator's network changes mid-session (e.g.
Wi-Fi → cellular) or the browser sends a different UA (rare, but e.g. some privacy extensions
randomize it), the session silently dies and looks exactly like "never logged in" — no error, no
reason, just `404` from
`/session` (or any other authenticated call) on the next check. Build the logged-out redirect to
be unsurprising rather than trying to explain why (there's nothing more specific to tell the user).

**Note for future admin tooling:** there is no HTTP endpoint yet for deleting a passcode — `DeletePasscode`
exists only at the service layer. When one is exposed, know that deleting a passcode now cascades to
revoking every session issued from it — an operator logged in under a deleted passcode is kicked out
immediately, not just blocked from future logins.

### `POST /auth/logout` — requires a valid session

Unlike everything else, this route is authenticated, so it returns real errors:

| Status | Meaning |
|---|---|
| `204` | Logged out — cookie cleared, session hard-deleted from MongoDB |
| `404` | No valid session (same ghost pattern via `RequireSession`) |
| `500` | `{"error": "internal server error"}` — revoke failed |

No response body on success (`204 No Content`). Clear any client-side auth state and redirect to
login regardless of the exact status — there's no recoverable state on a failed logout worth
retrying automatically.

---

## 7. Endpoint reference

| Method & path | Auth gate | Body in | Success | Failure |
|---|---|---|---|---|
| `GET /api/v1/setup/status` | none | — | `200 {rootExists}` | `500` |
| `POST /api/v1/setup/generate-grid` | `RequireNoRoot` | — | `200` grid JSON | `403` / `500` — used to generate the root passcode, see §2 |
| `POST /api/v1/setup/create-root` | `RequireNoRoot` | `{name, passcode, positions[]}` | `201` | `400` / `403` / `409` / `500` |
| `POST /api/v1/auth/knock` | none | `{signature, timestamp}` | `202` | `404` (generic) |
| `POST /api/v1/auth/np-knock` | none | — | `200` grid JSON | `404` (generic) |
| `POST /api/v1/auth/matrix-verify` | none | `{grid_id, response}` | `200 {message}` | `404` (generic), single attempt |
| `POST /api/v1/auth/passcode-login` | none (state-gated) | `{name, passcode}` | `200 {message}` + cookie | `404` (generic) |
| `POST /api/v1/auth/logout` | `RequireSession` (cookie) | — | `204` | `404` / `500` |
| `GET /api/v1/auth/session` | `RequireSession` (cookie) | — | `200 {authenticated:true}` | `404` (generic) |

---

## 8. Server-side timers that constrain your UI

| Window | Duration | Starts at | What happens on expiry |
|---|---|---|---|
| Knock → Telegram confirm | 30s | `/knock` success | State wiped, WAF closed, must knock again |
| Matrix grid validity | 30s | `/np-knock` success | Grid + state expire, must `/np-knock` again |
| Matrix-verify → passcode-login (Flow B) | 15s | `/matrix-verify` success | Must restart from `/np-knock` |
| Passcode-login window (Flow A, post-Telegram-tap) | 30s | Telegram button tap, **not** `/knock` itself | Must knock again |
| First-boot setup window | 5 min | backend boot with no root | Setup unreachable until process restart |
| Knock HMAC replay window | 30s | signature's own timestamp | Only relevant to the device generating the knock, not your UI |

None of these are exposed via API (no "seconds remaining" field) — any countdown you show is a
client-side estimate starting from when you got the relevant response, not a value read from the
server.

---

## 9. Suggested frontend routes/screens

- `/setup` — wizard: `generate-grid` → A1–E5 picker over the returned cells (no separate passcode
  field — it's derived from the picked cells) → `create-root`. Gate the whole app behind
  `GET /setup/status` on load; if `rootExists: false`, force this route.
- `/login` — entry point offering "I have my phone" (Flow A) vs "I don't have my phone" (Flow B).
- `/login/flow-a/waiting` — post-knock countdown + passcode form.
- `/login/flow-b/grid` — renders the `/np-knock` grid, single response input, explicit "you get
  one shot" warning before submit.
- `/login/flow-b/passcode` — passcode form after successful `matrix-verify`, same countdown
  pattern as Flow A.
- Authenticated app shell — any route here should treat a `404` from *any* API call as "session
  died, redirect to `/login`" per §6.

---

## 10. Open questions — resolved

1. **Cross-origin setup — CORS, decided.** Rather than a same-origin proxy, the backend now runs
   Fiber's `cors` middleware (`CORS_ALLOWED_ORIGINS` env var, default `http://localhost:3000`,
   `AllowCredentials: true`). See §0.2 for the full explanation.
   Frontend `fetch` calls must set
   `credentials: 'include'`.

2. **Cookie `Secure` in local dev — no HTTPS needed.** `localhost`/`127.0.0.1` are treated as
   secure contexts by all major browsers, so the `Secure` cookie attribute is satisfied over plain
   HTTP as long as both frontend and API are bound to `localhost` specifically. See §0.3.

3. **Session-check endpoint — built.** `GET /api/v1/auth/session` (behind `RequireSession`) is
   live — see §6. Returns `{"authenticated": true}` on `200`, ghost `404` otherwise. Nothing more.

4. **Countdown data — keep it client-side-only, don't add server timestamps.** Every window in
   the table in §8 (30s, 30s, 15s, 5min) is a hardcoded Go constant, not env-configurable — there
   is nothing that can drift between what's documented here and what the server actually enforces.
   Hardcoding these same numbers in the frontend costs nothing and avoids clock-skew edge cases
   that come with trusting a server-emitted `expires_at`. Revisit this only if these durations
   become configurable per-deployment (`KNOCK_WINDOW_SECS`-style env vars) — that would be the
   trigger to start exposing real expiry timestamps in responses instead of hardcoded constants.
