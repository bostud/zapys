# Tasks

## 1. ADR і правила розробки

- [x] 1.1 Переглянути ADR 0001–0004 у `docs/adr/`, змінити статус з `proposed` на `accepted`, а після перевірки статусу закомітити
- [x] 1.2 Додати до `CLAUDE.md` розділ про процес (spec-driven через OpenSpec, TDD, посилання на `docs/adr/`, правило expand/contract для міграцій). Перевірка: розділ присутній і посилання відкриваються
- [x] 1.3 Створити `docs/development.md` з циклом TDD, командами `Makefile` і гілковою моделлю `feature/*` → `dev` → `main`. Перевірка: кожна згадана команда існує в `Makefile` після групи 2

## 2. Каркас репозиторію

- [x] 2.1 Створити `apps/api` як Go-модуль зі структурою з design D1 (порожні пакети з `doc.go`). Перевірка: `go build ./...` і `go vet ./...` проходять
- [x] 2.2 Створити `apps/web` (pnpm, Vite, React, TypeScript strict) зі структурою `src/{app,modules,shared}`. Перевірка: `pnpm build` і `pnpm typecheck` проходять
- [x] 2.3 Налаштувати `golangci-lint` (`.golangci.yml` з `forbidigo` на `os.Getenv` поза `internal/config` і `depguard`) та ESLint і Prettier для web. Перевірка: `make lint` проходить на каркасі
- [x] 2.4 Створити кореневий `Makefile` з цілями `dev`, `up`, `down`, `test`, `test-api`, `test-web`, `test-e2e`, `lint`, `migrate` (поки що заглушки, які наповнюються в наступних групах). Перевірка: `make help` показує всі цілі
- [x] 2.5 Додати до `.gitignore` `.env`, `node_modules/`, `dist/`, `coverage/`, `playwright-report/`, `test-results/`. Перевірка: `git status` не показує згенерованих файлів після `pnpm build`

## 3. Конфігурація (app-configuration)

- [x] 3.1 Написати тести `internal/config`, що падають: успішне завантаження, відсутня обов'язкова змінна, нечисловий порт, кілька помилок в одному повідомленні, відсутність значення секрету в тексті помилки. Перевірка: `go test ./internal/config/...` падає з очікуваних причин
- [x] 3.2 Реалізувати `config.Load` (власний loader без залежностей, агрегація помилок, тип `Secret` з маскуванням). Перевірка: тести з 3.1 зелені
- [x] 3.3 Написати тест для `cmd/api`, що падає: при некоректній конфігурації процес виходить з кодом ≠ 0 і не відкриває порт. Реалізувати й перевірити, що тест зелений
- [x] 3.4 Створити `.env.example` з усіма змінними API і web (призначення, обов'язковість, локальні значення за замовчуванням). Перевірка: тест, що порівнює поля конфігурації з ключами `.env.example`, зелений

## 4. Платформа API

- [x] 4.1 Написати тести `platform/httpserver`, що падають: middleware request id, recover після panic повертає 500, graceful shutdown дочікується запиту, що виконується. Реалізувати й перевірити, що тести зелені
- [x] 4.2 Написати інтеграційні тести `platform/postgres` і `platform/redis` (testcontainers-go): пул підключається, `Ping` з таймаутом повертає помилку для зависаючого сервера. Реалізувати й перевірити, що `make test-api` зелений
- [x] 4.3 Налаштувати логер `slog` (JSON, рівень з конфігурації). Перевірка: тест, що в лозі немає значень `config.Secret`, зелений

## 5. Модуль health і межі модулів (service-health)

- [x] 5.1 Написати тест `archtest`, що падає: правила імпорту з design D2 (domain → лише stdlib, app без adapters, крос-модульний імпорт лише через фасад). Перевірка: тест падає на навмисно доданому порушенні в тестовій фікстурі
- [x] 5.2 Реалізувати `archtest` (аналіз імпортів через `golang.org/x/tools/go/packages`) з повідомленням, яке називає обидва модулі. Перевірка: тест зелений на чистому коді й червоний на фікстурі
- [x] 5.3 Написати тести use case readiness з фейковими портами, що падають: усі ok → ready, одна залежність недоступна → not ready з її назвою, таймаут перевірки → unavailable. Реалізувати `app` і `domain` модуля health
- [x] 5.4 Написати тести HTTP-адаптера (`httptest`), що падають: `GET /api/healthz` → 200 `{"status":"ok"}`, `GET /api/readyz` → 200 або 503 з тілом за специфікацією, без тексту внутрішніх помилок. Реалізувати адаптер
- [x] 5.5 Реалізувати адаптери перевірки PostgreSQL і Redis для порту health з інтеграційними тестами (зупинений контейнер → `unavailable` менш ніж за 2 с)
- [x] 5.6 Зібрати все в `bootstrap` і `cmd/api serve`. Перевірка: інтеграційний тест піднімає API з testcontainers і отримує 200 на `/api/readyz`

## 6. Міграції

- [x] 6.1 Написати тест, що падає: `api migrate` застосовує вбудовані міграції до порожньої бази й повторно виконується без змін. Реалізувати підкоманду `migrate` (goose + embed)
- [x] 6.2 Додати першу міграцію-шаблон, яка створює схему модуля `health` (порожню), і документ з правилом «одна міграція змінює схему одного модуля, expand/contract». Перевірка: тест з 6.1 зелений, `make migrate` працює локально

## 7. PWA-оболонка (web-pwa-shell, app-configuration)

- [x] 7.1 Написати тести `src/config.ts`, що падають: валідний `window.__APP_CONFIG__` → типізований конфіг, некоректний → помилка конфігурації. Реалізувати модуль і перевірити, що `pnpm test` зелений
- [x] 7.2 Написати тести компонента індикатора з'єднання з MSW, що падають: 200 на `/api/healthz` → «з'єднано», помилка чи мережевий збій → «немає з'єднання». Реалізувати порт `ApiClient`, fetch-адаптер та індикатор
- [x] 7.3 Написати тест банера оновлення, що падає: при `needRefresh` банер показано, натискання викликає `updateServiceWorker(true)`. Реалізувати через `vite-plugin-pwa` (`registerType: 'prompt'`)
- [x] 7.4 Налаштувати manifest (назва, іконки 192 і 512, `display: standalone`, `start_url`) і Workbox (`NetworkOnly` для `/api/`). Перевірка: тест конфігурації збірки підтверджує правило `/api/` і наявність іконок у `dist/`
- [x] 7.5 Налаштувати Vite dev proxy `/api` → локальний API. Перевірка: `make dev` дає «з'єднано» в браузері

## 8. Контейнери (container-runtime)

- [x] 8.1 Написати `apps/api/Dockerfile` (multi-stage → distroless nonroot). Перевірка: `docker run` образу без env виходить з кодом ≠ 0, а `docker inspect` показує nonroot-користувача
- [x] 8.2 Написати `apps/web/Dockerfile` (multi-stage → nginx-unprivileged) з entrypoint, що генерує `config.js` з `WEB_*`, і заголовками `no-cache` для `index.html`, `config.js`, `sw.js`. Перевірка: `curl` до контейнера з різними env повертає різний `config.js`
- [x] 8.3 Написати кореневий `compose.yaml` (postgres, redis, migrate, api, web з healthcheck і `depends_on: condition`). Перевірка: `make up` на чистому клоні дає 200 на `http://localhost:<web-port>/api/readyz`
- [x] 8.4 Перевірити збереження даних: після `make down && make up` дані тестової таблиці на іменованому томі залишаються

## 9. E2E (web-pwa-shell, container-runtime)

- [x] 9.1 Налаштувати e2e проти стека з `compose.yaml`: go-api-tester (зафіксований коміт, `e2e/http/`) для HTTP-перевірок і Playwright лише для браузерних сценаріїв PWA. Перевірка: `make test-e2e` запускає обидва набори, go-api-tester завершується з ненульовим кодом на недоступній цілі, Playwright зберігає trace при помилці
- [x] 9.2 Написати e2e-сценарії зі специфікацій. go-api-tester: liveness, readiness, 405 і 404 для `/api/`, index, SPA fallback, `config.js`, manifest, `sw.js`, іконки. Playwright: офлайн-відкриття оболонки з індикатором, запит `/api/` не обслуговується з кешу, банер оновлення після зміни версії. Перевірка: усі сценарії зелені

## 10. CI (delivery-pipeline)

> `ci.yml` реалізовано (jobs `api`, `web`, `images`, `e2e`, кеш Go/pnpm/GHA). Перевірки через тестові PR на GitHub не виконувалися на момент архівування; CI на PR перевіряється в `manual-deploy` (задача 2.3).

- [ ] 10.1 Написати `.github/workflows/ci.yml` (`pull_request` + `workflow_call`) з jobs `api` (lint, unit, integration, archtest), `web` (lint, typecheck, vitest, build), `images` (build без push) і `e2e`. Перевірка: тестовий PR із навмисно поламаним тестом червоний, після виправлення зелений
- [ ] 10.2 Перевірити блокування межами модулів: тестовий PR з крос-модульним імпортом падає на `archtest` з назвами обох модулів. Після перевірки PR закрити
- [ ] 10.3 Закешувати Go-модулі, pnpm store і Docker-шари. Перевірка: повторний запуск CI на тому самому коміті помітно швидший (час записати в PR)

## 11. Розгортання (delivery-pipeline, container-runtime)

- [x] 11.1 Написати `deploy/compose.yaml` (`name: zapys-${ENV}`, образи `ghcr.io/...:${IMAGE_TAG}`, окремі томи й мережа, ліміти пам'яті, сервіс `migrate`). Перевірка: `docker compose config` валідний для обох оточень
- [x] 11.2 Написати `deploy/edge/compose.yaml` і `Caddyfile` (два домени, `/api/*` → api, решта → web, HTTP → HTTPS). Перевірка: `caddy validate` проходить
- [x] 11.3 Написати `.github/workflows/deploy.yml` (`workflow_call`: scp compose, `IMAGE_TAG`, pull, migrate, `up -d --wait`, readyz до 60 с, `concurrency: deploy-<env>` без скасування). Перевірка: `actionlint` проходить
- [x] 11.4 Написати `.github/workflows/pipeline.yml` (push у `dev`/`main` → `ci.yml` → publish у GHCR з тегом SHA → `deploy.yml` з `staging` або `production`). Перевірка: `actionlint` проходить
- [x] 11.5 Написати `.github/workflows/rollback.yml` (`workflow_dispatch`: `environment`, `sha` → `deploy.yml` без збирання). Перевірка: `actionlint` проходить
- [x] ~~11.6 Описати в `docs/deployment.md` одноразове налаштування VPS, GitHub Environments і секретів, процедуру відкату. Перевірка: інструкцію пройдено на чистому VPS у групі 12~~ Замінено зміною `manual-deploy` (одне оточення, ручне розгортання, nginx замість Caddy).

## 12. Інфраструктура та інтеграційна перевірка

- [x] ~~12.1 Підготувати VPS за `docs/deployment.md` (Docker, deploy-користувач, `docker login ghcr.io`, `/opt/zapys/{staging,production}/.env`, edge Caddy, DNS). Перевірка: `https://<staging-domain>` віддає TLS-сертифікат Caddy~~ Замінено зміною `manual-deploy` (одне оточення, ручне розгортання, nginx замість Caddy).
- [x] ~~12.2 Створити GitHub Environments `staging` і `production` із секретами, гілку `dev` з `main`, захист `dev` і `main` (обов'язковий `ci`, без прямого push). Перевірка: прямий push у `main` відхилено~~ Замінено зміною `manual-deploy` (одне оточення, ручне розгортання, nginx замість Caddy).
- [x] ~~12.3 Злити цю зміну в `dev`. Перевірка: `pipeline.yml` розгорнув staging, `https://<staging-domain>/api/readyz` повертає 200, PWA встановлюється з телефона~~ Замінено зміною `manual-deploy` (одне оточення, ручне розгортання, nginx замість Caddy).
- [x] ~~12.4 Створити PR `dev` → `main` і злити його. Перевірка: production розгорнуто, readyz повертає 200, дані й версія staging не змінилися~~ Замінено зміною `manual-deploy` (одне оточення, ручне розгортання, nginx замість Caddy).
- [x] ~~12.5 Пробний відкат: `rollback.yml` на staging з попереднім SHA. Перевірка: staging працює на вказаній версії, readyz повертає 200~~ Замінено зміною `manual-deploy` (одне оточення, ручне розгортання, nginx замість Caddy).
- [x] ~~12.6 Пробне невдале розгортання: на staging тимчасово прибрати обов'язкову змінну з `.env` і запустити розгортання. Перевірка: workflow червоний, після повернення змінної наступний запуск зелений~~ Замінено зміною `manual-deploy` (одне оточення, ручне розгортання, nginx замість Caddy).

## Workflow follow-up

- Після злиття в `main` і проходження всіх перевірок заархівувати зміну через `openspec archive setup-project-architecture`, щоб специфікації потрапили в `openspec/specs/`.
- Після архівації перевірити `openspec list --specs`: мають бути п'ять capability.
