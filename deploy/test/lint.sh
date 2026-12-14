#!/usr/bin/env bash
# Static checks of the deployment files (`make lint-deploy`). Needs only Docker.
#   ACTIONLINT_IMAGE, SHELLCHECK_IMAGE  pinned tool images (set by the Makefile)
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$root"
: "${ACTIONLINT_IMAGE:=rhysd/actionlint:1.7.12}"
: "${SHELLCHECK_IMAGE:=koalaman/shellcheck:v0.12.0}"
: "${NGINX_IMAGE:=nginx:stable-alpine}"

status=0
step() { printf '\n== %s\n' "$1"; }
fail() { echo "FAIL: $1" >&2; status=1; }

step "actionlint (.github/workflows)"
docker run --rm -v "$root:/repo:ro" -w /repo "$ACTIONLINT_IMAGE" -color || fail "actionlint"

step "shellcheck (deploy/**/*.sh)"
mapfile -t scripts < <(find deploy -name '*.sh' -type f | sort)
if [ "${#scripts[@]}" -gt 0 ]; then
  docker run --rm -v "$root:/repo:ro" -w /repo "$SHELLCHECK_IMAGE" -x "${scripts[@]}" || fail "shellcheck"
fi

step "docker compose config (deploy/compose.yaml)"
# compose resolves env_file relative to its own directory, so lint a copy laid
# out like /opt/zapys on the server.
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
cp deploy/compose.yaml "$tmp/compose.yaml"
cp deploy/test/example.env "$tmp/.env"
docker compose -f "$tmp/compose.yaml" --env-file "$tmp/.env" config -q || fail "compose config"

step "nginx -t (deploy/nginx/zapys.conf, rendered)"
# Next to the image's own default server, like a host nginx with other sites.
if [ -f deploy/nginx/zapys.conf ]; then
  # shellcheck source=deploy/test/nginx_fixture.sh
  . deploy/test/nginx_fixture.sh
  nginx_fixture "$tmp/nginx" zapys.test 18000 18080
  docker run --rm \
    -v "$tmp/nginx/conf.d/zapys.conf:/etc/nginx/conf.d/zapys.conf:ro" \
    -v "$tmp/nginx/letsencrypt:/etc/letsencrypt:ro" \
    --entrypoint nginx "$NGINX_IMAGE" -t -q || fail "nginx -t"
else
  fail "deploy/nginx/zapys.conf is missing"
fi

if [ "$status" -eq 0 ]; then echo; echo "lint-deploy: OK"; fi
exit "$status"
