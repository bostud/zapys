-- Module: services. The organization's service catalog (ADR-0003).
-- Expand-only: adds a schema and a table; nothing existing changes.
-- +goose Up
CREATE SCHEMA IF NOT EXISTS services;

CREATE TABLE services.services (
    id               uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    -- organization.organizations id; no FK across module schemas (ADR-0003).
    organization_id  uuid        NOT NULL,
    name             text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 100),
    -- lower(trim(name)), computed by the API (domain.NameKey) so the rule does
    -- not depend on the database collation.
    name_key         text        NOT NULL,
    price_minor      bigint      NOT NULL CHECK (price_minor >= 0),
    duration_minutes integer     NOT NULL CHECK (duration_minutes BETWEEN 5 AND 720 AND duration_minutes % 5 = 0),
    active           boolean     NOT NULL DEFAULT true,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT services_name_unique UNIQUE (organization_id, name_key)
);

-- List order: Ukrainian alphabet, then id.
CREATE INDEX services_list ON services.services (organization_id, (name COLLATE "uk-UA-x-icu"), id);

-- +goose Down
DROP TABLE IF EXISTS services.services;
DROP SCHEMA IF EXISTS services;
