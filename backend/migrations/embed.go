// Package migrations embeds the goose SQL migrations so the migrate binary
// always ships with the schema it was built for.
package migrations

import "embed"

// FS holds every *.sql migration in this directory.
//
//go:embed *.sql
var FS embed.FS
