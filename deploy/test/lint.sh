#!/usr/bin/env bash
# Static checks of the deployment files (`make lint-deploy`). Needs only Docker.
#   ACTIONLINT_IMAGE, SHELLCHECK_IMAGE  pinned tool images (set by the Makefile)
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$root"
: "${ACTIONLINT_IMAGE:=rhysd/actionlint:1.7.12}"
: "${SHELLCHECK_IMAGE:=koalaman/shellcheck:v0.12.0}"

status=0
step() { printf '\n== %s\n' "$1"; }
fail() { echo "FAIL: $1" >&2; status=1; }

step "actionlint (.github/workflows)"
docker run --rm -v "$root:/repo:ro" -w /repo "$ACTIONLINT_IMAGE" -color || fail "actionlint"

step "deploy contract (.github/workflows/deploy.yml → bostud/deploys@v2)"
# delivery-pipeline spec: secrets come from Google Secret Manager through
# bostud/deploys v2; the app .env is the secret zapys-env.
wf=.github/workflows/deploy.yml
grep -q 'uses: bostud/deploys/.github/workflows/deploy.yml@v2$' "$wf" || fail "$wf must call bostud/deploys/.github/workflows/deploy.yml@v2"
grep -q '^      env-secret: zapys-env$' "$wf" || fail "$wf must pass env-secret: zapys-env"
if grep -n 'infisical-' "$wf"; then fail "$wf must not pass infisical-* inputs"; fi
grep -q 'uses: bostud/deploys/.github/workflows/build-push.yml@v2$' .github/workflows/deploy-manual.yml \
  || fail "deploy-manual.yml must call bostud/deploys/.github/workflows/build-push.yml@v2"
# Image tags are full commit SHAs: 64 hex in this SHA-256 repository, 40 in a
# SHA-1 one. deploy/remote/deploy.sh checks the same pattern (make test-deploy).
sha_re='^([0-9a-f]{40}|[0-9a-f]{64})$'
for f in .github/workflows/deploy.yml .github/workflows/rollback.yml deploy/remote/deploy.sh; do
  grep -qF "=~ $sha_re ]]" "$f" || fail "$f must accept a full commit SHA with $sha_re"
done

step "shellcheck (deploy/**/*.sh)"
mapfile -t scripts < <(find deploy -name '*.sh' -type f | sort)
if [ "${#scripts[@]}" -gt 0 ]; then
  docker run --rm -v "$root:/repo:ro" -w /repo "$SHELLCHECK_IMAGE" -x "${scripts[@]}" || fail "shellcheck"
fi

step "docker compose config (deploy/compose.yaml)"
# compose resolves env_file relative to its own directory, so lint a copy laid
# out like /opt/apps/zapys on the server.
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
cp deploy/compose.yaml "$tmp/compose.yaml"
cp deploy/test/example.env "$tmp/.env"
docker compose -f "$tmp/compose.yaml" --env-file "$tmp/.env" config -q || fail "compose config"

step "traefik routing (deploy/compose.yaml labels)"
# The edge contract of the container-runtime spec, as compose resolves it:
# api and web are routed by the shared Traefik over the proxy network, nothing
# publishes a host port, and the databases stay off the proxy network.
config="$(docker compose -f "$tmp/compose.yaml" --env-file "$tmp/.env" config --format json)" || fail "compose config --format json"
check() { jq -e "$1" >/dev/null <<< "$config" || fail "$2"; }
# shellcheck disable=SC2016 # the backticks belong to Traefik's rule syntax
check_labels() {
  check '.services.api.labels["traefik.http.routers.zapys-api.rule"] == "Host(`zapys.test`) && PathPrefix(`/api/`)"' "api router rule"
  check '.services.web.labels["traefik.http.routers.zapys-web.rule"] == "Host(`zapys.test`)"' "web router rule"
  check '[.services.api, .services.web] | all(.labels["traefik.enable"] == "true" and .labels["traefik.docker.network"] == "proxy")' "traefik.enable and traefik.docker.network"
  check '.services.api.labels["traefik.http.services.zapys-api.loadbalancer.server.port"] == "8000"' "api service port"
  check '.services.web.labels["traefik.http.services.zapys-web.loadbalancer.server.port"] == "8080"' "web service port"
  check '[.services[] | .ports // [] | length] | add == 0' "no service may publish ports"
  check '[.services.postgres, .services.redis] | all(.networks | has("proxy") | not)' "databases must stay off the proxy network"
  check '.networks.proxy.external == true and .networks.proxy.name == "proxy"' "external proxy network"
}
check_labels

if [ "$status" -eq 0 ]; then echo; echo "lint-deploy: OK"; fi
exit "$status"
