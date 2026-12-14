# Tasks

## 1. Передумова: специфікації setup-project-architecture

- [x] 1.1 У `openspec/changes/setup-project-architecture/tasks.md` позначити задачі групи 12 і 11.6 як замінені зміною `manual-deploy` (з посиланням). Звірити групу 10 з наявним `ci.yml` і відмітити виконане. Заархівувати зміну. Перевірка: `openspec list --specs` показує `delivery-pipeline` і `container-runtime`, `openspec validate manual-deploy` без помилок

## 2. Каркас перевірок розгортання

- [x] 2.1 Додати `make lint-deploy`: `actionlint` (Docker-образ) для `.github/workflows`, `shellcheck` для `deploy/**/*.sh`, `docker compose -f deploy/compose.yaml config -q` з `deploy/test/example.env`. Перевірка: на поточних файлах ціль запускається і чесно показує наявні помилки або зелена
- [x] 2.2 Створити `deploy/test/deploy_test.sh` і `make test-deploy`: тимчасовий каталог-«сервер», локальний `registry:2`, локально зібрані `api`/`web` під двома фейковими SHA, функції `assert_*`, прибирання контейнерів і томів у `trap`. Поки один тест-заглушка. Перевірка: `make test-deploy` проходить і не лишає контейнерів, томів і мереж (`docker ps -a`, `docker volume ls`)
- [ ] 2.3 Додати в `ci.yml` job `deploy (lint, script test)` з `make lint-deploy` і `make test-deploy`. Перевірка: job зелений на PR цієї зміни

## 3. Compose одного оточення

- [x] 3.1 Написати тести, що падають: після розгортання порти `api` і `web` слухають лише `127.0.0.1` (`docker port`), `postgres` і `redis` портів не публікують, а контейнер стороннього compose-проєкту, запущений до розгортання, не перезапущено (той самий `StartedAt`). Змінити `deploy/compose.yaml`: `name: zapys`, без `ENV` і мережі `edge`, `ports: 127.0.0.1:${API_HOST_PORT:-18000}` і `${WEB_HOST_PORT:-18080}`, `WEB_ENVIRONMENT: production`. Перевірка: тести зелені
- [x] 3.2 Написати тести, що падають: рядок, записаний у PostgreSQL, і ключ `identity:session:*` у Redis лишаються після повторного розгортання, після `docker compose down -v` і нового розгортання. Зробити томи `zapys-postgres-data` і `zapys-redis-data` `external: true`. Перевірка: тести зелені
- [x] 3.3 Додати в `.env.example` `API_HOST_PORT`, `WEB_HOST_PORT`, `BACKUP_KEEP` з описом (ADR-0004), оновити `deploy/test/example.env`. Перевірка: `make lint-deploy` зелений

## 4. Серверний скрипт розгортання

- [x] 4.1 Написати тести, що падають, для `deploy/remote/deploy.sh <registry> <sha>`: на чистому «сервері» створює томи, стартує postgres/redis, застосовує міграції й піднімає `api` і `web` з тегом `<sha>` (readyz через `127.0.0.1:${API_HOST_PORT}` = 200). `.deploy.env` містить новий тег лише після успіху. Тег, якого немає в реєстрі, завершує скрипт помилкою, і `.deploy.env` та контейнери не змінюються. Реалізувати кроки D3. Перевірка: тести зелені, `shellcheck` чистий
- [x] 4.2 Написати тести, що падають: перед кроком міграції в `backups/` є дамп `zapys-<UTC>-<sha12>.dump`, `pg_restore --list` на ньому не порожній, а відновлення дампу в тимчасову БД повертає записаний тестом рядок. Реалізувати бекап (D4). Перевірка: тести зелені
- [x] 4.3 Написати тести, що падають: якщо каталог `backups/` недоступний для запису, скрипт завершується помилкою до міграцій (нова міграція-маркер не застосована), `api` працює на старому SHA з readyz 200, а `.tmp`-файлу не лишається. Реалізувати. Перевірка: тести зелені
- [x] 4.4 Написати тести ротації, що падають: при `BACKUP_KEEP=3` і трьох наявних дампах успішне розгортання лишає три найновіші. Невдалий дамп не видаляє жодного. Реалізувати. Перевірка: тести зелені
- [x] 4.5 Описати в `docs/deployment.md` бекапи (де лежать, `BACKUP_KEEP`, обмеження: на тому самому VPS) і процедуру відновлення з дампу (`pg_restore --clean --if-exists` у зупиненому застосунку). Перевірка: тест із 4.2 виконує ту саму команду відновлення, що й документ

## 5. nginx і TLS

- [x] 5.1 Додати в `make lint-deploy` перевірку, що падає: шаблон `deploy/nginx/zapys.conf`, відрендерений `envsubst` із тестовим доменом і самопідписаним сертифікатом, проходить `nginx -t` у контейнері `nginx:stable`. Створити шаблон за D6 (80 → 301 крім ACME, 443 з HSTS, `/api/` → API, `/` → web, без `default_server`). Перевірка: ціль зелена
- [x] 5.2 Додати в `deploy_test.sh` тест, що падає: контейнер `nginx` з відрендереним шаблоном (на хост-мережі, тестовий сертифікат) на `curl -k https://<тестовий домен>/api/healthz` повертає відповідь API, на `/calendar` — HTML web, а на `http://` — `301` на `https://`. Перевірка: тест зелений
- [x] 5.3 Описати в `docs/deployment.md` встановлення server-блоку (`envsubst`, `sites-available`, `nginx -t`, reload), `certbot certonly --nginx -d <domain>`, `certbot renew --dry-run` і перевірку вільних портів `ss -ltnp`. Видалити `deploy/edge/` і всі згадки Caddy в документації та коментарях. Перевірка: `grep -ri caddy deploy docs .github` порожній (окрім `deploy/local/`, якщо локальний стек ним користується)

## 6. GitHub Actions

- [x] 6.1 Написати тест, що падає (у `deploy_test.sh`), для `deploy/ci/allowed-ref.sh`: `refs/heads/develop` і `refs/heads/main` дають 0, а `refs/heads/feature/x`, `refs/tags/v1` і `refs/heads/main-old` дають помилку з текстом про дозволені гілки. Реалізувати. Перевірка: тест зелений
- [x] 6.2 Змінити `deploy.yml`: без input `environment`, секрети репозиторію `VPS_SSH_HOST`/`VPS_SSH_USER`/`VPS_SSH_KEY` з перевіркою наявності (помилка називає відсутній), `VPS_SSH_KNOWN_HOSTS` або `ssh-keyscan` з попередженням (D10), `environment: production` лише для історії, `concurrency: deploy` без скасування, копіювання `compose.yaml` і `deploy.sh` у `/opt/zapys`, виклик `deploy.sh`, readiness і HTTP smoke як раніше. Перевірка: `make lint-deploy` (actionlint) зелений
- [x] 6.3 Створити `deploy-manual.yml` (`workflow_dispatch`): `guard` → `ci` → `publish` (пропуск збирання, якщо `docker manifest inspect` знаходить образ) → `deploy`. Видалити `pipeline.yml`. Перевірка: actionlint зелений, а в графі jobs `publish` і `deploy` залежать від `guard` і `ci`
- [x] 6.4 Змінити `rollback.yml`: лише input `sha`, перевірка обох образів у GHCR з повідомленням, яке називає відсутній образ. Змінити `ci.yml`: `pull_request` на `develop` і `main`. Перевірка: actionlint зелений
- [x] 6.5 Оновити розділи `docs/deployment.md` «Налаштування GitHub», «Реліз» і «Відкат» під ручний запуск, секрети `VPS_SSH_*` і змінну `APP_DOMAIN` репозиторію (як отримати `VPS_SSH_KNOWN_HOSTS`), гілку `develop`. Оновити діаграми. Перевірка: документ не згадує `staging`, `dev` і `pipeline.yml` (`grep`)

## 7. Розгортання на VPS (інтеграційна перевірка)

- [ ] 7.1 Налаштувати VPS за `docs/deployment.md`: Docker, користувач `deploy`, `docker login ghcr.io`, `/opt/zapys/.env`, DNS A-запис, сертифікат, server-блок nginx. Перевірка: `nginx -t` OK, інші сайти на сервері відповідають як і раніше
- [ ] 7.2 Створити гілку `develop` з `main`, секрети `VPS_SSH_HOST`, `VPS_SSH_USER`, `VPS_SSH_KEY`, `VPS_SSH_KNOWN_HOSTS` і змінну `APP_DOMAIN`. Запустити `deploy-manual` з `feature/manual-deploy`. Перевірка: job `guard` червоний, і з'єднання з сервером не було
- [ ] 7.3 Запустити `deploy-manual` з `develop`. Перевірка: `https://<домен>/api/readyz` повертає 200, `http://` редиректить на `https://`, `curl http://<IP>:18000` ззовні не з'єднується, у `/opt/zapys/backups` з'явився дамп
- [ ] 7.4 Увійти в портал, створити організацію й запис, потім запустити `deploy-manual` з `main`. Перевірка: дані й сесія на місці, з'явився новий дамп, повторний запуск без нових комітів пропускає збирання образів
- [ ] 7.5 Пробний відкат `rollback` на SHA з 7.3. Перевірка: `.deploy.env` містить цей SHA, readyz 200, дані на місці

## Workflow follow-up

- Заархівувати `manual-deploy` після злиття й успішної групи 7.
