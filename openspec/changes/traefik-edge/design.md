# Design

## Контекст

Спільна інфраструктура VPS описана в `bostud/deploys`: Traefik v3 на 80/443, мережа `proxy`, Infisical, reusable workflows. zapys лишає власний `deploy/remote/deploy.sh`, бо він уже покриває дамп перед міграціями, ротацію та відкат, а від спільних частин бере лише edge і доставку.

```mermaid
flowchart LR
    OP[Оператор] -->|Run workflow: develop або main| GH[deploy-manual.yml]
    GH -->|build-push.yml@v1| GHCR[(ghcr.io)]
    GH -->|deploy.yml@v1, OIDC| INF[(Infisical<br>vps-infra:/deploy, zapys:prod)]
    GH -->|ssh: deploy.sh registry sha| VPS
    subgraph VPS
      T[traefik :443] -->|Host && PathPrefix /api/| A[api :8000]
      T -->|Host| W[web :8080]
      A --> P[(postgres)]
      A --> R[(redis)]
      T --> O[інші застосунки]
    end
    U[Користувач] -->|HTTPS| T
```

## Маршрутизація

1. Traefik → бачить `api` і `web` з `traefik.enable=true` у мережі `proxy` → створює роутери `zapys-api` і `zapys-web`.
2. Браузер → `https://<APP_DOMAIN>/api/...` → роутер `zapys-api` (`Host && PathPrefix(/api/)`, довше правило має вищий пріоритет) → `api:8000`.
3. Браузер → будь-який інший шлях → роутер `zapys-web` (`Host`) → `web:8080`.
4. Браузер → `http://...` → entry point `web` Traefik → 301/308 на `https://`.
5. Тіло запиту до API обмежене 10 МБ (middleware `zapys-api-body-limit`, як `client_max_body_size 10m` в nginx).

HSTS, nosniff і стиснення додає Traefik на рівні entry point (`bostud/deploys`), тож labels їх не дублюють.

## Розгортання

```mermaid
sequenceDiagram
    participant O as Оператор
    participant D as deploy-manual.yml
    participant B as build-push.yml@v1
    participant R as deploy.yml@v1
    participant I as Infisical
    participant S as VPS
    O->>D: Run workflow (develop|main)
    D->>D: guard (гілка), ci
    D->>B: images api, web; tag sha; skip-if-exists
    D->>R: app zapys, remote-script deploy/remote/deploy.sh
    R->>I: OIDC → vps-infra:/deploy, zapys:prod
    R->>S: compose.yaml, deploy.sh, .env (.env.prev)
    R->>S: deploy.sh <registry> <sha>
    S->>S: томи → pull → дамп → migrate → up --wait
    R->>R: GET https://APP_DOMAIN/api/readyz = 200
    D->>D: smoke (go-api-tester) на origin з виходу R
```

## Тести

1. `deploy_test.sh` → запускає Traefik (`bostud/deploys` не потрібен: той самий образ і прапорці) у тестовій мережі → `readyz` і перевірки маршрутизації йдуть через Traefik на `zapys.test:28443` так само, як на сервері.
2. Тест ізоляції → `docker port` для `api`, `web`, `postgres`, `redis` порожній, а `postgres` і `redis` не входять у мережу `proxy`.
3. `lint.sh` → `docker compose config` → перевіряє наявність роутерів, `traefik.docker.network` і відсутність `ports`.

## Компроміси

- **Власний `deploy.sh` чи `deploy-app`.** Залишено власний, бо він протестований на вимоги zapys (дамп із перевіркою `pg_restore --list`, ротація, відкат). Перехід на `deploy-app` можливий окремою зміною.
- **Мережа `proxy` задається змінною `PROXY_NETWORK`** (типово `proxy`), щоб тести не торкалися справжньої мережі на машині розробника.
