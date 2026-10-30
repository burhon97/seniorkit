-- name: UpsertPackVersion :exec
INSERT INTO pack_versions (pack_id, version, name, sha256, archive) VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (pack_id, version) DO UPDATE SET name = EXCLUDED.name, sha256 = EXCLUDED.sha256, archive = EXCLUDED.archive;

-- name: ListPackVersions :many
SELECT pack_id, version, name, sha256, created_at FROM pack_versions ORDER BY pack_id, created_at DESC, version DESC;

-- name: GetPackVersion :one
SELECT * FROM pack_versions WHERE pack_id = $1 AND version = $2;
