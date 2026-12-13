-- Module: sales. Sales of storage items to people, with the prices, discount
-- and cost fixed at the time of the sale (ADR-0003).
-- Expand-only: adds a schema and two tables; nothing existing changes.
-- +goose Up
CREATE SCHEMA IF NOT EXISTS sales;

CREATE TABLE sales.sales (
    id               uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    -- organization.organizations id; no FK across module schemas (ADR-0003).
    organization_id  uuid        NOT NULL,
    -- people.people id; no FK across module schemas.
    person_id        uuid        NOT NULL,
    sold_at          timestamptz NOT NULL,
    discount_kind    text        NOT NULL CHECK (discount_kind IN ('none', 'percent', 'amount', 'final_price')),
    discount_percent integer     CHECK (discount_percent BETWEEN 0 AND 100),
    subtotal_minor   bigint      NOT NULL CHECK (subtotal_minor >= 0),
    discount_minor   bigint      NOT NULL,
    final_minor      bigint      NOT NULL,
    -- Sum of the lines' quantity × buy price at the time of the sale.
    cost_minor       bigint      NOT NULL CHECK (cost_minor >= 0),
    status           text        NOT NULL DEFAULT 'completed' CHECK (status IN ('completed', 'cancelled')),
    cancelled_at     timestamptz,
    created_at       timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT sales_discount CHECK (discount_minor BETWEEN 0 AND subtotal_minor),
    CONSTRAINT sales_final CHECK (final_minor = subtotal_minor - discount_minor),
    CONSTRAINT sales_percent CHECK ((discount_kind = 'percent') = (discount_percent IS NOT NULL)),
    CONSTRAINT sales_cancelled CHECK ((status = 'cancelled') = (cancelled_at IS NOT NULL)),
    -- Lets lines reference a sale of the same organization only.
    CONSTRAINT sales_org_id UNIQUE (organization_id, id)
);

-- The list of a period, and a person's sales (activity, filter).
CREATE INDEX sales_period ON sales.sales (organization_id, sold_at DESC);
CREATE INDEX sales_person ON sales.sales (organization_id, person_id, sold_at DESC);

CREATE TABLE sales.sale_lines (
    organization_id  uuid    NOT NULL,
    sale_id          uuid    NOT NULL,
    position         integer NOT NULL CHECK (position >= 0),
    -- storage.items id; no FK across module schemas.
    item_id          uuid    NOT NULL,
    -- The item's name at the time of the sale.
    item_name        text    NOT NULL,
    quantity         bigint  NOT NULL CHECK (quantity > 0),
    unit_price_minor bigint  NOT NULL CHECK (unit_price_minor >= 0),
    -- The item's buy price at the time of the sale.
    unit_cost_minor  bigint  NOT NULL CHECK (unit_cost_minor >= 0),
    -- The line's share of the sale's final price (the lines sum to it).
    line_final_minor bigint  NOT NULL CHECK (line_final_minor >= 0),
    PRIMARY KEY (sale_id, position),
    CONSTRAINT sale_lines_item_once UNIQUE (sale_id, item_id),
    CONSTRAINT sale_lines_sale FOREIGN KEY (organization_id, sale_id)
        REFERENCES sales.sales (organization_id, id)
);

-- An item's sales statistics.
CREATE INDEX sale_lines_item ON sales.sale_lines (organization_id, item_id);

-- +goose Down
DROP TABLE IF EXISTS sales.sale_lines;
DROP TABLE IF EXISTS sales.sales;
DROP SCHEMA IF EXISTS sales;
