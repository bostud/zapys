# Design

## Context

- Гроші (`platform/money`, зокрема ділення з округленням), періоди й доступ до даних організації є з `add-organization-workspace`.
- Продажі (`add-sales`) списуватимуть товари й повертатимуть їх у разі скасування, а статистика продажів товару береться з `sales`. Тому `storage` визначає порт `SalesSource`, а для продажів надає фасад зі списанням.
- Вимоги див. у `specs/storage/spec.md`.

## Goals / Non-Goals

**Goals:**
- Залишок, який завжди дорівнює сумі рухів і ніколи не стає від'ємним, навіть за одночасних операцій.
- Фасад списання, який продажі можуть викликати в одній транзакції зі збереженням продажу.

**Non-Goals:**
- Дробові кількості (ваговий товар). Одиницею може бути «мл» чи «г», але кількість ціла.
- Середньозважена собівартість, FIFO-партії, постачальники, кілька складів.
- Штрихкоди.

## Decisions

### D1. Модель даних

```mermaid
erDiagram
    ITEMS ||--o{ MOVEMENTS : has
    ITEMS {
        uuid id PK
        uuid organization_id
        text name
        text name_key "lower(trim(name))"
        text unit
        bigint quantity ">= 0"
        bigint buy_price_minor
        bigint sell_price_minor
        bigint received_total "усього надійшло"
        timestamptz archived_at
    }
    MOVEMENTS {
        uuid id PK
        uuid item_id FK
        uuid organization_id
        text kind "receipt | write_off | sale | sale_return"
        bigint quantity_delta
        bigint unit_cost_minor "nullable"
        bigint total_cost_minor "nullable"
        text reason "nullable"
        uuid sale_id "nullable, для sale і sale_return"
        timestamptz occurred_at
    }
```

1. `items.quantity` і `received_total` є денормалізованими значеннями, які оновлюються в тій самій транзакції, що й вставка руху. `CHECK (quantity >= 0)` є останнім рубежем проти від'ємного залишку.
2. `UNIQUE (organization_id, name_key)` для унікальних назв. Порушення стає `409 item_name_taken` з `id` наявного товару.
3. Типи `sale` і `sale_return` закладено в схему вже зараз (expand), а використає їх `add-sales`.
4. Обчислювані вартості не зберігаються, а рахуються в домені й у SQL-підсумках.

### D2. Рух товару

```mermaid
sequenceDiagram
    participant U as app.Receive / WriteOff
    participant T as TxManager
    participant R as repo
    U->>T: WithinTx
    T->>R: SELECT … FROM items WHERE org AND id FOR UPDATE
    R-->>U: item
    U->>U: домен: перевірка кількості, нова ціна закупівлі
    U->>R: INSERT movement
    U->>R: UPDATE items SET quantity, received_total, buy_price
    T-->>U: COMMIT або ROLLBACK
```

1. Use case → транзакція → блокування рядка товару (`FOR UPDATE`), тож одночасні списання не призводять до від'ємного залишку.
2. Домен → перевіряє, що `quantity + delta >= 0`. Інакше `ErrInsufficientStock` → `409`.
3. Надходження з загальною вартістю → `unit = round(total / qty)` через `money` (банківське округлення), а в рух записуються і `unit_cost`, і `total_cost` як введені.

### D3. Транзакції між модулями (для `add-sales`)

1. `platform/postgres.TxManager.WithinTx(ctx, fn)` кладе `pgx.Tx` у контекст. Репозиторії всіх модулів беруть з'єднання через `postgres.Querier(ctx, pool)`: транзакцію, якщо вона є, або пул.
2. Фасад `storage.Deduct(ctx, orgID, saleID, lines)` і `storage.Return(ctx, orgID, saleID)` працюють у транзакції викликача, тож продаж і списання або обидва зберігаються, або обидва відкочуються.
3. Схеми залишаються ізольованими: кожен модуль пише лише свої таблиці, спільним є тільки транзакційний контекст.

**Альтернатива:** saga з компенсацією (окремі транзакції + повернення залишку при збої). Відкинуто, бо модульний моноліт з однією БД дає атомарність без додаткової складності.

### D4. Статистика продажів через порт

1. `storage/app` визначає `SalesSource.ForItems(ctx, orgID, ids, range) → map[id]{LastSoldAt, SoldQty, Profit}` і `SalesSource.Total(ctx, orgID, range) → Profit`.
2. У цій зміні працює `noop`, а `add-sales` підключає адаптер над фасадом `sales`.

### D5. Web

1. Розділ «Склад»: таблиця на широкому екрані, картки на вузькому, рядок підсумків, `PeriodSwitcher` для колонок продажів.
2. Картка товару: значення, «усього надійшло», історія рухів, дії «Надходження» і «Списання».
3. Форма надходження: перемикач «за одиницю / загалом» і живий перерахунок ціни за одиницю.
4. `409 item_name_taken` у формі додавання → «Такий товар уже є. Оформити надходження?» з переходом до наявного товару.
5. `ItemPicker` для продажів: лише активні товари з залишком і ціною продажу.

## Risks / Trade-offs

- [Остання ціна закупівлі як собівартість не враховує різні партії] → свідомий вибір простоти. Середньозважену собівартість можна додати пізніше без зміни API продажів, бо продаж фіксує собівартість на момент продажу.
- [Денормалізований залишок може розійтися з рухами] → оновлюються в одній транзакції. Інтеграційний тест звіряє `quantity` із сумою `quantity_delta` після серії одночасних операцій.

## Migration Plan

1. Міграція `00007_storage_schema.sql` (expand).
2. Відкат: попередній образ.
