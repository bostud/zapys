# Design

## Context

- Вебзастосунок отримує налаштування з `/config.js`, який при старті контейнера генерує `docker/40-runtime-config.sh` зі змінних `WEB_*`. Читає його лише `src/config.ts` (ADR-0004). Зараз там тільки `environment`.
- Залежності передаються з `main.tsx` у `App` як порти (`authApi`, `healthApi`, `organizationApi`). Модулі мають шари `domain` / `application` / `infrastructure` / `ui`.
- Мутації створення живуть у `modules/*/ui/queries.ts` (TanStack Query), створення організації в `CreateOrganizationForm`, вхід — це повна навігація на `/api/auth/google/start` з `SignInPage`.
- Шляхи з ідентифікаторами: `/service/<section>/:id`, `:id/edit`, `:id/receipt`, `:id/write-off`. Пошук і фільтри йдуть у параметрах запиту (`?q=`).
- e2e (Playwright) працює проти compose-стеку, тож `/config.js` і запити до Google можна підмінити через `page.route`.
- CSP у `nginx.conf` зараз немає. Service worker кешує лише власну оболонку.

Вимоги описано в `specs/usage-analytics/spec.md`.

## Goals / Non-Goals

**Goals:**
- Один порт `Analytics`, за яким сховано Google. Тести й оточення без ID працюють з no-op реалізацією.
- Жодних персональних даних і параметрів запиту в Google, навіть через автоматичні механізми gtag.
- Згода керується з одного місця, а її стан переживає перезавантаження.

**Non-Goals:**
- Серверна аналітика (Measurement Protocol з API), Google Tag Manager, реклама й ремаркетинг.
- Дашборди й звіти в GA. Їх налаштовують в інтерфейсі Google.
- Синхронізація вибору згоди між уже відкритими вкладками (нові вкладки читають його при старті).
- Аналітика для інших провайдерів. Порт це дозволяє, але реалізація лише одна.

## Decisions

### 1. Ідентифікатор проходить через runtime-конфігурацію

```mermaid
flowchart LR
  env["WEB_GA_MEASUREMENT_ID<br/>(zapys-env / .env)"] --> sh["40-runtime-config.sh<br/>перевірка ^G-[A-Z0-9]+$"]
  sh -- некоректний --> fail["exit 1<br/>контейнер не стартує"]
  sh -- порожній --> cfgnull["config.js<br/>gaMeasurementId: null"]
  sh -- валідний --> cfgid["config.js<br/>gaMeasurementId: 'G-…'"]
  cfgnull --> parse["parseConfig()"]
  cfgid --> parse
  parse -- некоректний --> err["екран «Помилка конфігурації»"]
  parse -- ok --> main["main.tsx вибирає адаптер"]
```

1. Оператор → задає `WEB_GA_MEASUREMENT_ID` у `zapys-env` → значення потрапляє в `.env` на сервері.
2. `deploy/compose.yaml` → передає `WEB_GA_MEASUREMENT_ID: ${WEB_GA_MEASUREMENT_ID:-}` у контейнер web.
3. `40-runtime-config.sh` → перевіряє формат → пише `gaMeasurementId` у `config.js` або зупиняє старт.
4. `parseConfig` → повторно перевіряє формат → повертає `AppConfig.gaMeasurementId: string | null`.

Шлях виводу `config.js` у скрипті параметризується змінною (типово `/usr/share/nginx/html/config.js`), щоб скрипт можна було протестувати без контейнера.

Альтернатива: змінна Vite під час збирання. Відхилено, бо порушує ADR-0004 (один образ на всі оточення).

### 2. Порт `Analytics` і два адаптери

```mermaid
flowchart TB
  main["main.tsx"] -->|"config.gaMeasurementId ?"| gtag["createGtagAnalytics(id)<br/>infrastructure"]
  main -->|null| noop["noopAnalytics<br/>application"]
  gtag --> port["Analytics<br/>pageView · event · setConsent · consent"]
  noop --> port
  port --> ctx["AnalyticsProvider (React context)"]
  ctx --> track["TrackPageViews"]
  ctx --> banner["ConsentBanner / ConsentLink"]
  ctx --> hooks["useCreate*() onSuccess"]
```

- `modules/analytics/application/ports.ts`: інтерфейс `Analytics` і тип `AnalyticsEvent` як об'єднання з семи назв подій. Подія без параметрів, тож передати туди дані неможливо за типом.
- `modules/analytics/infrastructure/gtagAnalytics.ts`: єдине місце, що знає про `window.gtag`, `dataLayer` і cookies `_ga`.
- `AnalyticsProvider` / `useAnalytics()`: контекст, бо події виникають глибоко в хуках мутацій. Значення контексту за замовчуванням — `noopAnalytics`, тому наявні тести компонентів не змінюються.
- Модуль `analytics` не імпортує інші модулі. Інші модулі імпортують лише `useAnalytics` з його `ui`.

Альтернатива: передавати `analytics` пропсами, як `authApi`. Відхилено, бо події потрібні в п'яти модулях на глибині кількох компонентів.

### 3. Завантаження тегу і згода

```mermaid
sequenceDiagram
  participant M as main.tsx
  participant G as gtagAnalytics
  participant S as localStorage
  participant T as gtag.js (Google)
  M->>G: createGtagAnalytics(id)
  G->>S: read zapys.analytics-consent
  G->>G: gtag('consent','default', storage = denied | granted зі збереженого)
  G->>G: gtag('config', id, send_page_view:false, signals off)
  G->>T: <script async src=gtag/js?id=…>
  Note over T: якщо заблоковано, виклики лишаються в dataLayer
  M->>M: render App (банер, якщо вибору немає)
  M-->>G: setConsent('granted') після «Прийняти»
  G->>S: write granted
  G->>T: gtag('consent','update', analytics_storage: granted)
```

1. Адаптер → створює `dataLayer` і `gtag` → ставить `consent default` до будь-якого іншого виклику.
2. Адаптер → викликає `config` з `send_page_view: false`, `allow_google_signals: false`, `allow_ad_personalization_signals: false` → додає скрипт `async`.
3. `ad_storage`, `ad_user_data` і `ad_personalization` завжди `denied`. Змінюється лише `analytics_storage`.
4. Користувач → «Прийняти» / «Відхилити» → `setConsent` пише вибір у `localStorage` (`zapys.analytics-consent`) і надсилає `consent update`.
5. Відкликання → `consent update denied` → видалення cookies `_ga` і `_ga_*` для поточного хоста та його батьківських доменів (GA ставить cookie на домен верхнього рівня).

Режим Consent Mode — «advanced»: тег завантажується одразу, а до згоди Google отримує лише пінги без cookies. Альтернатива — «basic» (не завантажувати тег до згоди). Відхилено, бо тоді немає навіть знеособлених даних про тих, хто не відповів на банер. Обидва варіанти задовольняють специфікацію, бо вона забороняє cookies, а не запити.

Повторно відкрити вибір можна з посилання «Cookies» унизу оболонки, на кожній сторінці. Посилання видно лише коли аналітика ввімкнена.

### 4. Перегляди сторінок

```mermaid
stateDiagram-v2
  [*] --> Перший: відкриття порталу
  Перший --> Надіслано: normalize(pathname)
  Надіслано --> Надіслано: змінився pathname → set page_location + page_view
  Надіслано --> Надіслано: змінились лише ?query / #hash → нічого
```

1. `TrackPageViews` (усередині `BrowserRouter`) → слухає `useLocation().pathname` → викликає `analytics.pageView(pathname)`.
2. `normalizePath` → замінює сегменти-UUID і числові сегменти на `:id`, відкидає query і hash.
3. Адаптер → `gtag('set', { page_location: origin + path })` → `gtag('event','page_view')`. Через `set` нормалізований `page_location` мають і всі наступні події, а не лише перегляд.

GA4 за замовчуванням бере `page_location` з `document.location.href`, тобто разом із `?q=Олена`, і має Enhanced Measurement (перегляди за історією браузера, пошук на сайті за параметром `q`, кліки, форми). Тому:
- `page_location` завжди задається явно (крок 3);
- у потоці даних GA Enhanced Measurement вимикається повністю. Цей крок описано в `docs/deployment.md`, бо з коду його вимкнути не можна.

Альтернатива: лише Enhanced Measurement без власного компонента. Відхилено, бо у Google йдуть сирі URL з ID і пошуком.

### 5. Ключові події

| Подія | Де | Умова |
|---|---|---|
| `login` | `AuthProvider` | сесія з'явилась і в `sessionStorage` є позначка, яку `SignInPage` поставив перед переходом на вхід |
| `organization_created` | `CreateOrganizationForm` | `api.create` успішний |
| `record_created` | `calendar/ui/queries.ts` `useCreateRecord` | `onSuccess` |
| `sale_created` | `sales/ui/queries.ts` `useCreateSale` | `onSuccess` |
| `person_created` | `people/ui/queries.ts` `useSavePerson` | `onSuccess` і `id` не задано |
| `service_created` | `services/ui/queries.ts` `useSaveService` | `onSuccess` і `id` не задано |
| `storage_item_created` | `storage/ui/queries.ts` `useSaveItem` | `onSuccess` і `id` не задано |

Вхід — це повна навігація на інший origin, тож стан React губиться. Позначка `zapys.analytics.login-pending` у `sessionStorage` переживає редирект, а при перезавантаженні з наявною сесією її немає, тому подія не повторюється.

### 6. Стійкість

- Усі виклики `gtag` проходять через `dataLayer.push` і не кидають винятків. Помилку завантаження скрипта ловить `onerror`, і вона нікуди не виводиться.
- Скрипт Google cross-origin, тож workbox його не кешує, і офлайн-оболонка не змінюється.

## Risks / Trade-offs

- [Enhanced Measurement увімкнений у потоці GA (типово так)] → у Google потрапляють події пошуку з текстом запиту → крок налаштування в `docs/deployment.md` і e2e, який перевіряє, що запити `collect` не містять `q=` і ID.
- [GA ставить cookie на батьківський домен, недоступний з поточного хоста] → видалення пробує всі домени від хоста до домену другого рівня.
- [Блокувальники реклами] → дані неповні. Прийнятно для продуктової аналітики.
- [Згода в advanced-режимі все одно надсилає пінги без cookies] → якщо юридично потрібен basic-режим, змінюється лише адаптер (не завантажувати скрипт до `granted`), без зміни специфікації.
- [Поява CSP у майбутньому] → потрібно дозволити `script-src https://www.googletagmanager.com` і `connect-src https://*.google-analytics.com https://*.analytics.google.com`. Записано в коментарі `nginx.conf`.

## Migration Plan

1. Злити зміну. Без `WEB_GA_MEASUREMENT_ID` поведінка production не змінюється.
2. Створити властивість GA4 і веб-потік для production-домену, вимкнути Enhanced Measurement і Google signals.
3. Додати нову версію секрету `zapys-env` з `WEB_GA_MEASUREMENT_ID='G-…'`, запустити розгортання.
4. Перевірити в GA Realtime перегляд сторінки після згоди.

Відкат: прибрати змінну з `zapys-env` і перерозгорнути або відкотити образ. Старий образ змінну ігнорує, міграцій немає.
