// Package migrations embeds the SQL migration scripts of the ledger. The files
// in this directory are the only copy: internal/store reads them from here.
package migrations

import "embed"

// Files holds the numbered migration pairs and the legacy upgrade scripts.
//
//go:embed *.sql legacy/*.sql
var Files embed.FS
