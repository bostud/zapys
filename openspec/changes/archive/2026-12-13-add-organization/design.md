# Design

## Context

- Після `add-google-sign-in` поточного користувача дає `identity.UserFrom(ctx)`, а всі маршрути, крім health і auth, уже вимагають сесію.
- Ізоляція модулів (ADR-0003): власна схема, звернення до інших модулів лише через фасад.
- Вимоги див. у `specs/organization/spec.md`.

## Goals / Non-Goals

**Goals:**
- Фасад `organization`, через який наступні модулі отримуватимуть організацію запиту (див. `add-organization-workspace`).
- Модель даних, яка дозволить пізніше додати учасників без міграції наявних записів.

**Non-Goals:**
- Учасники, запрошення, ролі, передача власності.
- Видалення організації.
- Логотип, адреса, реквізити.

## Decisions

### D1. Модель даних

```mermaid
erDiagram
    ORGANIZATIONS {
        uuid id PK
        uuid owner_user_id UK "identity user id, без FK між схемами"
        text name
        char3 currency
        text timezone
        timestamptz created_at
        timestamptz updated_at
    }
```

1. `UNIQUE (owner_user_id)` забезпечує «одну організацію на користувача» навіть за одночасних запитів. Порушення унікальності адаптер перетворює на доменну помилку `ErrOrganizationExists` → `409`.
2. FK на `identity.users` свідомо немає: модулі не посилаються на чужі таблиці (ADR-0003). Цілісність гарантує те, що `owner_user_id` береться лише з контексту автентифікованого запиту.
3. Учасників пізніше додасть окрема таблиця `members (organization_id, user_id, role)`, а власник стане першим учасником. Записи інших модулів уже посилатимуться на `organization_id`, тож їх це не зачепить.

**Альтернатива:** колонка `organization_id` у `identity.users`. Відкинуто, бо вона змішує дані двох модулів і заважає майбутнім учасникам.

### D2. Створення організації

```mermaid
sequenceDiagram
    participant W as Web
    participant H as organization/http
    participant U as app.CreateOrganization
    participant R as adapters/postgres
    W->>H: POST /api/organization {name, currency?, timezone?}
    H->>U: Create(userID з identity.UserFrom, input)
    U->>U: валідація (назва, ISO 4217, time.LoadLocation)
    U->>R: Insert
    R-->>U: ok | unique violation
    U-->>H: Organization | ErrOrganizationExists | ValidationError
    H-->>W: 201 | 409 | 422
```

1. Web → `POST` → хендлер бере `userID` з контексту.
2. Use case → валідація → доменні помилки з переліком полів.
3. Адаптер → `INSERT` → унікальність перетворюється на `ErrOrganizationExists`.
4. Хендлер → відповідний статус через `platform/httpjson`.

### D3. Фасад для інших модулів

1. `organization.ForUser(ctx, userID) (Organization, error)` повертає `ErrNotFound`, якщо організації немає.
2. `Organization` у фасаді є value-об'єктом: `ID`, `Currency`, `Location *time.Location`. Інші модулі отримують готовий `*time.Location` і не парсять рядок самі.
3. `tzdata` вбудовується в бінарник (`import _ "time/tzdata"` у `cmd/api`), бо distroless-образ не містить системної бази часових поясів.

### D4. Web

```mermaid
stateDiagram-v2
    [*] --> Loading: SignedIn
    Loading --> Onboarding: GET /api/organization → 404
    Loading --> Ready: 200
    Onboarding --> Ready: POST → 201
```

1. `OrganizationGate` (усередині `AuthGate`) завантажує організацію і на `404` показує `CreateOrganizationForm`.
2. Список валют фіксований: `UAH`, `USD`, `EUR`, `PLN`. Часові пояси беруться з `Intl.supportedValuesOf('timeZone')`, за замовчуванням `Intl.DateTimeFormat().resolvedOptions().timeZone`.
3. Організація зберігається в контексті застосунку, тож заголовок робочого простору оновлюється після редагування без перезавантаження.

## Risks / Trade-offs

- [Валюту не можна змінити, тож помилка під час створення назавжди] → форма явно попереджає, що валюту не можна буде змінити. Якщо знадобиться, зміну валюти до появи грошових записів можна додати окремою зміною.
- [Зміна часового поясу зсуває межі вже порахованих періодів] → це очікувано: статистика завжди рахується на льоту в поточному поясі організації, нічого не кешується.
- [Список валют короткий] → розширюється без зміни схеми (`char(3)`).

## Migration Plan

1. Міграція `00003_organization_schema.sql` лише створює схему й таблицю (expand).
2. Відкат: повторне розгортання попереднього образу. Таблиця залишається і нікому не заважає.
