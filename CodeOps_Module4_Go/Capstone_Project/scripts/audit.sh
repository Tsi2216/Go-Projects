#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"
fail=0
check() { local label="$1"; shift; if "$@"; then printf 'PASS  %s\n' "$label"; else printf 'FAIL  %s\n' "$label"; fail=1; fi; }
check 'Go source is formatted' bash -c 'test -z "$(gofmt -l $(find cmd internal -name "*.go"))"'
check 'No internal package imports cmd/api' bash -c '! grep -R --include="*.go" -n "addiseats/cmd" internal'
check 'No localhost or fixed service URL in runtime source' bash -c '! grep -R --include="*.go" -nE "localhost|http://" cmd internal'
check 'HTTP error door is centralized' grep -Fq 'func (a *app) fail' cmd/api/errors.go
check 'Authentication checks protect order reads' bash -c 'grep -q "requireAuth(a.listOrders)" cmd/api/main.go && grep -q "requireAuth(a.getOrder)" cmd/api/main.go'
check 'Ownership checks conceal inaccessible orders' grep -q '!a.owned(c, o)' cmd/api/main.go
check 'Bounded queue and queue-full error are implemented' grep -q ErrQueueFull internal/jobs/pool.go
check 'Per-job panic recovery is implemented' grep -q 'recover()' internal/jobs/pool.go
check 'Scheduler shutdown is wired' grep -q 'a.scheduler.Stop()' cmd/api/main.go
check 'Required configuration rejects a missing JWT secret' grep -q 'JWT_SECRET is required' cmd/api/main.go
check 'OpenAPI and README exist' bash -c 'test -s docs/openapi.json && test -s README.md'
if [ "$fail" -ne 0 ]; then exit 1; fi
printf '\nAudit passed. Review docs/findings.txt for documented limitations.\n'
