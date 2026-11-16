CREATE TABLE notes (
    id BIGSERIAL PRIMARY KEY,
    owner TEXT NOT NULL,
    title VARCHAR(200) NOT NULL,
    body TEXT NOT NULL,
    version BIGINT NOT NULL DEFAULT 0
);
CREATE INDEX notes_owner_idx ON notes (owner);
