#!/usr/bin/env bash
# reset.sh — wipes all Fortis state and re-seeds Vault with fresh secrets.
# Safe to run repeatedly; also works as a first-time setup script.
set -euo pipefail

# ── Config (mirrors LoadConfig defaults) ─────────────────────────────────────
VAULT_ADDR="${VAULT_ADDR:-http://127.0.0.1:8200}"
VAULT_TOKEN="${VAULT_TOKEN:-$(cat ~/.vault-token 2>/dev/null || true)}"
MONGO_URI="${DATABASE_URI:-mongodb://localhost:27017}"
MONGO_DB="${DATABASE_NAME:-fortis}"
REDIS_HOST="${REDIS_HOST:-localhost}"
REDIS_PORT="${REDIS_PORT:-6379}"

export VAULT_ADDR VAULT_TOKEN

# ── Helpers ───────────────────────────────────────────────────────────────────
ok()   { echo "  ✓ $*"; }
step() { echo ""; echo "▶ $*"; }
die()  { echo "ERROR: $*" >&2; exit 1; }

command -v vault &>/dev/null || die "vault CLI not found  →  brew install hashicorp/tap/vault"
[[ -n "$VAULT_TOKEN" ]] || die "VAULT_TOKEN is not set. Run 'vault login' or export VAULT_TOKEN."
command -v docker &>/dev/null || die "docker not found"

# Redis: prefer local redis-cli, then exec into the running container
if command -v redis-cli &>/dev/null; then
  redis_flush() { redis-cli -h "$REDIS_HOST" -p "$REDIS_PORT" FLUSHDB >/dev/null; }
else
  REDIS_CONTAINER=$(docker ps --format "{{.Names}}" | xargs -I{} sh -c \
    'docker inspect --format "{{.Name}} {{range .Config.Env}}{{.}} {{end}}" {} 2>/dev/null' \
    | grep -i redis | awk '{print $1}' | tr -d '/' | head -1)
  [[ -n "$REDIS_CONTAINER" ]] || \
    REDIS_CONTAINER=$(docker ps --format "{{.Names}}" --filter "expose=6379" | head -1)
  [[ -n "$REDIS_CONTAINER" ]] || die "No running Redis container found. Start Redis first."
  redis_flush() { docker exec "$REDIS_CONTAINER" redis-cli FLUSHDB >/dev/null; }
fi

# MongoDB: prefer local mongosh/mongo, then exec into the running container
if command -v mongosh &>/dev/null; then
  mongo_drop() { mongosh "$MONGO_URI/$MONGO_DB" --quiet --eval "db.dropDatabase()" >/dev/null; }
elif command -v mongo &>/dev/null; then
  mongo_drop() { mongo "$MONGO_URI/$MONGO_DB" --quiet --eval "db.dropDatabase()" >/dev/null; }
else
  MONGO_CONTAINER=$(docker ps --format "{{.Names}}" --filter "expose=27017" | head -1)
  [[ -n "$MONGO_CONTAINER" ]] || die "No running MongoDB container found. Start MongoDB first."
  mongo_drop() {
    docker exec "$MONGO_CONTAINER" \
      mongosh "$MONGO_DB" --quiet --eval "db.dropDatabase()" >/dev/null
  }
fi

# ── Confirmation ──────────────────────────────────────────────────────────────
echo ""
echo "┌─────────────────────────────────────────────────┐"
echo "│           FORTIS FULL RESET                     │"
echo "│                                                 │"
echo "│  • MongoDB:  $MONGO_DB database dropped          │"
echo "│  • Redis:    all keys flushed (DB 0)            │"
echo "│  • Vault:    transit key + KV secrets replaced  │"
echo "└─────────────────────────────────────────────────┘"
echo ""
read -rp "  Type 'reset' to confirm: " CONFIRM
[[ "$CONFIRM" == "reset" ]] || { echo "Aborted."; exit 0; }

# ── Kill running app ──────────────────────────────────────────────────────────
step "Stopping running Fortis processes..."
pkill -f "fortis-one-backend" 2>/dev/null || true
pkill -f "go run ./cmd/api" 2>/dev/null || true
lsof -ti:"${SERVER_PORT:-3001}" 2>/dev/null | xargs kill -9 2>/dev/null || true
ok "Done"

# ── MongoDB ───────────────────────────────────────────────────────────────────
step "Dropping MongoDB database '$MONGO_DB'..."
mongo_drop
ok "Dropped"

# ── Redis ─────────────────────────────────────────────────────────────────────
step "Flushing Redis (DB 0)..."
redis_flush
ok "Flushed"

# ── Vault: enable engines ─────────────────────────────────────────────────────
step "Configuring Vault secrets engines..."
# Force-remount secret/ as KV v2 (dev mode starts it as KV v1 — incompatible).
vault secrets disable secret 2>/dev/null || true
vault secrets enable -path=secret kv-v2
ok "KV v2 mounted at secret/"
vault secrets enable transit 2>/dev/null && ok "Transit enabled" \
  || ok "Transit already enabled"

# ── Vault: transit key (log-master) ──────────────────────────────────────────
step "Recreating transit key 'log-master'..."
# Allow deletion first, then delete, then recreate
vault write transit/keys/log-master/config deletion_allowed=true -format=json >/dev/null 2>/dev/null || true
vault delete transit/keys/log-master >/dev/null 2>/dev/null || true
vault write -f transit/keys/log-master >/dev/null
ok "log-master created"

# ── Vault: KV secrets ─────────────────────────────────────────────────────────
step "Seeding Vault KV secrets with fresh random values..."

PEPPER=$(openssl rand -base64 32)
JWT_KEY=$(openssl rand -base64 64)
KNOCK_KEY=$(openssl rand -base64 32)

vault kv put secret/fortis/passcode-pepper value="$PEPPER"   >/dev/null
vault kv put secret/fortis/jwt-key          value="$JWT_KEY"  >/dev/null
vault kv put secret/fortis/knock-key        value="$KNOCK_KEY" >/dev/null

ok "passcode-pepper  →  new 32-byte random value"
ok "jwt-key          →  new 64-byte random value"
ok "knock-key        →  new 32-byte random value"

# ── GeoIP check ───────────────────────────────────────────────────────────────
step "Checking GeoIP database..."
GEOIP_PATH="${GEOIP_DB_PATH:-data/GeoLite2-Country.mmdb}"
if [[ -f "$GEOIP_PATH" ]]; then
  ok "Found at $GEOIP_PATH"
else
  echo "  ⚠  Not found at $GEOIP_PATH"
  echo "     Download from maxmind.com and place at: $GEOIP_PATH"
fi

# ── Done ──────────────────────────────────────────────────────────────────────
echo ""
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "  Reset complete."
echo ""
echo "  Start the app:"
echo "    go run ./cmd/api"
echo ""
echo "  First request after start:"
echo "    GET  http://localhost:3001/api/v1/setup/status"
echo "    POST http://localhost:3001/api/v1/setup/generate-grid"
echo "    POST http://localhost:3001/api/v1/setup/create-root"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
