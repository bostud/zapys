-- Module: expenses. What the organization spent money on and when (ADR-0003).
-- Expand-only: adds a schema and a table; nothing existing changes.
-- +goose Up
CREATE SCHEMA IF NOT EXISTS expenses;

CREATE TABLE expenses.expenses (
    id               uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    -- organization.organizations id; no FK across module schemas (ADR-0003).
    organization_id  uuid        NOT NULL,
    -- A calendar date as the owner entered it: no time zone involved.
    spent_on         date        NOT NULL,
    amount_minor     bigint      NOT NULL CHECK (amount_minor > 0),
    purpose          text        NOT NULL CHECK (char_length(purpose) BETWEEN 1 AND 200),
    created_at       timestamptz NOT NULL DEFAULT clock_timestamp(),
    updated_at       timestamptz NOT NULL DEFAULT clock_timestamp()
);

-- The list, newest first, and sums per day.
CREATE INDEX expenses_list ON expenses.expenses (organization_id, spent_on DESC, created_at DESC, id DESC);

-- +goose Down
DROP TABLE IF EXISTS expenses.expenses;
DROP SCHEMA IF EXISTS expenses;
