package service

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/burhon97/senior-kit/backend/internal/auth"
	"github.com/burhon97/senior-kit/backend/internal/reportschema"
	"github.com/burhon97/senior-kit/backend/internal/repository/db"
)

// CreateAPIKey creates a key; the plaintext is returned only here.
func (s *Service) CreateAPIKey(ctx context.Context, user uuid.UUID, name string) (db.CreateAPIKeyRow, string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return db.CreateAPIKeyRow{}, "", &ValidationError{Fields: []FieldError{{"name", "must not be blank"}}}
	}
	key, prefix, err := auth.NewAPIKey()
	if err != nil {
		return db.CreateAPIKeyRow{}, "", err
	}
	row, err := s.q.CreateAPIKey(ctx, db.CreateAPIKeyParams{UserID: user, Name: name, Prefix: prefix, KeyHash: auth.HashToken(key)})
	return row, key, err
}

// ListAPIKeys lists a user's keys.
func (s *Service) ListAPIKeys(ctx context.Context, user uuid.UUID) ([]db.ListAPIKeysRow, error) {
	return s.q.ListAPIKeys(ctx, user)
}

// RevokeAPIKey revokes one of the user's keys; another user's key is not found.
func (s *Service) RevokeAPIKey(ctx context.Context, user, id uuid.UUID) error {
	n, err := s.q.RevokeAPIKey(ctx, db.RevokeAPIKeyParams{ID: id, UserID: user})
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// AuthenticateAPIKey returns the user of an active key.
func (s *Service) AuthenticateAPIKey(ctx context.Context, key string) (uuid.UUID, error) {
	if !auth.IsAPIKey(key) {
		return uuid.Nil, ErrUnauthorized
	}
	hash := auth.HashToken(key)
	row, err := s.q.GetActiveAPIKey(ctx, hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, ErrUnauthorized
	}
	if err != nil {
		return uuid.Nil, err
	}
	if subtle.ConstantTimeCompare(row.KeyHash, hash) != 1 {
		return uuid.Nil, ErrUnauthorized
	}
	if err := s.q.TouchAPIKey(ctx, row.ID); err != nil {
		s.log.WarnContext(ctx, "record api key use", "err", err)
	}
	return row.UserID, nil
}

// UploadReport validates and stores a report, creating the project on its
// first upload.
func (s *Service) UploadReport(ctx context.Context, user, project uuid.UUID, name string, report []byte) (db.CreateReportRow, error) {
	if err := reportschema.Validate(report); err != nil {
		var se *reportschema.Error
		if errors.As(err, &se) {
			ve := &ValidationError{}
			for _, f := range se.Fields {
				ve.Fields = append(ve.Fields, FieldError{Field: "report" + f.Field, Message: f.Message})
			}
			return db.CreateReportRow{}, ve
		}
		return db.CreateReportRow{}, err
	}
	sum, err := reportschema.Summarize(report)
	if err != nil {
		return db.CreateReportRow{}, err
	}
	generated, err := time.Parse(time.RFC3339, sum.GeneratedAt)
	if err != nil {
		return db.CreateReportRow{}, &ValidationError{Fields: []FieldError{{"report/generatedAt", "must be RFC 3339"}}}
	}
	var out db.CreateReportRow
	err = s.tx(ctx, func(q *db.Queries) error {
		if _, err := q.UpsertProject(ctx, db.UpsertProjectParams{ID: project, UserID: user, Name: strings.TrimSpace(name)}); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrProjectConflict
			}
			return err
		}
		out, err = q.CreateReport(ctx, db.CreateReportParams{
			ProjectID: project, UserID: user, Score: int16(sum.Score), Findings: int32(sum.Findings), //nolint:gosec // G115: bounded by the schema (0-100, <= 2000)
			ToolVersion: sum.ToolVersion, GeneratedAt: generated, Body: report,
		})
		return err
	})
	return out, err
}

// ListProjects lists a user's projects.
func (s *Service) ListProjects(ctx context.Context, user uuid.UUID) ([]db.ListProjectsRow, error) {
	return s.q.ListProjects(ctx, user)
}

// Page is one page of a project's reports.
type Page struct {
	Items      []db.ListReportsRow
	NextCursor string
}

// ListReports pages through a project's reports, newest first.
func (s *Service) ListReports(ctx context.Context, user, project uuid.UUID, cursor string, limit int) (*Page, error) {
	if _, err := s.q.GetProject(ctx, db.GetProjectParams{ID: project, UserID: user}); err != nil {
		return nil, notFound(err)
	}
	p := db.ListReportsParams{ProjectID: project, UserID: user, PageSize: int32(limit + 1)} //nolint:gosec // G115: limit <= 100 (validated)
	if cursor != "" {
		at, id, err := decodeCursor(cursor)
		if err != nil {
			return nil, &ValidationError{Fields: []FieldError{{"cursor", "invalid"}}}
		}
		p.CursorAt, p.CursorID = &at, uuid.NullUUID{UUID: id, Valid: true}
	}
	rows, err := s.q.ListReports(ctx, p)
	if err != nil {
		return nil, err
	}
	page := &Page{Items: rows}
	if len(rows) > limit {
		page.Items = rows[:limit]
		last := page.Items[limit-1]
		page.NextCursor = encodeCursor(last.CreatedAt, last.ID)
	}
	return page, nil
}

func encodeCursor(at time.Time, id uuid.UUID) string {
	return base64.RawURLEncoding.EncodeToString([]byte(at.UTC().Format(time.RFC3339Nano) + "|" + id.String()))
}

func decodeCursor(c string) (time.Time, uuid.UUID, error) {
	raw, err := base64.RawURLEncoding.DecodeString(c)
	if err != nil {
		return time.Time{}, uuid.Nil, err
	}
	ts, idStr, ok := strings.Cut(string(raw), "|")
	if !ok {
		return time.Time{}, uuid.Nil, errors.New("malformed cursor")
	}
	at, err := time.Parse(time.RFC3339Nano, ts)
	if err != nil {
		return time.Time{}, uuid.Nil, err
	}
	id, err := uuid.Parse(idStr)
	return at, id, err
}

// GetReport returns one of the user's reports.
func (s *Service) GetReport(ctx context.Context, user, id uuid.UUID) (db.Report, error) {
	r, err := s.q.GetReport(ctx, db.GetReportParams{ID: id, UserID: user})
	return r, notFound(err)
}

// SeedPacks publishes every pack in fsys (one directory with a pack.yaml
// per pack) as a deterministic .tar.gz. Re-running is idempotent.
func (s *Service) SeedPacks(ctx context.Context, fsys fs.FS) (int, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return 0, err
	}
	n := 0
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		manifest, err := fs.ReadFile(fsys, path.Join(e.Name(), "pack.yaml"))
		if err != nil {
			continue // not a pack (e.g. schema/)
		}
		version, name := yamlField(manifest, "version"), yamlField(manifest, "name")
		if version == "" {
			return n, fmt.Errorf("pack %s: no version", e.Name())
		}
		archive, err := tarGz(fsys, e.Name())
		if err != nil {
			return n, fmt.Errorf("pack %s: %w", e.Name(), err)
		}
		sum := sha256.Sum256(archive)
		if err := s.q.UpsertPackVersion(ctx, db.UpsertPackVersionParams{PackID: e.Name(), Version: version, Name: name, Sha256: sum[:], Archive: archive}); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// yamlField reads a top-level scalar from a pack manifest without a YAML
// dependency; pack.yaml is validated by the CLI's schema anyway.
func yamlField(doc []byte, key string) string {
	for _, line := range strings.Split(string(doc), "\n") {
		if v, ok := strings.CutPrefix(line, key+":"); ok {
			return strings.Trim(strings.TrimSpace(v), `"'`)
		}
	}
	return ""
}

// tarGz archives dir deterministically: sorted entries, fixed times and modes.
func tarGz(fsys fs.FS, dir string) ([]byte, error) {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	err := fs.WalkDir(fsys, dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(fsys, p)
		if err != nil {
			return err
		}
		hdr := &tar.Header{Name: p, Mode: 0o644, Size: int64(len(data)), ModTime: time.Unix(0, 0).UTC(), Format: tar.FormatPAX}
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		_, err = tw.Write(data)
		return err
	})
	if err != nil {
		return nil, err
	}
	if err := tw.Close(); err != nil {
		return nil, err
	}
	if err := gz.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// ListPackVersions lists every published pack version, newest first per pack.
func (s *Service) ListPackVersions(ctx context.Context) ([]db.ListPackVersionsRow, error) {
	return s.q.ListPackVersions(ctx)
}

// GetPackVersion returns one archive.
func (s *Service) GetPackVersion(ctx context.Context, id, version string) (db.PackVersion, error) {
	p, err := s.q.GetPackVersion(ctx, db.GetPackVersionParams{PackID: id, Version: version})
	return p, notFound(err)
}
