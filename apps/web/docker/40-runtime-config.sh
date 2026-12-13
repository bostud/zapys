#!/bin/sh
# Generates /config.js from WEB_* environment variables at container start
# (ADR-0004: one image for every environment). Fails fast on invalid values.
set -eu

env_name="${WEB_ENVIRONMENT:-production}"
case "$env_name" in
  development|staging|production) ;;
  *)
    echo "invalid configuration: WEB_ENVIRONMENT must be one of development, staging, production" >&2
    exit 1
    ;;
esac

cat > /usr/share/nginx/html/config.js <<JS
window.__APP_CONFIG__ = { environment: "${env_name}" }
JS
echo "runtime config written: environment=${env_name}"
