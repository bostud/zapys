#!/usr/bin/env bash
# Tests of the CI helper scripts in deploy/ci (`make test-ci`, delivery-pipeline
# spec). Fast: needs only bash and git, so the PR gate runs it every time.
#
#   TEST_FILTER=<regex>  run only matching test_* functions
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

die() { echo "    ASSERT: $*" >&2; exit 1; }
assert_eq() { [ "$1" = "$2" ] || die "$3: expected '$2', got '$1'"; }
assert_contains() { [[ "$1" == *"$2"* ]] || die "$3: '$2' not in '$1'"; }

# areas_for <path>...: commit the paths on top of a base commit in a fresh repo
# and print what changed-areas.sh reports for base...head, as "api web deploy".
areas_for() {
  local repo="$work/repo-$RANDOM$RANDOM" path base head
  git init -q "$repo"
  git -C "$repo" -c user.name=t -c user.email=t@t commit -q --allow-empty -m base
  base="$(git -C "$repo" rev-parse HEAD)"
  for path in "$@"; do
    mkdir -p "$repo/$(dirname "$path")"
    echo x > "$repo/$path"
  done
  git -C "$repo" add -A
  git -C "$repo" -c user.name=t -c user.email=t@t commit -q -m change
  head="$(git -C "$repo" rev-parse HEAD)"
  local out="$repo.out"
  (cd "$repo" && GITHUB_OUTPUT="$out" "$root/deploy/ci/changed-areas.sh" "$base" "$head" >/dev/null)
  paste -sd' ' "$out"   # the key=value lines, joined: "api=… web=… deploy=…"
}

test_changed_areas_web_only() {
  assert_eq "$(areas_for apps/web/src/main.tsx)" "api=false web=true deploy=false" "apps/web"
}

test_changed_areas_api_only() {
  assert_eq "$(areas_for apps/api/cmd/api/main.go apps/api/go.mod)" "api=true web=false deploy=false" "apps/api"
}

test_changed_areas_deploy_files() {
  assert_eq "$(areas_for deploy/compose.yaml)" "api=false web=false deploy=true" "deploy/"
  assert_eq "$(areas_for Makefile)" "api=false web=false deploy=true" "Makefile"
}

test_changed_areas_docs_only() {
  assert_eq "$(areas_for docs/deployment.md openspec/specs/x/spec.md README.md)" \
    "api=false web=false deploy=false" "docs and openspec"
}

test_changed_areas_ci_config_runs_everything() {
  assert_eq "$(areas_for .github/workflows/ci.yml)" "api=true web=true deploy=true" ".github"
}

test_changed_areas_several_parts() {
  assert_eq "$(areas_for apps/api/x.go apps/web/y.ts docs/z.md)" "api=true web=true deploy=false" "api and web"
}

test_changed_areas_prefix_is_a_directory() {
  # apps/webhooks is not apps/web, deploys/ is not deploy/
  assert_eq "$(areas_for apps/webhooks/a.txt deploys/b.txt)" "api=false web=false deploy=false" "look-alike paths"
}

test_changed_areas_rejects_missing_arguments() {
  if "$root/deploy/ci/changed-areas.sh" >/dev/null 2>&1; then die "accepted no arguments"; fi
}

test_changed_areas_fails_on_unknown_commit() {
  # A base that was never fetched must fail the job, not report "nothing changed".
  local repo="$work/repo-unknown"
  git init -q "$repo"
  git -C "$repo" -c user.name=t -c user.email=t@t commit -q --allow-empty -m base
  local missing; missing="$(printf 'f%.0s' {1..64})"
  if (cd "$repo" && GITHUB_OUTPUT="$repo.out" "$root/deploy/ci/changed-areas.sh" "$missing" HEAD >/dev/null 2>&1); then
    die "accepted an unknown base commit"
  fi
  [ ! -s "$repo.out" ] || die "wrote outputs for an unknown base commit"
}

test_allowed_ref_accepts_only_develop_and_main() {
  local guard="$root/deploy/ci/allowed-ref.sh" ref out
  for ref in refs/heads/develop refs/heads/main; do
    "$guard" "$ref" >/dev/null || die "$ref must be allowed"
  done
  for ref in refs/heads/feature/x refs/tags/v1 refs/heads/main-old refs/heads/develop/x refs/pull/1/merge ""; do
    if out="$("$guard" "$ref" 2>&1)"; then die "'$ref' must be rejected"; fi
    assert_contains "$out" "develop" "error names allowed branches"
    assert_contains "$out" "main" "error names allowed branches"
  done
}

mapfile -t tests < <(declare -F | awk '{print $3}' | grep '^test_' | grep -E "${TEST_FILTER:-.}")
passed=0; failed=()
for t in "${tests[@]}"; do
  echo "== $t"
  if ( set -e; "$t" ); then passed=$((passed + 1)); echo "   ok"; else failed+=("$t"); echo "   FAILED"; fi
done

echo
echo "test-ci: $passed passed, ${#failed[@]} failed"
[ "${#failed[@]}" -eq 0 ] || { printf '  - %s\n' "${failed[@]}"; exit 1; }
