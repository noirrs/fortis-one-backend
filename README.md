# Fortis One: Backend

[![CI](https://github.com/noirrs/fortis-one-backend/actions/workflows/ci.yml/badge.svg)](https://github.com/noirrs/fortis-one-backend/actions/workflows/ci.yml)

The Go API behind **Fortis One**, a personal command centre for training, logistics, study and
career. It serves exactly one person, so it has no user accounts and no public sign-in page to
attack. The interesting part is what replaces them.

**Go · Fiber v3 · MongoDB · Redis · HashiCorp Vault · Cloudflare WAF**

![Fortis One](docs/images/hero.webp)

Frontend: [fortis-one-frontend](https://github.com/noirrs/fortis-one-frontend)

## Highlights

- **Authentication that hides itself.** Every unauthenticated failure returns the same `404` as a
  route that does not exist: same status, body and headers.
- **Two ways in, neither a plain password form.** A signed "knock" confirmed on Telegram, or a
  one-shot 5×5 character grid read using positions you have memorised.
- **One recurrence engine for everything that repeats.** Training sessions, study blocks,
  habits and chores share a single generic template-to-occurrence engine.
- **Encrypted logs.** Log entries are AES-GCM encrypted before they reach MongoDB, with data keys
  issued and rotated through Vault.
- **Over 500 tests**, including integration tests against real MongoDB and Redis containers, run
  with the race detector.

## How sign-in works

```mermaid
flowchart LR
    A[Request] --> W{Cloudflare WAF}
    W -->|no session, not a knock| X[Dropped]
    W -->|knock| K{Phone available?}
    K -->|yes| T[HMAC-signed knock<br/>+ Telegram confirm]
    K -->|no| M[Random 5×5 grid<br/>one attempt, 30 s]
    T --> P[Passcode login]
    M --> P
    P --> S[15-minute session cookie<br/>+ rotating refresh token]
```

<img src="docs/images/login-matrix.webp" alt="Phone-less login using a random character grid" width="720">

In the phone-less flow the server shows a fresh random grid. You read the characters at your
memorised positions, so what you type is different every time and useless to anyone who sees it.

| Threat | Defence |
|---|---|
| Probing for routes | Uniform `404`s. Rate limits and wrong HTTP methods return `404` too, not `429` or `405` |
| Guessing passcode names by timing | 500 ms response floor, and a dummy Argon2id run when the name is unknown |
| Stolen database | Argon2id over an HMAC whose key (the pepper) lives only in Vault |
| Replayed knock | Each signature is accepted once, tracked in Redis |
| Stolen refresh token | Rotated on every use. Replaying an old one revokes the session |
| Revoked passcode, live session | The passcode behind a session is re-checked on every request |
| Token leak through the LMS integration | The Canvas client refuses to follow pagination links to any other host |

[docs/auth-design.md](docs/auth-design.md) covers the full design.

## Architecture

```mermaid
flowchart TB
    subgraph modules[Domain modules]
        ath[athletic] & log[logistics] & aca[academia] & goa[goals] & mac[macros] & con[contacts]
    end
    dash[dashboard<br/>calendar and alerts] -->|read-only| modules
    lms[lms<br/>Canvas sync] --> aca
    ath & log & aca & goa --> eng[Shared scheduling engine]
    modules --> repo[Repository interfaces] --> db[(MongoDB)]
    auth[auth + passcode] --> redis[(Redis)]
    auth --> vault[(Vault)]
```

```
cmd/api/              entry point
internal/core/        infrastructure: config, crypto, Vault, Redis, WAF, scheduler, Canvas and LLM clients
internal/modules/     one package per domain: models, service, repository, handlers
internal/shared/      recurrence, scheduling engine, logging, shared types
```

A few decisions worth explaining:

- **Templates and occurrences are separate.** A nightly job expands each recurring rule into dated
  rows 30 days ahead. Logging today's session never alters the plan, and editing the plan never
  rewrites history.
- **Dates are plain calendar strings.** "Tuesday's session" is a day, not an instant, so it does not
  move when the server or the user changes timezone.
- **The calendar and alerts store nothing.** Both are computed from the modules that own the data,
  so they cannot drift out of date.
- **Canvas sync merges instead of overwriting.** Canvas owns the synced fields. Notes, targets and
  priorities added by hand survive every sync.
- **Streaks are derived, never stored.** A habit's streak and adherence are computed from its history,
  so correcting a past day corrects the numbers too.
- **AI is optional and never trusted.** Macro parsing ("200g chicken and rice") validates the model's
  output and bounds-checks it before returning a result.

## Run it

You need Go 1.25+, Docker, and MaxMind's free GeoLite2 Country file, which cannot be redistributed
here. [docs/running-locally.md](docs/running-locally.md) has the details.

```bash
./scripts/dev-setup.sh                               # MongoDB, Redis, dev Vault, fresh keys
VAULT_TOKEN=dev-only-token go run ./cmd/api          # http://localhost:3001
```

```bash
go test ./...                                        # unit tests
go test -tags integration -race ./...                # everything, needs Docker
```

## Known limits

- Rate limits are held in memory, so they assume a single API instance.
- The 500 ms floor applies to the auth routes only. Those routes can still be told apart from unknown
  ones by timing, although not by content.
- Financial, travel and job-tracking screens in the frontend still use sample data and have no API yet.

## About this repository

This is a cleaned copy of a private project, published without its history. All names, clubs,
courses and figures in it are fictional. Real universities and cities appear only as
settings, with no affiliation.

## License

[MIT](LICENSE)
