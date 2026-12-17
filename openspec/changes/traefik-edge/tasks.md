# Tasks

## 1. Тести (червоні)

- [x] 1.1 `deploy/test/deploy_test.sh`: фікстура Traefik у тестовій мережі `proxy`, `readyz` через Traefik
- [x] 1.2 Тест «HTTPS на краю»: `/api/healthz` → api, `/calendar` → web, HTTP → HTTPS
- [x] 1.3 Тест «Ізоляція»: жоден контейнер не публікує портів, `postgres` і `redis` не в мережі `proxy`
- [x] 1.4 Тест ротації з типовим `BACKUP_KEEP` (3) і значеннями `.env` в одинарних лапках
- [x] 1.5 `deploy/test/lint.sh`: перевірка labels, мережі і відсутності `ports` у `docker compose config`

## 2. Розгортання

- [x] 2.1 `deploy/compose.yaml`: labels, мережа `proxy` (`PROXY_NETWORK`), без `ports`, `APP_DOMAIN`
- [x] 2.2 `deploy/remote/deploy.sh`: `BACKUP_KEEP` типово 3, одинарні лапки в `.env`, шлях `/opt/apps/zapys`
- [x] 2.3 Видалити `deploy/nginx/`, `deploy/test/nginx_fixture.sh`, `deploy/ci/check-settings.sh`; `Makefile`: `TRAEFIK_IMAGE`

## 3. Конвеєр

- [x] 3.1 `deploy-manual.yml`: `publish` → `bostud/deploys` `build-push.yml@v1`
- [x] 3.2 `deploy.yml`: виклик `bostud/deploys` `deploy.yml@v1` (Infisical, `remote-script`), smoke-тести окремим job
- [x] 3.3 `rollback.yml`: без `check-settings.sh`
- [x] 3.4 `make lint-deploy` і `make test-deploy` зелені

## 4. Документація

- [x] 4.1 `docs/deployment.md`: Traefik, Infisical, `/opt/apps/zapys`, без nginx і certbot
- [x] 4.2 `.env.example`: `APP_DOMAIN` замість `API_HOST_PORT`/`WEB_HOST_PORT`, `BACKUP_KEEP` 3
