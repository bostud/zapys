-- Module: organization. One organization per user, owning all workspace data (ADR-0003).
-- Expand-only: adds a schema and a table, nothing existing changes.
-- +goose Up
CREATE SCHEMA IF NOT EXISTS organization;

CREATE TABLE organization.organizations (
    id            uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    -- identity user id; no FK across module schemas (ADR-0003).
    -- UNIQUE: one organization per user, even under concurrent requests.
    owner_user_id uuid        NOT NULL UNIQUE,
    name          text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 100),
    -- ISO 4217; fixed at creation, never updated.
    currency      char(3)     NOT NULL,
    -- IANA time zone name, validated by the API.
    timezone      text        NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE IF EXISTS organization.organizations;
DROP SCHEMA IF EXISTS organization;
