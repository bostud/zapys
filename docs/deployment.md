# Розгортання

Застосунок працює на одному DigitalOcean VPS як compose-проєкт `zapys` поруч з іншими застосунками. Спільна інфраструктура сервера описана в репозиторії [`bostud/deploys`](https://github.com/bostud/deploys):
- **Traefik** тримає 80/443, сам отримує сертифікати Let's Encrypt і маршрутизує запити за Docker labels з `deploy/compose.yaml`;
- **reusable workflows** `build-push.yml@v2` і `deploy.yml@v2`.

Секрети лежать у **Google Secret Manager** (project `<PROJECT_ID>`): доступ до сервера (`vps-ssh-*`, `ghcr-read-token`) і `.env` застосунку (`zapys-env`). GitHub Actions читає їх без ключів: OIDC-токен job-а обмінюється на федеративний токен Google через Workload Identity Federation (пул `github`, provider `github-actions`). У тому ж project живе OAuth client для [входу через Google](#вхід-через-google).

Розгортання запускається лише вручну з гілки `develop` або `main`: GitHub Actions перевіряє коміт, публікує образи в GHCR з тегом SHA коміту, рендерить `.env` із секрету `zapys-env` і через SSH запускає на сервері `deploy.sh`. Перед міграціями `deploy.sh` робить дамп бази.

```mermaid
flowchart LR
    OP[Оператор] -->|Run workflow: develop або main| GH[GitHub Actions]
    GH -->|OIDC → WIF| SM[(Google Secret Manager)]
    GH -->|push образів :sha| GHCR[(ghcr.io)]
    GH -->|ssh: deploy.sh registry sha| VPS
    subgraph VPS
      T[traefik :443] -->|Host && /api/| A[api]
      T -->|Host| W[web]
      A --> P[(postgres<br>zapys-postgres-data)]
      A --> R[(redis<br>zapys-redis-data)]
      T --> O[інші застосунки]
    end
    U[Користувач] -->|HTTPS| T
    U -->|Увійти через Google| G[accounts.google.com]
    G -->|callback| A
```

| Шлях на сервері | Що містить | Хто змінює |
|---|---|---|
| `/opt/apps/zapys/.env` | налаштування й секрети застосунку із секрету `zapys-env` (версія `latest`) | CI при кожному розгортанні (попередній → `.env.prev`) |
| `/opt/apps/zapys/compose.yaml` | копія `deploy/compose.yaml` | CI при кожному розгортанні |
| `/opt/apps/zapys/deploy.sh` | копія `deploy/remote/deploy.sh` | CI при кожному розгортанні |
| `/opt/apps/zapys/.deploy.env` | `IMAGE_REGISTRY`, `IMAGE_TAG` версії, що працює | `deploy.sh` після успіху |
| `/opt/apps/zapys/backups/` | дампи бази `zapys-<UTC>-<sha12>.dump` | `deploy.sh` |

Томи `zapys-postgres-data` і `zapys-redis-data` створені як зовнішні (`external`), тож `docker compose down -v` їх не видаляє. Не видаляйте їх вручну.

`api` і `web` не публікують портів на хост. Traefik досягає їх через спільну мережу `proxy`, а `postgres` і `redis` до неї не підключені.

## Одноразове налаштування

Покроково від порожнього Google Cloud project до першого релізу, разом із VPS і `bostud/deploys`: [first-deploy.md](first-deploy.md). Нижче короткий перелік.

1. Сервер підготовлено за `bostud/deploys` [docs/server-setup.md](https://github.com/bostud/deploys/blob/main/docs/server-setup.md): Docker, користувач `deploy` у групі `docker` з ключем CI в `authorized_keys`, мережа `proxy`, Traefik.
2. DNS: A-запис (і AAAA, якщо є IPv6) домену застосунку, що вказує на VPS.
3. Каталог застосунку:
   ```bash
   sudo install -d -o deploy -g deploy /opt/apps/zapys
   ```
4. Google Cloud project `<PROJECT_ID>` з увімкненим Secret Manager і Workload Identity Federation ([first-deploy.md §4](first-deploy.md#4-google-cloud)). Секрет `zapys-env` у форматі `.env`, один `KEY='value'` на рядок (одинарні лапки, без `export`), за зразком серверної частини `.env.example`:
   - `APP_DOMAIN`: домен без схеми, наприклад `zapys.example.com`;
   - `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_DB`, `REDIS_PASSWORD`. Паролі генеруються як `openssl rand -hex 32`, бо вони вставляються в URL підключення і мають бути URL-безпечними;
   - `API_LOG_LEVEL=info`;
   - вхід: `API_PUBLIC_URL=https://<домен>`, `API_OIDC_ISSUER_URL=https://accounts.google.com`, `API_OIDC_CLIENT_ID` і `API_OIDC_CLIENT_SECRET` з OAuth client (див. [Вхід через Google](#вхід-через-google)). `API_OIDC_BACKCHANNEL_URL` не задавати;
   - за потреби: `API_SESSION_TTL` (типово `720h`), `BACKUP_KEEP` (типово 3), `API_STATS_CACHE_TTL`, `API_STATS_RATE_LIMIT_PER_MINUTE`, `API_RATE_LIMIT_PER_MINUTE` (див. [Ліміт запитів](#ліміт-запитів));
   - `ZAPYS_NAME`, `PROXY_NETWORK` і `WEB_ENVIRONMENT` не задавати;
   - доступ: роль `roles/secretmanager.secretAccessor` на `zapys-env` лише для `principal://…/workloadIdentityPools/github/subject/repo:bostud@25035960/zapys@1487626443:environment:production`, тобто для job-ів zapys в environment `production`.

   Якщо обов'язкової змінної немає, API не стартує, і розгортання стає червоним на очікуванні healthcheck.

   Значення змінюються новою версією секрету, деплой бере `latest`:
   ```bash
   umask 077; f=$(mktemp)
   gcloud secrets versions access latest --secret=zapys-env > "$f" && "${EDITOR:-vi}" "$f"
   gcloud secrets versions add zapys-env --data-file="$f" && shred -u "$f"
   ```
   Нова версія діє з наступного розгортання. Старі версії варто знищувати (`gcloud secrets versions destroy <N> --secret=zapys-env`), лишаючи попередню для відкату.

   Нове значення `POSTGRES_PASSWORD` чи `REDIS_PASSWORD` у `zapys-env` не змінює пароль уже створеної бази. Для Postgres спершу змініть пароль у самій базі (`ALTER USER`), потім додайте версію секрету й розгорніть. Redis бере пароль із `--requirepass` лише під час створення контейнера, а `deploy.sh` контейнер, що вже працює, не перестворює. Тому ротацію `REDIS_PASSWORD` треба робити вручну, у вікні обслуговування.

TLS налаштовувати не треба. Traefik отримує сертифікат для `APP_DOMAIN` під час першого запиту після розгортання.

## Вхід через Google

Портал входить через OpenID Connect. Локально й у CI замість Google працює mock-провайдер (сервіс `oidc` у `compose.yaml`), а на VPS використовується Google.

OAuth client створюється в тому самому Google Cloud project `<PROJECT_ID>`, що й секрети. Google Cloud Console → **Google Auth Platform**:

1. **Branding:** назва `zapys`, email підтримки, Authorized domains: домен застосунку. Без логотипа, інакше Google вимагає перевірку бренду.
2. **Audience:** тип *External* → **Publish app**. Поки застосунок у статусі *Testing*, увійти можуть лише додані тестові користувачі.
3. **Data Access:** scopes `openid`, `email`, `profile` (нечутливі, перевірка Google не потрібна).
4. **Clients → Create client**, тип *Web application*.
   - *Authorized JavaScript origins* не потрібні, бо вхід іде через редирект сервера.
   - *Authorized redirect URIs*: рівно `<API_PUBLIC_URL>/api/auth/google/callback`, наприклад `https://zapys.example.com/api/auth/google/callback`.
5. Client ID і client secret записати в `zapys-env` (`API_OIDC_CLIENT_ID`, `API_OIDC_CLIENT_SECRET`) новою версією секрету. Client secret Google показує лише під час створення. Він зберігається лише в Secret Manager і в `.env` на сервері, у GitHub він не потрібен.

| Змінна | На VPS |
|---|---|
| `API_PUBLIC_URL` | `https://<домен>`, без шляху й кінцевого `/`. Має збігатися з `APP_DOMAIN`. З `https` cookie сесії отримує `Secure` |
| `API_OIDC_ISSUER_URL` | `https://accounts.google.com` |
| `API_OIDC_BACKCHANNEL_URL` | не задається |
| `API_OIDC_CLIENT_ID`, `API_OIDC_CLIENT_SECRET` | з OAuth client (секрет) |
| `API_SESSION_TTL` | тривалість сесії без активності, типово `720h` |

Сесії зберігаються в Redis під ключами `identity:session:*` і переживають розгортання. Щоб примусово розлогінити всіх, видаліть ці ключі (`redis-cli --scan --pattern 'identity:session:*'` + `del`). Зміна client secret діючих сесій не анулює.

Ротація client secret: у client-і **Add secret** → нова версія `zapys-env` з новим секретом → розгортання → у client-і вимкнути й видалити старий секрет.

Якщо після розгортання вхід завершується `/sign-in?error=failed` або Google показує `redirect_uri_mismatch`, перевірте в `docker compose logs api`, чи redirect URI у Google точно збігається з `API_PUBLIC_URL` + `/api/auth/google/callback`. `Error 403: access_denied` з повідомленням про неперевірений застосунок означає, що він досі в статусі *Testing*.

## Ліміт запитів

API рахує запити з кожної IP-адреси за хвилину. Понад ліміт відповідає `429` із заголовком `Retry-After`, а вхід повертає на сторінку входу з поясненням. `/api/healthz` і `/api/readyz` не обмежуються.

| Змінна | Типово | Що обмежує |
|---|---|---|
| `API_STATS_RATE_LIMIT_PER_MINUTE` | `60` | `GET /api/stats`, цифри на головній |
| `API_RATE_LIMIT_PER_MINUTE` | `600` | решта `/api/`, разом для всіх користувачів за однією адресою (близько 85 відкриттів головної робочого простору за хвилину) |
| `API_STATS_CACHE_TTL` | `1h` | скільки API тримає цифри в пам'яті, не звертаючись до бази (щонайбільше `24h`) |

Лічильники живуть у пам'яті API і зникають після перезапуску. Від розподіленої атаки з тисяч адрес ліміт не захищає.

Адресу відвідувача API бере із заголовка `X-Real-Ip`, який записує Traefik. Якщо перед Traefik стоїть ще один проксі (nginx), Traefik має йому довіряти, інакше API бачить лише адресу Docker-мережі. Приватних адрес API не обмежує, щоб не заблокувати всіх відвідувачів одразу. Тоді ліміт не діє, а в лозі щонайбільше раз на годину з'являється:

```
rate limit is off: the proxy does not pass the visitor's address in X-Real-Ip
```

Що налаштувати за nginx: [first-deploy.md §6](first-deploy.md#6-міст-nginx--traefik-лише-якщо-80443-тримає-nginx).

Перевірка зі своєї машини, не із сервера:
```bash
curl -s -o /dev/null -w '%{http_code}\n' "https://<домен>/api/stats?n=[1-61]" | sort | uniq -c   # 60 × 200, 1 × 429
```

## Налаштування GitHub

1. Створити гілку `develop` з `main`.
2. Секрети й змінні репозиторію **не потрібні**. Доступ до сервера і `.env` workflow читає з Google Secret Manager через Workload Identity Federation. Provider пропускає лише токени, де `repository_owner_id` = `25035960` і `job_workflow_ref` указує на workflow із `bostud/deploys`; claims токена zapys описано в [first-deploy.md §4.3](first-deploy.md#43-workload-identity-federation-для-github-actions). zapys публічний, а публічний репозиторій не може викликати workflows приватного. Тому `bostud/deploys` публічний.
3. Environments → `production` → Deployment branches: лише `develop` і `main`. Назва environment входить у `sub` токена, від якого залежить доступ до `zapys-env`, тож перейменувати environment без зміни прив'язки в Secret Manager не можна.
4. **Settings → Rules (branch protection)** для `develop` і `main`:
   - заборонити прямий push, зміни лише через pull request;
   - обов'язкові перевірки з `ci`: `changes`, `api (lint, unit, integration, archtest)`, `web (lint, typecheck, unit, build)`, `image (api)`, `image (web)`, `deploy (lint, ci scripts)`.
   - `changes` має бути в списку: на PR він визначає змінені частини (`deploy/ci/changed-areas.sh`), а решта jobs запускаються лише для своїх частин. Пропущений job GitHub вважає успішним, тож без `changes` у списку впалий `changes` пропустив би PR без перевірок.
   - Довгі перевірки (`checks-long`: e2e і тест `deploy.sh`) не обов'язкові, бо запускаються лише вручну ([development.md](development.md#довгі-перевірки)).

Обмеження «лише `develop` і `main`» перевіряє job `guard` у `deploy-manual`, а environment `production` повторює його на рівні GitHub.

## Розгортання

```mermaid
sequenceDiagram
    participant O as Оператор
    participant GH as GitHub Actions
    participant S as VPS
    O->>GH: Actions → deploy-manual → Run workflow (develop або main)
    GH->>GH: guard: гілка develop або main
    GH->>GH: ci: усі швидкі перевірки, без окремого збирання образів
    opt long_checks
        GH->>GH: checks-long: e2e і тест deploy.sh
    end
    GH->>GH: publish :sha (якщо образів ще немає)
    GH->>GH: OIDC → Workload Identity Federation → Secret Manager: доступ до сервера, .env
    GH->>S: compose.yaml, deploy.sh, .env
    GH->>S: ssh: deploy.sh ghcr.io/<owner> <sha>
    S->>S: pull → дамп бази → migrate → up --wait
    GH->>S: https://<домен>/api/readyz, HTTP smoke
```

**Actions → deploy-manual → Run workflow**, у полі *Use workflow from* вибрати `develop` або `main`. Розгортається останній коміт вибраної гілки. Злиття pull request нічого не розгортає.

Прапорець **long_checks** (типово вимкнений) додає довгі перевірки: e2e і тест `deploy.sh` на імітації сервера. Вони йдуть паралельно зі швидкими, і образи публікуються лише після успіху обох. Вмикайте його для першого розгортання і для релізу, де змінено auth, PWA, міграції або `deploy/`, якщо `checks-long` ще не запускали для цього коміту.

Кроки:

1. `guard`: запуск з іншої гілки завершується помилкою до збирання й до звернення до сервера.
2. `ci`: усі швидкі перевірки pull request (API, web, лінт розгортання) незалежно від змінених файлів, але без окремого збирання образів: їх збирає `publish`, і якщо збирання впаде, нічого не буде запушено. З `long_checks` паралельно йде `checks-long`.
3. `publish` (`bostud/deploys` `build-push.yml@v2`): образи `zapys-api:<sha>` і `zapys-web:<sha>` збираються й публікуються в GHCR. Якщо вони вже є (повторний запуск того самого коміту), збирання пропускається.
4. `deploy` (`bostud/deploys` `deploy.yml@v2`):
   - входить у Google Cloud через Workload Identity Federation;
   - читає доступ до сервера (`vps-ssh-host`, `vps-ssh-user`, `vps-ssh-key`, `vps-ssh-known-hosts`, `ghcr-read-token`); якщо секрету немає або доступ заборонено, помилка називає секрет;
   - рендерить `.env` з останньої версії `zapys-env`;
   - копіює `compose.yaml`, `deploy.sh` і `.env` у `/opt/apps/zapys` (попередній `.env` → `.env.prev`);
   - запускає `deploy.sh`:
   1. завантажує образи (помилка реєстру нічого не змінює);
   2. запускає `postgres` і `redis`, якщо вони ще не працюють;
   3. робить дамп бази в `backups/` (див. [Резервні копії](#резервні-копії)). Якщо дамп не вдався, розгортання зупиняється, а стара версія працює далі;
   4. застосовує міграції. Якщо міграція впала, розгортання зупиняється, а стара версія працює далі;
   5. замінює `api` і `web` і чекає на healthcheck. Traefik переключається на нові контейнери за labels, під час заміни кілька секунд можливі `502`/`404`;
   6. записує нову версію в `.deploy.env` і видаляє старі образи zapys, лишаючи три найновіші.
5. Перевіряє `https://<APP_DOMAIN>/api/readyz`: протягом 60 с має бути `200`.
6. `smoke`: HTTP smoke-тести `make test-e2e-http` (go-api-tester) проти домену.

Розгортання й відкати виконуються по черзі (`concurrency: deploy-zapys`): другий запуск чекає на перший, а не скасовує його.

## Відкат

1. Знайти SHA попередньої робочої версії: **Actions → deploy-manual** (успішні запуски) або назви дампів у `/opt/apps/zapys/backups`.
2. **Actions → rollback → Run workflow**: вказати повний `sha`.
3. Workflow перевіряє, що обидва образи з цим тегом є в GHCR (якщо ні, помилка називає відсутній образ і сервер не змінюється), і виконує ті самі кроки `deploy.sh` без збирання, включно з дампом.

Відкат не виконує down-міграцій. Він безпечний, бо міграції пишуться за схемою expand/contract ([apps/api/migrations/README.md](../apps/api/migrations/README.md)). Якщо треба повернути й дані, відновіть дамп.

## Резервні копії

Кожне розгортання й відкат перед міграціями робить дамп бази у форматі `pg_dump --format=custom` (стиснений) у `/opt/apps/zapys/backups/zapys-<UTC час>-<перші 12 символів SHA>.dump`. SHA в назві належить версії, що розгорталася. Дамп містить стан бази до її міграцій.

- Зберігаються `BACKUP_KEEP` найновіших дампів (типово 3). Старіші видаляються лише після успішного нового дампу.
- Дамп спершу пишеться у `.tmp` і перевіряється через `pg_restore --list`. Недописаний файл не з'являється серед дампів.
- Дампи робляться лише перед розгортанням чи відкатом, за розкладом їх немає.
- Дампи лежать на тому самому VPS: втрата сервера означає й втрату дампів. Для копії поза сервером можна ввімкнути DigitalOcean Droplet Backups.

### Відновлення з дампу

```bash
cd /opt/apps/zapys
dc='docker compose --env-file .env --env-file .deploy.env'
ls -1 backups/                       # вибрати дамп
$dc stop api web
$dc exec -T postgres sh -c 'pg_restore --clean --if-exists -U "$POSTGRES_USER" -d "$POSTGRES_DB"' \
  < backups/zapys-<UTC>-<sha12>.dump
$dc start api web
```

`--clean --if-exists` замінює об'єкти з дампу, тож дані після моменту дампу втрачаються. Дамп відновлює й таблицю версій міграцій, тому стан бази відповідає версії до розгортання з SHA в назві дампу. Далі або відкотіть застосунок на попередню версію (**rollback**), або повторно запустіть **deploy-manual**, щоб міграції застосувалися знову. Ці самі команди виконує тест `test_backup_is_taken_before_migrations` у `deploy/test/deploy_test.sh`.

## Перевірки розгортання

- `make lint-deploy`: actionlint для workflow, shellcheck для скриптів, `docker compose config` для `deploy/compose.yaml` і перевірка labels Traefik (роутери, мережа `proxy`, жодних портів на хості, бази поза `proxy`).
- `make test-deploy`: запускає `deploy.sh` на імітації сервера в Docker (локальний реєстр, тимчасовий каталог замість `/opt/apps/zapys`, Traefik у тестовій мережі `proxy`). Перевіряються:
  - дамп перед міграціями і зупинка при невдалому дампі;
  - ротація (типово 3, значення в одинарних лапках, як вони записані в `zapys-env`);
  - збереження даних після повторного розгортання й `down -v`;
  - відсутність портів на хості, недоторканність сусідніх контейнерів;
  - маршрутизація Traefik `/api/` → api, решта → web, HTTP → HTTPS;
  - ліміт запитів: підроблена адреса замінюється, адреса від довіреного проксі обмежується.

  Потрібен лише Docker; запускати не від root.

`make lint-deploy` разом із `make test-ci` (тести `deploy/ci/*.sh`) виконує job `deploy (lint, ci scripts)` у `ci`, коли PR змінює `deploy/`, `Makefile` або `.github/`. `make test-deploy` триває близько 7 хвилин, тому виконується лише в ручному `checks-long` (і в `deploy-manual` з `long_checks`).

## Діагностика

```bash
cd /opt/apps/zapys
dc='docker compose --env-file .env --env-file .deploy.env'
$dc ps                      # стан і healthcheck сервісів
$dc logs --tail=200 api     # JSON-логи API (request_id у кожному записі)
cat .deploy.env             # яка версія працює
ls -lh backups/             # дампи бази
$dc exec api /api healthcheck                # API напряму, в обхід Traefik
docker compose -f /opt/traefik/compose.yaml logs --tail=100 traefik   # маршрути, сертифікати
```
