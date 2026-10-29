-- +goose Up
-- citext backs case-insensitive email columns (S4-T2).
CREATE EXTENSION IF NOT EXISTS citext;

-- +goose Down
DROP EXTENSION IF EXISTS citext;
