# Розробка

## Вимоги

- Docker (з Compose v2)
- Go (версія з `apps/api/go.mod`)
- Node.js 24 + pnpm (`corepack enable`)

## Перший запуск

1. `cp .env.example .env`
2. `make up`: збирає образи й піднімає PostgreSQL, Redis, міграції, API та web.
3. Відкрити `http://localhost:8080`. Індикатор має показати «з'єднано».

Для швидкого циклу розробки використовуйте `make dev`: PostgreSQL і Redis працюють у Docker, API запускається через `go run`, а web через Vite dev server з проксі `/api`.

## Цикл TDD

1. Взяти сценарій зі специфікації зміни (`openspec/changes/<change>/specs/`).
2. **Red.** Написати тест, що падає:
   - unit-тест для `domain` або `app` з фейковими портами;
   - інтеграційний тест для адаптера (testcontainers);
   - e2e для поведінки PWA.
3. **Green.** Написати мінімальний код, щоб тест пройшов.
4. **Refactor.** Покращити код, поки `make test` лишається зеленим.
5. Повторити для наступного сценарію. Коли всі сценарії покрито, відкрити PR у `dev`.

## Команди

| Команда | Що робить |
|---|---|
| `make help` | Список цілей |
| `make dev` | PostgreSQL і Redis у Docker, API (`go run`) і web (Vite) локально |
| `make up` / `make down` | Повний стек у Docker (`compose.yaml`) |
| `make test` | Усі тести API і web |
| `make test-api` | Go: unit, інтеграційні (testcontainers), архітектурний тест |
| `make test-web` | Vitest |
| `make test-e2e` | `make up`, потім обидва e2e-набори |
| `make test-e2e-http` | HTTP e2e через go-api-tester (`e2e/http/*.yaml`) проти `E2E_APP_URL` |
| `make test-e2e-browser` | Браузерні сценарії PWA (Playwright): офлайн, кеш `/api/`, оновлення |
| `make lint` | golangci-lint, ESLint, Prettier, typecheck |
| `make migrate` | Застосувати міграції до локальної БД |

## Гілки

```mermaid
flowchart LR
    F[feature/*] -->|PR| DEV[dev] -->|автоматично| STG[staging]
    DEV -->|PR dev → main| MAIN[main] -->|автоматично| PROD[production]
```

1. Розробник створює гілку `feature/<назва>` від `dev`.
2. Відкриває PR у `dev`, де CI запускає всі перевірки. Злиття можливе лише при зеленому CI.
3. Після злиття в `dev` зміна автоматично розгортається на staging.
4. Реліз: PR `dev` → `main`, після злиття зміна розгортається на production.
5. Прямий push у `dev` і `main` заборонено.

## Правила

- Межі модулів і шарів описані в [ADR-0002](adr/0002-hexagonal-architecture.md) і [ADR-0003](adr/0003-module-isolation.md). Їх перевіряє `apps/api/internal/archtest`.
- Конфігурація описана в [ADR-0004](adr/0004-env-config.md). Нова змінна оточення додається до `internal/config` і `.env.example` в одній зміні.
- Міграції пишуться за схемою expand/contract, і кожна змінює схему лише одного модуля. Деталі в [apps/api/migrations/README.md](../apps/api/migrations/README.md).
