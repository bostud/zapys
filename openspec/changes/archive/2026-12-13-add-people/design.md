# Design

## Context

- `add-organization-workspace` дає `organization.From(ctx)` у кожному хендлері даних, а також `platform/httpjson` і тестовий хелпер «двох організацій».
- На людей посилатимуться `calendar` і `sales` (через фасад `people`). Своєю чергою зведення активності людини залежить від даних цих модулів. Щоб уникнути циклу імпортів, `people` визначає порти, а `bootstrap` підключає до них фасади інших модулів (ADR-0002, ADR-0003).
- Вимоги див. у `specs/people/spec.md`.

## Goals / Non-Goals

**Goals:**
- Модуль `people`, який не імпортує `calendar` чи `sales`, але показує їхню активність.
- Пошук, що лишається швидким на тисячах людей.

**Non-Goals:**
- Імпорт контактів, дедуплікація, злиття людей.
- Нотатки, теги, дні народження, фото (можуть з'явитися окремими змінами).
- Повне видалення людей (див. Risks).

## Decisions

### D1. Модель даних

```mermaid
erDiagram
    PERSONS ||--o{ PERSONS : "referred_by_id"
    PERSONS ||--o{ SOCIAL_LINKS : has
    PERSONS {
        uuid id PK
        uuid organization_id
        text full_name
        text phone_e164 "nullable"
        text phone_digits "для пошуку"
        uuid referred_by_id FK "nullable, та сама організація"
        timestamptz archived_at "nullable"
        timestamptz created_at
        timestamptz updated_at
    }
    SOCIAL_LINKS {
        uuid person_id FK
        int position
        text url
        text platform
    }
```

1. `referred_by_id` має складений FK `(organization_id, referred_by_id) → (organization_id, id)` в межах схеми `people` і `CHECK (referred_by_id <> id)`. Отже належність до тієї ж організації гарантує і база, і use case (use case перетворює її на `422` з полем).
1a. Посилання на соцмережі зберігаються в колонці `social_links jsonb` (`[{url, platform}]`), а не в окремій таблиці `SOCIAL_LINKS` з діаграми. Їх завжди читають і записують разом з людиною, їх не більше 10, тож окрема таблиця лише додала б транзакції.
1b. Нормалізацію телефону виконує адаптер `adapters/phone` (`nyaruka/phonenumbers`) через порт `app.NormalizePhone`: домен за ADR-0002 не імпортує сторонні бібліотеки.
2. Пошук: розширення `pg_trgm` з GIN-індексами trigram на `lower(full_name)` і на `phone_digits`, щоб `LIKE '%кова%'` і `LIKE '%4567%'` використовували індекс.
3. Сортування: `ORDER BY full_name COLLATE "uk-UA-x-icu", id`. Keyset-пагінація з курсором `(full_name, id)` дає «без повторів і пропусків».

### D2. Зведення активності через порти

```mermaid
flowchart LR
    subgraph people
      UC[app.GetPerson] -. port .-> VS[(VisitActivitySource)]
      UC -. port .-> SS[(SaleActivitySource)]
    end
    subgraph bootstrap
      VS --> NV[noop: 0 / null]
      SS --> NS[noop: 0 / null]
    end
    CAL[calendar facade\nз'явиться в add-calendar] -.-> VS
    SAL[sales facade\nз'явиться в add-sales] -.-> SS
```

1. `people/app` визначає порти:
   - `VisitActivitySource.ForPeople(ctx, orgID, ids) → map[id]VisitActivity{LastService, LastVisitDate, TotalServices, TotalVisits}`;
   - `SaleActivitySource.ForPeople(ctx, orgID, ids) → map[id]SaleActivity{LastSale, TotalSales}`.
2. У цій зміні `bootstrap` підключає `noop`-реалізації, тому всі поля дорівнюють `0` або `null`.
3. `add-calendar` і `add-sales` замінюють `noop` адаптерами над своїми фасадами. Модуль `people` при цьому не змінюється.
4. Пакетний виклик за списком id означає один запит до кожного джерела на сторінку списку, а не N запитів.

### D3. Фасад для інших модулів

1. `people.Exists(ctx, orgID, id) (active bool, err)`: календар і продажі приймають нові записи лише для активних людей, а `ErrNotFound` перетворюють на `422`.
2. `people.Names(ctx, orgID, ids) map[id]string` для відображення імен у календарі й продажах.

### D4. API

| Метод | Шлях | Призначення |
|---|---|---|
| `GET` | `/api/people?q=&archived=&cursor=&limit=50` | список і пошук |
| `POST` | `/api/people` | створення |
| `GET` | `/api/people/{id}` | картка з `referredBy`, `referrals`, `activity` |
| `PATCH` | `/api/people/{id}` | редагування |
| `POST` | `/api/people/{id}/archive`, `/restore` | архівування й відновлення |

### D5. Web

```mermaid
flowchart LR
    L[PeopleListPage\nпошук + нескінченний список] -->|клік| C[PersonPage\nпрофіль, рекомендації, зведення]
    L -->|«Додати»| F[PersonForm]
    C -->|«Редагувати»| F
    P[PersonPicker\nдля календаря й продажів] -->|«Додати "ім'я"»| F
```

1. Розділ «Люди» реєструється в `sections.ts` замість заглушки.
2. `PersonPicker` використовує `GET /api/people?q=` з debounce 250 мс і показує лише активних.
3. Телефон: поле з маскою, `+380` за замовчуванням, перевірка `libphonenumber-js` на клієнті. Остаточно валідує API.
4. Посилання на соцмережі показуються з іконкою платформи й відкриваються з `rel="noopener noreferrer"`.

## Risks / Trade-offs

- [Без повного видалення в базі залишаються персональні дані, яких власник більше не хоче] → архівування покриває робочий сценарій. Видалення на вимогу людини (GDPR) потребує окремої зміни з анонімізацією записів календаря і продажів.
- [Дублікати людей з тим самим телефоном] → свідомо дозволено (сім'ї з одним номером). Форма показує підказку «Цей номер уже є в …», нічого не забороняючи.
- [`pg_trgm` потрібне розширення] → `CREATE EXTENSION IF NOT EXISTS pg_trgm` у міграції. Образ `postgres` його містить.

## Migration Plan

1. Міграція `00004_people_schema.sql` (expand): схема, таблиці, індекси, розширення `pg_trgm`.
2. Відкат: попередній образ. Таблиці залишаються.
