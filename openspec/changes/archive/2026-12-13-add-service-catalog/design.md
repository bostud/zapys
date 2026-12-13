# Design

## Context

- Спільні гроші, періоди й доступ до даних організації вже є після `add-organization-workspace`.
- Статистика використання береться із записів календаря, а календар залежить від каталогу. Тому, як і в `people`, модуль `services` визначає порт `UsageSource`, а `bootstrap` підключає до нього фасад `calendar` після `add-calendar`.
- Вимоги див. у `specs/service-catalog/spec.md`.

## Goals / Non-Goals

**Goals:**
- Каталог, з якого календар бере типові ціну й тривалість.
- Контракт статистики, незалежний від календаря.

**Non-Goals:**
- Категорії послуг, варіанти (наприклад, «довге волосся»), пакети.
- Історія змін цін (ціна фіксується в кожному записі календаря, див. `add-calendar`).
- Витратні матеріали зі складу для послуги.

## Decisions

### D1. Модель даних

```mermaid
erDiagram
    SERVICES {
        uuid id PK
        uuid organization_id
        text name
        text name_key "lower(trim(name))"
        bigint price_minor ">= 0"
        int duration_minutes "5..720, % 5 = 0"
        boolean active
        timestamptz created_at
        timestamptz updated_at
    }
```

1. `UNIQUE (organization_id, name_key)` забезпечує унікальність без урахування регістру навіть за одночасних запитів. Порушення стає `409 service_name_taken`.
2. `CHECK` на ціну й тривалість дублюють доменну валідацію як останній рубіж.

### D2. Статистика через порт

```mermaid
sequenceDiagram
    participant W as Web
    participant H as services/http
    participant U as app.ListServices
    participant R as repo
    participant S as UsageSource (порт)
    W->>H: GET /api/services?active=true&period=month&date=2026-05-14
    H->>U: List(orgCtx, filter, period.Range)
    U->>R: services організації
    U->>S: ForServices(orgID, ids, range)
    S-->>U: map[id]{Count, LastUsedAt}
    U->>U: найпопулярніші = max(Count) > 0, усі при рівності
    U-->>W: рядки + period {from, to}
```

1. Use case обчислює «найпопулярнішу» сам, тож правило однакове для будь-якого джерела.
2. У цій зміні `UsageSource` має `noop`-реалізацію (`0` і `null`).
3. `add-calendar` додає адаптер над фасадом `calendar` і вимоги до того, що саме рахується.

### D3. Фасад для календаря

1. `services.ForBooking(ctx, orgID, id) (Service{Name, Price, Duration}, error)`: `ErrNotFound` або `ErrInactive` → календар повертає `422 serviceId`.
2. `services.Names(ctx, orgID, ids)` для відображення назв у календарі, зокрема неактивних послуг.

### D4. Web

1. Розділ «Послуги» замінює заглушку: таблиця на широкому екрані, картки на вузькому.
2. `PeriodSwitcher` (з `add-organization-workspace`) над таблицею. Період зберігається в адресі.
3. `ServicePicker` для календаря: лише активні послуги, показує ціну й тривалість.

## Risks / Trade-offs

- [Колонки статистики до `add-calendar` завжди нульові] → це прийнятно: зміни розгортаються послідовно, а `add-calendar` наповнює їх без зміни UI.
- [Неможливо видалити помилково створену послугу] → її можна перейменувати або деактивувати. Видалення невикористаних послуг можна додати пізніше.

## Migration Plan

1. Міграція `00005_services_schema.sql` (expand).
2. Відкат: попередній образ.
