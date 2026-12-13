# Design

## Context

- API зараз має лише модуль `health`. Композиція відбувається в `internal/bootstrap`, маршрути реєструються в `http.ServeMux` (див. ADR-0002, ADR-0003).
- Web звертається до API через той самий origin: Vite proxy локально, Caddy в оточеннях. Service worker не обслуговує `/api/` (`NetworkOnly`, `navigateFallbackDenylist: [/^\/api\//]`), тож навігація на `/api/auth/google/start` доходить до API.
- Логер запитів пише лише `r.URL.Path` без query, тож `code` і `state` у логи не потрапляють. Це треба зберегти.
- Вимоги див. у `specs/user-auth/spec.md`.

## Goals / Non-Goals

**Goals:**
- Модуль `identity`, від якого інші модулі отримують поточного користувача через фасад.
- Вхід, який можна повністю перевірити автоматично (unit, integration, e2e) без справжнього Google.

**Non-Goals:**
- Інші способи входу (пароль, magic link), кілька провайдерів на одного користувача.
- Ролі, права, запрошення (з'являться разом з учасниками організації).
- Видалення акаунта, керування сесіями на інших пристроях.

## Decisions

### D1. Потік входу: серверний OIDC authorization code + PKCE

```mermaid
sequenceDiagram
    participant B as Браузер (PWA)
    participant A as API identity
    participant R as Redis
    participant G as Google (OIDC)
    participant P as PostgreSQL

    B->>A: GET /api/auth/google/start?returnTo=/calendar
    A->>R: SET identity:login:<state> {verifier, nonce, returnTo} EX 600
    A-->>B: 302 → Google authorize (state, nonce, code_challenge)
    B->>G: вхід і згода
    G-->>B: 302 → /api/auth/google/callback?code&state
    B->>A: GET /api/auth/google/callback
    A->>R: GETDEL identity:login:<state>
    A->>G: обмін code + code_verifier на токени
    A->>A: перевірка ID-токена (підпис, iss, aud, exp, nonce, email_verified)
    A->>P: upsert identity.users за google_sub
    A->>R: SET identity:session:<sha256(sid)> userId EX ttl
    A-->>B: 302 → returnTo, Set-Cookie zapys_session=sid
```

1. Браузер → `start` → API генерує `state`, `nonce` і `code_verifier` та зберігає їх у Redis на 10 хвилин.
2. Google → callback → API атомарно забирає запис (`GETDEL`), тож повторний callback із тим самим `state` відхиляється.
3. API → обмін коду → перевірка ID-токена бібліотекою `go-oidc` → upsert користувача.
4. API → нова сесія → cookie → перенаправлення на `returnTo`. Значення `returnTo` перевірено ще на кроці 1: дозволено лише шлях, що починається з `/` і не з `//`.
5. Будь-яка помилка → `302 /sign-in?error=<code>` (`cancelled`, `email_unverified`, `failed`) без створення сесії.

**Альтернативи:** SPA-потік з токенами в браузері відкинуто, бо токени стали б доступні JS, а refresh довелося б робити на клієнті. Google Identity Services (кнопка One Tap) прив'язує UI до скриптів Google і ускладнює e2e.

### D2. Сесії в Redis, у cookie лише непрозорий ідентифікатор

1. `sid` = 32 випадкові байти (`crypto/rand`) у base64url, cookie `zapys_session`.
2. У Redis ключ `identity:session:<sha256(sid)>` → `userId`. Навіть дамп Redis не дає готових cookie.
3. Кожен автентифікований запит виконує `GETEX … EX ttl` (sliding expiration, один round-trip).
4. Logout → `DEL` ключа → `Set-Cookie` з `Max-Age=0`.

**Альтернатива:** stateless JWT у cookie. Відкинуто, бо такий токен неможливо анулювати під час виходу (вимога «Вихід»).

### D3. Структура модуля

```mermaid
flowchart LR
    subgraph identity
      H[adapters/http\nstart, callback, me, logout] --> UC[app\nSignIn, CurrentUser, SignOut]
      UC --> D[domain\nUser, GoogleProfile]
      UC -. port .-> UR[(UserRepository)]
      UC -. port .-> SS[(SessionStore)]
      UC -. port .-> IP[(IdentityProvider)]
      PG[adapters/postgres] --> UR
      RS[adapters/redis] --> SS
      OI[adapters/oidc] --> IP
    end
    F[identity facade\nRequireUser, UserFrom ctx] --> UC
    BS[bootstrap] --> F
```

1. Фасад `identity` експортує middleware `RequireUser` і `identity.UserFrom(ctx) (UserID, bool)`. Інші модулі не імпортують нічого, крім фасаду.
2. `bootstrap` загортає mux: публічні маршрути (health, auth) реєструються окремо, а все інше йде через `RequireUser`.
3. Схема `identity`, таблиця `users` (`id uuid`, `google_sub text unique`, `email`, `name`, `avatar_url`, `created_at`, `updated_at`, `last_sign_in_at`). Міграція `00002_identity_schema.sql` лише додає об'єкти (expand).

### D4. Перевірка origin (CSRF)

1. Middleware `platform/httpserver.RequireSameOrigin(publicURL)` перевіряє методи зі зміною стану.
2. `Origin` має точно збігатися зі схемою, хостом і портом з `API_PUBLIC_URL`. Інакше відповідь `403` з кодом `forbidden_origin`.
3. `SameSite=Lax` додатково не дає браузеру надсилати cookie в крос-сайтових `POST`.

### D5. Помилки API

1. Пакет `platform/httpjson` з функціями `WriteError(w, status, code, msg)` і `WriteValidation(w, fields)`.
2. Коди стабільні й описані в специфікаціях (`unauthenticated`, `forbidden_origin`, `validation_failed` …). Тексти повідомлень українською.

### D6. Конфігурація (ADR-0004)

| Змінна | Обов'язкова | Призначення |
|---|---|---|
| `API_PUBLIC_URL` | так | Публічна адреса порталу: redirect URI і перевірка `Origin` |
| `API_OIDC_ISSUER_URL` | так | `https://accounts.google.com`, локально адреса mock-провайдера |
| `API_OIDC_CLIENT_ID` | так | OAuth client id |
| `API_OIDC_CLIENT_SECRET` | так | `config.Secret` |
| `API_OIDC_BACKCHANNEL_URL` | ні | Внутрішня адреса провайдера для API в compose, якщо вона відрізняється від публічної |
| `API_SESSION_TTL` | ні | За замовчуванням `720h` |

Атрибут `Secure` вмикається автоматично, коли `API_PUBLIC_URL` має схему `https`.

### D7. Local і e2e без Google

```mermaid
flowchart LR
    BR[Браузер / Playwright] -->|authorize| MO[mock OIDC\nlocalhost:8081]
    API -->|token, JWKS\nчерез backchannel| MO
    BR --> WEB[web / Vite] --> API
```

1. `compose.yaml` → сервіс `oidc` (образ `ghcr.io/navikt/mock-oauth2-server`, зафіксована версія) з неінтерактивним входом і фіксованими claims тестового користувача.
2. `.env.example` → `API_OIDC_ISSUER_URL=http://localhost:8081/default`. Тому `make dev` працює без змін (вимога app-configuration «Документований перелік змінних»).
3. Інтеграційні тести Go → власний фейковий OIDC-сервер на `httptest` з ключем RSA, який генерує тест. Так перевіряються підроблені `state`, `nonce`, `email_verified=false` і прострочені токени.
4. E2E: go-api-tester перевіряє `401` без сесії і `403` для `POST` без `Origin`. Він не вміє задавати заголовки й завжди йде за редиректами, тож `302` зі `start` (з PKCE `S256`) і `403` для чужого `Origin` перевіряє Playwright через request API крізь edge. Там само Playwright проходить повний вхід через mock-провайдер, повернення на deep link і вихід.
5. Mock-провайдер видає `iss` за хостом запиту, тому браузер і API мають бачити той самий issuer. Адаптер `oidc`, якщо задано `API_OIDC_BACKCHANNEL_URL`, виконує discovery, обмін коду і JWKS через backchannel (`http://oidc:8080/default`), а `authorization_endpoint` переносить на origin публічного issuer (`localhost:8081`). Discovery лінива (перший вхід, повтор після помилки), тож API стартує й без доступного провайдера. Claims тестового користувача mock-провайдер видає за правилом `requestParam: grant_type`, бо правило за `scope` не застосовувалося.

### D8. Web

```mermaid
stateDiagram-v2
    [*] --> Checking: старт застосунку
    Checking --> SignedOut: GET /api/me → 401
    Checking --> SignedIn: GET /api/me → 200
    SignedOut --> Redirecting: «Увійти через Google»
    Redirecting --> [*]: повна навігація на /api/auth/google/start?returnTo=…
    SignedIn --> SignedOut: будь-який 401 або «Вийти»
```

1. `react-router` для маршрутів. Маршрут `/sign-in` публічний, усе інше обгорнуто `AuthGate`.
2. Модуль `src/modules/auth`: `domain` (`User`), `application` (порт `AuthApi`: `me()`, `logout()`), `infrastructure` (fetch-адаптер), `ui` (`SignInPage`, `AuthGate`, `UserMenu`).
3. Спільний fetch-клієнт у `src/shared/api` перетворює `401` на подію `unauthenticated`, а `AuthGate` перемикається на сторінку входу з поточним `returnTo`.

## Risks / Trade-offs

- [Публічна й внутрішня адреси mock-провайдера в compose різні, а issuer у токені має збігатися] → `API_OIDC_BACKCHANNEL_URL`: discovery, токени і JWKS ідуть через backchannel, а адреса авторизації для браузера переноситься на origin публічного issuer (D7.5). Перевірку issuer у токені це не послаблює. Перевірено на реальному образі mock-провайдера до решти e2e.
- [Google вимагає зареєстрований redirect URI для кожного домену] → кроки в `docs/deployment.md`, окремі OAuth clients для staging і production.
- [Redis недоступний → ніхто не може увійти] → readiness уже позначає Redis. Сесії не дублюються в PostgreSQL свідомо: простота важливіша для одного VPS.
- [Sliding TTL додає запит до Redis на кожен виклик] → один `GETEX`, прийнятно для навантаження одного VPS.

## Migration Plan

1. Міграція `00002` створює схему `identity` і лише додає об'єкти, тож попередній реліз працює з нею без змін.
2. Перед розгортанням у staging і production треба додати секрети `API_OIDC_*`, `API_PUBLIC_URL` у `.env` оточення. Без них API не стартує (fail-fast), і deploy-workflow відкотиться за readiness.
3. Відкат: повторне розгортання попереднього образу. Схема `identity` залишається й нічому не заважає.
