-- Core tables: accounts, sessions, CLI API keys, projects and their audit reports, pack registry.

-- +goose Up
CREATE TABLE users (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    email         citext NOT NULL UNIQUE CHECK (length(email) BETWEEN 3 AND 254),
    -- argon2id PHC string; NULL for accounts that only sign in with GitHub.
    password_hash text,
    created_at    timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE oauth_identities (
    provider   text NOT NULL,
    subject    text NOT NULL,
    user_id    uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (provider, subject)
);

-- Opaque refresh tokens, stored as SHA-256 hashes. A family is one login;
-- presenting an already-used token revokes the whole family (reuse detection).
CREATE TABLE refresh_tokens (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    family_id  uuid NOT NULL,
    token_hash bytea NOT NULL UNIQUE,
    expires_at timestamptz NOT NULL,
    used_at    timestamptz,
    revoked_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX refresh_tokens_family_idx ON refresh_tokens (family_id);

-- CLI API keys: only the SHA-256 of the key and a display prefix are stored.
CREATE TABLE api_keys (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name         text NOT NULL CHECK (length(name) BETWEEN 1 AND 100),
    prefix       text NOT NULL,
    key_hash     bytea NOT NULL UNIQUE,
    created_at   timestamptz NOT NULL DEFAULT now(),
    last_used_at timestamptz,
    revoked_at   timestamptz
);
CREATE INDEX api_keys_user_idx ON api_keys (user_id, created_at DESC);

-- Projects are identified by a UUID the CLI generates and keeps in
-- .seniorkit/state.json, so uploads from any clone land in one history.
CREATE TABLE projects (
    id         uuid PRIMARY KEY,
    user_id    uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name       text NOT NULL CHECK (length(name) BETWEEN 1 AND 100),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX projects_user_idx ON projects (user_id, updated_at DESC);

-- Audit reports (schemas/audit-report.v1.json, metadata only). user_id is
-- denormalized so every read is scoped to the owner in one predicate.
CREATE TABLE reports (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id   uuid NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    user_id      uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    score        smallint NOT NULL CHECK (score BETWEEN 0 AND 100),
    findings     integer NOT NULL CHECK (findings >= 0),
    tool_version text NOT NULL,
    generated_at timestamptz NOT NULL,
    body         jsonb NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX reports_project_idx ON reports (project_id, created_at DESC, id DESC);

CREATE TABLE pack_versions (
    pack_id    text NOT NULL,
    version    text NOT NULL,
    name       text NOT NULL,
    sha256     bytea NOT NULL,
    archive    bytea NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (pack_id, version)
);

-- +goose Down
DROP TABLE pack_versions;
DROP TABLE reports;
DROP TABLE projects;
DROP TABLE api_keys;
DROP TABLE refresh_tokens;
DROP TABLE oauth_identities;
DROP TABLE users;
