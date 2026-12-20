# Tasks

## 1. Палітра й токени

- [x] 1.1 Розширити тести, що падають:
  - `palette.test.ts`: кожна пара контрасту перевіряється і для `theme`, і для `darkTheme`; `text` на кожній заливці `darkEventColors` ≥ 4.5:1; темних кольорів записів стільки ж, скільки світлих, і всі різні;
  - `tokens.test.ts`: блок `:root[data-theme='dark']` у `tokens.css` містить кожну змінну з `cssVariables(darkTheme, darkEventColors)` разом із `--color-bg-from` і `--color-bg-to`; тест «has no dark colour scheme» замінити на «light values in :root, dark values only under data-theme», а `prefers-color-scheme` у стилях і далі заборонений (схему перетворює JS, design D1).

  Додати в `shared/ui/palette.ts` `darkTheme` і `darkEventColors` з початковими значеннями design D5, підібрати їх до зеленого контрасту, зробити `cssVariables` параметризованою. Перевірка: тести зелені
- [x] 1.2 Додати в `tokens.css` блок `:root[data-theme='dark']` зі значеннями темної палітри, `color-scheme` для обох тем і похідні токени `--page-bg` та `--card-bg` (design D5). У `base.css` і `components.css` перевести `body`, `.card`, плитки й `.calendar-view` на `--page-bg` і `--card-bg`. У `HomePage.tsx` замінити hex-відтінки плиток на `var(--event-i-*)` і змінні скасованого. Перевірка: тести зелені, `pnpm lint` чистий

## 2. Збереження й визначення теми

- [x] 2.1 Написати unit-тести `shared/theme/theme.ts`, що падають:
  - `readChoice`: `light`, `dark` → те саме; немає значення, `purple`, виняток `getItem` → `system`;
  - `writeChoice`: `dark` → `setItem('zapys.theme', 'dark')`, `system` → `removeItem`, виняток `setItem` не прокидається;
  - `resolveTheme`: `light`/`dark` ігнорують схему, `system` іде за `prefersDark`;
  - `applyTheme`: ставить `data-theme` на `<html>` і `content` у `meta[name=theme-color]` (`theme.primary` для світлої, `darkTheme.bgFrom` для темної).

  Реалізувати. Перевірка: тести зелені
- [x] 2.2 Додати хелпер фейкового `matchMedia` у `src/test` (jsdom його не має), зі зміною схеми під час тесту. Написати тести `ThemeProvider`/`useTheme`, що падають:
  - без збереженого вибору й з темною схемою → `choice=system`, `resolved=dark`, `data-theme=dark`;
  - зміна схеми пристрою в режимі `system` → `data-theme` змінюється без перемонтування; у режимі `light` не змінюється;
  - `setChoice('dark')` → `localStorage` і `data-theme`; `setChoice('system')` прибирає ключ.

  Реалізувати і підключити `ThemeProvider` в `App.tsx` поза `AuthProvider` (design D3). Перевірка: тести зелені
- [x] 2.3 Написати тест, що падає: скрипт у `<head>` з `index.html`, виконаний у jsdom для кожної комбінації (немає / `light` / `dark` / `purple` / недоступне сховище) × (світла / темна схема), ставить той самий `data-theme` і `theme-color`, що `resolveTheme` + `applyTheme`; скрипт стоїть до будь-якого `<link rel="stylesheet">` і `<script type="module">`. Реалізувати inline-скрипт (design D2). Перевірка: тест зелений, `pnpm build` проходить

## 3. Меню теми

- [x] 3.1 Написати тести `ThemeMenu`, що падають, за вимогою «Вибір теми»:
  - кнопка «Тема» з `aria-haspopup="menu"` і `aria-expanded`; відкрите меню має пункти «Світла», «Темна», «Як у системі», позначено «Як у системі», фокус на ньому;
  - вибір «Темна» → `data-theme=dark`, меню закрите, фокус на кнопці, при повторному відкритті позначено «Темна»;
  - стрілки переходять між пунктами, Enter вибирає;
  - Escape і натискання поза меню закривають без зміни теми й повертають фокус;
  - кнопка є в шапці без сесії (сторінка входу, `App.test.tsx`) і з сесією.

  Реалізувати `app/ThemeMenu.tsx` з іконками і стилями в `app.css`, підключити в шапку перед `UserMenu` (design D4). Перевірка: тести зелені, `pnpm lint` і `pnpm typecheck` чисті

## 4. E2E

- [ ] 4.1 Додати `apps/web/e2e/theme.spec.ts`:
  - з `emulateMedia({ colorScheme: 'dark' })` без збереженого вибору сторінка входу темна, у меню позначено «Як у системі»; перемикання емуляції на світлу змінює тему без перезавантаження;
  - вибір «Темна» на світлому пристрої → після перезавантаження `data-theme=dark` і темний фон `body` уже в першому кадрі (перевірка до гідратації через `page.addInitScript`/`waitUntil: 'commit'`), `theme-color` темний;
  - вибір «Темна» лишається після входу й виходу;
  - у темній темі немає горизонтальної прокрутки на 390 px, а кнопка «Тема» має 44×44 px.

  Перевірка: `make test-e2e-browser` зелений

## 5. Інтеграційна перевірка

- [ ] 5.1 Прогнати `make test`, `make lint` і `make test-e2e`. Вручну (`make dev`) на 390 px і 1280 px пройти в темній темі головну (блоки «Сьогодні», «Підсумок», плитки), календар (день, тиждень, місяць, редактор запису, порівняння), людей, послуги, склад, продажі, налаштування й сторінку входу; виправити кольори, які не взялися з токенів. Виконати `graphify update .`

## Workflow follow-up

- Заархівувати `redesign-ui` раніше за цю зміну: вона створює специфікацію `design-system`, яку змінює ця зміна (`openspec validate` попереджає, що інакше архівування відмовить).
- Після рев'ю заархівувати цю зміну (`openspec archive dark-theme`).
