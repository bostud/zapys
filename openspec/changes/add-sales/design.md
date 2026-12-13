# Design

## Context

- Фасади `people.Exists` і `people.Names`; `storage.ForSale`, `storage.Deduct` і `storage.Return`; `TxManager` з контекстною транзакцією (з `add-storage`). Порти `people.SaleActivitySource` і `storage.SalesSource` підключені до `noop`.
- `platform/money.Allocate` розподіляє суму пропорційно без втрати копійок (з `add-organization-workspace`).
- Вимоги див. у `specs/sales`, а також у доданих вимогах до `specs/people` і `specs/storage`.

## Goals / Non-Goals

**Goals:**
- Атомарність «продаж + списання» і «скасування + повернення».
- Зафіксовані на момент продажу ціни, знижка й собівартість, тож історичні звіти не змінюються.

**Non-Goals:**
- Редагування рядків оформленого продажу (лише скасування).
- Часткове повернення товарів, оплата, способи оплати, чеки, фіскалізація.
- Продаж послуг через «Продажі» (послуги ведуться в календарі).
- Анонімний покупець без картки людини.

## Decisions

### D1. Модель даних

```mermaid
erDiagram
    SALES ||--|{ SALE_LINES : contains
    SALES {
        uuid id PK
        uuid organization_id
        uuid person_id "people, без FK між схемами"
        timestamptz sold_at
        text discount_kind "none | percent | amount | final_price"
        int discount_percent "nullable"
        bigint subtotal_minor
        bigint discount_minor
        bigint final_minor
        bigint cost_minor
        text status "completed | cancelled"
        timestamptz cancelled_at
    }
    SALE_LINES {
        uuid sale_id FK
        uuid item_id "storage, без FK між схемами"
        text item_name "знімок назви"
        bigint quantity
        bigint unit_price_minor
        bigint unit_cost_minor "знімок ціни закупівлі"
        bigint line_final_minor "частка кінцевої ціни"
    }
```

1. `profit = final_minor − cost_minor` обчислюється, а не зберігається.
2. `line_final_minor` рахується під час оформлення через `money.Allocate(final, [line subtotals])`, тож сума рядків точно дорівнює `final_minor`. Прибуток рядка дорівнює `line_final − quantity × unit_cost`.
3. `CHECK (discount_minor BETWEEN 0 AND subtotal_minor)`, `CHECK (final_minor = subtotal_minor − discount_minor)`.
4. Індекси: `(organization_id, sold_at DESC)`, `(organization_id, person_id, sold_at DESC)`, `(item_id)` у `sale_lines`.

### D2. Оформлення продажу

```mermaid
sequenceDiagram
    participant W as Web
    participant U as app.CreateSale
    participant P as people facade
    participant T as TxManager
    participant S as storage facade
    participant R as sales repo
    W->>U: lines, discount, personId, soldAt
    U->>P: Exists(orgID, personId)
    U->>S: ForSale(orgID, itemIds) → ціни, собівартість, назви
    U->>U: домен: subtotal, знижка, final, Allocate, cost
    U->>T: WithinTx
    T->>R: INSERT sale + lines
    T->>S: Deduct(orgID, saleID, lines) з FOR UPDATE
    alt не вистачає
        S-->>U: ErrInsufficientStock{items}
        T-->>U: ROLLBACK
        U-->>W: 409 insufficient_stock + перелік
    else достатньо
        T-->>U: COMMIT
        U-->>W: 201 продаж
    end
```

1. Use case → перевірка людини → дані товарів зі складу (ціна продажу як типова, ціна закупівлі як собівартість).
2. Домен → розрахунок сум, знижки, кінцевої ціни, розподіл між рядками, собівартість.
3. Транзакція → вставка продажу → списання (`storage.Deduct` блокує рядки товарів у стабільному порядку `id`, щоб уникнути deadlock) → коміт.
4. Нестача будь-якого товару → відкат усього → `409` з переліком.

### D3. Знижка

```mermaid
flowchart LR
    K{discount_kind} -->|none| N[discount = 0]
    K -->|percent p| P["discount = round_half_up(subtotal × p / 100)"]
    K -->|amount a| A["discount = a, 0 ≤ a ≤ subtotal"]
    K -->|final_price f| F["discount = subtotal − f, 0 ≤ f ≤ subtotal"]
    N & P & A & F --> FIN[final = subtotal − discount]
```

Той самий розрахунок реалізовано в TS для живого перерахунку у формі. Спільні приклади лежать у `testdata/sales-discounts.json` для Go- і Vitest-тестів.

### D4. Скасування

1. Транзакція → `SELECT … FOR UPDATE` продажу → якщо вже `cancelled`, то `409`.
2. `storage.Return(orgID, saleID)` → рухи `sale_return` за рядками → `UPDATE sales SET status = 'cancelled'` → коміт.

### D5. Джерела статистики для інших модулів

```mermaid
flowchart LR
    SF[sales facade] --> A1[адаптер → people.SaleActivitySource\nTotalSales, LastSale]
    SF --> A2[адаптер → storage.SalesSource\nпо товарах: LastSoldAt, SoldQty, Profit\nзагалом: Profit за період]
```

1. Агрегати рахуються лише за `status = 'completed'`.
2. Прибуток товару за період: `sum(line_final − quantity × unit_cost)` за рядками продажів, де `sold_at ∈ range`.
3. `bootstrap` замінює `noop`-адаптери з `add-people` і `add-storage`.

### D6. Web

1. Розділ «Продажі»: `PeriodSwitcher`, фільтр за людиною (`PersonPicker`), картки підсумків, список.
2. `SaleForm`: `PersonPicker`, рядки з `ItemPicker` (залишок поруч), кількість і ціна, перемикач знижки (немає, %, сума, кінцева ціна), живий блок «сума → знижка → до сплати → собівартість → прибуток».
3. `409 insufficient_stock` → підсвічування рядків з наявним залишком.
4. Картка продажу: рядки, знижка, прибуток, дія «Скасувати продаж» з підтвердженням.

## Risks / Trade-offs

- [Розрахунок знижки в Go і TS розійдеться] → спільний фікстур прикладів. Остаточні значення завжди рахує сервер.
- [Блокування рядків товарів під час продажу] → коротка транзакція, стабільний порядок блокувань. Навантаження однієї організації не створює черг.
- [Неможливо виправити помилку в продажу без скасування] → свідомий вибір: скасування й нове оформлення залишають чесну історію рухів складу.

## Migration Plan

1. Міграція `00008_sales_schema.sql` (expand).
2. Розгортання: `bootstrap` підключає адаптери продажів замість `noop`.
3. Відкат: попередній образ повертає `noop`. Дані продажів і рухи складу залишаються.
