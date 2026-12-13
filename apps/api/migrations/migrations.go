// Package migrations embeds the API's SQL migrations (goose format).
// Rules: see README.md in this directory.
package migrations

import "embed"

// FS holds every *.sql migration, applied in version order by `api migrate`.
//
//go:embed *.sql
var FS embed.FS
