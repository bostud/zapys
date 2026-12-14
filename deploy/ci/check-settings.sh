#!/usr/bin/env bash
# Fails, naming every missing one, when a repository secret or variable needed to
# reach the VPS is not set (delivery-pipeline spec). Runs in the guard/verify jobs
# before anything is built, and again in deploy.yml. Reads them from the env:
#   secrets   VPS_SSH_HOST, VPS_SSH_USER, VPS_SSH_KEY (VPS_SSH_KNOWN_HOSTS is optional)
#   variable  APP_DOMAIN
set -euo pipefail

missing=()
for name in VPS_SSH_HOST VPS_SSH_USER VPS_SSH_KEY APP_DOMAIN; do
  [ -n "${!name:-}" ] || missing+=("$name")
done

if [ "${#missing[@]}" -gt 0 ]; then
  echo "::error::not set: ${missing[*]}." \
    "Secrets and the APP_DOMAIN variable live in Settings → Secrets and variables → Actions (docs/deployment.md)." >&2
  exit 1
fi
echo "deploy settings: OK"
