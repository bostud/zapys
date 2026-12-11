# Розробка

## Вимоги

- Docker з Compose v2, а користувач має бути в групі `docker`.
- Go: версія з `apps/api/go.mod` або новіша. Старіший Go 1.21+ сам завантажить потрібний toolchain.
- Node.js 24 і pnpm через corepack: `corepack enable`. Без root, коли Node встановлено в `/usr/local`, використовуйте `corepack enable --install-directory ~/.local/bin`.

`make doctor` перевіряє все це, а також `.env` і зайнятість портів 5432, 6379, 8000, 8080, 5173.

## Перший запуск

1. `make doctor`
2. `make up`. Якщо `.env` немає, команда створить його з `.env.example` зі значеннями для локальної розробки. Потім вона збирає образи й піднімає PostgreSQL, Redis, міграції, API, web і edge-проксі.
3. Відкрити `http://localhost:8080`. Індикатор має показати «з'єднано».

Для швидкого циклу розробки використовуйте `make dev`: PostgreSQL і Redis працюють у Docker, API запускається через `go run` на `:8000`, а web через Vite dev server на `http://localhost:5173` з проксі `/api`. Залежності web pnpm встановлює автоматично перед першим запуском. `Ctrl+C` зупиняє API і Vite, а `make down` зупиняє контейнери.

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
| `make doctor` | Перевірка інструментів, `.env` і портів |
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

## Якщо щось не працює

| Симптом | Причина й рішення |
|---|---|
| `make` пише `Go is not working: 'go version' printed ''` | `go` на PATH нічого не виконує. Наприклад, `/snap/bin/go` всередині іншого snap (VS Code snap) може не мати доступу до виводу. Вкажіть робочий Go: `make dev GO=/usr/local/go/bin/go` або виправте PATH. |
| `port is already allocated` при `make up` / `make dev` | Порт зайнятий іншим сервісом (локальний PostgreSQL, Redis тощо). `make doctor` покаже, який саме. Зупиніть той сервіс або змініть `WEB_PORT` у `.env`. |
| `pnpm: command not found` | Виконайте `corepack enable` (див. «Вимоги»). |
| `readyz` повертає 503 | Перевірте `docker compose ps` і `docker compose logs api`. Скоріше за все, PostgreSQL чи Redis ще стартують або паролі в `.env` не збігаються з URL підключення. |
