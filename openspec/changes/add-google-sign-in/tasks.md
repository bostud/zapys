# Tasks

## 1. Спільні основи API

- [x] 1.1 Написати тести `platform/httpjson`, що падають: формат `{"error":{"code","message"}}`, `422` з `fields`, відсутність внутрішніх деталей. Реалізувати пакет. Перевірка: `go test ./internal/platform/httpjson/...` зелений
- [x] 1.2 Написати тести middleware `RequireSameOrigin`, що падають: `POST` без `Origin` → `403`, з чужим `Origin` → `403`, з власним → проходить, `GET` без `Origin` → проходить. Реалізувати. Перевірка: тести зелені
- [x] 1.3 Додати до `config` змінні з design D6 (тести на обов'язковість, `Secret` для client secret, автоматичний `Secure` за схемою `API_PUBLIC_URL`) і до `.env.example` значення для mock-провайдера. Перевірка: тести `config` і тест відповідності `.env.example` зелені

## 2. Домен і use cases identity

- [x] 2.1 Створити каркас модуля `internal/modules/identity` (domain, app, adapters, фасад) за шаблоном `health`. Перевірка: `archtest` зелений
- [x] 2.2 Написати тести use case `SignIn` з фейковими портами, що падають: новий користувач створюється, повторний вхід повертає той самий `id` з оновленим іменем, `email_verified=false` → помилка без створення користувача і сесії. Реалізувати
- [x] 2.3 Написати тести `CurrentUser` і `SignOut`, що падають: невідома або анульована сесія → `unauthenticated`, вихід видаляє сесію. Реалізувати

## 3. Адаптери identity

- [x] 3.1 Написати міграцію `00002_identity_schema.sql` і інтеграційні тести адаптера `postgres` (testcontainers), що падають: upsert за `google_sub`, унікальність `google_sub`. Реалізувати. Перевірка: `make test-api` зелений
- [x] 3.2 Написати інтеграційні тести адаптера `redis`, що падають: сесія зберігається під хешем `sid`, `GETEX` продовжує TTL, після TTL сесії немає, login-state забирається одноразово (`GETDEL`). Реалізувати
- [x] 3.3 Написати тести адаптера `oidc` проти фейкового OIDC-сервера на `httptest`, що падають: валідний токен приймається, чужий підпис, неправильні `aud`, `nonce` і прострочений `exp` відхиляються, backchannel URL працює. Реалізувати

## 4. HTTP і підключення

- [x] 4.1 Написати `httptest`-тести хендлерів, що падають: `start` → `302` з `state`, `nonce` і `code_challenge`; callback з підробленим або повторним `state` → `302 /sign-in?error=failed`; `access_denied` → `error=cancelled`; успіх → cookie з потрібними атрибутами і `302` на `returnTo`; `returnTo=https://evil.example/` → `/`; `GET /api/me` → `200` або `401`; logout → `204` і `Max-Age=0`. Реалізувати
- [x] 4.2 Написати тест `bootstrap`, що падає: без сесії захищений маршрут → `401`, а `/api/healthz`, `/api/readyz` і `/api/auth/*` доступні. Підключити `RequireUser` і `RequireSameOrigin` у `bootstrap`. Перевірка: тест зелений
- [x] 4.3 Написати тест логера, що падає: у логах callback немає `code`, `state`, токенів і cookie. Перевірка: тест зелений

## 5. Local і e2e-середовище

- [x] 5.1 Додати сервіс `oidc` (mock-oauth2-server, зафіксована версія) у `compose.yaml` з тестовим користувачем. Перевірити ручним входом через `make dev`, що обидві адреси (публічна та backchannel) працюють
- [x] 5.2 Додати сценарії go-api-tester у `e2e/http/`: `401` для `/api/me` без сесії, `403` для `POST` без `Origin`, оновити очікування для `/api/` без сесії (`401`) і `POST /api/healthz` (`403`). Перевірки `302` зі `start` і `403` для чужого `Origin` винесено в Playwright (6.4), бо go-api-tester не задає заголовки й завжди йде за перенаправленнями. Перевірка: `make test-e2e-http` зелений

## 6. Web

- [x] 6.1 Додати `react-router` і написати тести `AuthGate`, що падають (Vitest + MSW): `401` → сторінка входу, `200` → вміст маршруту, `401` під час роботи → сторінка входу зі збереженим `returnTo`. Реалізувати модуль `src/modules/auth` і спільний fetch-клієнт `src/shared/api`
- [x] 6.2 Написати тести `SignInPage`, що падають: кнопка веде на `/api/auth/google/start?returnTo=<поточний шлях>`, `?error=cancelled|email_unverified|failed` показує відповідне повідомлення. Реалізувати
- [x] 6.3 Написати тести `UserMenu`, що падають: показує ім'я та аватар, «Вийти» викликає `logout` і показує сторінку входу. Реалізувати
- [x] 6.4 Написати Playwright-сценарії: вхід через mock-провайдер із deep link `/calendar?view=week` → повернення на нього, вихід → сторінка входу; через request API крізь edge: `start` → `302` на провайдер, `POST /api/auth/logout` з чужим `Origin` → `403`. Перевірка: `make test-e2e-browser` зелений

## 7. Документація та оточення

- [x] 7.1 Описати в `docs/deployment.md` створення OAuth client у Google Cloud (redirect URI для кожного домену), нові секрети й змінні `.env` на VPS. Перевірка: перелік змінних збігається з `.env.example`
- [x] 7.2 Оновити `docs/development.md`: локальний вхід через mock-провайдер і тестовий користувач. Перевірка: інструкцію пройдено на чистому клоні через `make dev`

## Workflow follow-up

- Після злиття та розгортання заархівувати зміну через `openspec archive add-google-sign-in` до архівації наступних змін ланцюжка.
