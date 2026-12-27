# Tasks

## 1. Ідентифікатор у runtime-конфігурації

- [x] 1.1 Розширити `src/config.test.ts` тестами, що падають: `gaMeasurementId` відсутній, `null` чи `''` → `null`; `G-ABC123XYZ` → те саме значення; `UA-12345-1`, `g-abc`, `abc`, число → `ConfigError`, у повідомленні якого є `gaMeasurementId`. Наявний тест «returns typed config» оновити під нове поле. Реалізувати в `src/config.ts` поле `gaMeasurementId: string | null` і перевірку `^G-[A-Z0-9]+$`. Перевірка: тести зелені
- [x] 1.2 Написати тест, що падає (Vitest, `src/runtimeConfigScript.test.ts`, бо Vitest і ESLint охоплюють лише `src`): запускає `sh docker/40-runtime-config.sh` з виводом у тимчасовий файл і перевіряє, що без змінної в `config.js` є `gaMeasurementId: null`, з `G-ABC123XYZ` є `"G-ABC123XYZ"`, а з `UA-12345-1` код виходу ненульовий і stderr називає `WEB_GA_MEASUREMENT_ID`. Наявна поведінка `WEB_ENVIRONMENT` лишається покритою тим самим тестом. Реалізувати в скрипті перевірку формату й параметр шляху виводу (design §1). Перевірка: тест зелений, `make up` стартує web без змінної
- [x] 1.3 Додати `WEB_GA_MEASUREMENT_ID` у `.env.example` (розділ Web, необов'язкова, з поясненням, що порожнє значення вимикає аналітику), у `compose.yaml` і `deploy/compose.yaml` (`${WEB_GA_MEASUREMENT_ID:-}`). Перевірка: `docker compose config` для обох файлів показує змінну в сервісі web, `make up` без неї працює як раніше

## 2. Порт і адаптери аналітики

- [x] 2.1 Написати тести, що падають, для `modules/analytics/domain/normalizePath.ts`: `/service/people` без змін; UUID і числові сегменти → `:id` (`/service/people/<uuid>/edit` → `/service/people/:id/edit`, `/service/sales/42` → `/service/sales/:id`); query і hash відкидаються; `/`, `/sign-in`, `/service/calendar/compare` без змін. Реалізувати. Перевірка: тести зелені
- [x] 2.2 Створити `modules/analytics/application/ports.ts` (інтерфейс `Analytics`, тип `AnalyticsEvent` з семи назв, тип `ConsentChoice`) і `noopAnalytics`. Написати тест, що падає: `noopAnalytics` не створює `window.dataLayer` і не додає `<script>`. Перевірка: тест зелений, `pnpm typecheck` чистий
- [x] 2.3 Написати тести, що падають, для `infrastructure/gtagAnalytics.ts` (jsdom, без мережі):
  - перший запис у `dataLayer` — `consent default` з `analytics_storage: denied` і всіма `ad_*` у `denied`; зі збереженим `granted` — `analytics_storage: granted`;
  - далі `config` з `send_page_view: false`, `allow_google_signals: false`, `allow_ad_personalization_signals: false`;
  - у `<head>` рівно один `<script async>` з `gtag/js?id=G-…`, навіть якщо адаптер створено двічі;
  - `pageView('/service/people/:id')` → `set page_location` з origin + шлях, потім `event page_view`;
  - `event('sale_created')` → `event` без параметрів;
  - `setConsent('granted')` пише `zapys.analytics-consent` і шле `consent update granted`; `setConsent('denied')` шле `denied` і видаляє cookies `_ga`, `_ga_X` для хоста й батьківських доменів;
  - подія `error` скрипта не кидає винятку і не пише в `console.error`; недоступний `localStorage` → стан `denied` без винятку.

  Реалізувати (design §3). Перевірка: тести зелені

## 3. Підключення і перегляди сторінок

- [x] 3.1 Написати тести, що падають, для `AnalyticsProvider` / `useAnalytics`: без провайдера хук повертає `noopAnalytics`, з провайдером — переданий екземпляр. Реалізувати в `modules/analytics/ui`. Перевірка: тести зелені
- [x] 3.2 Написати тести, що падають, для `TrackPageViews` з фейковим `Analytics` у `MemoryRouter`: перше відкриття → один `pageView` з нормалізованим шляхом; перехід на інший шлях → ще один; зміна лише `?q=` чи `#` → нового немає; рендер у `StrictMode` не дублює виклик. Реалізувати. Перевірка: тести зелені
- [x] 3.3 Підключити: `main.tsx` вибирає `createGtagAnalytics(id)` або `noopAnalytics` за `config.gaMeasurementId` і передає в `App` пропсом `analytics`; `App` обгортає портал в `AnalyticsProvider` і рендерить `TrackPageViews`. Тест `App.test.tsx`: з фейковим `Analytics` відкриття `/` дає `pageView('/')`; з помилкою конфігурації аналітика не викликається. Перевірка: тести зелені, `pnpm build` проходить

## 4. Згода

- [x] 4.1 Написати тести, що падають, для `ConsentBanner`: показується, коли аналітика ввімкнена і вибору немає; не показується з `noopAnalytics` чи зі збереженим вибором; «Прийняти» → `setConsent('granted')` і банер зникає; «Відхилити» → `setConsent('denied')` і банер зникає; кнопки однакового вигляду (той самий клас), банер доступний з клавіатури і має `role="region"` з підписом. Реалізувати з текстами українською, стилі через наявні токени. Перевірка: тести зелені
- [x] 4.2 Написати тести, що падають, для посилання «Cookies» в оболонці: видно лише з увімкненою аналітикою, на публічній сторінці й у робочому просторі; натискання знову показує банер з поточним вибором. Реалізувати й додати в `App`. Перевірка: тести зелені, `pnpm lint` чистий

## 5. Ключові події

- [x] 5.1 Написати тести, що падають, для хуків створення з фейковим `Analytics` і MSW: `useCreateRecord`, `useCreateSale` → `record_created` / `sale_created` рівно раз після `2xx`, жодного після `4xx`/`5xx`; `useSavePerson`, `useSaveService`, `useSaveItem` → `person_created` / `service_created` / `storage_item_created` лише без `id`, а з `id` нічого; `useUpdateRecord`, `useCancelSale`, `useSetArchived`, `useSetActive`, `useReceive`, `useWriteOff` подій не шлють. Реалізувати через `useAnalytics()` в `onSuccess`. Перевірка: тести зелені
- [x] 5.2 Написати тест, що падає, для `CreateOrganizationForm`: успішне створення → `organization_created`, помилка → нічого. Реалізувати. Перевірка: тест зелений
- [x] 5.3 Написати тести, що падають: `SignInPage` перед переходом на вхід ставить `zapys.analytics.login-pending` у `sessionStorage`; `AuthProvider` при сесії з позначкою шле `login` один раз і прибирає позначку; при сесії без позначки й для гостя з позначкою `login` не шле. Реалізувати (design §5). Перевірка: тести зелені
- [x] 5.4 Перевірити типами, що `Analytics.event` не приймає параметрів (тест `expectTypeOf` або `// @ts-expect-error` у тесті), щоб у події не можна було передати персональні дані. Перевірка: `pnpm typecheck` чистий

## 6. Документація

- [x] 6.1 Описати в `docs/deployment.md` налаштування GA: створити властивість і веб-потік, вимкнути Enhanced Measurement повністю й Google signals, додати `WEB_GA_MEASUREMENT_ID='G-…'` у нову версію `zapys-env`, перевірити в Realtime після згоди; відкат — прибрати змінну. Додати в `nginx.conf` коментар про домени Google для майбутньої CSP. Перевірка: кроки документа відповідають `design.md` §Migration Plan

## 7. e2e

- [x] 7.1 Написати `e2e/analytics.spec.ts` (Playwright, проект `chromium`):
  - стек без ID → за весь сценарій (головна, вхід, розділ «Люди») немає запитів до `googletagmanager.com` і `google-analytics.com`, банера немає;
  - `/config.js` підмінено з `gaMeasurementId: 'G-TEST123'`, `gtag/js` підмінено заглушкою, яка пише `dataLayer` у `window.__gaHits` → банер видно, cookies `_ga*` немає; після «Відхилити» і перезавантаження банера немає; перехід на картку людини дає `page_view` з `:id`, пошук `?q=` не потрапляє в `page_location`; створення людини дає `person_created` без імені й телефону;
  - запити до `gtag/js` абортуються → створення людини проходить, повідомлень про помилку й помилок сторінки немає (та сама мутація після відповіді сервера, що й у продажу, але без підготовки складу).

  Перевірка: `make test-e2e` зелений

## 8. Інтеграційна перевірка

- [x] 8.1 Запустити повні набори вебзастосунку: `pnpm lint`, `pnpm typecheck`, `pnpm test`, `pnpm build`, потім `make test-e2e`. Перевірка: усі зелені, без пропущених тестів
- [x] 8.2 Виконати `openspec validate portal-analytics --strict` і `graphify update .`. Перевірка: валідація проходить, граф оновлено

## Workflow follow-up

- Після злиття й розгортання з ID перевірити в GA Realtime перегляди сторінок і подію після згоди.
- Заархівувати зміну після злиття в `develop`.
