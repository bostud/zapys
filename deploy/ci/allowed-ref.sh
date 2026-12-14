#!/usr/bin/env bash
# Deploys run only from develop or main (delivery-pipeline spec). Used by the
# `guard` job of .github/workflows/deploy-manual.yml before anything is built
# or the server is contacted. Usage: allowed-ref.sh "$GITHUB_REF"
set -euo pipefail

case "${1:-}" in
  refs/heads/develop | refs/heads/main) echo "deploying from ${1#refs/heads/}" ;;
  *)
    echo "::error::deploys run only from the develop or main branch, not '${1:-<empty>}'." \
      "Choose develop or main in 'Use workflow from'." >&2
    exit 1
    ;;
esac
