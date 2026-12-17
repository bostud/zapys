# Proposal

## Why

Застосунок розгортається на тому самому VPS, що й brands та eventhub. На цьому сервері системний nginx із certbot замінюється спільним Traefik з репозиторію `bostud/deploys`. Traefik знаходить контейнери за Docker labels і сам отримує сертифікати Let's Encrypt. Через це zapys більше не потребує server-блоку nginx, certbot і портів на хості, а доступ до сервера та `.env` переходять у спільний менеджер секретів Infisical. Логіка SSH-розгортання в кожному репозиторії замінюється спільними reusable workflows.

## What Changes

- **BREAKING** HTTPS на краю забезпечує спільний Traefik, а не системний nginx. Маршрутизацію `/api/` → `api`, решта → `web` описують labels у `deploy/compose.yaml`. Шаблон `deploy/nginx/zapys.conf` видаляється.
- **BREAKING** `api` і `web` не публікують порти на хост: Traefik досягає їх через спільну мережу `proxy`. PostgreSQL і Redis до цієї мережі не підключаються. Змінні `API_HOST_PORT` і `WEB_HOST_PORT` зникають, натомість у `.env` сервера з'являється `APP_DOMAIN`.
- **BREAKING** Доступ до сервера (`VPS_SSH_*`) і `.env` застосунку зберігаються в Infisical (проєкти `vps-infra` і `zapys`) і читаються через OIDC. Секрети й змінна `APP_DOMAIN` у GitHub більше не потрібні. `.env` на сервері рендериться при кожному розгортанні, а попередній зберігається як `.env.prev`.
- Публікація образів і розгортання викликають `bostud/deploys/.github/workflows/build-push.yml@v1` і `deploy.yml@v1`. Серверна частина лишається власним `deploy/remote/deploy.sh` (дамп, міграції, запуск), бо вона вже покриває вимоги до даних.
- Каталог на сервері `/opt/zapys` → `/opt/apps/zapys` (конвенція `bostud/deploys`).
- Ротація дампів за замовчуванням зберігає 3 останні замість 14.
- `deploy/ci/check-settings.sh` видаляється: відсутні налаштування доступу називає reusable deploy.

## Capabilities

### New Capabilities
<!-- Немає. -->

### Modified Capabilities
- `container-runtime`: «HTTPS на краю» (Traefik замість nginx), «Ізоляція від інших сервісів на сервері» (без портів на хості, лише мережа `proxy`), «Ротація резервних копій» (типово 3).
- `delivery-pipeline`: «Секрети доступу до сервера» (Infisical через OIDC замість секретів репозиторію).

**Передумова.** Вимоги, які тут змінюються, додає незаархівована зміна `manual-deploy`. Її треба заархівувати першою.

## Impact

- **Розгортання:**
  - `deploy/compose.yaml`: labels, мережа `proxy`, без `ports`;
  - видаляються `deploy/nginx/`, `deploy/test/nginx_fixture.sh`, `deploy/ci/check-settings.sh`;
  - `deploy/remote/deploy.sh`: типовий `BACKUP_KEEP=3`, значення в одинарних лапках.
- **Перевірки:** `make lint-deploy` замість `nginx -t` перевіряє labels. `make test-deploy` запускає справжній Traefik у тестовій мережі й перевіряє маршрутизацію, HTTPS-переспрямування і відсутність портів на хості.
- **GitHub Actions:** `deploy-manual.yml`, `deploy.yml`, `rollback.yml` викликають reusable workflows `bostud/deploys`. Smoke-тести отримують домен з виходу розгортання.
- **VPS:** `/opt/apps/zapys`, мережа `proxy` і Traefik (`bostud/deploys` docs/server-setup.md). Налаштування certbot і nginx для zapys не потрібне.
- **Код застосунків:** без змін. nginx усередині образу `web` (SPA-сервер) лишається.
- **Дані:** VPS ще не розгортався, переносити нічого не треба. Томи `zapys-postgres-data` і `zapys-redis-data` не змінюються.
