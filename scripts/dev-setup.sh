#!/usr/bin/env bash
# Starts the local dependencies and seeds a dev Vault with fresh random keys.
#
# Vault dev mode is in-memory: restarting it loses the passcode pepper, and every
# passcode already in Mongo stops verifying. Existing keys are therefore never
# overwritten here; use scripts/reset.sh for a deliberate clean slate.
set -euo pipefail
cd "$(dirname "$0")/.."

docker compose up -d
v() { docker compose exec -T -e VAULT_ADDR=http://127.0.0.1:8200 -e VAULT_TOKEN=dev-only-token vault vault "$@"; }

until v status >/dev/null 2>&1; do sleep 0.5; done

v secrets list | grep -q '^transit/' || v secrets enable transit
v read transit/keys/log-master >/dev/null 2>&1 || v write -f transit/keys/log-master >/dev/null

seed() {
  v kv get "secret/fortis/$1" >/dev/null 2>&1 && return
  v kv put "secret/fortis/$1" value="$(openssl rand -base64 "$2" | tr -d '\n')" >/dev/null
  echo "seeded $1"
}
seed passcode-pepper 32
seed jwt-key 64
seed knock-key 32

[[ -f data/GeoLite2-Country.mmdb ]] ||
  echo "NOTE: data/GeoLite2-Country.mmdb is missing. The API will not boot without it (see docs/running-locally.md)."

echo "Ready. Start the API with:"
echo "  VAULT_TOKEN=dev-only-token go run ./cmd/api"
