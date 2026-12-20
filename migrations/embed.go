// Package migrations embeds the forward-only SQL migrations (docs/conventions.md, Data rules).
package migrations

import "embed"

// FS holds the numbered *.sql files.
//
//go:embed *.sql
var FS embed.FS
