// Package migrations embeds the SQL files that create and change the database
// schema. Files are applied in the order of their names and never edited after
// a release; a change needs a new file.
package migrations

import "embed"

// Files contains all migrations.
//
//go:embed *.sql
var Files embed.FS
