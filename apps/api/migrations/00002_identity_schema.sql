-- Module: identity. Users signed in through the OpenID Connect provider (ADR-0003).
-- Expand-only: adds a schema and a table, nothing existing changes.
-- +goose Up
CREATE SCHEMA IF NOT EXISTS identity;

CREATE TABLE identity.users (
    id              uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    -- Provider account id ("sub" claim): the only key users are matched on.
    google_sub      text        NOT NULL UNIQUE,
    email           text        NOT NULL,
    name            text        NOT NULL DEFAULT '',
    avatar_url      text        NOT NULL DEFAULT '',
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    last_sign_in_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE IF EXISTS identity.users;
DROP SCHEMA IF EXISTS identity;
