# Fortis Authentication Design

## Overview

Authentication is a two-phase, two-path system. The first phase (**knock**) opens a time-boxed ingress window at the Cloudflare WAF layer for the client's IP. The second phase (**passcode-login**) is the shared convergence point where the actual credential is verified. There are no persistent open endpoints — by default Cloudflare drops all traffic except `/knock` and requests carrying a valid `FORTIS_SESSION` cookie.

```
                    ┌──────────────────────────┐
                    │    Cloudflare WAF Edge    │
                    │                           │
  All traffic ──>  │  No cookie & not /knock?  │──> DROP
                    │  Has FORTIS_SESSION?       │──> Pass to Go backend
                    │  /knock or /np-knock?      │──> Pass to Go backend
                    └──────────────────────────┘
```

---

## Runtime Dependencies

| System       | Purpose                                                           | Config key(s)                          |
|--------------|-------------------------------------------------------------------|----------------------------------------|
| MongoDB      | Passcode documents, session documents, audit archive              | `DATABASE_URI`, `DATABASE_NAME`        |
| HashiCorp Vault | Log data-key management, passcode pepper (KV), knock HMAC key (KV), JWT signing key (KV) | `VAULT_ADDRESS`, `VAULT_TOKEN` |
| Redis        | Auth state machine TTL keys, matrix grid challenge cache          | `REDIS_ADDRESS`                        |
| Cloudflare   | WAF dynamic IP rule management                                    | `CF_API_TOKEN`, `CF_ZONE_ID`, `CF_WAF_RULE_ID` |
| Telegram     | Out-of-band confirmation push (Flow A)                            | `TELEGRAM_BOT_TOKEN`, `TELEGRAM_CHAT_ID` |

---

## Passcode Hashing (Pepper + Argon2id)

All passcodes are stored as:

```
argon2id( HMAC-SHA256(pepper, rawPasscode) )
```

1. `pepper` is fetched from Vault KV at path `secret/fortis/passcode-pepper` at service startup (cached in memory for the process lifetime; not rotated at runtime since rotation invalidates all existing hashes).
2. `HMAC-SHA256(pepper, rawPasscode)` is computed in-process and base64url-encoded.
3. The encoded HMAC output is fed into `argon2id.Hash()` as the input string.
4. Only the argon2id PHC string is stored in MongoDB — the raw input and pepper never touch the database.

**Verification path** (`ValidatePasscode`):
- Recompute `HMAC-SHA256(pepper, rawInput)`
- Call `argon2id.Verify(hmacOutput, storedHash)`
- Return `ErrUnauthorized` on any failure — never distinguish wrong-password from not-found to callers.

> **Pepper rotation note**: Rotating the Vault KV pepper value requires re-hashing every passcode. This must be done as a deliberate migration, not automatically. The pepper version can be tracked via Vault KV versioning.

---

## Location Lock

Non-root passcodes carry a `location` field (ISO 3166-1 alpha-2 country code, e.g. `"DE"`) that acts as an access control constraint, not just audit metadata.

| Passcode level | Location check on `/passcode-login`                                  |
|----------------|----------------------------------------------------------------------|
| `root`         | No location lock — allowed from any country.                         |
| `admin` / `write` / `read` | Request's GeoIP country code must match passcode's `location` field. Mismatch → `ErrUnauthorized`. |

GeoIP resolution uses the client IP captured at the Go backend (after Cloudflare passes it through `CF-Connecting-IP`).

---

## Flow A — Standard Access

**Endpoint:** `POST /api/v1/auth/knock`

Used when the operator has access to their trusted mobile device (iOS Shortcut or equivalent).

### Steps

**1. Knock payload (client-side)**
The client device generates:
```
timestamp = current Unix timestamp (seconds)
secret    = fetched from Vault KV: secret/fortis/knock-key
signature = HMAC-SHA256(secret, timestamp_string)
```
The HTTP request body: `{ "signature": "<hex>", "timestamp": <unix> }`.

**2. IP harvesting**
The Go backend reads the client's public IP from `CF-Connecting-IP` (set by Cloudflare; falls back to `X-Forwarded-For`, then `RemoteAddr`).

**3. Vault HMAC verification**
- Fetch `secret/fortis/knock-key` from Vault KV.
- Recompute `HMAC-SHA256(knockKey, timestamp_string)` in-process.
- Constant-time compare with submitted signature.
- Reject if `|now - timestamp| > 30s` (replay window).

**4. Cloudflare WAF window**
Call Cloudflare API to rewrite the single dynamic WAF rule expression:
```
ip.src eq <client_ip>
```
This opens a 30-second ingress window to `/api/v1/auth/passcode-login` for this IP only.

**5. Telegram notification**
Send an inline-button message to the configured `TELEGRAM_CHAT_ID`:
```
🔐 Knock received from <client_ip> at <time>
[✅ Confirm Login]
```

**6. Redis state initialization**
```
SET fortis:auth:state:awaiting_telegram:<client_ip>  1  EX 30
```

**7. Response**
`202 Accepted` — no body. The client must now wait for Telegram confirmation and then hit `/passcode-login` within the window.

### Telegram confirmation (long poll)

When a knock state entry exists in Redis, a goroutine is spawned that long-polls `getUpdates` from the Telegram API. It runs **only for the duration of the 30-second window** — no idle polling when there is no active knock.

The goroutine receives two termination signals:
- **Context timeout** (`context.WithTimeout(ctx, 30*time.Second)`) — hard deadline. When it fires, the HTTP client connection is cancelled immediately and the goroutine exits. Prevents goroutine leaks if the user never taps the button.
- **Cancel channel** — fired early by the `/passcode-login` handler on successful authentication. Frees resources before the 30-second deadline in the happy path.

On receiving the button callback:
- Verify the callback data matches the expected token for this knock.
- Transition Redis state:
  ```
  DEL  fortis:auth:state:awaiting_telegram:<client_ip>
  SET  fortis:auth:state:passcode_pending:<client_ip>  "flow_a"  EX 30
  ```
- Answer the Telegram callback (clear button spinner).
- Fire the cancel channel — the goroutine exits cleanly.

If the 30-second context deadline fires before confirmation, the goroutine exits with no state transition. `/passcode-login` will find no valid state for this IP and return a ghost `404`.

---

## Flow B — No-Phone Matrix Access

**Endpoint:** `POST /api/v1/auth/np-knock`

Used when the trusted device is unavailable. Authentication shifts entirely to a physical **Matrix Card** kept in the operator's wallet.

### Steps

**1. Silent trigger**
Raw HTTP request to `/np-knock`. No payload required (or optional identity hint).

**2. IP harvesting & immediate WAF window**
Same IP extraction as Flow A. Cloudflare WAF rule is immediately rewritten to allow the client IP, but targeting `/api/v1/auth/matrix-verify` (not `/passcode-login`):
```
ip.src eq <client_ip> and http.request.uri.path eq "/api/v1/auth/matrix-verify"
```
30-second TTL.

**3. Matrix grid challenge generation**
Generate a fresh 5×5 random grid (via `passcodeService.GenerateGrid(ctx)`).

**4. Redis state + grid caching**
```
SET fortis:auth:state:matrix_pending:<client_ip>  <gridID>  EX 30
SET fortis:auth:grid:<gridID>                     <gridJSON>  EX 30
```
The grid is stored in Redis (replaces the in-memory GridStore). The GridID is stored against the client IP for the verification step.

**5. Response**
`200 OK` — body contains the raw 5×5 grid cells for display:
```json
{
  "id": "<gridID>",
  "rows": 5,
  "cols": 5,
  "cells": [["A","B",...], ...]
}
```

---

## Matrix Verification

**Endpoint:** `POST /api/v1/auth/matrix-verify`  
**Exclusive to Flow B.** This route is only accessible behind the WAF window opened by `/np-knock`.

### Physical card

The operator's wallet card is a printed 5×5 template showing position labels (rows A–E, columns 1–5). The card itself is blank — it is a grid overlay. Their secret is the sequence of positions they memorized and stored during root passcode enrollment (e.g. `A5 → C3 → B2 → D1`). These are stored as `GridPositions` on their Passcode document.

### Steps

**1. Payload**
```json
{ "grid_id": "<gridID>", "response": "X7K2" }
```
The operator overlaid their card on the screen grid, read the characters at their memorized positions in order, and typed them. The `grid_id` received in the `/np-knock` response is submitted alongside the response string.

**2. State lookup (IP-primary)**
- Fetch `fortis:auth:state:matrix_pending:<client_ip>` from Redis → get the **expected** `gridID`.
- If missing or expired → ghost `404`. No further information given.
- If the submitted `grid_id` does **not** match the expected `gridID` for this IP → ghost `404`. This prevents a stolen or guessed `gridID` from being used from a different IP address; the IP is always the trust anchor.

**3. Grid + position lookup**
- Fetch the grid JSON from Redis key `fortis:auth:grid:<expectedGridID>`.
- Load the root passcode document from MongoDB → read `GridPositions`.

**4. Expected string reconstruction**
Iterate `GridPositions` in order against the cached grid, concatenate characters → expected string.

**5. Comparison**
Constant-time compare `submitted_response == expected_string`.

**Max attempts: 1.** Any failure:
- Hard-delete both Redis keys.
- Call Cloudflare API to close the WAF window immediately.
- No error detail returned — ghost `404` only.

**On success:**
```
DEL  fortis:auth:state:matrix_pending:<client_ip>
DEL  fortis:auth:grid:<gridID>
SET  fortis:auth:state:passcode_pending:<client_ip>  "flow_b"  EX 15
```
Cloudflare WAF rule is rewritten to allow the IP on `/api/v1/auth/passcode-login` for 15 seconds.

---

## Final Passcode Authentication (Both Flows)

**Endpoint:** `POST /api/v1/auth/passcode-login`

The convergence point. The client IP must have a `fortis:auth:state:passcode_pending` key in Redis (set by either flow).

### Steps

**1. State gate**
```
GET fortis:auth:state:passcode_pending:<client_ip>
```
If missing or expired → ghost `404`. Cloudflare WAF should already be blocking, but this is a second check at the application layer.

**2. Payload**
```json
{ "name": "<passcode name>", "passcode": "<raw passcode>" }
```

**3. Pepper + argon2id verification**
Call `ValidatePasscode(ctx, name, rawPasscode)`. This:
- Computes `HMAC-SHA256(pepper, rawPasscode)` internally.
- Verifies against stored argon2id hash.
- Checks `ExpiresAt`.
- Returns `ErrUnauthorized` on any failure (no differentiation).

**4. Location lock**
If the matched passcode is not `root`:
- Resolve client IP to country code via GeoIP.
- Compare to `passcode.Location`.
- Mismatch → ghost `404`, immediate WAF teardown.

**5. WAF teardown (goroutine)**
Immediately dispatch a goroutine to reset the Cloudflare WAF rule expression to reject all IPs (close the window for everyone, including this IP).

**6. Session creation**
Write a `Session` document to MongoDB (handled by `auth` module):
- Bound to `PasscodeID`, `IP`, `UserAgent`.
- Hard-delete on logout (no soft delete).

**7. JWT issuance**
Generate an encrypted JWT encapsulating `{ sessionID, passcodeID }`:
- Signing key is fetched from Vault KV at path `secret/fortis/jwt-key` at bootstrap and cached for the process lifetime. The `JWT_SECRET_KEY` env var is **not used** — the key never touches the filesystem or environment.
- Signed with HMAC-SHA256 using the Vault-fetched key bytes.
- Set as `FORTIS_SESSION` cookie: `HttpOnly`, `SameSite=Strict`, `Secure`.

**8. Redis cleanup**
```
DEL fortis:auth:state:passcode_pending:<client_ip>
```

**9. Expired passcode handling**
If the authenticated passcode's `ExpiresAt` has passed (caught during validation), after session creation:
- Hard-delete from `passcodes` collection.
- Asynchronously insert into an `passcodes_archive` collection for audit.

---

## Redis Key Schema

| Key pattern                                          | Value           | TTL   | Set by           | Consumed by         |
|------------------------------------------------------|-----------------|-------|------------------|---------------------|
| `fortis:auth:state:awaiting_telegram:<ip>`           | `1`             | 30s   | `/knock`         | Telegram poller     |
| `fortis:auth:state:passcode_pending:<ip>`            | `"flow_a"` or `"flow_b"` | 30s / 15s | Telegram poller / `/matrix-verify` | `/passcode-login` |
| `fortis:auth:state:matrix_pending:<ip>`              | `<gridID>`      | 30s   | `/np-knock`      | `/matrix-verify`    |
| `fortis:auth:grid:<gridID>`                          | JSON grid       | 30s   | `/np-knock`      | `/matrix-verify`    |

---

## Cloudflare WAF Rule Management

A single pre-existing custom WAF rule (`CF_WAF_RULE_ID`) with a dynamic expression is rewritten via the Cloudflare Rules API on each state transition. Default (closed) expression:

```
(ip.src eq 0.0.0.0)
```

This expression never matches real traffic, effectively blocking all non-cookie requests. On a knock, it is rewritten to the client's IP + target path. On session issuance or failure, it is reset to the closed expression.

---

## Production Edge Case Mitigations

### 1. Matrix Verification IP Collision (Flow B)

**Risk:** In shared NAT environments (e.g. university Wi-Fi, corporate NAT), multiple users may share the same public IP. Storing the active `gridID` keyed only by IP means a collision is possible — two users hitting `/np-knock` from the same IP would overwrite each other's grid state.

**Fix:** The `/matrix-verify` request body includes the `grid_id` returned by `/np-knock`. On the server, the IP is **primary**: `fortis:auth:state:matrix_pending:<ip>` is fetched first to get the expected `gridID`. The submitted `grid_id` must match that expected value before the grid is fetched or any verification proceeds. Mismatch → ghost `404` immediately. The IP remains the trust anchor; the `grid_id` is a secondary confirmation that prevents cross-session confusion.

---

### 2. Goroutine Leak in Telegram Long-Polling (Flow A)

**Risk:** The long-polling goroutine calls `getUpdates` with an open HTTP connection. If the operator never taps the Telegram button, the Redis key expires after 30 seconds but the goroutine can remain blocked on the HTTP response until the Telegram API's own timeout fires (potentially minutes), leaking the goroutine.

**Fix:** Two-signal termination model:
- `context.WithTimeout(ctx, 30*time.Second)` is the **hard deadline**. When it fires, the Go HTTP client cancels the connection immediately, unblocking the goroutine.
- A **cancel channel** passed into the goroutine allows early exit when the confirmation is received and state transitions successfully. In the happy path (button tapped), the goroutine exits well before the 30-second deadline.

The goroutine is **never started when there is no active knock** — no background polling at idle.

---

### 4. First-Boot WAF Lockout

**Risk:** On an empty system (`rootExists == false`), the Cloudflare WAF is in its default closed state — `(ip.src eq 0.0.0.0)`. Because no root passcode, knock key, or matrix coordinates exist yet, the operator cannot trigger `/knock` or `/np-knock` to open a window. The setup endpoints (`/api/v1/setup/*`) are the only way to create the root credential, but they are unreachable because the WAF blocks everything that isn't a knock or a valid session cookie. The result is an immediate system lockout on every fresh deployment.

**Fix:** After step 15 of the bootstrap sequence (routes registered, server about to listen), the backend queries MongoDB to check whether a root passcode exists. If `rootExists == false`, it immediately calls the Cloudflare API to rewrite the WAF rule to:

```
(http.request.uri.path matches "^/api/v1/setup/")
```

This opens the `/api/v1/setup/*` prefix and nothing else — all auth endpoints, module endpoints, and everything else remain blocked.

Two automatic closure triggers are then armed:

1. **Successful root creation:** `POST /api/v1/setup/create-root` calls `cloudflare.CloseWindow()` as its final step before returning `201`. The WAF reverts to `(ip.src eq 0.0.0.0)` immediately.
2. **5-minute safety timer:** A background goroutine started at the same time as the WAF open fires after 5 minutes. If the root passcode still does not exist at that point, it force-calls `cloudflare.CloseWindow()` regardless. This prevents an abandoned first-boot from leaving the setup surface permanently exposed.

The Cloudflare WAF client requires a new method for this: `OpenSetupWindow(ctx)`, which uses a path-prefix expression rather than the exact-path allowlist used by `OpenWindowForPath`. The setup paths are hardcoded into this method — no caller input involved.

```
Bootstrap check:
  rootExists == false
        │
        ▼
  cloudflare.OpenSetupWindow()    ◄──── WAF now allows /api/v1/setup/* only
        │
        ├─── Goroutine: time.After(5 min) ──► cloudflare.CloseWindow() if still no root
        │
  Operator hits /setup/generate-grid
  Operator hits /setup/create-root
        │
        ▼
  cloudflare.CloseWindow()        ◄──── WAF back to (ip.src eq 0.0.0.0)
```

---

### 3. JWT Signing Key via Vault (Not Env Var)

**Risk:** `JWT_SECRET_KEY` stored as a plaintext environment variable is exposed to anyone with access to the process environment (container inspect, `/proc/self/environ`, leaked `.env` files, cloud metadata APIs). A stolen signing key allows offline token forgery for any session.

**Fix:** The JWT signing key is fetched from Vault KV (`secret/fortis/jwt-key`) at bootstrap, stored in memory for the process lifetime, and **never written to the filesystem or environment**. An attacker who obtains the MongoDB database and the server environment still cannot forge tokens without also compromising Vault. This extends the same "Vault as the root of trust" philosophy used for the passcode pepper and knock key.

The `JWT_SECRET_KEY` config variable is removed.

---

## Security Properties

| Property | Mechanism |
|---|---|
| Offline hash cracking impossible | Vault-held pepper; DB dump alone is useless without Vault access |
| JWT offline forgery impossible | JWT signing key in Vault KV, never in env vars or filesystem |
| Replay attack prevention | 30-second HMAC timestamp window on `/knock` |
| Shoulder surfing (matrix) | Grid characters change on every `/np-knock`; only positions are permanent |
| Brute force (matrix) | Single attempt allowed; failure immediately closes WAF window |
| Endpoint enumeration | Cloudflare drops all traffic by default; endpoints are unreachable without a prior knock |
| First-boot lockout | Bootstrap auto-opens WAF only to `/api/v1/setup/*`; closes on root creation or after 5 minutes |
| Session fixation | Sessions are IP + UserAgent bound |
| Timing oracle | All verification paths use constant-time comparison |

---

## Future: Trusted Devices Module

Operators will be able to register trusted mobile devices (e.g. iOS Shortcuts identity) using:
1. Root passcode authentication (Flow B or active session).
2. Matrix grid confirmation (new grid generated, positions verified).

Each trusted device stores its HMAC signing key in Vault KV under a per-device path. Flow A knock signature verification will look up the specific device's key. To be implemented as a separate `devices` module.

---

## Full System Walkthrough — From Bootstrap to Session

This section narrates the complete lifecycle in operational order: what happens the first time the app starts, how both auth flows work end-to-end, and what an attacker sees at each stage.

---

### Bootstrap Sequence

When `go run ./cmd/api` is executed, the process initialises every dependency in strict order before serving a single request:

1. **Config** is loaded from environment variables — Redis address, Cloudflare credentials, Telegram tokens, Vault address.
2. **MongoDB** connects. All collection indexes are created (including the partial unique index that prevents two root passcodes from ever existing simultaneously at the DB level).
3. **Redis** connects and is pinged to confirm liveness. This single client is shared by the auth state machine and the matrix grid store.
4. **Vault** connects. Three secrets are fetched via KV reads and held in process memory for the lifetime of the app — never written to disk or env vars:
   - `secret/fortis/passcode-pepper` — the HMAC key applied before every argon2id hash
   - `secret/fortis/jwt-key` — the HMAC-SHA256 JWT signing key
   - `secret/fortis/knock-key` — the key the mobile device uses to sign knock payloads
5. **Vault transit** is initialised separately for log encryption (the `log-master` key).
6. **Logging** starts — terminal sink (immediate) + async MongoDB sink (encrypted with the transit key).
7. **GeoIP** database is loaded into memory from the MaxMind `.mmdb` file.
8. **Cloudflare WAFClient** is initialised with the API token, zone ID, and rule ID.
9. **Telegram Bot** is initialised. No goroutines are started — it only polls when a knock is active.
10. **Auth state store** is initialised over Redis.
11. **Knock Verifier** is initialised with the in-memory knock key and a 30-second replay window.
12. **JWT Signer** is initialised with the in-memory signing key.
13. **All repositories and services** are wired — PasscodeService receives the pepper bytes and the Redis GridStore.
14. **Fiber app** is configured with `CF-Connecting-IP` as the proxy header.
15. **Routes** are registered. The server starts listening.
16. **First-boot WAF check** — MongoDB is queried for a root passcode. Two outcomes:
    - **Root exists:** WAF remains in its default closed state. The system is fully operational and locked down.
    - **No root:** Cloudflare API is called to open the WAF to `/api/v1/setup/*` only (all auth endpoints and module endpoints remain blocked). A background goroutine is started with a 5-minute timer; if the operator has not created the root passcode by then, it force-closes the WAF regardless.

On normal boots (root already exists), the Cloudflare WAF stays closed — every request not carrying a `FORTIS_SESSION` cookie, and not hitting `/knock` or `/np-knock`, is dropped at the edge before reaching the Go process.

---

### First Boot — No Root Passcode

The system is structurally empty. There is no credential, no session, no access. The Cloudflare WAF is open **only** to `/api/v1/setup/*` (see mitigation #4 — the bootstrap sequence detected no root and opened this window automatically). A 5-minute background timer is running; the operator must complete enrollment before it fires and closes the WAF. The operator must bootstrap a root passcode exactly once through the setup endpoints.

**Step 1 — Check status.**
`GET /api/v1/setup/status` is always open. It queries MongoDB and returns `{ rootExists: false }`.

**Step 2 — Generate the matrix grid.**
`POST /api/v1/setup/generate-grid` generates a 5×5 grid of cryptographically random characters (uppercase letters + digits, visually unambiguous charset). The grid is stored in Redis with a 5-minute TTL. The response returns the full grid cells plus a `gridId`.

```
     1    2    3    4    5
  A [ K ][ 7 ][ R ][ N ][ 2 ]
  B [ 4 ][ H ][ 9 ][ A ][ M ]
  C [ W ][ 3 ][ T ][ 6 ][ P ]
  D [ 8 ][ B ][ Y ][ J ][ 5 ]
  E [ Q ][ F ][ C ][ U ][ X ]
```

**Step 3 — Operator selects positions.**
The operator looks at the grid and commits to a sequence of cells — for example: `A2, C5, D1, B3` (minimum 4 positions). These positions, in that exact order, are the permanent secret coordinate sequence stored on the root passcode. The operator also writes these positions on their physical matrix card (a blank 5×5 template they keep in their wallet).

**Step 4 — Submit root passcode creation.**
`POST /api/v1/setup/create-root` with `{ name, gridId, positions: [{row,col},...] }`.

The server:
- Fetches the grid from Redis by `gridId`
- Reads the characters at the submitted positions in order → raw passcode string (e.g. `"7PMB"` for positions A2, C5, D1, B3)
- Applies the Vault pepper: `HMAC-SHA256(pepper, "7PMB")` → base64url-encoded string
- Hashes via `argon2id.Hash(pepperedInput)` → PHC-encoded hash
- Stores the document: `{ name, encryptedPasscode: <hash>, encryptionType: "argon2id", accessLevel: "root", gridPositions: [...], createdBy: nil, expiresAt: nil }`
- Deletes the grid from Redis immediately — one-time use, consumed regardless of outcome
- Calls `cloudflare.CloseWindow()` — the setup WAF window is closed immediately, before the response is returned. The 5-minute safety goroutine also exits at this point (it checks for root existence before acting).

From this point, `/setup/create-root` permanently returns ghost `404` (the `RequireNoRoot` guard blocks it at the application layer, and the partial unique MongoDB index blocks it at the database layer). The root passcode is the system's trust anchor and can never be deleted through the normal API.

**If the 5-minute timer fires before enrollment completes**, the WAF is force-closed. The operator will need to restart the process, which re-runs the bootstrap check and opens the setup window again.

**Subsequent boots.** On every restart, the bootstrap check finds `rootExists == true` and leaves the WAF closed. The system is fully locked down and operational from the first request.

---

### Flow A — Standard Knock (Phone Available)

**Trigger.**
The operator activates their iOS Shortcut (or equivalent trusted device). The device:
- Gets the current Unix timestamp
- Computes `HMAC-SHA256(knockKey, timestamp)` — the knock key is installed securely on the device
- Makes `POST /api/v1/auth/knock` with `{ signature, timestamp }`

Cloudflare sees a request to `/knock` (always open) and passes it through.

**Server processes the knock:**
1. Extracts the client IP from `CF-Connecting-IP`
2. Fetches the knock key from process memory (loaded from Vault at boot)
3. Recomputes the HMAC, does a constant-time comparison with the submitted signature
4. Checks `|now − timestamp| ≤ 30 seconds` — this is the replay window; the same valid signature cannot be reused after 30 seconds
5. Calls Cloudflare API → rewrites the WAF rule expression to `(ip.src eq <ip>)` — the external door opens specifically for this IP
6. Sends a Telegram message with an inline "✅ Confirm Login" button to the operator's Telegram chat
7. Writes Redis key `fortis:auth:state:awaiting_telegram:<ip>` (30s TTL)
8. Spawns a goroutine that begins long-polling Telegram's `getUpdates` API — bounded by a 30-second context timeout and a cancel channel
9. Returns `202 Accepted` immediately — the device interaction is complete

**The goroutine races two outcomes:**

- **Telegram button tapped** → goroutine receives confirmation, transitions Redis state: deletes `awaiting_telegram`, sets `fortis:auth:state:passcode_pending:<ip>` = `"flow_a"` (30s TTL), goroutine exits via the cancel channel
- **30 seconds pass with no tap** → context deadline fires, the HTTP connection to Telegram is cancelled, goroutine exits cleanly, all Redis keys are deleted, the Cloudflare window is closed — the attempt is abandoned with no residual state

**Login.** The operator opens their browser and submits `POST /api/v1/auth/passcode-login`.

---

### Flow B — No-Phone Knock (Physical Matrix Card)

The operator's device is dead, lost, or unavailable. Authentication shifts entirely to the physical wallet card.

**Trigger.** The operator makes `POST /api/v1/auth/np-knock` (no body needed).

**Server responds immediately:**
1. Calls Cloudflare API → rewrites rule to `(ip.src eq <ip> and http.request.uri.path eq "/api/v1/auth/matrix-verify")` — a 30-second window that only opens the single matrix-verify path, nothing else
2. Generates a fresh 5×5 random grid — completely different characters from enrollment
3. Stores it in Redis as `fortis:auth:grid:<gridId>` (30s TTL)
4. Stores `fortis:auth:state:matrix_pending:<ip>` = `<gridId>` (30s TTL)
5. Returns the grid to the client

**Challenge-response.**
The operator takes out their wallet card, overlays it on the screen. At their memorised positions (e.g. A2, C5, D1, B3), they read the characters shown in this brand-new grid. The characters will be completely different from enrollment — this is the security property. They type the resulting string and submit `POST /api/v1/auth/matrix-verify` with `{ grid_id, response }`.

**Server verifies:**
1. Fetches `fortis:auth:state:matrix_pending:<ip>` → the expected `gridId` for this IP
2. Checks submitted `grid_id` == expected `gridId` — IP is the primary trust anchor; this prevents a replayed or cross-session grid ID from being used
3. Fetches the root passcode document from MongoDB → reads `GridPositions`
4. Reconstructs the expected response by reading the stored grid characters at those positions in order
5. Does a constant-time comparison with the submitted response
6. **Deletes the grid immediately, regardless of outcome** — one attempt only, always consumed

**On failure:** all Redis state deleted, Cloudflare window closed immediately. ghost `404`, no detail. The operator must trigger `/np-knock` again to get a completely new grid.

**On success:**
- Rewrites WAF rule to `(ip.src eq <ip> and http.request.uri.path eq "/api/v1/auth/passcode-login")` — 15-second window, only to the passcode-login endpoint
- Transitions Redis state to `passcode_pending` = `"flow_b"` (15s TTL)

---

### Passcode Login — Convergence Point

Both flows arrive here. The operator submits `POST /api/v1/auth/passcode-login` with `{ name, passcode }`.

**1. State gate.**
Server checks `fortis:auth:state:passcode_pending:<ip>` exists. If missing or expired, ghost `404` immediately. Cloudflare should already be blocking this at the edge, but the application enforces it independently as a second layer.

**2. Credential verification.**
- MongoDB lookup by passcode name
- `ExpiresAt` check — if expired, `ErrUnauthorized`
- Pepper applied in-process: `HMAC-SHA256(vaultPepper, submittedPasscode)` → base64url
- `argon2id.Verify(pepperedInput, storedHash)` — deliberately slow (~300ms at configured parameters). The salt and work-factor parameters are embedded in the stored PHC string.
- Constant-time comparison inside argon2id

**3. Location lock** (non-root passcodes only).
GeoIP resolves the client IP to a country code. If it doesn't match the passcode's `location` field → ghost `404`, all state cleaned up.

**4. WAF teardown.**
A goroutine immediately calls `cloudflare.CloseWindow()` — the WAF rule is reset to the closed expression. The external door locks before the response is even written.

**5. Session creation.**
A Session document is written to MongoDB: `{ passcodeId, loginIP, userAgent, location, expiresAt }`. Sessions are hard-bound to both IP and UserAgent. There is no soft-delete — logout physically removes the document.

**6. JWT issuance.**
`HMAC-SHA256(vaultJWTKey, { sessionId, passcodeId, iss, iat, exp })` is signed. The key exists only in process memory, fetched from Vault at boot and never persisted anywhere.

**7. Cookie.**
`FORTIS_SESSION` is set as `HttpOnly`, `Secure`, `SameSite=Strict`. This is the only credential the browser carries for all future requests.

**8. Cleanup.**
`authstate.DeleteAll(ip)` removes all Redis state for this IP. In Flow A, this fires the Telegram goroutine's cancel channel, freeing it immediately rather than waiting for its own context timeout.

---

### Ongoing Access

For every subsequent request to a protected endpoint:

1. Cloudflare sees the `FORTIS_SESSION` cookie → passes the request through (cookie-based WAF exception)
2. `RequireSession` middleware reads the cookie, verifies the JWT signature and expiry using the in-memory Vault key
3. Calls `sessionService.ValidateSession` — checks the live MongoDB session document against the request's IP and UserAgent
4. Any of these fail → ghost `404`:
   - JWT signature invalid or expired
   - Session document not found in MongoDB (revoked or expired)
   - IP changed mid-session
   - UserAgent changed mid-session
5. If valid, the session UUID is attached to the request context and the handler proceeds normally

---

### Logout

`POST /api/v1/auth/logout` (requires a valid session):
1. Reads the `FORTIS_SESSION` cookie, verifies the JWT
2. Hard-deletes the Session document from MongoDB — no soft delete, no archive
3. Clears the `FORTIS_SESSION` cookie from the browser
4. Any subsequent request with the old token will fail at step 3 above — the session no longer exists in the database

---

### What an Attacker Sees

| Attack vector | What happens |
|---|---|
| Scanning for login endpoints | Cloudflare drops the request. No HTTP response, no timing signal, no indication anything is there. |
| Replaying a valid knock signature | Fails after 30 seconds — the timestamp window rejects it. |
| Hitting `/passcode-login` without knocking first | Blocked by Cloudflare at the edge. The route is physically unreachable without a prior knock. |
| Hitting `/setup/create-root` after root exists | `RequireNoRoot` middleware returns `403` at the app layer; MongoDB partial unique index blocks it at the DB layer. |
| Abusing the first-boot setup window | The window only exposes `/api/v1/setup/*`. All auth and module endpoints remain blocked. Window closes automatically after 5 minutes if unused. |
| Getting a matrix grid and brute-forcing the response | Single attempt. Wrong answer closes the WAF window instantly and requires triggering a new `/np-knock`, which generates a completely different grid. |
| Dumping the MongoDB database | Has argon2id hashes with random salts. Without also compromising Vault to obtain the pepper, offline cracking produces outputs that do not match the stored hashes — the pepper is an invisible extra factor that is never in the database. |
| Stealing a `FORTIS_SESSION` cookie | Sessions are bound to both IP and UserAgent. The stolen cookie fails session validation from any different device or network. |
| Stealing the JWT signing key from the filesystem or env | The key does not exist on disk or in environment variables. It lives only in process memory, fetched from Vault at startup. |
