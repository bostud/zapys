-- Module: health. Creates the module's own schema (ADR-0003).
-- +goose Up
CREATE SCHEMA IF NOT EXISTS health;

-- +goose Down
DROP SCHEMA IF EXISTS health;
