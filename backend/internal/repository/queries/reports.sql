-- name: UpsertProject :one
-- A project id owned by another user is never attached: the WHERE makes the
-- upsert return no row, which the service reports as a conflict.
INSERT INTO projects (id, user_id, name) VALUES ($1, $2, $3)
ON CONFLICT (id) DO UPDATE SET name = EXCLUDED.name, updated_at = now()
WHERE projects.user_id = EXCLUDED.user_id
RETURNING *;

-- name: CreateReport :one
INSERT INTO reports (project_id, user_id, score, findings, tool_version, generated_at, body)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING id, project_id, score, findings, tool_version, generated_at, created_at;

-- name: ListProjects :many
-- latest_score is -1 (and latest_report_id/latest_report_at meaningless) for a
-- project with no reports yet. recent_scores holds up to the last 5 scores,
-- oldest first, for the dashboard trend.
SELECT p.id, p.name, p.created_at, p.updated_at,
       COALESCE(r.score, -1)::smallint AS latest_score,
       COALESCE(r.id, '00000000-0000-0000-0000-000000000000')::uuid AS latest_report_id,
       COALESCE(r.created_at, p.created_at)::timestamptz AS latest_report_at,
       ARRAY(
           SELECT t.score FROM (
               SELECT score, created_at, id FROM reports
               WHERE project_id = p.id ORDER BY created_at DESC, id DESC LIMIT 5
           ) t ORDER BY t.created_at, t.id
       )::smallint[] AS recent_scores,
       (SELECT count(*) FROM reports c WHERE c.project_id = p.id)::bigint AS report_count
FROM projects p
LEFT JOIN LATERAL (
    SELECT id, score, created_at FROM reports WHERE project_id = p.id ORDER BY created_at DESC, id DESC LIMIT 1
) r ON true
WHERE p.user_id = $1
ORDER BY p.updated_at DESC, p.id DESC;

-- name: GetProject :one
SELECT * FROM projects WHERE id = $1 AND user_id = $2;

-- name: ListReports :many
-- Keyset pagination, newest first. Pass the last row's (created_at, id) as the cursor.
SELECT id, project_id, score, findings, tool_version, generated_at, created_at
FROM reports
WHERE project_id = sqlc.arg(project_id) AND user_id = sqlc.arg(user_id)
  AND (sqlc.narg(cursor_at)::timestamptz IS NULL OR (created_at, id) < (sqlc.narg(cursor_at)::timestamptz, sqlc.narg(cursor_id)::uuid))
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(page_size);

-- name: GetReport :one
SELECT * FROM reports WHERE id = $1 AND user_id = $2;
