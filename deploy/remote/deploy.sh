#!/usr/bin/env bash
# Server-side deploy (container-runtime spec), run by .github/workflows/deploy.yml
# over SSH (bostud/deploys deploy.yml, remote-script) as
#   /opt/apps/zapys/deploy.sh <registry> <sha>
# next to compose.yaml and .env (the Secret Manager secret zapys-env, written by
# the same workflow).
#
#   1. write .deploy.env.next (the running release stays described by .deploy.env)
#   2. create the data volumes (idempotent; external, so `down -v` cannot delete them)
#   3. pull the release images        - a registry error changes nothing
#   4. start postgres and redis       - first deploy; a no-op afterwards
#   5. dump the database              - a failed dump stops before migrations;
#                                       then keep the newest BACKUP_KEEP dumps
#   6. run migrations                 - a failed migration keeps the old release running
#   7. start the release and wait for healthchecks
#   8. promote .deploy.env.next to .deploy.env, drop old zapys images
set -euo pipefail

usage() { echo "usage: $0 <registry> <full commit sha: 40 or 64 hex>" >&2; exit 2; }
[ "$#" -eq 2 ] || usage
registry="$1"
tag="$2"
[[ "$tag" =~ ^([0-9a-f]{40}|[0-9a-f]{64})$ ]] || { echo "invalid release sha: $tag" >&2; usage; }
[[ "$registry" =~ ^[a-z0-9.:_/-]+$ ]] || { echo "invalid registry: $registry" >&2; usage; }

dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$dir"
[ -f .env ] || { echo "$dir/.env is missing (see docs/deployment.md)" >&2; exit 1; }

# Reads KEY from .env without sourcing it (values are compose syntax, not shell).
# zapys-env holds KEY='value' lines; a hand-written file may use KEY="value" or KEY=value.
env_get() {
  local value
  value="$(sed -n "s/^$1=//p" .env | tail -n 1)"
  case "$value" in
    \'*\') value="${value:1:${#value}-2}" ;;
    \"*\") value="${value:1:${#value}-2}" ;;
  esac
  printf '%s' "${value:-$2}"
}
name="$(env_get ZAPYS_NAME zapys)"
keep="$(env_get BACKUP_KEEP 3)"
[[ "$keep" =~ ^[1-9][0-9]*$ ]] || { echo "BACKUP_KEEP must be a positive integer, got: $keep" >&2; exit 1; }

step() { printf '==> %s\n' "$*"; }

next=.deploy.env.next
trap 'rm -f "$dir/$next"' EXIT
printf 'IMAGE_REGISTRY=%s\nIMAGE_TAG=%s\n' "$registry" "$tag" > "$next"
dc() { docker compose -f compose.yaml --env-file .env --env-file "$next" "$@"; }

step "volumes"
for volume in "$name-postgres-data" "$name-redis-data"; do
  docker volume create "$volume" >/dev/null
done

step "pull $registry/zapys-{api,web}:$tag"
dc pull --quiet

step "postgres and redis"
dc up -d --wait --wait-timeout 120 postgres redis

# Custom format is compressed and restorable with pg_restore (docs/deployment.md).
# Written to .tmp and renamed only once it lists as a valid archive.
step "backup database"
mkdir -p backups
dump="backups/zapys-$(date -u +%Y%m%dT%H%M%SZ)-${tag:0:12}.dump"
dump_database() {
  local listing
  dc exec -T postgres sh -c 'pg_dump --format=custom --compress=9 -U "$POSTGRES_USER" "$POSTGRES_DB"' > "$dump.tmp" || return 1
  listing="$(dc exec -T postgres pg_restore --list < "$dump.tmp")" || return 1
  [ -n "$listing" ]
}
if ! dump_database; then
  rm -f "$dump.tmp"
  echo "database backup failed: nothing was migrated, the running release is unchanged" >&2
  exit 1
fi
mv "$dump.tmp" "$dump"
echo "    $dump ($(du -h "$dump" | cut -f1))"
# Only after a successful dump: keep the newest $keep (names sort by UTC time).
find backups -maxdepth 1 -name 'zapys-*.dump' | sort | head -n -"$keep" | xargs -r rm -f --

step "migrate"
dc --profile migrate run --rm migrate

step "start release $tag"
dc up -d --wait --wait-timeout 120 --remove-orphans

mv "$next" .deploy.env

# Keep the three newest images per app for quick rollbacks; images used by a
# container cannot be removed. Only zapys images are touched.
step "prune old zapys images"
for app in api web; do
  docker image ls "$registry/zapys-$app" --format '{{.Repository}}:{{.Tag}}' | tail -n +4 \
    | while read -r image; do docker image rm "$image" >/dev/null 2>&1 || true; done
done

step "deployed $tag"
