package migrations

import "embed"

//go:embed *.sql admin/*.sql
var Files embed.FS
