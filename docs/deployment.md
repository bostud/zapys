# Розгортання

Застосунок працює на одному DigitalOcean VPS як compose-проєкт `zapys` поруч з іншими сервісами. HTTPS забезпечує системний nginx із сертифікатом Let's Encrypt (certbot). Розгортання запускається лише вручну з гілки `develop` або `main`: GitHub Actions перевіряє коміт, публікує образи в GHCR з тегом SHA коміту й через SSH запускає на сервері `deploy.sh`. Перед міграціями `deploy.sh` робить дамп бази.

```mermaid
flowchart LR
    OP[Оператор] -->|Run workflow: develop або main| GH[GitHub Actions]
    GH -->|push образів :sha| GHCR[(ghcr.io)]
    GH -->|ssh: deploy.sh registry sha| VPS
    subgraph VPS
      N[nginx + certbot] -->|/api/ → 127.0.0.1:18000| A[api]
      N -->|/ → 127.0.0.1:18080| W[web]
      A --> P[(postgres<br>zapys-postgres-data)]
      A --> R[(redis<br>zapys-redis-data)]
      N --> O[інші сайти]
    end
    U[Користувач] -->|HTTPS| N
```

| Шлях на сервері | Що містить | Хто змінює |
|---|---|---|
| `/opt/zapys/.env` | налаштування й секрети застосунку | вручну |
| `/opt/zapys/compose.yaml` | копія `deploy/compose.yaml` | CI при кожному розгортанні |
| `/opt/zapys/deploy.sh` | копія `deploy/remote/deploy.sh` | CI при кожному розгортанні |
| `/opt/zapys/.deploy.env` | `IMAGE_REGISTRY`, `IMAGE_TAG` версії, що працює | `deploy.sh` після успіху |
| `/opt/zapys/backups/` | дампи бази `zapys-<UTC>-<sha12>.dump` | `deploy.sh` |
| `/etc/nginx/sites-available/zapys.conf` | server-блок із `deploy/nginx/zapys.conf` | вручну |

Томи `zapys-postgres-data` і `zapys-redis-data` створені як зовнішні (`external`), тож `docker compose down -v` їх не видаляє. Не видаляйте їх вручну.

## Одноразове налаштування VPS

1. Встановити Docker Engine з Compose v2, якщо його ще немає. Наявні правила firewall не змінюються: застосунок слухає лише `127.0.0.1`, назовні відкриті ті самі 80 і 443 nginx.
2. Створити користувача для деплою з доступом до Docker:
   ```bash
   sudo useradd -m -s /bin/bash deploy && sudo usermod -aG docker deploy
   sudo install -d -o deploy -g deploy /opt/zapys
   ```
3. Згенерувати SSH-ключ лише для CI (`ssh-keygen -t ed25519 -f zapys-deploy -N ""`) і додати `zapys-deploy.pub` у `~deploy/.ssh/authorized_keys`. Приватний ключ потрапить лише в секрет GitHub `VPS_SSH_KEY`.
4. Якщо пакети GHCR приватні, дати серверу доступ до образів: створити GitHub token (classic) лише з `read:packages` і виконати від імені `deploy`:
   ```bash
   echo <token> | docker login ghcr.io -u <github-user> --password-stdin
   ```
5. DNS: A-запис (і AAAA, якщо є IPv6) домену застосунку, що вказує на VPS.
6. Вибрати вільні порти для `api` і `web` (типово 18000 і 18080): `ss -ltnp | grep -E ':(18000|18080)\b'` нічого не має показати. Інакше задати інші в `.env` (`API_HOST_PORT`, `WEB_HOST_PORT`) і в server-блоці nginx.
7. Створити `/opt/zapys/.env` (від імені `deploy`) за зразком `.env.example`:
   - `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_DB`, `REDIS_PASSWORD`. Паролі генеруються як `openssl rand -hex 32`, бо вони вставляються в URL підключення і мають бути URL-безпечними;
   - `API_LOG_LEVEL=info`;
   - вхід: `API_PUBLIC_URL=https://<домен>`, `API_OIDC_ISSUER_URL=https://accounts.google.com`, `API_OIDC_CLIENT_ID` і `API_OIDC_CLIENT_SECRET` з OAuth client (див. [Вхід через Google](#вхід-через-google)); `API_OIDC_BACKCHANNEL_URL` не задавати;
   - за потреби: `API_SESSION_TTL` (типово `720h`), `API_HOST_PORT`, `WEB_HOST_PORT`, `BACKUP_KEEP` (типово 14);
   - `ZAPYS_NAME` і `WEB_ENVIRONMENT` не задавати;
   - `chmod 600 .env`.

   Якщо обов'язкової змінної немає, API не стартує, і розгортання стає червоним на очікуванні healthcheck.
8. Налаштувати nginx і TLS ([nginx і сертифікат](#nginx-і-сертифікат)).

## nginx і сертифікат

Шаблон server-блоку лежить у [deploy/nginx/zapys.conf](../deploy/nginx/zapys.conf). Він переспрямовує HTTP на HTTPS, маршрутизує `/api/` до API, а решту до вебзастосунку. `default_server` він не оголошує, тож інші сайти на сервері не змінюються. CI конфігурацію nginx не чіпає.

1. Встановити certbot з nginx-плагіном, якщо його ще немає: `sudo apt install certbot python3-certbot-nginx`.
2. Отримати сертифікат. `certonly` не редагує конфігурацію nginx:
   ```bash
   sudo certbot certonly --nginx -d zapys.example.com
   ```
3. Встановити server-блок (з локальної копії репозиторію скопіювати `deploy/nginx/zapys.conf` на сервер, наприклад у `/tmp/zapys.conf`):
   ```bash
   export APP_DOMAIN=zapys.example.com API_HOST_PORT=18000 WEB_HOST_PORT=18080
   envsubst '${APP_DOMAIN} ${API_HOST_PORT} ${WEB_HOST_PORT}' < /tmp/zapys.conf \
     | sudo tee /etc/nginx/sites-available/zapys.conf >/dev/null
   sudo ln -s /etc/nginx/sites-available/zapys.conf /etc/nginx/sites-enabled/zapys.conf
   sudo nginx -t && sudo systemctl reload nginx
   ```
   Якщо nginx на сервері не використовує `sites-enabled`, покладіть файл у каталог, який підключає `nginx.conf` (зазвичай `/etc/nginx/conf.d/`).
4. Перевірити автоматичне оновлення: `sudo certbot renew --dry-run`. Сертифікат оновлює таймер certbot, а nginx-плагін сам перезавантажує nginx. Let's Encrypt більше не надсилає листів про завершення сертифіката, тож дату варто перевіряти зовнішнім монітором або `sudo certbot certificates`.

До першого розгортання nginx на `https://<домен>/` відповідає `502`, бо контейнерів ще немає.

## Вхід через Google

Портал входить через OpenID Connect. Локально й у CI замість Google працює mock-провайдер (сервіс `oidc` у `compose.yaml`), а на VPS використовується Google.

1. **Google Cloud Console → APIs & Services → OAuth consent screen.** Тип *External*, назва застосунку, email підтримки, scopes `openid`, `email`, `profile` (нечутливі, перевірка Google не потрібна). Поки застосунок у статусі *Testing*, увійти можуть лише додані тестові користувачі. Для відкритої реєстрації переведіть його в *In production*.
2. **Credentials → Create credentials → OAuth client ID**, тип *Web application*.
   - *Authorized JavaScript origins* не потрібні, бо вхід іде через редирект сервера.
   - *Authorized redirect URIs*: рівно `<API_PUBLIC_URL>/api/auth/google/callback`, наприклад `https://zapys.example.com/api/auth/google/callback`.
3. Client ID і client secret записати в `/opt/zapys/.env` (`API_OIDC_CLIENT_ID`, `API_OIDC_CLIENT_SECRET`). Секрет зберігається лише на сервері, у GitHub він не потрібен.

| Змінна | На VPS |
|---|---|
| `API_PUBLIC_URL` | `https://<домен>`, без шляху й кінцевого `/`. Має збігатися з `APP_DOMAIN`. З `https` cookie сесії отримує `Secure` |
| `API_OIDC_ISSUER_URL` | `https://accounts.google.com` |
| `API_OIDC_BACKCHANNEL_URL` | не задається |
| `API_OIDC_CLIENT_ID`, `API_OIDC_CLIENT_SECRET` | з OAuth client (секрет) |
| `API_SESSION_TTL` | тривалість сесії без активності, типово `720h` |

Сесії зберігаються в Redis під ключами `identity:session:*` і переживають розгортання. Щоб примусово розлогінити всіх, видаліть ці ключі (`redis-cli --scan --pattern 'identity:session:*'` + `del`). Зміна client secret діючих сесій не анулює.

Якщо після розгортання вхід завершується `/sign-in?error=failed`, перевірте в `docker compose logs api`, чи redirect URI у Google точно збігається з `API_PUBLIC_URL` + `/api/auth/google/callback`.

## Налаштування GitHub

1. Створити гілку `develop` з `main`.
2. **Settings → Secrets and variables → Actions → Secrets** (секрети репозиторію):
   - `VPS_SSH_HOST`: адреса VPS;
   - `VPS_SSH_USER`: `deploy`;
   - `VPS_SSH_KEY`: вміст приватного ключа `zapys-deploy`;
   - `VPS_SSH_KNOWN_HOSTS` (рекомендовано): вивід `ssh-keyscan -t ed25519 <host>`, виконаного з довіреної мережі. Без нього workflow при кожному запуску бере ключ сервера через `ssh-keyscan` і виводить попередження, тобто довіряє серверу без перевірки.
3. **Variables** (змінна репозиторію): `APP_DOMAIN`, домен застосунку без схеми, наприклад `zapys.example.com`.
4. **Settings → Rules (branch protection)** для `develop` і `main`:
   - заборонити прямий push, зміни лише через pull request;
   - обов'язкові перевірки з `ci`: `api (lint, unit, integration, archtest)`, `web (lint, typecheck, unit, build)`, `images (build only)` (обидва варіанти matrix), `deploy (lint, script test)`, `e2e (go-api-tester + Playwright)`.

Секрети репозиторію доступні workflow з будь-якої гілки, тож обмеження «лише `develop` і `main`» перевіряє job `guard` у `deploy-manual`. Якщо в репозиторії з'являться інші автори з правом запису, перенесіть секрети в Environment `production` з правилом *Deployment branches*.

## Розгортання

```mermaid
sequenceDiagram
    participant O as Оператор
    participant GH as GitHub Actions
    participant S as VPS
    O->>GH: Actions → deploy-manual → Run workflow (develop або main)
    GH->>GH: guard: гілка develop або main, секрети задані
    GH->>GH: ci: усі перевірки
    GH->>GH: publish :sha (якщо образів ще немає)
    GH->>S: ssh: deploy.sh ghcr.io/<owner> <sha>
    S->>S: pull → дамп бази → migrate → up --wait
    GH->>S: https://<домен>/api/readyz, HTTP smoke
```

**Actions → deploy-manual → Run workflow**, у полі *Use workflow from* вибрати `develop` або `main`. Розгортається останній коміт вибраної гілки. Злиття pull request нічого не розгортає.

Кроки:

1. `guard`: запуск з іншої гілки, а також відсутній секрет `VPS_SSH_*` чи змінна `APP_DOMAIN` (помилка називає, яких бракує), завершується помилкою до збирання й до звернення до сервера.
2. `ci`: ті самі перевірки, що й на pull request.
3. `publish`: образи `zapys-api:<sha>` і `zapys-web:<sha>` збираються й публікуються в GHCR. Якщо вони вже є (повторний запуск того самого коміту), збирання пропускається.
4. `deploy`: копіює `compose.yaml` і `deploy.sh` у `/opt/zapys` і запускає `deploy.sh`:
   1. завантажує образи (помилка реєстру нічого не змінює);
   2. запускає `postgres` і `redis`, якщо вони ще не працюють;
   3. робить дамп бази в `backups/` (див. [Резервні копії](#резервні-копії)). Якщо дамп не вдався, розгортання зупиняється, а стара версія працює далі;
   4. застосовує міграції. Якщо міграція впала, розгортання зупиняється, а стара версія працює далі;
   5. замінює `api` і `web` і чекає на healthcheck. Під час заміни nginx кілька секунд може відповідати `502`;
   6. записує нову версію в `.deploy.env` і видаляє старі образи zapys, лишаючи три найновіші.
5. Перевіряє `https://<APP_DOMAIN>/api/readyz`: протягом 60 с має бути `200`.
6. Запускає HTTP smoke-тести `make test-e2e-http` (go-api-tester) проти домену.

Розгортання й відкати виконуються по черзі (`concurrency: deploy`): другий запуск чекає на перший, а не скасовує його.

## Відкат

1. Знайти SHA попередньої робочої версії: **Actions → deploy-manual** (успішні запуски) або назви дампів у `/opt/zapys/backups`.
2. **Actions → rollback → Run workflow**: вказати повний `sha`.
3. Workflow перевіряє секрети й те, що обидва образи з цим тегом є в GHCR (якщо ні, помилка називає відсутній образ і сервер не змінюється), і виконує ті самі кроки `deploy.sh` без збирання, включно з дампом.

Відкат не виконує down-міграцій. Він безпечний, бо міграції пишуться за схемою expand/contract ([apps/api/migrations/README.md](../apps/api/migrations/README.md)). Якщо треба повернути й дані, відновіть дамп.

## Резервні копії

Кожне розгортання й відкат перед міграціями робить дамп бази у форматі `pg_dump --format=custom` (стиснений) у `/opt/zapys/backups/zapys-<UTC час>-<перші 12 символів SHA>.dump`. SHA в назві належить версії, що розгорталася. Дамп містить стан бази до її міграцій.

- Зберігаються `BACKUP_KEEP` найновіших дампів (типово 14). Старіші видаляються лише після успішного нового дампу.
- Дамп спершу пишеться у `.tmp` і перевіряється через `pg_restore --list`. Недописаний файл не з'являється серед дампів.
- Дампи лежать на тому самому VPS: втрата сервера означає й втрату дампів. Для копії поза сервером можна ввімкнути DigitalOcean Droplet Backups або періодично копіювати `backups/` в інше місце.

### Відновлення з дампу

```bash
cd /opt/zapys
dc='docker compose --env-file .env --env-file .deploy.env'
ls -1 backups/                       # вибрати дамп
$dc stop api web
$dc exec -T postgres sh -c 'pg_restore --clean --if-exists -U "$POSTGRES_USER" -d "$POSTGRES_DB"' \
  < backups/zapys-<UTC>-<sha12>.dump
$dc start api web
```

`--clean --if-exists` замінює об'єкти з дампу, тож дані після моменту дампу втрачаються. Дамп відновлює й таблицю версій міграцій, тому стан бази відповідає версії до розгортання з SHA в назві дампу. Далі або відкотіть застосунок на попередню версію (**rollback**), або повторно запустіть **deploy-manual**, щоб міграції застосувалися знову. Ці самі команди виконує тест `test_backup_is_taken_before_migrations` у `deploy/test/deploy_test.sh`.

## Перевірки розгортання

- `make lint-deploy`: actionlint для workflow, shellcheck для скриптів, `docker compose config` для `deploy/compose.yaml`, `nginx -t` для відрендереного шаблону.
- `make test-deploy`: запускає `deploy.sh` на імітації сервера в Docker (локальний реєстр, тимчасовий каталог замість `/opt/zapys`). Перевіряються дамп перед міграціями, зупинка при невдалому дампі, ротація, збереження даних після повторного розгортання й `down -v`, порти лише на `127.0.0.1`, недоторканність сусідніх контейнерів і маршрутизація nginx. Потрібен лише Docker; запускати не від root.

Обидві цілі виконує job `deploy (lint, script test)` у `ci`.

## Діагностика

```bash
cd /opt/zapys
dc='docker compose --env-file .env --env-file .deploy.env'
$dc ps                      # стан і healthcheck сервісів
$dc logs --tail=200 api     # JSON-логи API (request_id у кожному записі)
cat .deploy.env             # яка версія працює
ls -lh backups/             # дампи бази
sudo nginx -t               # конфігурація nginx
curl -s http://127.0.0.1:18000/api/readyz   # API напряму, в обхід nginx
```
