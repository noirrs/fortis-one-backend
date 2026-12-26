# Running locally

You need Go 1.25+ and Docker.

1. **Get the GeoIP database.** Fortis pins non-root passcodes to a country, so it needs
   MaxMind's *GeoLite2 Country* file. The licence does not allow redistribution, so it is not in
   this repo: download it with a free [MaxMind account](https://www.maxmind.com/en/geolite2/signup)
   and save it as `data/GeoLite2-Country.mmdb` (or point `GEOIP_DB_PATH` at it).

2. **Start the dependencies.**

   ```bash
   ./scripts/dev-setup.sh
   ```

   This starts MongoDB, Redis and a dev-mode Vault on loopback, and seeds Vault with fresh keys.

3. **Start the API.**

   ```bash
   VAULT_TOKEN=dev-only-token go run ./cmd/api
   ```

   `curl localhost:3001/api/v1/setup/status` returns `{"rootExists":false}` on a fresh database.

4. **Enrol a root passcode**, either through the frontend's `/setup` page or by running
   `node scripts/seed-demo.mjs` in the frontend repo, which also loads demo data.

All settings are environment variables; see [`.env.example`](../.env.example).

## Things that will catch you out

- **Restarting Vault invalidates every passcode.** Dev mode is in-memory. Hashes in MongoDB are
  peppered with a key held in Vault, so a new pepper means nothing verifies. Run
  `scripts/reset.sh` to start clean (it needs the `vault` CLI and drops the local database).
- **`VAULT_ADDRESS`, not `VAULT_ADDR`.** The CLI reads one, the app reads the other.
- **Setup has a five-minute window** from boot. If it closes, restart the API.
- **Cloudflare, Telegram, Canvas and Gemini are optional.** Without a Telegram bot, use the
  phone-less login. Without `LLM_API_KEY`, natural-language macro parsing returns `503`.
  Canvas sync turns on when a token exists at Vault KV `secret/fortis/lms-token`.
