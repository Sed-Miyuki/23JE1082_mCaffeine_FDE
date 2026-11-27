package migrations

import "embed"

// Files embeds all versioned SQL migration files into the binary.
//
//go:embed *.sql
var Files embed.FS
