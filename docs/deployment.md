# Розгортання

Staging і production працюють на одному VPS як окремі compose-проєкти за спільним edge-проксі (Caddy, автоматичний TLS). Образи збирає GitHub Actions і публікує в GHCR з тегом SHA коміту, а розгортає через SSH.

```mermaid
flowchart LR
    GH[GitHub Actions] -->|push образів :sha| GHCR[(ghcr.io)]
    GH -->|ssh: pull, migrate, up| VPS
    subgraph VPS
      C[Caddy edge<br>/opt/zapys/edge] --> SA[staging: api, web]
      C --> PA[production: api, web]
      SA --> SDB[(staging: postgres, redis)]
      PA --> PDB[(production: postgres, redis)]
    end
    U[Користувач] -->|HTTPS| C
```

| Шлях на сервері | Що містить | Хто змінює |
|---|---|---|
| `/opt/zapys/edge/` | `compose.yaml`, `Caddyfile` з `deploy/edge/`, `.env` | вручну |
| `/opt/zapys/<env>/.env` | налаштування й секрети оточення | вручну |
| `/opt/zapys/<env>/compose.yaml` | копія `deploy/compose.yaml` | CI при кожному розгортанні |
| `/opt/zapys/<env>/.deploy.env` | `ENV`, `IMAGE_REGISTRY`, `IMAGE_TAG` | CI при кожному розгортанні |

## Одноразове налаштування VPS

1. Встановити Docker Engine з Compose v2. Відкрити у firewall лише порти 22, 80, 443 (TCP) і 443 (UDP).
2. Створити користувача для деплою з доступом до Docker:
   ```bash
   sudo useradd -m -s /bin/bash deploy && sudo usermod -aG docker deploy
   sudo install -d -o deploy -g deploy /opt/zapys/edge /opt/zapys/staging /opt/zapys/production
   ```
3. Згенерувати SSH-ключ лише для CI (`ssh-keygen -t ed25519 -f zapys-deploy -N ""`), додати `zapys-deploy.pub` у `~deploy/.ssh/authorized_keys`. Приватний ключ потрапить лише в секрети GitHub.
4. Дати серверу доступ до приватних образів: створити GitHub token (classic) лише з `read:packages` і виконати від імені `deploy`:
   ```bash
   echo <token> | docker login ghcr.io -u <github-user> --password-stdin
   ```
5. DNS: A/AAAA-записи для production- і staging-доменів, що вказують на VPS.
6. Edge-проксі (від імені `deploy`). Він створює мережі `zapys-staging-edge` і `zapys-production-edge`, тож запускається першим:
   ```bash
   cd /opt/zapys/edge
   # скопіювати сюди deploy/edge/compose.yaml і deploy/edge/Caddyfile з репозиторію
   cat > .env <<'EOF'
   ACME_EMAIL=you@example.com
   STAGING_DOMAIN=staging.example.com
   PRODUCTION_DOMAIN=example.com
   EOF
   docker compose up -d
   ```
7. Створити OAuth client для входу через Google (див. [Вхід через Google](#вхід-через-google)).
8. Для кожного оточення створити `/opt/zapys/<env>/.env` за зразком `.env.example`:
   - паролі генеруються як `openssl rand -hex 32`, бо вони вставляються в URL підключення і мають бути URL-безпечними;
   - `API_LOG_LEVEL=info`;
   - вхід: `API_PUBLIC_URL=https://<домен оточення>`, `API_OIDC_ISSUER_URL=https://accounts.google.com`, `API_OIDC_CLIENT_ID` і `API_OIDC_CLIENT_SECRET` з OAuth client; `API_OIDC_BACKCHANNEL_URL` не задавати;
   - `API_SESSION_TTL` за потреби (типово `720h`);
   - `WEB_ENVIRONMENT` не потрібна, бо її задає `ENV` з `.deploy.env`;
   - `chmod 600 .env`.

   Якщо обов'язкової змінної немає, API не стартує, і розгортання стає червоним на кроці перевірки готовності.

## Вхід через Google

Портал входить через OpenID Connect. Локально й у CI замість Google працює mock-провайдер (сервіс `oidc` у `compose.yaml`), а на VPS використовується Google.

1. **Google Cloud Console → APIs & Services → OAuth consent screen.** Тип *External*, назва застосунку, email підтримки, scopes `openid`, `email`, `profile` (нечутливі, перевірка Google не потрібна). Поки застосунок у статусі *Testing*, увійти можуть лише додані тестові користувачі. Для відкритої реєстрації переведіть його в *In production*.
2. **Credentials → Create credentials → OAuth client ID**, тип *Web application*. Можна мати один client на обидва оточення або окремі (рекомендовано: секрет staging тоді не відкриває production).
   - *Authorized JavaScript origins* не потрібні, бо вхід іде через редирект сервера.
   - *Authorized redirect URIs*: по одному на кожен домен, рівно `<API_PUBLIC_URL>/api/auth/google/callback`, наприклад `https://staging.example.com/api/auth/google/callback` і `https://example.com/api/auth/google/callback`.
3. Client ID і client secret записати в `.env` відповідного оточення (`API_OIDC_CLIENT_ID`, `API_OIDC_CLIENT_SECRET`, крок 8 вище). Секрет зберігається лише на сервері, у GitHub він не потрібен.

| Змінна | Staging / production |
|---|---|
| `API_PUBLIC_URL` | `https://<домен оточення>`, без шляху й кінцевого `/`. Має збігатися з `APP_DOMAIN`. З `https` cookie сесії отримує `Secure` |
| `API_OIDC_ISSUER_URL` | `https://accounts.google.com` |
| `API_OIDC_BACKCHANNEL_URL` | не задається |
| `API_OIDC_CLIENT_ID`, `API_OIDC_CLIENT_SECRET` | з OAuth client (секрет) |
| `API_SESSION_TTL` | тривалість сесії без активності, типово `720h` |

Сесії зберігаються в Redis оточення під ключами `identity:session:*`. Щоб примусово розлогінити всіх, видаліть ці ключі (`redis-cli --scan --pattern 'identity:session:*'` + `del`). Зміна client secret діючих сесій не анулює.

Якщо після розгортання вхід завершується `/sign-in?error=failed`, перевірте в `docker compose logs api`, чи redirect URI у Google точно збігається з `API_PUBLIC_URL` + `/api/auth/google/callback`.

## Налаштування GitHub

1. Створити гілку `dev` з `main`.
2. **Settings → Environments.** Створити `staging` і `production`. Для кожного:
   - Secrets: `SSH_HOST`, `SSH_USER` (`deploy`), `SSH_PRIVATE_KEY` (вміст `zapys-deploy`), `SSH_KNOWN_HOSTS` (вивід `ssh-keyscan -t ed25519 <host>`);
   - Variables: `APP_DOMAIN` (домен цього оточення);
   - для `production` за бажанням: *Required reviewers* (ручне підтвердження релізу) і *Deployment branches*: лише `main`.
3. **Settings → Rules (branch protection)** для `dev` і `main`:
   - заборонити прямий push, зміни лише через pull request;
   - обов'язкові перевірки з `ci`: `api (lint, unit, integration, archtest)`, `web (lint, typecheck, unit, build)`, `images (build only)` (обидва варіанти matrix), `e2e (go-api-tester + Playwright)`.

## Реліз

```mermaid
sequenceDiagram
    participant D as Розробник
    participant GH as GitHub Actions
    participant S as staging
    participant P as production
    D->>GH: PR feature/* → dev (ci)
    D->>GH: merge у dev
    GH->>S: pipeline: ci → publish :sha → deploy staging
    D->>GH: PR dev → main (ci)
    D->>GH: merge у main
    GH->>P: pipeline: ci → publish :sha → deploy production
```

Кроки `deploy.yml` для кожного оточення:

1. Скопіювати `deploy/compose.yaml` на сервер і записати `.deploy.env` з SHA релізу.
2. `docker compose pull`: завантажити образи `zapys-api:<sha>` і `zapys-web:<sha>`.
3. `docker compose --profile migrate run --rm migrate`. Якщо міграція впала, розгортання зупиняється, а стара версія продовжує працювати.
4. `docker compose up -d --wait`: замінити контейнери й дочекатися healthcheck.
5. Перевірити `https://<APP_DOMAIN>/api/readyz`: має бути 200 протягом 60 с, інакше розгортання позначається невдалим.
6. Запустити HTTP smoke-тести `make test-e2e-http` (go-api-tester) проти домену оточення.

Розгортання одного оточення виконуються послідовно (`concurrency: deploy-<env>`), тож при двох злиттях поспіль останньою працюватиме версія з пізнішого коміту.

## Відкат

1. Знайти SHA попереднього успішного розгортання: **Actions → pipeline** або **Deployments** оточення.
2. **Actions → rollback → Run workflow**: вказати `environment` і повний `sha`.
3. Workflow перевірить, що обидва образи з цим тегом є в GHCR, і виконає ті самі кроки розгортання без збирання.

Відкат не виконує down-міграцій. Він безпечний, бо міграції пишуться за схемою expand/contract ([apps/api/migrations/README.md](../apps/api/migrations/README.md)).

## Діагностика

```bash
cd /opt/zapys/<env>
dc='docker compose --env-file .env --env-file .deploy.env'
$dc ps                      # стан і healthcheck сервісів
$dc logs --tail=200 api     # JSON-логи API (request_id у кожному записі)
$dc --profile migrate run --rm migrate   # повторно застосувати міграції
cat .deploy.env             # яка версія розгорнута
```
