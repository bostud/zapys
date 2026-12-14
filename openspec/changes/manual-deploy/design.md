# Design

## Context

Зараз у репозиторії є: `ci.yml` (PR у `dev`/`main` + `workflow_call`), `pipeline.yml` (push → CI → publish у GHCR → deploy), `deploy.yml` (reusable: scp `deploy/compose.yaml`, `pull` → `migrate` → `up --wait`, readiness, HTTP smoke), `rollback.yml`, `deploy/compose.yaml` (staging/production за `ENV`, мережа `edge` з Caddy), `deploy/edge/` (Caddy з автоматичним TLS). Redis уже є в `deploy/compose.yaml` з `--appendonly yes` і томом, PostgreSQL зберігає дані в іменованому томі. На VPS ще нічого не розгорталося.

Обмеження сервера: DigitalOcean VPS, на якому вже працюють інші сервіси за системним nginx (apt) із сертифікатами certbot. Порти 80/443 зайняті nginx, а його конфігурацію спільно використовують інші сайти.

Розміри образів (виміряно на `zapys-*:local`, gzip): `api` близько 8 MB, `web` близько 26 MB. Між релізами змінюються лише верхні шари: бінарник API (близько 7 MB) і статика web (менше 1 MB). Тож новий реліз додає в реєстр і тягне на VPS приблизно 8 MB.

## Goals / Non-Goals

**Goals:**
- Серверна логіка розгортання (бекап, міграції, запуск) живе в одному shell-скрипті, який можна протестувати локально на Docker до будь-якого VPS.
- Зміна реєстру образів у майбутньому зводиться до логіна та `IMAGE_REGISTRY`.
- CI не має прав змінювати nginx чи інші сервіси на VPS.

**Non-Goals:**
- Розгортання без простою. Під час заміни контейнерів можливі кілька секунд `502`.
- Позасерверні (off-site) резервні копії та бекапи за розкладом. Тут лише дамп перед кожним розгортанням.
- Керування конфігурацією nginx чи certbot з CI. Це одноразове ручне налаштування за `docs/deployment.md`.
- Окремий staging.

## Decisions

### D1. Реєстр: лишається GHCR

Оцінка для припущення «30 розгортань на місяць, зберігаються останні 30 тегів»: близько 0,3 GB у реєстрі й 0,3–1 GB завантажень на VPS на місяць. Ціни взято з публічних прайсів і оглядів станом на грудень 2026. Перед зміною реєстру їх треба перевірити на офіційних сторінках.

| Реєстр | Зберігання | Завантаження на VPS (internet egress) | Разом / міс | Що потрібно налаштувати |
|---|---|---|---|---|
| **GHCR** | безкоштовно (GitHub обіцяє попередити за місяць до змін) | безкоштовно | **$0** | нічого: `GITHUB_TOKEN` у CI, token `read:packages` на VPS |
| AWS ECR (private) | $0,10/GB-міс → ≈ $0,03 | ≈ $0,09/GB → ≤ $0,09 | < $0,15 | AWS-акаунт, IAM-користувач для CI і VPS. Login-token ECR живе 12 год, тож на VPS потрібен credential helper або cron |
| GCP Artifact Registry | 0,5 GB безкоштовно → $0 | Premium tier ≈ $0,12/GB → ≤ $0,12 | < $0,15 | GCP-проєкт, service account із JSON-ключем на VPS і в GitHub |
| DigitalOcean Container Registry | Starter: 500 MiB і лише 1 репозиторій (потрібно 2) → Basic $5 | у межах DO | $5 | `doctl registry login` |

Обрано GHCR: він безкоштовний і вже інтегрований. AWS і GCP коштують копійки, але додають хмарний акаунт і секрети, які треба ротувати. DOCR при нашому розмірі дорожчий без жодного виграшу.

### D2. Ручний запуск: `deploy-manual.yml` з `workflow_dispatch`

Гілку вибирають у стандартному полі *Use workflow from*. Окремого input для гілки немає, тож запуск завжди виконує код workflow і застосунку з того самого коміту, і `guard` перевіряє саме цю гілку.

Jobs:
1. `guard`: `deploy/ci/allowed-ref.sh "$GITHUB_REF"` пропускає лише `refs/heads/develop` і `refs/heads/main` (помилка називає дозволені гілки), а `deploy/ci/check-settings.sh` перевіряє секрети (D10).
2. `ci`: `uses: ./.github/workflows/ci.yml`, і лише після `guard`.
3. `publish` (matrix `api`, `web`): `docker manifest inspect ghcr.io/<owner>/zapys-<app>:<sha>`. Якщо образ є, збирання пропускається, інакше `build-push-action` з GHA-кешем, як зараз.
4. `deploy`: `uses: ./.github/workflows/deploy.yml` з `image_tag`, `image_registry`.

`pipeline.yml` видаляється, а `rollback.yml` втрачає input `environment`. Concurrency `group: deploy`, `cancel-in-progress: false` стоїть у `deploy.yml`, тож ручні розгортання й відкати теж стають у чергу.

Розглянуто input `branch: choice [develop, main]` з checkout цієї гілки. Відкинуто: workflow виконувався б з однієї гілки, а розгортав іншу.

### D3. Серверна логіка в `deploy/remote/deploy.sh`

`deploy.yml` копіює на VPS `deploy/compose.yaml` і `deploy/remote/deploy.sh` у `/opt/zapys`, а потім виконує `ssh target /opt/zapys/deploy.sh <registry> <sha>`. Скрипт (`set -euo pipefail`):

1. Записує `.deploy.env.next` (`IMAGE_REGISTRY`, `IMAGE_TAG`). Чинний `.deploy.env` лишається описом версії, що працює.
2. `docker volume create zapys-postgres-data zapys-redis-data` (ідемпотентно, D5).
3. `pull` нових образів. Помилка реєстру нічого не змінює на сервері.
4. `up -d --wait postgres redis`: для першого запуску. Якщо сервіси вже працюють, нічого не відбувається.
5. Бекап (D4). Якщо він не вдався, вихід із помилкою.
6. `--profile migrate run --rm migrate`. Якщо міграція впала, вихід із помилкою, і стара версія працює далі.
7. `up -d --wait --wait-timeout 120 --remove-orphans`.
8. `mv .deploy.env.next .deploy.env`, `docker image prune -f --filter until=168h`.

Скрипт, а не команди в YAML: його можна запустити локальним тестом (D9) і перевірити shellcheck, і він не потребує подвійного екранування в `ssh "..."`. Readiness і HTTP smoke лишаються в `deploy.yml` (з боку GitHub, через публічний домен), як зараз.

### D4. Бекап перед міграцією

`docker compose exec -T postgres pg_dump --format=custom --compress=9 -U "$POSTGRES_USER" "$POSTGRES_DB"` пише в `/opt/zapys/backups/zapys-<UTC YYYYmmddTHHMMSSZ>-<sha12>.dump.tmp`. Після успіху виконується `pg_restore --list` на файлі (має бути не порожнім) і `mv` у `.dump`. Тимчасовий файл після помилки видаляється. Ротація: після успішного дампу видаляються всі `zapys-*.dump`, крім `BACKUP_KEEP` найновіших (типово 14, з `.env`). `.tmp` ротацію не зачіпає.

Формат custom уже стиснений і дозволяє вибіркове та паралельне відновлення через `pg_restore`, тож окремий gzip не потрібен. Дамп робить контейнер `postgres` тієї самої мажорної версії, що й сервер. Альтернатива `pg_dumpall | gzip` відкинута: вона витягує й ролі, що зайве для однієї БД, і відновлюється лише цілком.

### D5. Томи з фіксованими іменами, `external: true`

`volumes: postgres-data: { name: zapys-postgres-data, external: true }`, так само `zapys-redis-data`. Їх створює `deploy.sh` (крок 2). `external` означає, що `docker compose down -v` і зміна імені проєкту їх не видаляють і не «губують». Розглянуто лише `name:` без `external`. Відкинуто, бо тоді `down -v` видаляє том.

### D6. nginx і TLS

`deploy/nginx/zapys.conf` — шаблон із плейсхолдерами `${APP_DOMAIN}`, `${API_HOST_PORT}`, `${WEB_HOST_PORT}` (рендериться через `envsubst` під час встановлення):
- `server :80` → `301 https://$host$request_uri`, крім `/.well-known/acme-challenge/`;
- `server :443 ssl http2` з `/etc/letsencrypt/live/${APP_DOMAIN}/{fullchain,privkey}.pem`, `include /etc/letsencrypt/options-ssl-nginx.conf`, HSTS;
- `location /api/` → `proxy_pass http://127.0.0.1:${API_HOST_PORT}`, `location /` → `proxy_pass http://127.0.0.1:${WEB_HOST_PORT}`, з `Host`, `X-Forwarded-For`, `X-Forwarded-Proto`, `X-Real-IP`;
- без `default_server`, тож сайти інших сервісів не змінюються.

Сертифікат отримується `certbot certonly --nginx -d <domain>`. Цей варіант не редагує конфіг, тож файл на сервері збігається з шаблоном. Оновлює його наявний таймер certbot (nginx-плагін сам робить reload). Розглянуто `certbot --nginx` з автоматичним редагуванням server-блоку. Відкинуто: конфіг на сервері розходився б із репозиторієм.

### D7. Порти на `127.0.0.1`, налаштовувані

`api: ports: ["127.0.0.1:${API_HOST_PORT:-18000}:8000"]`, `web: ports: ["127.0.0.1:${WEB_HOST_PORT:-18080}:8080"]`. Типові значення відходять від поширених 8000/8080, щоб не конфліктувати з наявними сервісами. `postgres` і `redis` портів не публікують. Мережа `edge` і alias-и `${ENV}-api` зникають. Нові змінні compose (`API_HOST_PORT`, `WEB_HOST_PORT`, `BACKUP_KEEP`) документуються в `.env.example` (ADR-0004).

### D8. Одне оточення

`deploy/compose.yaml`: `name: zapys`, змінної `ENV` більше немає, `WEB_ENVIRONMENT: production`. На сервері лишаються `/opt/zapys/{compose.yaml,deploy.sh,.env,.deploy.env,backups/}`. Змінна `ZAPYS_NAME` (типово `zapys`) задає ім'я compose-проєкту й префікс томів. На сервері її не задають, а тести перевизначають, щоб не торкатися справжніх даних.

### D10. Доступ до VPS: секрети репозиторію

Секрети репозиторію (не Environment): `VPS_SSH_HOST`, `VPS_SSH_USER`, `VPS_SSH_KEY` і необов'язковий `VPS_SSH_KNOWN_HOSTS`. Змінна репозиторію — `APP_DOMAIN`. `deploy/ci/check-settings.sh` перевіряє, що обов'язкові секрети й `APP_DOMAIN` задані, і називає відсутні. Він запускається в `guard` (до CI й збирання), у `verify` відкату й повторно в `deploy.yml`. SSH працює зі `StrictHostKeyChecking yes`. Якщо `VPS_SSH_KNOWN_HOSTS` порожній, відбиток береться через `ssh-keyscan -t ed25519` з `::warning::`: це довіра при першому з'єднанні в кожному запуску, тож секрет рекомендовано задати. Job `deploy` і далі оголошує `environment: production` без секретів, лише заради історії *Deployments* і URL.

Компроміс: секрети репозиторію доступні workflow з будь-якої гілки, тож обмеження «лише `develop` і `main`» тримає job `guard` (і `deploy.yml` викликається лише після нього), а не GitHub. Для особистого репозиторію з одним власником це прийнятно. Якщо з'являться інші автори з правом запису, секрети варто перенести в Environment `production` із правилом *Deployment branches*.

### D9. Перевірки (TDD для інфраструктури)

- `make lint-deploy`: `actionlint` (образ `rhysd/actionlint`) для `.github/workflows`, `shellcheck` для `deploy/**/*.sh`, `docker compose -f deploy/compose.yaml config -q` з `deploy/test/example.env`, `nginx -t` у контейнері `nginx:stable` на відрендереному шаблоні з самопідписаним сертифікатом.
- `make test-deploy`: `deploy/test/deploy_test.sh` імітує сервер у тимчасовому каталозі. Він піднімає локальний `registry:2`, пушить локально зібрані образи під двома фейковими SHA і запускає `deploy.sh`. Кожен сценарій зі специфікацій `container-runtime` (бекап перед міграцією, невдалий бекап зупиняє розгортання, ротація, дані після повторного розгортання і `down -v`, сесія в Redis після перезапуску, порти лише на `127.0.0.1`, сторонній контейнер не перезапускається) — окремий тест-кейс. Спершу він червоний, потім стає зеленим.
- `deploy/ci/allowed-ref.sh` має власний тест у тому самому скрипті.
- `ci.yml`: новий job `deploy (lint, script test)` запускає обидві цілі.

Сценарії, які можна перевірити лише на GitHub чи реальному VPS (`guard` на реальному запуску, HTTPS, редирект, доступ ззовні), перевіряються вручну в групі задач розгортання.

## Risks / Trade-offs

- [Розгортання з `develop` іде на те саме оточення з реальними даними] → запуск лише вручну, дамп перед міграціями, відкат за SHA. 
- [Бекапи лежать на тому самому VPS: втрата VPS означає їх втрату] → поза цією зміною. Дешеве доповнення — DigitalOcean Droplet Backups або копія в Spaces (відкрите питання).
- [Заповнення диска дампами] → ротація `BACKUP_KEEP`. Дамп пишеться в `.tmp`, і помилка запису зупиняє розгортання до міграцій.
- [Кілька секунд `502` під час `up`] → прийнято (Non-Goals). nginx відповідає власною сторінкою помилки, а PWA показує офлайн-стан.
- [GHCR стане платним] → GitHub попереджає за місяць. Зміна реєстру торкається лише `publish`/`verify` і логіна на VPS (D1).
- [certbot не оновив сертифікат] → `certbot renew --dry-run` під час налаштування. Листи про завершення сертифіката Let's Encrypt більше не надсилає (з 2025 року), тож треба перевіряти дату сертифіката або підключити зовнішній монітор.
- [Міграція, несумісна з попередньою версією, ламає відкат] → наявне правило expand/contract (`apps/api/migrations/README.md`). У крайньому разі — відновлення з дампу за `docs/deployment.md`.
- [Конфлікт портів 18000/18080 із наявними сервісами] → порти налаштовуються в `.env`, а `docs/deployment.md` радить перевірити їх через `ss -ltnp`.

## Migration Plan

1. Заархівувати `setup-project-architecture`: групу 12 позначити як замінену цією зміною, щоб `delivery-pipeline` і `container-runtime` потрапили в `openspec/specs/` (передумова з proposal).
2. Реалізувати зміни з тестами (`make lint-deploy`, `make test-deploy` зелені).
3. Налаштувати VPS за новим `docs/deployment.md`: Docker, користувач `deploy`, `/opt/zapys/.env`, DNS A-запис, `certbot certonly --nginx`, шаблон nginx, `nginx -t && systemctl reload nginx`.
4. Створити гілку `develop` з `main`, секрети `VPS_SSH_*` і змінну `APP_DOMAIN` репозиторію.
5. Перший ручний запуск з `develop`: readyz 200, дамп створено.
6. Повторний запуск з `main`, потім пробний відкат.

Відкат самої зміни не потрібен: раніше на VPS нічого не розгорталося.

## Open Questions

- Позасерверні бекапи (DigitalOcean Droplet Backups близько 20% ціни droplet або дамп у Spaces) і бекап за розкладом, а не лише перед розгортанням, — окремою зміною.
