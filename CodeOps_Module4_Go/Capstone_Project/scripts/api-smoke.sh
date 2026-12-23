#!/usr/bin/env bash
set -euo pipefail
BASE="${BASE_URL:-http://127.0.0.1:8080}"
CUSTOMER_TOKEN="${CUSTOMER_TOKEN:-}"
if [ -z "$CUSTOMER_TOKEN" ]; then
  LOGIN=$(curl -fsS -X POST "$BASE/v1/auth/login" -H 'Content-Type: application/json' -d '{"phone":"+251911111111","password":"customer123"}')
  CUSTOMER_TOKEN=$(python3 -c 'import json,sys; print(json.load(sys.stdin)["data"]["access_token"])' <<<"$LOGIN")
fi
curl -fsS "$BASE/v1/healthcheck" >/dev/null
curl -fsS "$BASE/v1/dishes?page=1&limit=10" >/dev/null
ORDER=$(curl -fsS -X POST "$BASE/v1/orders" -H "Authorization: Bearer $CUSTOMER_TOKEN" -H 'Content-Type: application/json' -d '{"area":"Bole","items":[{"dish_id":"d2","quantity":2}]}')
ORDER_ID=$(python3 -c 'import json,sys; print(json.load(sys.stdin)["data"]["id"])' <<<"$ORDER")
curl -fsS "$BASE/v1/orders/$ORDER_ID" -H "Authorization: Bearer $CUSTOMER_TOKEN" >/dev/null
printf 'API smoke test passed; created order %s\n' "$ORDER_ID"
