# Design

## Context

Репозиторій містить лише README, налаштування інструментів (OpenSpec, graphify) і `.gitignore`. Коду, тестів та інфраструктури ще немає. Мотивацію див. у proposal.md (розділ Why), вимоги у `specs/`. Обмеження, задані власником проєкту:

- TDD
- моноліт
- PWA на TypeScript
- Go
- PostgreSQL і Redis
- окремі застосунки web і api
- Docker
- GitHub Actions
- гілки `dev` і `main`
- VPS

## Goals / Non-Goals

**Goals:**
- Робочий «walking skeleton»: запит із PWA проходить через edge-проксі до API, API перевіряє PostgreSQL і Redis, і все це розгортається автоматично.
- Структура, у якій додати новий модуль означає скопіювати шаблон, а порушення меж автоматично ламає CI.
- Перший бізнес-модуль можна почати одразу з червоного тесту, без додаткового налаштування інфраструктури.

**Non-Goals:**
- Бізнес-функціональність, автентифікація, користувачі. Це окремі зміни.
- Моніторинг, алертинг, централізовані логи. Поки що лише структуровані логи в stdout.
- Горизонтальне масштабування, Kubernetes, кілька серверів.
- Резервне копіювання БД. Це окрема зміна до першого релізу з реальними даними.

## Decisions

### D1. Монорепо з двома застосунками і модульним монолітом в API

Див. ADR-0001. Компоненти системи:

```mermaid
flowchart LR
    U[Браузер / встановлена PWA] -->|HTTPS| C[Caddy edge-проксі]
    C -->|/api/*| A[api: Go модульний моноліт]
    C -->|/*| W[web: nginx зі статикою PWA]
    A --> P[(PostgreSQL)]
    A --> R[(Redis)]
```

Структура репозиторію:

```text
apps/
  api/                      # Go module
    cmd/api/                # main: serve | migrate
    internal/
      bootstrap/            # composition root: збирає config → platform → modules
      config/               # єдина точка читання env (ADR-0004)
      platform/             # спільна інфраструктура: httpserver, postgres, redis, logger
      modules/
        health/             # перший модуль, водночас шаблон для наступних
          health.go         # публічний фасад модуля, єдиний пакет, доступний іншим модулям
          domain/
          app/              # use cases + порти (інтерфейси)
          adapters/
            http/
            postgres/
            redis/
      archtest/             # архітектурний тест меж (ADR-0002, ADR-0003)
    migrations/             # SQL-міграції goose, вбудовані в бінарник
    Dockerfile
  web/                      # pnpm package
    src/
      app/                  # оболонка: роутинг, layout, індикатор з'єднання, update prompt
      modules/<module>/{domain,application,infrastructure,ui}/
      shared/
      config.ts             # єдина точка читання runtime-конфігурації
    public/
    Dockerfile
deploy/
  compose.yaml              # стек одного оточення (staging або production)
  edge/compose.yaml         # Caddy, спільний для оточень на хості
  edge/Caddyfile
compose.yaml                # локальне оточення
.env.example
Makefile
.github/workflows/
docs/adr/
```

Альтернатива: мікросервіси, а також два окремі репозиторії. Відхилено: для одного розробника і на старті це зайва координація та складніше розгортання.

### D2. Гексагональна структура модуля

Див. ADR-0002. Залежності спрямовані лише всередину:

```mermaid
flowchart LR
    subgraph adapters [adapters: вхідні]
      H[http handler]
    end
    subgraph app [app]
      UC[use case]
      PI([порт вхідний])
      PO([порт вихідний])
    end
    subgraph domain [domain]
      D[сутності, правила]
    end
    subgraph adaptersOut [adapters: вихідні]
      PG[postgres repo]
      RD[redis]
    end
    H --> PI --> UC --> D
    UC --> PO
    PG -. implements .-> PO
    RD -. implements .-> PO
```

Правила імпорту, які перевіряє `archtest`:

1. `domain` імпортує лише stdlib і власні пакети `domain`.
2. `app` імпортує `domain` свого модуля, але не `adapters` і не `platform`.
3. `adapters` імпортують `app` і `domain` свого модуля та `platform`.
4. Модуль A може імпортувати лише фасадний пакет модуля B (`modules/b`), але не `modules/b/...` (ADR-0003).
5. `bootstrap` єдиний збирає адаптери та передає їх у use cases.

Альтернатива: шарова архітектура (handlers/services/repositories на рівні всього застосунку). Відхилено: вона розмиває межі модулів і змушує тести use case піднімати інфраструктуру.

### D3. Ізоляція модулів і даних

Див. ADR-0003.

1. Кожен модуль працює зі своєю схемою PostgreSQL (`CREATE SCHEMA <module>`) і не читає та не пише чужі таблиці.
2. Модуль, якому потрібні дані іншого модуля, викликає його фасад (Go-інтерфейс), а не SQL.
3. Ключі Redis мають префікс `<module>:`.
4. Міграції спільні для застосунку (одна послідовність goose), але кожна міграція змінює лише схему одного модуля.

### D4. Конфігурація

Див. ADR-0004. Старт API:

```mermaid
flowchart TD
    S[старт процесу] --> L[config.Load: читає env у типізовану структуру]
    L --> V{валідація}
    V -- помилки --> E[лог: імена всіх некоректних змінних, без значень] --> X[exit 1]
    V -- ok --> B[bootstrap: platform → modules → router]
    B --> CMD{підкоманда}
    CMD -- migrate --> M[goose up] --> X0[exit 0 / 1]
    CMD -- serve --> HS[HTTP-сервер слухає порт]
    HS --> SIG[SIGTERM] --> SH[shutdown: дочекатися запитів, закрити пули] --> X0b[exit 0]
```

1. `internal/config` визначає структуру з підструктурами `HTTP`, `Postgres`, `Redis`, `Health`, `Log`. Змінні (префікс `API_`) читає власний невеликий loader без зовнішніх залежностей. `caarlos0/env` відхилено під час реалізації: його помилки називають поле Go, а не змінну оточення, і містять сире значення. Перелік змінних (`config.Variables()`) отримується з того самого `Load`, тож не може розійтися з кодом.
2. Секрети мають тип `config.Secret`, у якого `String()` і `MarshalJSON` повертають `***`, тож значення не потрапить у лог випадково.
3. Валідація збирає всі помилки в один список і лише потім повертає помилку (вимога «кілька помилок одночасно»).
4. Лише `bootstrap` отримує повний `Config`. Кожен модуль чи адаптер отримує лише свою підструктуру.
5. Будь-яке читання `os.Getenv` поза `internal/config` ловить лінтер (forbidigo).

Runtime-конфігурація web:

```mermaid
sequenceDiagram
    participant Ctr as web-контейнер (entrypoint)
    participant N as nginx
    participant B as Браузер
    Ctr->>Ctr: читає env WEB_* і генерує /config.js з window.__APP_CONFIG__
    Ctr->>N: старт nginx
    B->>N: GET /index.html
    B->>N: GET /config.js (no-cache)
    B->>B: src/config.ts валідує window.__APP_CONFIG__
    alt конфіг некоректний
        B->>B: екран помилки конфігурації
    else ok
        B->>B: рендер оболонки
    end
```

Альтернатива: `VITE_*` під час збирання. Відхилено: тоді потрібен окремий образ для кожного оточення, і staging перевіряв би не той самий артефакт, що піде в production.

### D5. Технології API

| Що | Вибір | Чому / альтернатива |
|---|---|---|
| HTTP | stdlib `net/http` + `ServeMux` з методами в патернах | Без залежності, якої вистачає для REST. Chi/Echo можна додати пізніше без зміни архітектури |
| Логи | `log/slog` JSON у stdout | stdlib. Request id через middleware |
| PostgreSQL | `pgx/v5` pool, без ORM | Явний SQL в адаптерах. Чи додавати `sqlc`, вирішимо з першим модулем, що має дані |
| Міграції | `goose`, SQL-файли вбудовані через `embed`, підкоманда `api migrate` | Один бінарник для serve і migrate. golang-migrate теж підійшов би |
| Redis | `go-redis/v9` | Стандарт де-факто |
| Тести | `go test` + `testcontainers-go` для адаптерів; go-api-tester для HTTP e2e | Реальні PostgreSQL і Redis замість моків (специфікація delivery-pipeline) |
| Лінтер | `golangci-lint` (з `forbidigo`, `depguard` як додатковий захист меж) | |

### D6. Технології web

1. React + TypeScript (strict) + Vite. Менеджер пакетів pnpm.
2. `vite-plugin-pwa` (Workbox) з `registerType: 'prompt'`: оновлення лише після підтвердження користувача.
3. Workbox precache для оболонки та правило `NetworkOnly` для `/api/` (специфікація web-pwa-shell).
4. Модулі web мають ту саму логіку, що й API: `domain` → `application` (порти, наприклад `ApiClient`) → `infrastructure` (fetch-адаптер) → `ui`.
5. Тести: Vitest + Testing Library для компонентів і хуків, MSW для імітації API на рівні мережі.
6. Локально Vite dev server проксує `/api` на API, тож запити йдуть з того самого origin, як і в production.
7. E2E проти compose-стека через edge-проксі, двома інструментами:
   - [go-api-tester](https://github.com/bostud/go-api-tester) (YAML-сценарії в `e2e/http/`, запуск через `go run` із зафіксованим комітом) для всього, що видно по HTTP: health-ендпоінти, маршрутизація `/api/`, manifest, іконки, `config.js`, SPA fallback. Він перевіряє лише статус-коди, тож тіла відповідей покривають Go- і Vitest-тести;
   - Playwright лише для сценаріїв, які потребують браузера: офлайн-оболонка, `/api/` не віддається з кешу service worker'а, контрольоване оновлення.

### D7. Цикл розробки (TDD)

```mermaid
stateDiagram-v2
    [*] --> Red: тест зі сценарію специфікації
    Red --> Green: мінімальний код, щоб тест пройшов
    Green --> Refactor: прибрати дублювання, вирівняти межі
    Refactor --> Red: наступний сценарій
    Refactor --> PR: сценарії зміни покрито
    PR --> [*]: CI зелений → merge у dev
```

1. Розробник бере сценарій зі `specs/` і пише тест, що падає: unit для domain/app, інтеграційний для адаптера, e2e для поведінки PWA.
2. Пише мінімальну реалізацію, поки тест не стане зеленим.
3. Рефакторить, і `make test` залишається зеленим.
4. Повторює для наступного сценарію. Коли всі сценарії зміни покриті, відкриває PR у `dev`.

Команди `Makefile`: `make dev`, `make up`, `make test`, `make test-api`, `make test-web`, `make test-e2e`, `make lint`, `make migrate`.

### D8. Гілки та доставка

```mermaid
flowchart LR
    F[feature/*] -->|PR: ci.yml| DEV[dev]
    DEV -->|push: pipeline.yml| STG[staging]
    DEV -->|PR dev → main: ci.yml| MAIN[main]
    MAIN -->|push: pipeline.yml| PROD[production]
    RB[rollback.yml вручну] -.-> STG
    RB -.-> PROD
```

Workflow:

1. `ci.yml` запускається на `pull_request` у `dev`/`main` і через `workflow_call`. Його jobs:
   - `api`: lint, unit, integration, archtest;
   - `web`: lint, typecheck, vitest, build;
   - `images`: збирання обох образів без push;
   - `e2e`: `docker compose up` + go-api-tester (HTTP) + Playwright (браузерні сценарії PWA).
2. `pipeline.yml` запускається на `push` у `dev`/`main`:
   1. викликає `ci.yml`;
   2. `publish` пушить образи `ghcr.io/<owner>/zapys-{api,web}:<sha>`;
   3. викликає `deploy.yml`, де оточення визначається гілкою: `dev` → `staging`, `main` → `production`.
3. `deploy.yml` (`workflow_call`) містить спільні кроки розгортання. Він має `concurrency: deploy-<env>` без скасування запущених і `environment: <env>`.
4. `rollback.yml` (`workflow_dispatch` з входами `environment` і `sha`) викликає `deploy.yml` з наявним тегом, без збирання.

Розгортання:

```mermaid
sequenceDiagram
    participant GH as GitHub Actions (deploy.yml)
    participant VPS as VPS /opt/zapys/<env>
    participant CR as GHCR
    GH->>VPS: scp deploy/compose.yaml
    GH->>VPS: ssh: echo IMAGE_TAG=<sha> > .deploy.env
    VPS->>CR: docker compose pull
    VPS->>VPS: docker compose run --rm migrate
    alt міграція впала
        VPS-->>GH: exit ≠ 0 → workflow failed, стара версія працює
    else ok
        VPS->>VPS: docker compose up -d --wait
        GH->>VPS: curl https://<domain>/api/readyz (до 60 с)
        alt 200
            VPS-->>GH: успіх
        else таймаут
            VPS-->>GH: workflow failed
        end
    end
```

1. На VPS для кожного оточення є каталог `/opt/zapys/<env>/` з `.env`, який створюють вручну за `.env.example`. CI секрети застосунку не змінює.
2. GitHub Environment: секрети `SSH_HOST`, `SSH_USER`, `SSH_PRIVATE_KEY`, `SSH_KNOWN_HOSTS` і змінна (не секрет) `APP_DOMAIN`. Після перевірки readyz `deploy.yml` запускає HTTP smoke-тести go-api-tester проти домену оточення. VPS отримує доступ до GHCR через `docker login` з read-only токеном (налаштовується одноразово).
3. `compose.yaml` оточення бере образи з тегом `${IMAGE_TAG}`, а `name: zapys-<env>` ізолює контейнери, томи й мережі.
4. Edge Caddy (`deploy/edge/`) є окремим compose-проєктом на хості. Він приєднується до зовнішніх мереж `zapys-staging` і `zapys-production` і маршрутизує домени: `/api/*` → `api`, решта → `web`.

### D9. Docker-образи

1. `api`: multi-stage, `golang` → `gcr.io/distroless/static:nonroot`. Бінарник статичний (`CGO_ENABLED=0`), міграції вбудовані.
2. `web`: multi-stage, `node` + pnpm → `nginxinc/nginx-unprivileged`. Entrypoint генерує `config.js`, а для `index.html`, `config.js` і `sw.js` діє `Cache-Control: no-cache`.
3. Локальний `compose.yaml` збирає образи з вихідного коду й підіймає `postgres`, `redis`, `migrate`, `api` і `web` з healthcheck-залежностями. Мажорні версії PostgreSQL і Redis однакові в локальному, CI і production оточеннях.

### D10. PWA: оновлення версії

```mermaid
sequenceDiagram
    participant U as Користувач
    participant App as Оболонка
    participant SW as Service worker
    App->>SW: register (registerType: prompt)
    SW-->>App: onNeedRefresh (знайдено нову версію)
    App->>U: банер «Доступна нова версія»
    U->>App: «Оновити»
    App->>SW: updateServiceWorker(true) → skipWaiting
    SW-->>App: controllerchange → reload
```

## Risks / Trade-offs

- [Rollback коду при forward-only міграціях] → Міграції пишуться за схемою expand/contract: кожна міграція сумісна з попередньою версією коду, а видалення колонок виконується окремим наступним релізом. Правило записане в tasks і в README розробника.
- [Staging і production на одному VPS ділять ресурси] → Окремі compose-проєкти, томи й мережі, плюс ліміти пам'яті в compose. Перенесення staging на окремий хост зводиться до зміни секретів GitHub Environment.
- [Модульні межі розмиваються з часом] → `archtest` у CI блокує злиття, `depguard` дублює правила на рівні лінтера.
- [e2e-тести PWA нестабільні в CI] → Playwright запускається лише на production-збірці через compose, з ретраями лише для e2e job і збереженням trace як артефакту.
- [Ручний `.env` на сервері розходиться з `.env.example`] → fail-fast конфігурації і readyz-перевірка після розгортання роблять розбіжність видимою одразу, як невдале розгортання.
- [Один спільний Caddy є єдиною точкою відмови для обох оточень] → Прийнятно для поточного масштабу. Конфігурація Caddy версіонується в репозиторії.

## Migration Plan

1. Реалізувати зміну в гілці від `main`, а потім створити з `main` гілку `dev`.
2. Одноразово підготувати VPS:
   1. Docker;
   2. користувач для деплою з SSH-ключем;
   3. `docker login ghcr.io`;
   4. каталоги `/opt/zapys/{staging,production}` з `.env`;
   5. edge Caddy;
   6. DNS-записи доменів.
3. Створити GitHub Environments `staging` і `production` із секретами та увімкнути захист гілок `dev` і `main`: обов'язкові перевірки `ci`, заборона прямого push.
4. Злиття в `dev` має дати перше розгортання на staging і перевірити readyz. Потім PR `dev` → `main` дає перше production-розгортання.
5. Відкат: `rollback.yml` з SHA попереднього успішного розгортання.

## Open Questions

- Доменні імена для staging і production. Вони потрібні лише як значення секретів і Caddyfile, на структуру не впливають.
- Чи додавати `sqlc` для типізованих запитів. Вирішимо разом із першим модулем, що зберігає дані.
- Чи потрібне ручне підтвердження (required reviewers) для GitHub Environment `production`. Це налаштування GitHub, код воно не змінює.
