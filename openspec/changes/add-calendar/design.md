# Design

## Context

- Фасади `people` (`Exists`, `Names`) і `services` (`ForBooking`, `Names`) уже є. Порти `people.VisitActivitySource` і `services.UsageSource` підключені до `noop`.
- Періоди (`platform/period`), гроші (`platform/money`) і `OrgContext` з часовим поясом надає `add-organization-workspace`.
- Вимоги див. у `specs/calendar`, `specs/calendar-comparison`, а також у доданих вимогах до `specs/people` і `specs/service-catalog`.

## Goals / Non-Goals

**Goals:**
- Модуль `calendar`, що є єдиним джерелом даних про візити для інших модулів.
- Взаємодія «натиснув і редагуєш на місці» на телефоні й на комп'ютері.

**Non-Goals:**
- Перетягування записів мишею (drag & drop) і зміна тривалості розтягуванням.
- Робочі години, перерви, кілька майстрів чи кабінетів.
- Нагадування людям (SMS, месенджери), повторювані записи.
- Синхронізація з Google Calendar.

## Decisions

### D1. Модель даних

```mermaid
erDiagram
    RECORDS {
        uuid id PK
        uuid organization_id
        uuid person_id "people, без FK між схемами"
        uuid service_id "services, без FK між схемами"
        timestamptz starts_at
        int duration_minutes
        bigint price_minor
        text note
        text status "scheduled | cancelled"
        timestamptz created_at
        timestamptz updated_at
    }
```

1. Індекси: `(organization_id, starts_at)` для діапазонів і порівнянь, `(organization_id, person_id, starts_at DESC)` для зведення людини, `(organization_id, service_id, starts_at DESC)` для статистики послуг.
2. Візит у SQL: `status = 'scheduled' AND starts_at <= now()`.
3. Дата візиту в поясі організації: `(starts_at AT TIME ZONE $tz)::date`. Унікальні візити рахуються як `count(DISTINCT …)`.

### D2. Створення й редагування

```mermaid
sequenceDiagram
    participant W as Web (редактор на місці)
    participant H as calendar/http
    participant U as app.CreateRecord / UpdateRecord
    participant P as people facade
    participant S as services facade
    participant R as repo
    W->>H: POST /api/calendar/records {personId, serviceId, startsAt, duration?, price?}
    H->>U: Create(orgCtx, input)
    U->>P: Exists(orgID, personId)
    U->>S: ForBooking(orgID, serviceId)
    U->>U: duration ??= service.Duration, price ??= service.Price
    U->>R: Insert
    U-->>W: 201 запис з personName, serviceName
```

1. Web → `POST` → use case перевіряє людину й послугу через фасади (`422` з полем, якщо її не знайдено або вона неактивна).
2. Use case → підставляє типові тривалість і ціну → зберігає.
3. Під час редагування людина і послуга перевіряються на активність лише тоді, коли їх змінено.
4. `PATCH` змінює поля, `POST …/cancel` і `POST …/restore` змінюють статус, `DELETE` видаляє назавжди.

```mermaid
stateDiagram-v2
    [*] --> scheduled: створення
    scheduled --> cancelled: cancel
    cancelled --> scheduled: restore
    scheduled --> [*]: delete
    cancelled --> [*]: delete
```

### D3. Джерело активності для інших модулів

```mermaid
flowchart LR
    CF[calendar facade\nVisitStats, ServiceUsage] --> A1[bootstrap adapter\n→ people.VisitActivitySource]
    CF --> A2[bootstrap adapter\n→ services.UsageSource]
    A1 --> PP[people]
    A2 --> SS[services]
```

1. Фасад `calendar.VisitStats(ctx, orgID, personIDs)` → один SQL-запит з агрегатами за людьми (`count`, `count DISTINCT date`, `max(starts_at)`, остання послуга через `DISTINCT ON`).
2. Фасад `calendar.ServiceUsage(ctx, orgID, serviceIDs, range)` → кількість у періоді та остання дата за весь час.
3. `bootstrap` замінює `noop`-адаптери з попередніх змін на ці. Модулі `people` і `services` не змінюються. Назву останньої послуги адаптер бере з `services.Names`.

### D4. Порівняння

```mermaid
flowchart TB
    IN["period=week, a=2026-05-13, b=2026-05-06, sameElapsed=true"] --> R1[Range A = Containing a]
    IN --> R2[Range B = Containing b]
    R1 --> C{A містить now і sameElapsed?}
    C -->|так| T["A.To = now\nB.To = B.From + (now − A.From)"]
    C -->|ні| F[повні періоди]
    T --> Q[один SQL з GROUP BY period, service_id]
    F --> Q
    Q --> M[метрики, різниці, % або null при B = 0]
```

1. Use case `Compare` будує обидва діапазони через `platform/period`, обрізає їх для однакового відрізка і робить один агрегуючий запит.
2. Різниці й відсотки рахує домен (`domain.Comparison`): відсоток дорівнює `null`, коли база нульова. Середній чек рахується в мінорних одиницях з округленням.
3. Записи для порівняння: усі нескасовані записи в діапазоні, включно з майбутніми, якщо однаковий відрізок вимкнено (див. специфікацію).

### D5. Web

```mermaid
flowchart LR
    T[Вкладки: Календар / Порівняння] --> V[CalendarView\nFullCalendar day/week/month]
    V -->|dateClick / select| NE[RecordEditor\nпоповер створення]
    V -->|eventClick| EE[RecordEditor\nпоповер редагування]
    NE --> PP[PersonPicker]
    NE --> SP[ServicePicker]
    T --> CMP[ComparisonView\nрежим, A, B, однаковий відрізок]
```

1. FullCalendar (стандартні плагіни, MIT): `timeGridDay`, `timeGridWeek`, `dayGridMonth`, `slotDuration: '00:15'`, `firstDay: 1`, `timeZone` організації, `slotEventOverlap: false` для показу перекриттів поруч, `dayMaxEvents` для «+N».
2. Події завантажуються через TanStack Query за видимим діапазоном (`datesSet` → `from`/`to`). Після збереження діапазон інвалідовано, а зміни показуються оптимістично з відкатом при помилці.
3. `RecordEditor`: поповер біля слоту чи запису на широкому екрані, нижній аркуш (bottom sheet) на вузькому. В обох випадках сторінка не змінюється.
4. Адреса: `/calendar?view=week&date=2026-05-13`, `/calendar/compare?period=week&a=…&b=…&sameElapsed=1`.

**Альтернатива:** власна сітка календаря. Відкинуто, бо часова сітка з перекриттями, DST і «+N» у місяці є великим обсягом роботи, який FullCalendar уже покриває тестованими налаштуваннями.

## Risks / Trade-offs

- [FullCalendar важкий для бандла] → завантажується лише в маршруті календаря (`lazy`), що не впливає на інші розділи.
- [Часовий пояс організації відрізняється від пояса пристрою] → FullCalendar отримує `timeZone` організації (плагін `@fullcalendar/luxon3` або named-timezone), а сервер завжди повертає RFC 3339 зі зсувом. Сценарії DST покриті тестами.
- [Статистика на льоту при великій кількості записів] → індекси з D1. Один VPS і масштаб однієї організації дають тисячі записів на рік, тож агрегати лишаються в мілісекундах.

## Migration Plan

1. Міграція `00006_calendar_schema.sql` (expand).
2. Розгортання: `bootstrap` починає використовувати адаптери календаря замість `noop`, тож зведення людей і статистика послуг наповнюються автоматично.
3. Відкат: попередній образ знову підключає `noop`. Дані календаря залишаються в схемі.
