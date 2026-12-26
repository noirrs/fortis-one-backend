# Frontend Integration: Silent Token Refresh

This describes how the frontend keeps a session alive across the short-lived
access token, using the `/api/v1/auth/refresh` endpoint. Read this alongside
[auth-api.md](auth-api.md), which covers the
login flows themselves.

## The two cookies

On successful login the server sets **two** cookies. Both are `HttpOnly`,
`Secure`, `SameSite=Strict` — **JavaScript cannot read either of them**, and the
browser attaches them automatically. You never touch the token values.

| Cookie | Lifetime | Sent on | Purpose |
|--------|----------|---------|---------|
| `FORTIS_SESSION` | 15 minutes | every request (`Path=/`) | the access token — proves the request is authenticated |
| `FORTIS_REFRESH` | up to 10 days | **only** `/api/v1/auth/refresh` (`Path=/api/v1/auth/refresh`) | used to mint a new access token when the old one expires |

Because the refresh cookie is path-scoped, it is **not** sent on normal API
calls — only when you explicitly POST to the refresh endpoint. That is by
design; do not try to change it.

## Every request must send cookies

All authenticated calls (and the refresh call) must include credentials so the
browser sends the cookies:

```js
fetch("/api/v1/auth/session", { credentials: "include" })
```

With `fetch`, use `credentials: "include"`. With `axios`, set
`withCredentials: true`.

## The refresh endpoint

```
POST /api/v1/auth/refresh
```

- **No request body.** The `FORTIS_REFRESH` cookie carries everything.
- **Success:** `200 { "message": "refreshed" }` and fresh `FORTIS_SESSION` +
  `FORTIS_REFRESH` cookies are set on the response (the refresh token is
  rotated every time — see below).
- **Failure:** `404` (see the next section on why).

## Understand the 404 convention

This backend **never leaks whether an auth request failed for a real reason.**
Bad token, expired session, wrong IP, revoked session, replayed token,
rate-limited — *all of them return a `404`*, byte-for-byte identical to hitting
a URL that doesn't exist. There are no `401`/`403`/`429` responses on the
unauthenticated auth surface.

So on the frontend, treat this as the rule:

> A `404` on a call you expected to succeed = "not authenticated (anymore)",
> **not** "route missing."

## Silent-refresh pattern

Wrap your authenticated API calls so that a `404` triggers one refresh attempt,
then a single retry:

```js
async function apiFetch(input, init = {}) {
  const opts = { ...init, credentials: "include" };

  let res = await fetch(input, opts);
  if (res.status !== 404) return res;

  // Access token may have expired — try to refresh once, then retry.
  const refreshed = await refreshSession();
  if (!refreshed) {
    redirectToLogin();      // refresh also failed → truly logged out
    return res;
  }
  return fetch(input, opts); // retry the original request once
}
```

### Serialize refresh — only one in flight at a time

The refresh token is **rotated on every call**: each successful refresh
invalidates the previous refresh token. If two requests 404 at the same moment
and both POST `/refresh` in parallel, the second one presents an
already-rotated token — the server treats that as a **stolen-token replay and
revokes the entire session**, logging the user out.

So concurrent 404s must share a *single* in-flight refresh:

```js
let refreshInFlight = null;

function refreshSession() {
  if (!refreshInFlight) {
    refreshInFlight = fetch("/api/v1/auth/refresh", {
      method: "POST",
      credentials: "include",
    })
      .then((r) => r.status === 200)
      .finally(() => { refreshInFlight = null; });
  }
  return refreshInFlight;   // every caller awaits the same promise
}
```

## How long a session lasts

- Each refresh resets the ~10-day refresh window (**sliding**): an actively-used
  session keeps going without re-login.
- But refresh **never** extends the session's absolute cap (up to 30 days from
  login). When that cap is reached — or after ~10 days of no refresh at all —
  `/refresh` returns `404` and the user must log in again.
- Nothing to implement for this; just know that an eventual `404` from
  `/refresh` is normal and means "send them to login."

## Logout caveat

`POST /api/v1/auth/logout` is behind session auth — it needs a **valid access
token**. If the user has been idle and the access token has already expired,
logout will `404`. Refresh first, then log out:

```js
async function logout() {
  let res = await fetch("/api/v1/auth/logout", {
    method: "POST",
    credentials: "include",
  });
  if (res.status === 404) {
    if (await refreshSession()) {
      res = await fetch("/api/v1/auth/logout", {
        method: "POST",
        credentials: "include",
      });
    }
  }
  redirectToLogin(); // either way, the local session is over
}
```

Logout clears **both** cookies server-side and revokes the session.

## Local development note

Both cookies are `Secure`, so the browser will only store and send them over
**HTTPS**. Over plain `http://localhost` they are silently dropped and every
authenticated call will 404. Run the frontend against an HTTPS origin (or a
TLS-terminating dev proxy) when testing the authenticated flows.
