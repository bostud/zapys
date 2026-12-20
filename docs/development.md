# Розробка

## Вимоги

- Docker з Compose v2, а користувач має бути в групі `docker`.
- Go: версія з `apps/api/go.mod` або новіша. Старіший Go 1.21+ сам завантажить потрібний toolchain.
- Node.js 24 і pnpm через corepack: `corepack enable`. Без root, коли Node встановлено в `/usr/local`, використовуйте `corepack enable --install-directory ~/.local/bin`.

`make doctor` перевіряє все це, а також `.env` (наявність усіх змінних з `.env.example`) і зайнятість портів 5432, 6379, 8000, 8080, 8081, 5173.

## Перший запуск

1. `make doctor`
2. `make up`. Якщо `.env` немає, команда створить його з `.env.example` зі значеннями для локальної розробки. Потім вона збирає образи й піднімає PostgreSQL, Redis, міграції, API, web і edge-проксі.
3. Відкрити `http://localhost:8080`. Індикатор має показати «з'єднано».

Для швидкого циклу розробки використовуйте `make dev`: PostgreSQL і Redis працюють у Docker, API запускається через `go run` на `:8000`, а web через Vite dev server на `http://localhost:5173` з проксі `/api`. Залежності web pnpm встановлює автоматично перед першим запуском. `Ctrl+C` зупиняє API і Vite, а `make down` зупиняє контейнери.

## Вхід локально

Замість Google локально працює mock-провайдер OpenID Connect, сервіс `oidc` у `compose.yaml` на `http://localhost:8081`. Його піднімають і `make dev`, і `make up`. Форми логіну немає: натискання «Увійти через Google» одразу входить як тестовий користувач із [deploy/local/oidc.json](../deploy/local/oidc.json) («Локальний розробник», `dev@zapys.local`, підтверджений email). Щоб перевірити інший акаунт, змініть `sub`, `email` чи `name` у цьому файлі й виконайте `docker compose restart oidc`. Новий `sub` означає нового користувача.

- `make dev`: портал на `http://localhost:5173`, `API_PUBLIC_URL` з `.env` вказує саме туди.
- `make up`: портал на `http://localhost:8080` (`WEB_PORT`); `compose.yaml` сам підставляє `API_PUBLIC_URL` і внутрішню адресу провайдера (`API_OIDC_BACKCHANNEL_URL`).

Браузерні e2e (`make test-e2e-browser`) входять тим самим тестовим користувачем і видаляють його організацію, щоб пройти онбординг. Тому після них локальний стек знову попросить створити організацію.

Запити, що змінюють дані (`POST`, `PUT`, `PATCH`, `DELETE`), API приймає лише із заголовком `Origin`, рівним `API_PUBLIC_URL`. Для ручних перевірок через curl додавайте `-H "Origin: http://localhost:5173"`.

**Якщо `.env` створено до появи входу**, API не стартує з помилкою на кшталт `API_PUBLIC_URL: required`. Допишіть у `.env` блок `Sign-in` з `.env.example` або видаліть `.env`, і `make up`/`make dev` створить його знову.

## Цикл TDD

1. Взяти сценарій зі специфікації зміни (`openspec/changes/<change>/specs/`).
2. **Red.** Написати тест, що падає:
   - unit-тест для `domain` або `app` з фейковими портами;
   - інтеграційний тест для адаптера (testcontainers);
   - e2e для поведінки PWA.
3. **Green.** Написати мінімальний код, щоб тест пройшов.
4. **Refactor.** Покращити код, поки `make test` лишається зеленим.
5. Повторити для наступного сценарію. Коли всі сценарії покрито, відкрити PR у `develop`.

## Команди

| Команда | Що робить |
|---|---|
| `make help` | Список цілей |
| `make doctor` | Перевірка інструментів, `.env` і портів |
| `make dev` | PostgreSQL і Redis у Docker, API (`go run`) і web (Vite) локально |
| `make up` / `make down` | Повний стек у Docker (`compose.yaml`) |
| `make test` | Усі тести API і web |
| `make test-api` | Go: unit, інтеграційні (testcontainers), архітектурний тест |
| `make test-web` | Vitest |
| `make test-e2e` | `make up`, потім обидва e2e-набори |
| `make test-e2e-http` | HTTP e2e через go-api-tester (`e2e/http/*.yaml`) проти `E2E_APP_URL` |
| `make lint-deploy` | actionlint, shellcheck, `docker compose config` і перевірка labels Traefik для файлів розгортання |
| `make test-deploy` | Тести серверного `deploy.sh` на імітації VPS у Docker (не від root) |
| `make test-ci` | Тести CI-скриптів `deploy/ci/*.sh` (лише bash і git, секунди) |
| `make test-e2e-browser` | Браузерні сценарії PWA (Playwright): офлайн, кеш `/api/`, оновлення |
| `make lint` | golangci-lint, ESLint, Prettier, typecheck |
| `make migrate` | Застосувати міграції до локальної БД |

## Гілки

```mermaid
flowchart LR
    F[feature/*] -->|PR| DEV[develop]
    DEV -->|PR develop → main| MAIN[main]
    DEV -.->|deploy-manual вручну| VPS[VPS]
    MAIN -.->|deploy-manual вручну| VPS
```

1. Розробник створює гілку `feature/<назва>` від `develop`.
2. Відкриває PR у `develop`. CI запускає швидкі перевірки тих частин, які PR змінює (див. [Перевірки в CI](#перевірки-в-ci)). Злиття можливе лише при зеленому CI.
3. Реліз: PR `develop` → `main`.
4. Злиття нічого не розгортає. Розгортання на VPS запускається вручну workflow `deploy-manual` з `develop` або `main` ([docs/deployment.md](deployment.md#розгортання)). Оточення одне, тож розгортання з `develop` теж іде на робочий сервер.
5. Прямий push у `develop` і `main` заборонено.

## Перевірки в CI

На кожен PR workflow `ci` запускає лише швидкі перевірки й лише для змінених частин:

| Змінено | Jobs |
|---|---|
| `apps/api/**` | `api (lint, unit, integration, archtest)`, `image (api)` |
| `apps/web/**` | `web (lint, typecheck, unit, build)`, `image (web)` |
| `deploy/**`, `Makefile` | `deploy (lint, ci scripts)` |
| `.github/**` | усі |
| лише `docs/`, `openspec/`, `*.md` | жодного, крім `changes` |

Новий коміт у PR скасовує запуск для попереднього.

### Довгі перевірки

e2e (`make test-e2e`, 3–4 хв) і тест `deploy.sh` (`make test-deploy`, ~7 хв) автоматично не запускаються. Запуск: **Actions → checks-long → Run workflow**, гілка PR, потрібні набори. Посилання на зелений запуск додайте в PR, якщо зміна торкається:

- e2e-сценаріїв (`e2e/`, `apps/web/e2e/`), auth, PWA (офлайн, кеш, оновлення) або взаємодії API і web;
- `deploy/remote/`, `deploy/compose.yaml`, міграцій.

`deploy-manual` запускає їх лише з прапорцем `long_checks` ([deployment.md](deployment.md#розгортання)).

## Правила

- Межі модулів і шарів описані в [ADR-0002](adr/0002-hexagonal-architecture.md) і [ADR-0003](adr/0003-module-isolation.md). Їх перевіряє `apps/api/internal/archtest`.
- Конфігурація описана в [ADR-0004](adr/0004-env-config.md). Нова змінна оточення додається до `internal/config` і `.env.example` в одній зміні.
- Міграції пишуться за схемою expand/contract, і кожна змінює схему лише одного модуля. Деталі в [apps/api/migrations/README.md](../apps/api/migrations/README.md).

## Якщо щось не працює

| Симптом | Причина й рішення |
|---|---|
| `make` пише `Go is not working: 'go version' printed ''` | `go` на PATH нічого не виконує. Наприклад, `/snap/bin/go` всередині іншого snap (VS Code snap) може не мати доступу до виводу. Вкажіть робочий Go: `make dev GO=/usr/local/go/bin/go` або виправте PATH. |
| `port is already allocated` при `make up` / `make dev` | Порт зайнятий іншим сервісом (локальний PostgreSQL, Redis тощо). `make doctor` покаже, який саме. Зупиніть той сервіс або змініть `WEB_PORT` у `.env`. |
| `pnpm: command not found` | Виконайте `corepack enable` (див. «Вимоги»). |
| API не стартує: `API_PUBLIC_URL: required` (чи інша `API_OIDC_*`) | `.env` старіший за вхід через Google. Скопіюйте блок `Sign-in` з `.env.example` у `.env`. |
| Після «Увійти через Google» сторінка `localhost:8081` не відкривається | Не запущено mock-провайдер: `docker compose up -d --wait oidc`. |
| `readyz` повертає 503 | Перевірте `docker compose ps` і `docker compose logs api`. Скоріше за все, PostgreSQL чи Redis ще стартують або паролі в `.env` не збігаються з URL підключення. |
