# Design

## Context

- Після `add-organization` фасад `organization.ForUser(ctx, userID)` повертає організацію з `ID`, `Currency` і `Location`.
- Web має `AuthGate` → `OrganizationGate`, але сторінок розділів ще немає.
- Service worker не кешує `/api/` (`NetworkOnly`), тож офлайн-стан розділу означає саме відсутність даних, а не застарілий кеш.
- Вимоги див. у `specs/workspace`, `specs/organization-data-access`, `specs/reporting-periods`.

## Goals / Non-Goals

**Goals:**
- Одна точка, де API визначає організацію запиту. Кожен наступний модуль отримує її з контексту.
- Одна реалізація періодів для Go і одна для TypeScript, з однаковими тестовими прикладами.
- Реєстр розділів у web, до якого кожна наступна зміна додає свій розділ, не змінюючи оболонку.

**Non-Goals:**
- Вміст розділів (окремі зміни).
- Офлайн-редагування чи синхронізація.
- Налаштовуваний перший день тижня (завжди понеділок).

## Decisions

### D1. Визначення організації запиту

```mermaid
sequenceDiagram
    participant C as Клієнт
    participant I as identity.RequireUser
    participant O as organization.RequireOrganization
    participant M as Хендлер модуля (people, calendar…)
    C->>I: запит з cookie
    I->>O: ctx + userID
    O->>O: ForUser(userID)
    alt немає організації
        O-->>C: 409 organization_required
    else є
        O->>M: ctx + OrgContext{ID, Currency, Location}
        M->>M: усі запити до БД з WHERE organization_id = ctx.OrgID
    end
```

1. `bootstrap` реєструє маршрути модулів даних у під-mux, загорнутий у `RequireUser` → `RequireOrganization`.
2. `RequireOrganization` кладе в контекст `orgctx.Org{ID, Currency, Location}`, а `organization.From(ctx)` її читає.
3. Репозиторії модулів отримують `orgID` першим аргументом кожного методу. Запит без нього не скомпілюється.
4. «Чужий» запис шукається з `organization_id = $1 AND id = $2`, тож він природно не знаходиться і повертається `404`.
5. Посилання на інші записи (наприклад, `serviceId`) перевіряються через фасад іншого модуля з тим самим `orgID`. Неіснуючий або чужий запис → `422` з полем.

**Альтернатива:** Row-Level Security у PostgreSQL. Відкинуто на цьому етапі: ускладнює пул з'єднань (`SET` на кожну транзакцію), а явний `orgID` у кожному методі репозиторію перевіряється тестами та code review.

Кожен модуль даних додає інтеграційний тест «двох організацій»: дані A не видно з B у списках, за id і в статистиці.

### D2. Періоди

```mermaid
flowchart LR
    Q["?period=week&date=2026-03-29"] --> P[period.Parse]
    TZ[OrgContext.Location] --> P
    P --> R["Range{From, To} у UTC\n[пн 00:00, наст. пн 00:00) локально"]
    R --> SQL["WHERE starts_at >= From AND starts_at < To"]
    R --> PREV[Range.Previous]
```

1. `platform/period`: `Kind` (`day` … `year`), `Range{Kind, From, To}`, `Containing(kind, date, loc)`, `Previous()`, `Next()`.
2. Межі будуються через `time.Date(y, m, d, 0, 0, 0, 0, loc)`, тож DST обробляється коректно (день може мати 23 або 25 годин).
3. Межі передаються в SQL як `timestamptz`. Агрегація за днями в часовому поясі організації: `date_trunc('day', starts_at AT TIME ZONE $tz)`.
4. Web: `src/shared/period` з тими самими функціями на `Intl` і `Temporal`-сумісних обчисленнях (бібліотека `date-fns` + `@date-fns/tz`). Однакові приклади (DST, межа кварталу, неділя) лежать у спільному JSON-фікстурі `testdata/periods.json`, який читають і Go-, і Vitest-тести.

### D3. Гроші й дати в API

1. `platform/money`: JSON-форма суми для HTTP-адаптерів, `{"amount": 35050, "currency": "UAH"}` (мінорні одиниці `int64` + валюта з `OrgContext`), і перевірка вхідної суми (ціле, не від'ємне) з помилкою поля.
2. Множення на кількість і розподіл знижки рахуються в `int64` з округленням до мінорної одиниці лише в одному місці, `Allocate` у домені `sales`. ADR-0002 дозволяє домену імпортувати лише стандартну бібліотеку, а шару `app` не дозволяє імпортувати `platform`. Тому доменна арифметика грошей не може жити в `platform`, а `sales` є єдиним її користувачем.
3. Так само `platform/period` використовують лише HTTP-адаптери: вони перетворюють `?period=&date=` на межі `From`/`To` (`time.Time`) і передають їх у use case.
4. Дати й час в API передаються у форматі RFC 3339 зі зсувом часового поясу організації, а дати без часу як `YYYY-MM-DD`.

### D4. Оболонка web

```mermaid
flowchart TB
    AG[AuthGate] --> OG[OrganizationGate]
    OG --> WS[WorkspaceLayout\nзаголовок + навігація]
    WS --> OUT[Outlet розділу]
    REG[(sections.ts\nреєстр розділів)] --> WS
    REG --> RT[маршрути]
```

1. `src/app/workspace/sections.ts`: масив `{id, path, title, icon, element}`. Наступні зміни додають свій елемент.
2. Поки розділ не реалізовано, його елемент є заглушкою «Розділ готується». Заглушка тимчасова й зникає, коли відповідна зміна додає розділ.
3. TanStack Query керує серверним станом: `networkMode: 'online'`, без persist-кешу. Тож офлайн означає «Немає з'єднання» з кнопкою «Повторити», а `onlineManager` повторює запити після відновлення мережі.
4. Компоненти станів у `src/shared/ui`: `Loading`, `Offline`, `ErrorState`, `Empty`.
5. Розкладка: CSS-змінні й медіазапит `768px`, нижня навігація з `env(safe-area-inset-bottom)` для встановленої PWA.

**Альтернатива:** власні хуки з `fetch`. Відкинуто, бо календар і списки потребують інвалідації після змін, повторних запитів і скасування. Це вже вирішено в TanStack Query.

## Risks / Trade-offs

- [Розбіжність обчислення періодів між Go і TS] → спільний фікстур прикладів, які обидві сторони мусять пройти.
- [Явний `orgID` можна забути в новому запиті] → сигнатури репозиторіїв з `orgID` і обов'язковий тест «двох організацій» у кожному модулі.
- [Тимчасові заглушки розділів можуть потрапити на production] → кожна наступна зміна має задачу прибрати свою заглушку, а Playwright-тест перевіряє, що розділ показує не заглушку.

## Migration Plan

1. Міграцій немає.
2. Відкат: попередній образ. Маршрути розділів зникнуть, даних це не зачіпає.
