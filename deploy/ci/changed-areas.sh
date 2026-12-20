#!/usr/bin/env bash
# Which parts of the repository a pull request changes (delivery-pipeline spec:
# a PR runs only the checks of the parts it changes). Used by the `changes` job
# of .github/workflows/ci.yml. Usage: changed-areas.sh <base-sha> <head-sha>
#
# Writes api=, web=, deploy= (true/false) to $GITHUB_OUTPUT, or to stdout
# without it:
#   apps/api/**          → api
#   apps/web/**          → web
#   deploy/**, Makefile  → deploy
#   .github/**           → all three (the CI itself changed)
#   anything else (docs/, openspec/, *.md) → nothing
set -euo pipefail

[ "$#" -eq 2 ] || { echo "usage: $0 <base-sha> <head-sha>" >&2; exit 2; }

# Not a process substitution: a failed diff (e.g. an unfetched base) must fail
# the job instead of reporting that nothing changed.
changed="$(git diff --name-only "$1...$2")"

api=false web=false deploy=false
while IFS= read -r path; do
  case "$path" in
    apps/api/*) api=true ;;
    apps/web/*) web=true ;;
    deploy/* | Makefile) deploy=true ;;
    .github/*) api=true web=true deploy=true ;;
  esac
done <<< "$changed"

{
  echo "api=$api"
  echo "web=$web"
  echo "deploy=$deploy"
} | tee -a "${GITHUB_OUTPUT:-/dev/null}"
