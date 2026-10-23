// Package migrations embeds the versioned SQL files so the api binary can apply
// them without shipping loose files.
package migrations

import "embed"

// FS contains every NNNN_*.sql migration, applied in lexical order.
//
//go:embed *.sql
var FS embed.FS
