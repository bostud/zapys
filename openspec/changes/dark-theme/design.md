# Design

## Context

- Мотивація в proposal.md, поведінка в `specs/theme-preference` і `specs/design-system`.
- Кольори мають єдине джерело `shared/ui/palette.ts` (`theme`, `eventColors`). `tokens.css` дзеркалить їх як CSS-змінні в `:root`, а `tokens.test.ts` перевіряє збіг і зараз забороняє `prefers-color-scheme` у стилях. `palette.test.ts` перевіряє контраст пар кольорів.
- Майже весь UI бере кольори з `var(--color-*)` і `var(--event-*)`, разом із темою FullCalendar у `app.css` (`--fc-*`). Винятки: плитки головної отримують відтінки hex-рядками з `eventColors` через inline `--tile-tint`, а плитка «Налаштування» має кодований `#e8ebef`. Ще кілька тіней і підкладка модального вікна з `rgb(16 24 40 / …)`, що лишаються доречними й на темному.
- `index.html` має `<meta name="theme-color" content="#0e5a52">`, маніфест PWA бере `background_color` і `theme_color` зі світлої палітри (`pwa.config.ts`).
- Шапка (`App.tsx`) однакова для всіх маршрутів, разом зі сторінкою входу, і містить `UserMenu`.
- CSP у `docker/nginx.conf` немає, тож inline-скрипт у `index.html` дозволений.

## Goals / Non-Goals

**Goals:**
- Одне джерело кольорів для обох тем, з тими самими перевірками збігу й контрасту.
- Жодного спалаху світлої теми при відкритті в темній.
- Тема не залежить від сесії, сервера й мережі.

**Non-Goals:**
- Темний маніфест PWA: `background_color` заставки не має медіаумов.
- Плавна анімація переходу між темами.
- Перегляд кожного розділу заради точкових кольорів: усе, що вже на токенах, переходить на темну тему саме.

## Decisions

### D1. Активна тема — атрибут `data-theme` на `<html>`

```mermaid
flowchart LR
    LS[("localStorage<br/>zapys.theme")] --> C{choice}
    C -- light / dark --> R[resolved]
    C -- немає / невідоме --> SYS["system:<br/>matchMedia('(prefers-color-scheme: dark)')"]
    SYS --> R
    R --> A["&lt;html data-theme=light|dark&gt;"]
    R --> M["&lt;meta name=theme-color&gt;"]
    A --> CSS[":root[data-theme='dark'] { --color-*: … }"]
```

- Вибір (`choice`): `light`, `dark` або `system`. Активна тема (`resolved`): лише `light` або `dark`.
- CSS знає тільки `:root[data-theme='dark']`. Схему пристрою перетворює на атрибут JS, тож темні значення не дублюються в окремому блоці `@media (prefers-color-scheme: dark)`.
- Альтернатива: `:root` + `@media (prefers-color-scheme: dark) { :root:not([data-theme='light']) }` + `[data-theme='dark']`. Вона працює без JS, але потребує двох копій темних змінних і складнішого тесту збігу. Застосунок усе одно не працює без JS.

### D2. Скрипт у `<head>` до стилів

Inline-скрипт у `index.html` перед будь-якими `<link rel="stylesheet">`:

1. Читає `localStorage.getItem('zapys.theme')` у `try/catch`.
2. Значення не `light` і не `dark` → `matchMedia('(prefers-color-scheme: dark)').matches`.
3. Ставить `document.documentElement.dataset.theme` і `content` у `<meta name="theme-color">`.

- Скрипт синхронний і крихітний, тому перший кадр уже має правильні змінні.
- Логіка визначення теми дублюється в TypeScript (`shared/theme/theme.ts`). Тест рендерить `index.html` у jsdom, виконує скрипт для кожного варіанта сховища й схеми і порівнює результат із `resolveTheme()`, тож копії не розійдуться.
- Альтернатива: окремий `public/theme.js` через `<script src>`. Це зайвий запит на критичному шляху, і його довелося б виключити з кешування nginx та прекешувати окремо. Inline-скрипт простіший.

### D3. `shared/theme`

- `theme.ts` — чисті функції без React:
  - `THEME_KEY = 'zapys.theme'`, тип `ThemeChoice = 'light' | 'dark' | 'system'`, `ResolvedTheme = 'light' | 'dark'`;
  - `readChoice(storage)`: невідоме значення чи виняток → `'system'`;
  - `writeChoice(storage, choice)`: `system` → `removeItem`, інакше `setItem`; виняток ковтається;
  - `resolveTheme(choice, prefersDark)`;
  - `applyTheme(resolved, doc)`: ставить `data-theme` і `theme-color` з палітри (`theme.primary` для світлої, як зараз; `darkTheme.bgFrom` для темної).
- `ThemeProvider` + `useTheme()`:
  - стан `choice` (початково `readChoice(localStorage)`) і `prefersDark` з `matchMedia`;
  - підписка на `change` у `matchMedia`, поки компонент змонтований;
  - `setChoice(c)` → `writeChoice` + стан; `useEffect` викликає `applyTheme` при зміні `resolved`.
- `ThemeProvider` огортає все в `App.tsx`, поза `AuthProvider`, бо тема не залежить від сесії.
- Тема — це налаштування інтерфейсу браузера, а не конфігурація оточення, тому ADR-0004 тут не діє. Модулем у сенсі ADR-0003 вона теж не є: не має даних на сервері, тому живе в `shared`.

### D4. Меню теми в шапці

- `app/ThemeMenu.tsx` стоїть у `App.tsx` перед `<UserMenu />`, тож видно на всіх маршрутах.
- Кнопка: `aria-label="Тема"`, `aria-haspopup="menu"`, `aria-expanded`, іконка активної теми (сонце, місяць; для «Як у системі» — півколо), область натискання 44×44 px.
- Меню: `role="menu"` з трьома `role="menuitemradio"` і `aria-checked`. Стрілки вгору й вниз переходять між пунктами, Enter чи пробіл вибирає, Escape і натискання поза меню закривають і повертають фокус на кнопку (той самий підхід, що у `Fab`). Відкриття ставить фокус на вибраний пункт.
- Пункти: «Світла», «Темна», «Як у системі».

### D5. Темна палітра

У `palette.ts` поруч із `theme` і `eventColors` з'являються `darkTheme` (ті самі ключі плюс `bgFrom`, `bgTo`) і `darkEventColors`. `cssVariables(palette)` генерує змінні для обох, а `tokens.test.ts` перевіряє, що блок `:root[data-theme='dark']` у `tokens.css` містить кожну.

Початкові значення. Остаточні підбираються, поки `palette.test.ts` не стане зеленим для обох тем:

| Роль | Світла | Темна |
|---|---|---|
| `bgFrom` → `bgTo` (градієнт фону) | — | `#0B1F1C` → `#1A1030` |
| `bg` (суцільний фон, підкладки FullCalendar) | `#F3F4F6` | `#141827` |
| `surface` | `#FFFFFF` | `#1E1830` |
| `border` | `#E3E6EA` | `#342C4A` |
| `text` / `muted` | `#1F2933` / `#5F6B7A` | `#ECEAF4` / `#A9A3BF` |
| `primary` / `onPrimary` | `#0E5A52` / `#FFFFFF` | `#3DBEA2` / `#0B1F1C` |
| `primarySoft` | `#E2F1EE` | `#173B36` |
| `accent` / `onAccent` | `#F5A524` / `#1F2933` | без змін |
| `danger` / `onDanger` | `#B42318` / `#FFFFFF` | `#F97066` / `#2A0E0B` |
| `success` | `#166534` | `#4ADE80` |
| `cancelledBg` / `cancelledText` | `#E5E7EB` / `#4B5563` | `#2C2840` / `#B7B1C9` |

- Кольори записів у темній темі: темна заливка того самого відтінку й яскрава смуга, наприклад зелений `#123A2E` / `#3FBF8A`, фіолетовий `#2A2150` / `#9D85F2`. Текст запису `text` має контраст ≥ 4.5:1 з кожною заливкою.
- Нові токени без пари у `palette.ts`, бо це похідні, а не кольори:
  - `--page-bg`: `var(--color-bg)` у світлій, `linear-gradient(135deg, var(--color-bg-from), var(--color-bg-to))` у темній. `body` бере `background: var(--page-bg) fixed`.
  - `--card-bg`: `var(--color-surface)` у світлій, `color-mix(in srgb, var(--color-surface) 88%, transparent)` у темній. `.card`, `.calendar-view` і плитки беруть його. Поля, меню й поповери лишаються на суцільному `--color-surface`, бо поверх тексту прозорість шкодить читанню.
  - Контраст на напівпрозорій картці перевіряється по `surface`: градієнт темніший за `surface`, тож суміш лише темніша, а контраст світлого тексту — вищий.
- `color-scheme: light` / `dark` на `:root` за темою, щоб нативні поля дати й часу, смуги прокрутки і `<select>` мали темний вигляд.
- Плитки головної: `tint(i)` повертає `var(--event-i-bg)` і `var(--event-i-edge)` замість hex, а плитка «Налаштування» — `var(--color-cancelled-bg)` і `var(--color-cancelled-text)`.

### D6. Тестування

- Unit: `theme.ts` (читання, запис, недоступне сховище, невідоме значення, визначення активної теми, `applyTheme`).
- Компонент: `ThemeMenu` з `ThemeProvider`, з фейковим `matchMedia` (jsdom його не має; хелпер у `src/test`).
- Збіг скрипту з `index.html` і `resolveTheme` (D2).
- Палітра: збіг `tokens.css` для обох тем і контраст пар для обох тем.
- Playwright: `page.emulateMedia({ colorScheme: 'dark' })` для режиму «Як у системі», `localStorage` після перезавантаження, колір фону `body` і `theme-color` до гідратації.

## Risks / Trade-offs

- [Inline-скрипт і майбутній CSP] → якщо з'явиться CSP, скрипту знадобиться хеш у `script-src`. Ризик записано тут, бо CSP зараз немає.
- [Дубль логіки скрипту й `theme.ts`] → тест збігу з D2.
- [Сторонні кольори FullCalendar, не перекриті змінними `--fc-*`] → ручна перевірка всіх трьох виглядів календаря в темній темі в 6.1, точкові правила в `app.css` за потреби.
- [Напівпрозорі картки на старих браузерах без `color-mix`] → `--card-bg` має запасне значення `var(--color-surface)` (оголошення до `color-mix`), тож картка лише стане непрозорою.
- [Заставка встановленої PWA світла при темній темі] → свідомо поза межами: маніфест статичний; заставка видна частку секунди.

## Migration Plan

- Сервер, база й деплой не змінюються. Відкат — це відкат вебобразу; збережене значення в `localStorage` старий образ просто ігнорує.
- Порядок архівування: спершу `redesign-ui` (створює `design-system`), потім ця зміна.
