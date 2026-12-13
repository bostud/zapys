#!/usr/bin/env bash
# Checks that this machine can run zapys locally (make doctor).
# Usage: scripts/doctor.sh [go-binary]
set -uo pipefail

GO_BIN="${1:-go}"
fail=0
ok()   { printf '  \033[32m✓\033[0m %s\n' "$1"; }
bad()  { printf '  \033[31m✗\033[0m %s\n' "$1"; fail=1; }
warn() { printf '  \033[33m!\033[0m %s\n' "$1"; }

echo "zapys doctor"

# Docker + Compose v2 (required for every workflow)
if docker info >/dev/null 2>&1; then ok "docker daemon reachable"; else bad "docker daemon not reachable (is Docker running? is your user in the docker group?)"; fi
if v=$(docker compose version --short 2>/dev/null); then ok "docker compose $v"; else bad "docker compose v2 plugin missing"; fi

# Go: must actually run. A broken wrapper (e.g. /snap/bin/go launched from inside
# another snap) can print nothing and exit 0, which would make `make test-api`
# and `make migrate` silently do nothing.
gov=$("$GO_BIN" version 2>&1)
case "$gov" in
  "go version go1."*) ok "$gov ($(command -v "$GO_BIN" || echo "$GO_BIN"))" ;;
  *) bad "Go is not working: '$GO_BIN version' printed '${gov:-<nothing>}'. Use a working Go: make <target> GO=/path/to/go (see docs/development.md)" ;;
esac

# Node 24 + pnpm (web app, make dev, make test-web)
if nv=$(node --version 2>/dev/null); then
  major=${nv#v}; major=${major%%.*}
  if [ "$major" -ge 24 ]; then ok "node $nv"; else bad "node $nv is too old; need >= 24"; fi
else
  bad "node not found; install Node.js 24"
fi
if pv=$(pnpm --version 2>/dev/null); then ok "pnpm $pv"; else bad "pnpm not found; run: corepack enable  (without root: corepack enable --install-directory ~/.local/bin)"; fi

# Local configuration
if [ -f .env ]; then
  ok ".env present"
  # A .env created before a new variable appeared in .env.example lacks it;
  # required ones stop the API from starting.
  missing=$(comm -23 <(grep -oE '^[A-Z0-9_]+=' .env.example | sort -u) <(grep -oE '^[A-Z0-9_]+=' .env | sort -u) | tr -d '=' | tr '\n' ' ')
  if [ -n "$missing" ]; then bad ".env lacks variables from .env.example: $missing(copy them from .env.example)"; fi
else
  warn ".env missing; make up / make dev create it from .env.example"
fi

# Host ports used by the local stack and make dev
for port in 5432 6379 8000 8080 8081 5173; do
  if (exec 3<>"/dev/tcp/127.0.0.1/$port") 2>/dev/null; then
    warn "port $port is in use (fine if it is this project's stack; otherwise stop the other service)"
  fi
done

if [ "$fail" -eq 0 ]; then echo "All required tools work."; else echo "Fix the ✗ items above."; fi
exit "$fail"
