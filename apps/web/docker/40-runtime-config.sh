#!/bin/sh
# Generates /config.js from WEB_* environment variables at container start
# (ADR-0004: one image for every environment). Fails fast on invalid values.
# WEB_CONFIG_JS overrides the output path (tests only).
set -eu

out="${WEB_CONFIG_JS:-/usr/share/nginx/html/config.js}"

env_name="${WEB_ENVIRONMENT:-production}"
case "$env_name" in
  development|staging|production) ;;
  *)
    echo "invalid configuration: WEB_ENVIRONMENT must be one of development, staging, production" >&2
    exit 1
    ;;
esac

# Google Analytics is off when empty (usage-analytics spec).
ga_id="${WEB_GA_MEASUREMENT_ID:-}"
if [ -z "$ga_id" ]; then
  ga_js=null
elif printf '%s' "$ga_id" | grep -Eq '^G-[A-Z0-9]+$'; then
  ga_js="\"$ga_id\""
else
  echo "invalid configuration: WEB_GA_MEASUREMENT_ID must be a GA4 measurement ID like G-XXXXXXX" >&2
  exit 1
fi

cat > "$out" <<JS
window.__APP_CONFIG__ = { environment: "${env_name}", gaMeasurementId: ${ga_js} }
JS
echo "runtime config written: environment=${env_name} analytics=$([ -n "$ga_id" ] && echo on || echo off)"
