-- Module: calendar. Records of who gets which service when (ADR-0003).
-- Expand-only: adds a schema and a table; nothing existing changes.
-- +goose Up
CREATE SCHEMA IF NOT EXISTS calendar;

CREATE TABLE calendar.records (
    id               uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    -- organization, person and service ids of other modules: no FK across
    -- module schemas (ADR-0003); the API checks them through the facades.
    organization_id  uuid        NOT NULL,
    person_id        uuid        NOT NULL,
    service_id       uuid        NOT NULL,
    starts_at        timestamptz NOT NULL,
    duration_minutes integer     NOT NULL CHECK (duration_minutes BETWEEN 5 AND 720 AND duration_minutes % 5 = 0),
    -- Fixed when booked: later service price changes do not touch it.
    price_minor      bigint      NOT NULL CHECK (price_minor >= 0),
    note             text        NOT NULL DEFAULT '' CHECK (char_length(note) <= 500),
    status           text        NOT NULL DEFAULT 'scheduled' CHECK (status IN ('scheduled', 'cancelled')),
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now()
);

-- Ranges and comparisons; a person's and a service's latest records.
CREATE INDEX records_range ON calendar.records (organization_id, starts_at);
CREATE INDEX records_person ON calendar.records (organization_id, person_id, starts_at DESC);
CREATE INDEX records_service ON calendar.records (organization_id, service_id, starts_at DESC);

-- +goose Down
DROP TABLE IF EXISTS calendar.records;
DROP SCHEMA IF EXISTS calendar;
