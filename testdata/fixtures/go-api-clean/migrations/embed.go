// Package migrations embeds the goose migrations.
package migrations

import (
	"embed"

	_ "github.com/pressly/goose/v3" // migration runner, wired in cmd/migrate in a real app
)

// FS holds the SQL migrations.
//
//go:embed *.sql
var FS embed.FS
