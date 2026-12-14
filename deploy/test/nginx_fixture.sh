#!/usr/bin/env bash
# Sourced by lint.sh and deploy_test.sh: renders deploy/nginx/zapys.conf the way
# docs/deployment.md does and fakes what certbot leaves in /etc/letsencrypt.
#
#   nginx_fixture <out dir> <domain> <api port> <web port>
#     <out dir>/conf.d/zapys.conf    rendered server block
#     <out dir>/letsencrypt/...      self-signed cert + options-ssl-nginx.conf
nginx_fixture() {
  local out="$1" domain="$2" api_port="$3" web_port="$4"
  local root
  root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
  mkdir -p "$out/conf.d" "$out/letsencrypt/live/$domain"

  # shellcheck disable=SC2016 # literal variable list for envsubst
  APP_DOMAIN="$domain" API_HOST_PORT="$api_port" WEB_HOST_PORT="$web_port" \
    envsubst '${APP_DOMAIN} ${API_HOST_PORT} ${WEB_HOST_PORT}' \
    < "$root/deploy/nginx/zapys.conf" > "$out/conf.d/zapys.conf"

  openssl req -x509 -newkey rsa:2048 -nodes -days 1 -subj "/CN=$domain" \
    -keyout "$out/letsencrypt/live/$domain/privkey.pem" \
    -out "$out/letsencrypt/live/$domain/fullchain.pem" >/dev/null 2>&1
  chmod 644 "$out/letsencrypt/live/$domain/privkey.pem"

  # The shape of certbot's options-ssl-nginx.conf.
  cat > "$out/letsencrypt/options-ssl-nginx.conf" <<'CONF'
ssl_session_cache shared:le_nginx_SSL:10m;
ssl_session_timeout 1440m;
ssl_session_tickets off;
ssl_protocols TLSv1.2 TLSv1.3;
ssl_prefer_server_ciphers off;
CONF
}
