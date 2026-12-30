#!/usr/bin/env bash
# Tests of the server-side deploy (`make test-deploy`, container-runtime spec).
#
# Simulates the VPS in a temp directory laid out like /opt/apps/zapys, with
# Traefik on a test proxy network in front of it: a local registry stands in
# for GHCR, the images are built from this checkout under two
# fake release SHAs. Release B carries one extra migration (deploy_test_marker),
# so a test can tell whether migrations ran. Needs only Docker and curl.
#
#   TEST_FILTER=<regex>  run only matching test_* functions
#   KEEP_IMAGES=1        keep the built test images after the run
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$root"

: "${TRAEFIK_IMAGE:=traefik:v3.8.2}"
: "${NEIGHBOUR_IMAGE:=nginx:stable-alpine}"
NAME=zapys-deploytest                # compose project and volume prefix (never "zapys")
REG_PORT="${REG_PORT:-5055}"
REG="127.0.0.1:$REG_PORT/zapys"
REG_CONTAINER="$NAME-registry"
# This repository uses SHA-256 object IDs (64 hex); SHA-1 IDs (40 hex) are
# accepted too, so the two releases use one of each.
SHA_A="$(printf 'a%.0s' {1..64})"
SHA_B="$(printf 'b%.0s' {1..40})"
PROXY_NET="$NAME-proxy"              # stands in for the server's shared "proxy" network
DOMAIN=zapys.test
HTTP_PORT=28081                      # Traefik's :80 and :443 on spare ports
HTTPS_PORT=28443
TRUSTED_PORT=28444                   # the same Traefik behind a proxy it trusts, as behind nginx

work="$(mktemp -d)"
srv="$work/opt-zapys"               # the simulated /opt/zapys

# ---------------------------------------------------------------------------
# helpers
# ---------------------------------------------------------------------------
log() { printf '    %s\n' "$*"; }
die() { echo "    ASSERT: $*" >&2; exit 1; }

assert_eq() { [ "$1" = "$2" ] || die "${3:-values differ}: expected '$2', got '$1'"; }
assert_contains() { [[ "$1" == *"$2"* ]] || die "${3:-missing text}: '$2' not in: $1"; }
assert_file() { [ -f "$1" ] || die "file not found: $1"; }

# docker compose for the simulated server, as deploy.sh runs it.
dc() {
  local files=(--env-file "$srv/.env")
  [ -f "$srv/.deploy.env" ] && files+=(--env-file "$srv/.deploy.env")
  docker compose -f "$srv/compose.yaml" "${files[@]}" "$@"
}

psql_q() { dc exec -T postgres psql -U zapys -d zapys -tAc "$1"; }
redis_cmd() { dc exec -T redis redis-cli -a test --no-auth-warning "$@"; }

# Requests reach the app the way they do on the server: through Traefik.
https() { curl -sk --max-time 5 --resolve "$DOMAIN:$HTTPS_PORT:127.0.0.1" "$@"; }

readyz() { # waits for Traefik to pick up a new container, like the deploy workflow does
  local code
  for _ in $(seq 1 20); do
    code="$(https -o /dev/null -w '%{http_code}' "https://$DOMAIN:$HTTPS_PORT/api/readyz" || true)"
    [ "$code" = 200 ] && break
    sleep 0.5
  done
  echo "$code"
}

running_tag() { # image tag of the running api container
  docker inspect -f '{{.Config.Image}}' "$(dc ps -q api)" | sed 's/.*://'
}

compose_up() { # compose_up <sha>: start a release with plain compose (no deploy.sh)
  printf 'IMAGE_REGISTRY=%s\nIMAGE_TAG=%s\n' "$REG" "$1" > "$srv/.deploy.env"
  docker volume create "$NAME-postgres-data" >/dev/null
  docker volume create "$NAME-redis-data" >/dev/null
  dc --profile migrate run --rm -q migrate >/dev/null 2>&1 || dc --profile migrate run --rm migrate
  dc up -d --wait --wait-timeout 120 --remove-orphans >/dev/null 2>&1
}

started_at() { docker inspect -f '{{.State.StartedAt}}' "$1"; }

deploy() { # deploy <sha> [env assignments...]: run deploy.sh like CI does over ssh
  local sha="$1"; shift
  env "$@" "$srv/deploy.sh" "$REG" "$sha"
}

new_server() {
  if [ -f "$srv/compose.yaml" ]; then dc --profile migrate down --remove-orphans -t 2 >/dev/null 2>&1 || true; fi
  docker volume rm -f "$NAME-postgres-data" "$NAME-redis-data" >/dev/null
  [ -d "$srv" ] && chmod -R u+w "$srv"
  rm -rf "$srv"
  mkdir -p "$srv"
  cp deploy/compose.yaml "$srv/compose.yaml"
  [ -f deploy/remote/deploy.sh ] && cp deploy/remote/deploy.sh "$srv/deploy.sh"
  {
    grep -vE '^(ENV|IMAGE_REGISTRY|IMAGE_TAG|ZAPYS_NAME|APP_DOMAIN|PROXY_NETWORK|BACKUP_KEEP)=' deploy/test/example.env
    echo "ZAPYS_NAME=$NAME"
    echo "APP_DOMAIN=$DOMAIN"
    echo "PROXY_NETWORK=$PROXY_NET"
  } > "$srv/.env"
}

# Every helper container is named "$NAME-*" (tests run in subshells, so a list
# kept in a variable would not reach this cleanup).
remove_test_containers() {
  local ids
  mapfile -t ids < <(docker ps -aq --filter "name=^$NAME-")
  [ "${#ids[@]}" -eq 0 ] || docker rm -f "${ids[@]}" >/dev/null 2>&1 || true
}

cleanup() {
  local rc=$?
  if [ -f "$srv/compose.yaml" ]; then dc --profile migrate down --remove-orphans -t 2 >/dev/null 2>&1 || true; fi
  remove_test_containers
  docker network rm "$PROXY_NET" >/dev/null 2>&1 || true
  local volumes
  mapfile -t volumes < <(docker volume ls -q --filter "name=^$NAME")
  [ "${#volumes[@]}" -eq 0 ] || docker volume rm -f "${volumes[@]}" >/dev/null 2>&1 || true
  if [ -z "${KEEP_IMAGES:-}" ]; then
    docker image rm -f "$REG/zapys-api:$SHA_A" "$REG/zapys-api:$SHA_B" \
      "$REG/zapys-web:$SHA_A" "$REG/zapys-web:$SHA_B" >/dev/null 2>&1 || true
  fi
  chmod -R u+w "$work" 2>/dev/null || true
  rm -rf "$work"
  exit "$rc"
}
trap cleanup EXIT

# ---------------------------------------------------------------------------
# fixtures
# ---------------------------------------------------------------------------
setup_registry_and_images() {
  echo "== building test images and local registry on 127.0.0.1:$REG_PORT"
  remove_test_containers # leftovers of an interrupted run
  docker run -d --name "$REG_CONTAINER" -p "127.0.0.1:$REG_PORT:5000" registry:2 >/dev/null

  docker build -q -t "$REG/zapys-api:$SHA_A" apps/api >/dev/null
  docker build -q -t "$REG/zapys-web:$SHA_A" apps/web >/dev/null
  docker tag "$REG/zapys-web:$SHA_A" "$REG/zapys-web:$SHA_B"

  # Release B = release A + one migration that creates deploy_test_marker.
  local ctx="$work/api-b"
  cp -R apps/api "$ctx"
  cat > "$ctx/migrations/99999_deploy_test_marker.sql" <<'SQL'
-- +goose Up
CREATE TABLE public.deploy_test_marker (id int);
-- +goose Down
DROP TABLE public.deploy_test_marker;
SQL
  docker build -q -t "$REG/zapys-api:$SHA_B" "$ctx" >/dev/null

  for app in api web; do
    for sha in "$SHA_A" "$SHA_B"; do docker push -q "$REG/zapys-$app:$sha" >/dev/null; done
  done
}

# The server's shared Traefik (bostud/deploys server/traefik): same image and
# routing flags, spare ports, no ACME, so certificates fall back to Traefik's
# self-signed default.
start_traefik() {
  echo "== traefik on 127.0.0.1:$HTTP_PORT/$HTTPS_PORT, network $PROXY_NET"
  docker network create "$PROXY_NET" >/dev/null
  # Connections from the host arrive from the network's gateway.
  local gateway; gateway="$(docker network inspect -f '{{(index .IPAM.Config 0).Gateway}}' "$PROXY_NET")"
  docker run -d --name "$NAME-traefik" --network "$PROXY_NET" \
    -p "127.0.0.1:$HTTP_PORT:80" -p "127.0.0.1:$HTTPS_PORT:443" -p "127.0.0.1:$TRUSTED_PORT:8443" \
    -v /var/run/docker.sock:/var/run/docker.sock:ro \
    "$TRAEFIK_IMAGE" \
    --entryPoints.web.address=:80 \
    --entryPoints.web.http.redirections.entryPoint.to=websecure \
    --entryPoints.web.http.redirections.entryPoint.scheme=https \
    --entryPoints.web.http.redirections.entryPoint.permanent=true \
    --entryPoints.websecure.address=:443 \
    --entryPoints.trusted.address=:8443 \
    "--entryPoints.trusted.forwardedHeaders.trustedIPs=$gateway/32" \
    --providers.docker.exposedByDefault=false \
    "--providers.docker.network=$PROXY_NET" >/dev/null
}

# ---------------------------------------------------------------------------
# tests (container-runtime spec scenarios)
# ---------------------------------------------------------------------------
test_registry_serves_both_releases() {
  for app in api web; do
    for sha in "$SHA_A" "$SHA_B"; do
      docker manifest inspect --insecure "$REG/zapys-$app:$sha" >/dev/null \
        || die "$REG/zapys-$app:$sha is not in the test registry"
    done
  done
}

networks_of() { docker inspect -f '{{range $k, $v := .NetworkSettings.Networks}}{{$k}} {{end}}' "$(dc ps -q "$1")"; }

test_no_host_ports_and_databases_off_proxy() {
  compose_up "$SHA_A"
  for service in api web postgres redis; do
    assert_eq "$(docker port "$(dc ps -q "$service")")" "" "$service must not publish ports"
  done
  assert_contains "$(networks_of api)" "$PROXY_NET" "api on the proxy network"
  assert_contains "$(networks_of web)" "$PROXY_NET" "web on the proxy network"
  [[ "$(networks_of postgres)" != *"$PROXY_NET"* ]] || die "postgres must not join the proxy network"
  [[ "$(networks_of redis)" != *"$PROXY_NET"* ]] || die "redis must not join the proxy network"
  assert_eq "$(readyz)" "200" "readyz via traefik"
}

test_neighbour_containers_are_not_restarted() {
  local neighbour="$NAME-neighbour"
  docker run -d --name "$neighbour" "$NEIGHBOUR_IMAGE" >/dev/null
  local before; before="$(started_at "$neighbour")"
  compose_up "$SHA_A"
  compose_up "$SHA_B"
  assert_eq "$(started_at "$neighbour")" "$before" "neighbour StartedAt"
  assert_eq "$(docker inspect -f '{{.State.Running}}' "$neighbour")" "true" "neighbour running"
  docker rm -f "$neighbour" >/dev/null
}

seed_data() { # a row in PostgreSQL and a session key in Redis
  psql_q "CREATE TABLE public.deploy_test_data (v text); INSERT INTO public.deploy_test_data VALUES ('kept');" >/dev/null
  redis_cmd SET identity:session:deploy-test alive >/dev/null
}

assert_data_kept() {
  assert_eq "$(psql_q 'SELECT v FROM public.deploy_test_data')" "kept" "postgres row ($1)"
  assert_eq "$(redis_cmd GET identity:session:deploy-test)" "alive" "redis session ($1)"
}

test_data_survives_redeploy_and_down_v() {
  compose_up "$SHA_A"
  seed_data
  compose_up "$SHA_B"
  assert_data_kept "after redeploy"
  dc restart redis >/dev/null 2>&1
  assert_data_kept "after redis restart"
  dc --profile migrate down -v --remove-orphans -t 5 >/dev/null 2>&1
  compose_up "$SHA_A"
  assert_data_kept "after down -v and new deploy"
}

deploy_env_tag() { sed -n 's/^IMAGE_TAG=//p' "$srv/.deploy.env"; }

test_deploy_sh_starts_release_on_fresh_server() {
  deploy "$SHA_A"
  assert_eq "$(readyz)" "200" "readyz after first deploy"
  assert_eq "$(running_tag)" "$SHA_A" "running api tag"
  assert_eq "$(deploy_env_tag)" "$SHA_A" ".deploy.env tag"
  docker volume inspect "$NAME-postgres-data" "$NAME-redis-data" >/dev/null || die "volumes not created"
  assert_eq "$(psql_q "SELECT count(*) FROM information_schema.schemata WHERE schema_name = 'identity'")" "1" "migrations applied"
  [ ! -e "$srv/.deploy.env.next" ] || die ".deploy.env.next left behind"
}

test_deploy_sh_unknown_tag_changes_nothing() {
  deploy "$SHA_A"
  local missing; missing="$(printf 'c%.0s' {1..64})"
  if deploy "$missing" >/dev/null 2>&1; then die "deploy of a missing tag succeeded"; fi
  assert_eq "$(deploy_env_tag)" "$SHA_A" ".deploy.env tag after failed deploy"
  assert_eq "$(running_tag)" "$SHA_A" "running api tag after failed deploy"
  assert_eq "$(readyz)" "200" "readyz after failed deploy"
}

test_deploy_sh_rejects_invalid_arguments() {
  local bad
  for bad in "not-a-sha" "$(printf 'a%.0s' {1..39})" "$(printf 'a%.0s' {1..63})" \
    "$(printf 'a%.0s' {1..65})" "$(printf 'A%.0s' {1..64})"; do
    if deploy "$bad" >/dev/null 2>&1; then die "accepted an invalid tag: $bad"; fi
  done
  if "$srv/deploy.sh" >/dev/null 2>&1; then die "accepted no arguments"; fi
  [ ! -e "$srv/.deploy.env" ] || die ".deploy.env written for invalid arguments"
}

dumps() { find "$srv/backups" -maxdepth 1 -name 'zapys-*.dump' 2>/dev/null | sort; }

# Same commands as "Відновлення з дампу" in docs/deployment.md.
restore_dump() {
  dc stop api web >/dev/null 2>&1
  dc exec -T postgres sh -c 'pg_restore --clean --if-exists -U "$POSTGRES_USER" -d "$POSTGRES_DB"' < "$1"
  dc start api web >/dev/null 2>&1
}

test_backup_is_taken_before_migrations() {
  deploy "$SHA_A"
  seed_data
  deploy "$SHA_B"
  local latest; latest="$(dumps | tail -n 1)"
  assert_file "$latest"
  [[ "$(basename "$latest")" =~ ^zapys-[0-9]{8}T[0-9]{6}Z-bbbbbbbbbbbb\.dump$ ]] || die "dump name: $(basename "$latest")"
  local listing; listing="$(dc exec -T postgres pg_restore --list < "$latest")"
  assert_contains "$listing" "deploy_test_data" "dump content"
  [[ "$listing" != *deploy_test_marker* ]] || die "dump was taken after release B's migration"

  psql_q "DELETE FROM public.deploy_test_data" >/dev/null
  restore_dump "$latest"
  assert_eq "$(psql_q 'SELECT v FROM public.deploy_test_data')" "kept" "row restored from dump"
  assert_eq "$(readyz)" "200" "readyz after restore"
}

test_failed_backup_stops_before_migrations() {
  [ "$(id -u)" != 0 ] || die "run as a non-root user: the test relies on a read-only backups dir"
  deploy "$SHA_A"
  chmod 555 "$srv/backups"
  if deploy "$SHA_B" >/dev/null 2>&1; then die "deploy succeeded although the backup could not be written"; fi
  chmod 755 "$srv/backups"
  assert_eq "$(psql_q "SELECT to_regclass('public.deploy_test_marker') IS NULL")" "t" "release B migration must not run"
  assert_eq "$(running_tag)" "$SHA_A" "running api tag"
  assert_eq "$(deploy_env_tag)" "$SHA_A" ".deploy.env tag"
  assert_eq "$(readyz)" "200" "readyz of the old release"
  assert_eq "$(find "$srv/backups" -name '*.tmp' | wc -l)" "0" "temporary dump left behind"
}

set_env() { # set_env KEY VALUE in the simulated server .env
  sed -i "/^$1=/d" "$srv/.env"
  echo "$1=$2" >> "$srv/.env"
}

old_dumps() { # three dumps older than anything deploy.sh writes
  mkdir -p "$srv/backups"
  for stamp in 20200101T000000Z 20200102T000000Z 20200103T000000Z; do
    echo old > "$srv/backups/zapys-$stamp-000000000000.dump"
  done
}

# A docker wrapper first on PATH that fails pg_dump and passes everything else.
fault_pg_dump() {
  mkdir -p "$work/fault"
  cat > "$work/fault/docker" <<SH
#!/usr/bin/env bash
case " \$* " in *pg_dump*) echo "injected pg_dump failure" >&2; exit 1;; esac
exec $(command -v docker) "\$@"
SH
  chmod +x "$work/fault/docker"
}

test_rotation_keeps_newest_backups() {
  set_env BACKUP_KEEP 3
  old_dumps
  deploy "$SHA_A"
  mapfile -t left < <(dumps | xargs -n1 basename)
  assert_eq "${#left[@]}" "3" "dumps kept"
  assert_eq "${left[0]}" "zapys-20200102T000000Z-000000000000.dump" "oldest kept"
  assert_eq "${left[1]}" "zapys-20200103T000000Z-000000000000.dump" "second kept"
  [[ "${left[2]}" == *-aaaaaaaaaaaa.dump ]] || die "newest dump is not this deploy: ${left[2]}"
}

test_rotation_keeps_three_by_default() {
  old_dumps
  echo old > "$srv/backups/zapys-20191231T000000Z-000000000000.dump"
  deploy "$SHA_A"
  assert_eq "$(dumps | wc -l)" "3" "dumps kept without BACKUP_KEEP"
}

# zapys-env (Secret Manager) holds .env as KEY='value' lines.
test_rotation_reads_single_quoted_backup_keep() {
  set_env BACKUP_KEEP "'2'"
  old_dumps
  deploy "$SHA_A"
  assert_eq "$(dumps | wc -l)" "2" "dumps kept with BACKUP_KEEP='2'"
}

test_failed_dump_deletes_no_backups() {
  set_env BACKUP_KEEP 3
  deploy "$SHA_A"
  rm -f "$srv"/backups/*.dump
  old_dumps
  fault_pg_dump
  local out
  if out="$(deploy "$SHA_B" "PATH=$work/fault:$PATH" 2>&1)"; then die "deploy succeeded with a failing pg_dump"; fi
  assert_contains "$out" "injected pg_dump failure" "failure cause"
  assert_eq "$(dumps | wc -l)" "3" "no dump may be deleted"
  assert_eq "$(running_tag)" "$SHA_A" "running api tag"
}

test_traefik_routes_api_and_web_and_redirects_http() {
  deploy "$SHA_A"
  assert_eq "$(readyz)" "200" "/api/readyz via traefik"
  assert_eq "$(https -o /dev/null -w '%{http_code}' "https://$DOMAIN:$HTTPS_PORT/api/healthz")" "200" "/api/healthz is served by api"
  local page; page="$(https "https://$DOMAIN:$HTTPS_PORT/calendar")"
  assert_contains "${page,,}" "<!doctype html" "/calendar is served by web"
  local redirect
  redirect="$(curl -s -o /dev/null -w '%{http_code} %{redirect_url}' --resolve "$DOMAIN:$HTTP_PORT:127.0.0.1" "http://$DOMAIN:$HTTP_PORT/calendar?x=1")"
  [[ "$redirect" =~ ^(301|308)\ https://zapys\.test/calendar\?x=1$ ]] || die "http redirect: $redirect"
}

stats_codes() { # stats_codes <port> <claimed address>: statuses of 61 requests, counted
  curl -sk --max-time 5 --resolve "$DOMAIN:$1:127.0.0.1" -H "X-Real-Ip: $2" -H "X-Forwarded-For: $2" \
    -o /dev/null -w '%{http_code}\n' "https://$DOMAIN:$1/api/stats?n=[1-61]" | sort | uniq -c | xargs
}

# rate-limiting spec «Адреса клієнта»: Traefik's defaults replace an address a
# visitor claims; the address passed on by a trusted proxy is the one limited.
test_rate_limit_uses_the_address_from_the_proxy() {
  compose_up "$SHA_A"
  assert_eq "$(readyz)" "200" "readyz via traefik"
  assert_eq "$(stats_codes "$HTTPS_PORT" 203.0.113.5)" "61 200" "a claimed address must be replaced (here by the private gateway, not limited)"
  assert_contains "$(dc logs api)" "rate limit is off" "warning about unknown visitors"
  assert_eq "$(stats_codes "$TRUSTED_PORT" 203.0.113.5)" "60 200 1 429" "the visitor behind a trusted proxy is limited"
  assert_eq "$(stats_codes "$TRUSTED_PORT" 203.0.113.6)" "60 200 1 429" "another visitor has a limit of their own"
}

# ---------------------------------------------------------------------------
# runner
# ---------------------------------------------------------------------------
setup_registry_and_images
start_traefik

mapfile -t tests < <(declare -F | awk '{print $3}' | grep '^test_' | grep -E "${TEST_FILTER:-.}")
passed=0; failed=()
for t in "${tests[@]}"; do
  echo "== $t"
  new_server
  set +e
  ( set -e; "$t" )
  rc=$?
  set -e
  if [ "$rc" -eq 0 ]; then passed=$((passed + 1)); echo "   ok"; else failed+=("$t"); echo "   FAILED"; fi
done

echo
echo "test-deploy: $passed passed, ${#failed[@]} failed"
[ "${#failed[@]}" -eq 0 ] || { printf '  - %s\n' "${failed[@]}"; exit 1; }
