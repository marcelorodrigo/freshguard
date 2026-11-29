package importer

import (
	"context"
	"errors"
)

// ErrSourceUnavailable reports a source that could not be read at all: a
// database that refuses the connection or lacks a table. It is separate from a
// malformed export, so the caller can tell "wrong host" from "wrong file".
var ErrSourceUnavailable = errors.New("importer: source unavailable")

// Source produces the export to import. There are two: Files for the JSON an
// export directory holds, and MySQL for reading the Laravel database directly
// on a host where no shell can run the export command.
type Source interface {
	Export(ctx context.Context) (Export, error)
}

// Files reads the five files written by php artisan freshguard:export.
type Files struct {
	// Dir is the directory holding manifest.json and the four table files.
	Dir string
}

// Export parses the directory, refusing anything that is not a format 1
// FreshGuard export.
func (f Files) Export(context.Context) (Export, error) {
	return Load(f.Dir)
}
