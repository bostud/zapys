-- Module: people. The organization's people (clients) with contacts and referrals (ADR-0003).
-- Expand-only: adds an extension, a schema and a table; nothing existing changes.
-- +goose Up
-- Trigram indexes make "%part%" name and phone searches index-assisted.
CREATE EXTENSION IF NOT EXISTS pg_trgm;

CREATE SCHEMA IF NOT EXISTS people;

CREATE TABLE people.persons (
    id              uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    -- organization.organizations id; no FK across module schemas (ADR-0003).
    organization_id uuid        NOT NULL,
    full_name       text        NOT NULL CHECK (char_length(full_name) BETWEEN 1 AND 200),
    -- E.164 ("+380671234567"), normalized by the API.
    phone_e164      text,
    phone_digits    text        GENERATED ALWAYS AS (regexp_replace(coalesce(phone_e164, ''), '[^0-9]', '', 'g')) STORED,
    -- [{"url": "...", "platform": "instagram"}, ...], at most 10, validated by the API.
    social_links    jsonb       NOT NULL DEFAULT '[]',
    referred_by_id  uuid,
    archived_at     timestamptz,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    UNIQUE (organization_id, id),
    CONSTRAINT persons_not_self_referred CHECK (referred_by_id <> id),
    -- The referrer is a person of the same organization.
    CONSTRAINT persons_referred_by_same_org FOREIGN KEY (organization_id, referred_by_id)
        REFERENCES people.persons (organization_id, id)
);

-- List order: Ukrainian alphabet, then id (keyset pagination).
CREATE INDEX persons_list ON people.persons (organization_id, (full_name COLLATE "uk-UA-x-icu"), id);
CREATE INDEX persons_name_trgm ON people.persons USING gin (lower(full_name) gin_trgm_ops);
CREATE INDEX persons_phone_trgm ON people.persons USING gin (phone_digits gin_trgm_ops);
CREATE INDEX persons_referrals ON people.persons (organization_id, referred_by_id) WHERE referred_by_id IS NOT NULL;

-- +goose Down
DROP TABLE IF EXISTS people.persons;
DROP SCHEMA IF EXISTS people;
-- pg_trgm stays: other schemas may use it.
