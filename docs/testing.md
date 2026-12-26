# Fortis Testing Guide

## Philosophy

**No mocked databases.** Integration tests hit real MongoDB and Redis via `testcontainers-go`. Mocks hide the bugs that matter — schema mismatches, index violations, TTL races. The only thing we mock is Vault, because spinning up a dev-mode Vault container for every test run adds too much friction and Vault's logic isn't what we're testing.

**Security tests are first-class.** This codebase has explicit security policies (zero leakage, timing equalization, replay prevention). Each policy has dedicated tests that would fail if the policy were accidentally removed.

**Tests live next to code.** Every `foo.go` has a `foo_test.go` in the same package. Integration tests that need external infrastructure live in `_test` suffix packages (e.g. `package authstate_test`) and use the container helpers in `internal/testutil/`.

## Current coverage

As of this writing, the suite has ~100 tests across unit, integration, security-scenario, and fuzz categories, all passing with `-race`:

| Area | Location | Notes |
|---|---|---|
| Knock verifier | `core/knock/knock_test.go` | HMAC, expiry, replay (fake nonce store) |
| Knock nonce store | `core/knock/nonce_test.go` | Redis SET NX EX, TTL expiry — integration |
| Argon2id | `core/security/crypto/argon2id/` | Hash/verify round-trip, malformed hash rejection |
| JWT | `core/security/jwt/jwt_test.go` | Sign/verify, expiry, tampering |
| Matrix grid | `core/security/matrix/` | Generation, derivation, Redis store — integration for the store |
| Timing middleware | `core/server/middleware/timing_test.go` | Floor enforcement |
| Passcode service | `modules/passcode/service_test.go` | Full `CreatePasscode`/`CreateRootPasscode`/`ValidatePasscode` matrix + timing-parity proof |
| Passcode/session repos | `modules/passcode/repository_test.go`, `modules/auth/repository_test.go` | Real MongoDB — integration |
| Auth state machine | `core/authstate/authstate_test.go` | Full transition matrix, TTL, concurrent IP isolation with `-race` |
| Zero-leakage matrix | `modules/auth/handlers/security_test.go` | Every unauthenticated failure path → identical 404 |
| Full Flow A | `modules/auth/handlers/happy_path_test.go` | knock → confirm → login, cookie attribute assertions |
| Fuzz | `*_fuzz_test.go` in knock, argon2id, matrix | See note below |

**A fuzz test caught a real bug during development**: `argon2id.Verify` called `argon2.IDKey` with attacker-controllable `m`/`t`/`p` parameters parsed straight from the PHC string. A crafted hash with `t=0` caused the underlying library to `panic` instead of returning an error — a process crash reachable from any code path that verifies a stored hash. Fixed by validating `m`, `t`, `p`, salt length, and hash length are non-zero before calling into `argon2.IDKey`. This is the textbook payoff of fuzzing: it found an input class no one thought to write by hand.

---

## Test categories

### 1. Unit tests — pure functions, no I/O

These are fast and run with no infrastructure. Target functions with no external dependencies.

| Package | What to test |
|---|---|
| `internal/core/knock` | `Verifier.Verify` — valid sig, wrong key, expired ts, bad hex, replay via mock NonceStore |
| `internal/core/security/crypto/argon2id` | `Hash` + `Verify` round-trip, wrong password, malformed PHC string |
| `internal/core/security/crypto/pepper` | HMAC output is deterministic and changes when key changes |
| `internal/core/security/jwt` | `Sign` + `Verify` round-trip, expired token, tampered payload, wrong issuer |
| `internal/core/security/matrix` | `GenerateGrid` dimensions, `DerivePasscode` correct extraction, out-of-bounds positions, fewer than MinPositions |
| `internal/core/cloudflare` | `patchRule` returns nil when credentials are empty (dev no-op guard) |
| `internal/core/server/middleware` | `MinResponseTime` — response arrives no sooner than d, longer handlers are not delayed past their actual time |

**Run:** `go test ./internal/core/knock/... ./internal/core/security/...` etc.

### 2. Integration tests — real MongoDB + Redis via testcontainers

Spin up throwaway containers per test suite (one `TestMain` per package). Containers start once, tests share them, containers are torn down on exit.

| Package | What to test |
|---|---|
| `internal/modules/passcode` (repo) | `CreatePasscode`, `GetPasscodeByName`, `GetPasscodeByUUID`, unique name index enforcement, `GetPasscodeByAccessLevel` |
| `internal/modules/auth` (repo) | `CreateSession`, `GetSessionByUUID`, `RevokeSession`, `GetActiveSessionsByPasscodeID` |
| `internal/core/authstate` | Full state machine: `SetAwaitingTelegram` → `TransitionToPasscodePending` → `GetPasscodePending` → `DeleteAll`; TTL expiry; can't skip steps |
| `internal/core/security/matrix` (Redis store) | `Store`, `Get`, `Delete`; expired grid returns `ErrGridExpired` |
| `internal/core/knock` (nonce store) | `CheckAndSet` returns false on first call, true on second (same signature); TTL expiry clears the nonce |
| `internal/modules/passcode` (service) | `ValidatePasscode` — correct password succeeds, wrong password fails, unknown name takes ≥ argon2id time (timing test), expired passcode fails |

**Infrastructure:** `internal/testutil/containers.go` exposes `StartMongo(t)` and `StartRedis(t)` helpers that return connection strings and register `t.Cleanup` to stop the container.

**Run:** `go test ./internal/modules/... ./internal/core/authstate/... -tags integration`

### 3. HTTP handler tests — Fiber `app.Test()`

Fiber's `app.Test(req)` sends an `*http.Request` through the full middleware + handler stack without opening a TCP socket. These tests exercise routing, middleware ordering, cookie handling, and response shape.

Each test builds a minimal `*handlers.Handler` with fake/stub services and calls `app.Test()`.

| Scenario | Expected |
|---|---|
| `POST /knock` with valid sig + timestamp | 202, state set in Redis |
| `POST /knock` replayed signature | 404 ghost |
| `POST /passcode-login` with no prior knock state | 404 ghost |
| `POST /passcode-login` after state expires | 404 ghost |
| `POST /passcode-login` correct credentials | 200 + `FORTIS_SESSION` cookie |
| `POST /logout` with valid cookie | 204 |
| `POST /logout` with expired/invalid cookie | 404 ghost (same as no cookie) |
| `GET /api/v1/setup/status` before root exists | 200 `rootExists: false` |
| `POST /api/v1/setup/create-root` after root exists | 403 |

**Run:** `go test ./internal/modules/auth/handlers/... ./internal/modules/setup/...`

### 4. Security scenario tests

These tests encode the security policies explicitly. A future refactor that breaks a policy will break a named, documented test — not just cause a mysterious regression.

#### Zero information leakage (`ghost()` policy)

Every failure path on unauthenticated endpoints must return:
- HTTP status `404`
- Body `{"error":"Not Found"}`
- No `X-Fortis-*` or application-specific headers

Test matrix (each row = one test case, all must produce identical 404 responses):

| Endpoint | Failure trigger |
|---|---|
| `POST /knock` | Empty body |
| `POST /knock` | Valid JSON, wrong HMAC |
| `POST /knock` | Valid JSON, expired timestamp (> 30s old) |
| `POST /knock` | Valid HMAC, replayed signature |
| `POST /np-knock` | Empty body |
| `POST /matrix-verify` | No prior np-knock state |
| `POST /matrix-verify` | Wrong grid positions |
| `POST /passcode-login` | No knock state |
| `POST /passcode-login` | Unknown passcode name |
| `POST /passcode-login` | Known name, wrong passcode |
| `POST /logout` | No cookie |
| `POST /logout` | Expired/malformed cookie |
| `GET /nonexistent` | Route doesn't exist |

The last row is the baseline. All rows must produce bit-identical responses.

#### Timing oracle (`MinResponseTime` + dummy argon2id)

Test that the response time for "passcode not found" is statistically indistinguishable from "wrong password". Measure 10 samples of each, verify both P50 and P95 fall within a 50ms band of each other (argon2id dominates both; the dummy hash ensures the work is done on miss too).

Also verify that `POST /knock` with a bad HMAC still takes ≥ 500ms (the middleware floor).

#### Replay attack prevention

```
1. Generate valid signature S with timestamp T.
2. POST /knock with S, T → expect 202.
3. POST /knock with S, T again (within 30s window) → expect 404.
4. Wait for nonce TTL to expire.
5. POST /knock with S, T again → expect 404 (timestamp now expired, window passed).
```

Verify the nonce key in Redis is set after step 2 and absent after step 4.

#### Auth state machine — cannot skip steps

```
Flow A skip test:
  POST /passcode-login (no knock) → 404

Flow B skip test:
  POST /matrix-verify (no np-knock) → 404
  POST /passcode-login after np-knock but before matrix-verify → 404
```

#### Session cookie security attributes

After successful `POST /passcode-login`, verify the `Set-Cookie` header has:
- `HttpOnly`
- `Secure`
- `SameSite=Strict`
- No `Expires` (session cookie)

#### Concurrent knocks from distinct IPs

Fire 10 concurrent knocks from 10 different IPs. Verify each IP gets independent Redis state and one IP's confirmation does not affect another's.

### 5. Fuzz tests

Go native fuzzing (`go test -fuzz`). These generate random inputs automatically.

| Target | Seed corpus |
|---|---|
| `knock.Verifier.Verify` — timestamp field | `"0"`, `"-1"`, `"99999999999999"`, `"abc"`, `""`, `"\x00"` |
| `argon2id.Verify` — encoded field | valid PHC string, truncated PHC, garbage, empty |
| `matrix.Grid.DerivePasscode` — positions | empty slice, one position, 25 positions, out-of-bounds rows/cols |

Fuzz tests live in `_fuzz_test.go` files and are skipped in normal `go test` runs; run explicitly with `-fuzz=FuzzFoo`.

---

## Infrastructure

### Test helpers (`internal/testutil/`)

```
internal/testutil/
  containers.go   — StartMongo(t), StartRedis(t)
  vault.go        — FakeVaultClient (interface stub for Vault KV reads)
  fixtures.go     — helper to create a seeded root passcode for tests that need one
```

`StartMongo(t)` and `StartRedis(t)` each:
1. Pull the container image once (Docker layer cache keeps this fast after the first run)
2. Wait for the healthcheck
3. Return the connection string
4. Register `t.Cleanup` to stop and remove the container

### Dependencies to add

```bash
go get github.com/testcontainers/testcontainers-go@latest
go get github.com/testcontainers/testcontainers-go/modules/mongodb
go get github.com/testcontainers/testcontainers-go/modules/redis
go get github.com/stretchr/testify@latest
```

### Build tags

| Tag | When used |
|---|---|
| *(none)* | Unit tests only — no Docker required |
| `integration` | Integration tests — requires Docker |

Add `//go:build integration` at the top of any file that needs testcontainers.

### Running tests

```bash
# Unit tests only (no Docker)
go test ./...

# Integration tests (requires Docker running)
go test -tags integration ./...

# Single package
go test ./internal/core/knock/...

# With race detector (always use for concurrency tests)
go test -race ./...

# Fuzz a specific target (runs until you stop it)
go test -fuzz=FuzzKnockVerify ./internal/core/knock/...

# Verbose with timing
go test -v -count=1 ./...
```

### CI note

The CI pipeline should run `go test -race -tags integration ./...`. The `-race` flag is mandatory — the auth state machine and Telegram goroutines have concurrency that the race detector will catch if a test exercises them wrong.

---

## Conventions

- **One `_test.go` per source file** — `knock.go` → `knock_test.go`, same package.
- **Integration test files** get the `//go:build integration` tag and live in `package foo_test` (external test package) so they can only access exported symbols.
- **Table-driven tests** for anything with many input variants (especially the zero-leakage matrix above).
- **No `t.Log` spam** — use `t.Errorf` with a clear message that includes the input that caused the failure.
- **Seed the test Argon2ID config with reduced work** — use `Memory: 64*1024, Iterations: 1` in tests to keep argon2id under 50ms instead of ~300ms. The production config is tested separately to confirm it meets the time floor.
- **Never use `time.Sleep` in tests** — use `testcontainers`' built-in wait strategies or mock the clock via the `timeNow` hook already present in `internal/core/security/matrix/matrix.go`.
