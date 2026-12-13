-- Module: storage. Items in stock and the movements that change them (ADR-0003).
-- Expand-only: adds a schema and two tables; nothing existing changes.
-- +goose Up
CREATE SCHEMA IF NOT EXISTS storage;

CREATE TABLE storage.items (
    id               uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    -- organization.organizations id; no FK across module schemas (ADR-0003).
    organization_id  uuid        NOT NULL,
    name             text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 100),
    -- lower(trim(name)), computed by the API (domain.NameKey).
    name_key         text        NOT NULL,
    unit             text        NOT NULL CHECK (char_length(unit) BETWEEN 1 AND 10),
    -- Kept equal to the sum of the item's movements, in the same transaction.
    quantity         bigint      NOT NULL DEFAULT 0 CHECK (quantity >= 0),
    buy_price_minor  bigint      NOT NULL CHECK (buy_price_minor >= 0),
    sell_price_minor bigint      NOT NULL CHECK (sell_price_minor >= 0),
    -- Every unit ever received, the initial quantity included.
    received_total   bigint      NOT NULL DEFAULT 0 CHECK (received_total >= 0),
    archived_at      timestamptz,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT items_name_unique UNIQUE (organization_id, name_key),
    -- Lets movements reference an item of the same organization only.
    CONSTRAINT items_org_id UNIQUE (organization_id, id)
);

-- List order: Ukrainian alphabet, then id.
CREATE INDEX items_list ON storage.items (organization_id, (name COLLATE "uk-UA-x-icu"), id);

CREATE TABLE storage.movements (
    id               uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id  uuid        NOT NULL,
    item_id          uuid        NOT NULL,
    -- sale and sale_return are written by the sales module (add-sales).
    kind             text        NOT NULL CHECK (kind IN ('receipt', 'write_off', 'sale', 'sale_return')),
    quantity_delta   bigint      NOT NULL CHECK (quantity_delta <> 0),
    unit_cost_minor  bigint      CHECK (unit_cost_minor >= 0),
    total_cost_minor bigint      CHECK (total_cost_minor >= 0),
    reason           text        CHECK (reason IN ('defect', 'inventory', 'own_use', 'other')),
    comment          text        CHECK (char_length(comment) <= 500),
    -- sales.sales id for sale and sale_return; no FK across module schemas.
    sale_id          uuid,
    occurred_at      timestamptz NOT NULL,
    -- Insertion order, to order movements of the same instant.
    seq              bigint      GENERATED ALWAYS AS IDENTITY,
    CONSTRAINT movements_item FOREIGN KEY (organization_id, item_id)
        REFERENCES storage.items (organization_id, id),
    CONSTRAINT movements_receipt CHECK (kind <> 'receipt' OR quantity_delta > 0),
    CONSTRAINT movements_write_off CHECK (kind <> 'write_off' OR (quantity_delta < 0 AND reason IS NOT NULL))
);

-- An item's history, newest first.
CREATE INDEX movements_item ON storage.movements (organization_id, item_id, occurred_at DESC, seq DESC);
-- A sale's movements (returns).
CREATE INDEX movements_sale ON storage.movements (organization_id, sale_id) WHERE sale_id IS NOT NULL;

-- +goose Down
DROP TABLE IF EXISTS storage.movements;
DROP TABLE IF EXISTS storage.items;
DROP SCHEMA IF EXISTS storage;
