# Proposal

## Why

Наявний конвеєр (зміна `setup-project-architecture`) розгортає автоматично при кожному push у `dev`/`main` на два оточення за власним edge-проксі Caddy. Реальний сервер інший: це один DigitalOcean VPS, на якому вже працюють інші сервіси за системним nginx із сертифікатами certbot, тож Caddy не може зайняти порти 80/443. Потрібне одне оточення на власному домені під HTTPS, розгортання лише вручну з `develop` або `main`, і гарантія, що нова версія не знищить дані бази.

## What Changes

- **BREAKING** Розгортання лише вручну: workflow `deploy` (`workflow_dispatch`) запускається з гілки `develop` або `main`. Запуск з іншої гілки відхиляється до будь-яких змін на сервері. Автоматичне розгортання при push (`pipeline.yml`) видаляється.
- Ручний запуск виконує CI для вибраного коміту, збирає й публікує образи `zapys-api` і `zapys-web` у GHCR з тегом SHA коміту (якщо образів із цим тегом ще немає), потім розгортає їх на VPS.
- **BREAKING** Одне оточення замість staging і production: один compose-проєкт `zapys`, одна база, один Redis, один домен. GitHub Environment `staging` більше не використовується.
- **BREAKING** Edge-проксі Caddy (`deploy/edge/`) видаляється. HTTPS забезпечує системний nginx на VPS: репозиторій містить шаблон server-блоку (`/api/` → API, решта → web, HTTP → HTTPS), сертифікат отримує й оновлює certbot. Контейнери `api` і `web` публікують порти лише на `127.0.0.1`, тож наявні сервіси на VPS не зачіпаються.
- Перед міграціями розгортання робить стиснений дамп PostgreSQL у `/opt/zapys/backups` і зберігає останні N дампів. Якщо дамп не вдався, розгортання зупиняється, а поточна версія працює далі.
- Томи PostgreSQL і Redis отримують фіксовані імена, незалежні від імені compose-проєкту. Redis лишається в compose з AOF-персистентністю для сесій і майбутніх потреб.
- Відкат (`rollback.yml`) приймає лише SHA: оточення одне.
- CI для pull request запускається на `develop` і `main` (замість `dev` і `main`).
- `docs/deployment.md` переписується під один VPS із nginx і certbot, з процедурою відновлення з дампу.
- Реєстр образів лишається GHCR. Порівняння вартості з AWS ECR, GCP Artifact Registry і DigitalOcean Container Registry наведено в design.md.

## Capabilities

### New Capabilities
<!-- Немає: поведінка розширює наявні delivery-pipeline і container-runtime. -->

### Modified Capabilities
- `delivery-pipeline`: автоматичні розгортання `dev`→staging і `main`→production замінюються ручним розгортанням з `develop`/`main` на одне оточення. Змінюються вимоги до перевірок PR (гілки), послідовності розгортань і відкату.
- `container-runtime`: замість ізольованих staging і production одне оточення. HTTPS на краю забезпечує системний nginx. Томи мають фіксовані імена, і перед міграціями робиться резервна копія бази.

**Передумова.** Специфікації `delivery-pipeline` і `container-runtime` поки існують лише в незаархівованій зміні `setup-project-architecture` (групи задач 10 і 12 не відмічені). Перед архівуванням цієї зміни ту треба заархівувати, щоб її специфікації потрапили в `openspec/specs/`. Задачі групи 12 (staging/production з Caddy) ця зміна замінює.

## Impact

- **GitHub Actions:** новий `deploy-manual.yml` (точка входу `workflow_dispatch`), змінені `deploy.yml`, `rollback.yml`, `ci.yml`; видаляється `pipeline.yml`. Доступ до VPS — секрети репозиторію `VPS_SSH_HOST`, `VPS_SSH_USER`, `VPS_SSH_KEY` (і необов'язковий `VPS_SSH_KNOWN_HOSTS`), домен — змінна репозиторію `APP_DOMAIN`. GitHub Environment `production` лишається лише для історії розгортань.
- **Розгортання:** `deploy/compose.yaml` (одне оточення, порти на `127.0.0.1`, фіксовані імена томів), новий серверний скрипт `deploy/remote/deploy.sh` (дамп бази, міграції, запуск), шаблон `deploy/nginx/zapys.conf`. Видаляється `deploy/edge/`.
- **Перевірки:** нова CI-перевірка `deploy` (actionlint, shellcheck, `docker compose config`, `nginx -t`) і локальний тест серверного скрипта на Docker.
- **VPS:** каталог `/opt/zapys` з `.env`, `/opt/zapys/backups`, server-блок nginx, сертифікат certbot, DNS A-запис домену. Наявні сервіси й конфігурація nginx не змінюються.
- **Код застосунків:** без змін.
- **Дані:** VPS ще не розгортався (задачі 12.x не виконані), тож переносити дані зі старих томів не потрібно.
