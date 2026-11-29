// Package importer loads the one-shot JSON export written by the Laravel app
// and writes it into a fresh SQLite database.
//
// It is a migration tool, not a feature: docs/import.md is its contract, and
// it is deleted together with the export command after cutover (step 10 of
// docs/REWRITE.md). Every run writes one transaction and prints a report
// proving that nothing was lost or silently changed.
package importer

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/marcelorodrigo/freshguard/internal/auth"
	"github.com/marcelorodrigo/freshguard/internal/ids"
	"github.com/marcelorodrigo/freshguard/internal/store"
)

const (
	// Format is the only export layout this importer understands.
	Format = 1
	// App is the only application a manifest may name.
	App = "freshguard"

	// dateLayout is the only shape batches.expires_at accepts.
	dateLayout = "2006-01-02"
)

// ErrUsersPresent reports a target database that already holds accounts. A
// stray retry must not seed a live install twice, so the run refuses unless the
// operator passes Force.
var ErrUsersPresent = errors.New("importer: database already has users")

// ErrChecksFailed reports a verification that did not add up. The run is rolled
// back; the report says which line failed.

// ErrChecksFailed reports a verification that did not add up. The run is rolled
// back; the report says which line failed.
var ErrChecksFailed = errors.New("importer: verification failed")

// ErrMaintenance reports housekeeping (PRAGMA optimize, the WAL checkpoint) that
// failed *after* the data was committed. The import itself succeeded, so the
// caller keeps the report and says the maintenance failed; it must not treat
// the run as lost.
var ErrMaintenance = errors.New("importer: maintenance failed after commit")

// Options configures one run.

// Options configures one run.
type Options struct {
	// DryRun writes nothing: the transaction is rolled back and the report is
	// the same one the real run prints.
	DryRun bool
	// Force permits a database that already has users, so a second run over the
	// same file is possible when a cutover needs it.
	Force bool
	// BeforeCommit runs inside the import transaction once every row is written
	// and verified. Returning an error rolls the whole run back, so a caller
	// that must leave a way back in — the migration screen's reset links —
	// can never end up with a committed database it cannot enter. A dry run
	// never calls it.
	BeforeCommit func(ctx context.Context, tx *sql.Tx, users []User) error
}

// Manifest is manifest.json: what produced the export and how much it holds.

// Import loads the export from src and writes it into db in one transaction.
// It returns the verification report whether or not every check passed.
func Import(ctx context.Context, db *store.Store, src Source, opts Options) (Report, error) {
	export, err := src.Export(ctx)
	if err != nil {
		return Report{}, err
	}

	prep, err := prepare(export)
	if err != nil {
		return Report{}, err
	}

	hashes, err := unusableHashes(prep.users)
	if err != nil {
		return Report{}, err
	}

	tx, err := db.Writer().BeginTx(ctx, nil)
	if err != nil {
		return Report{}, fmt.Errorf("begin import: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// Inside the transaction, so a user created between the check and the
	// write cannot slip past it.
	if err := ensureImportable(ctx, tx, opts.Force); err != nil {
		return Report{}, err
	}

	if err := write(ctx, tx, prep, hashes); err != nil {
		return Report{}, err
	}

	report, err := verify(ctx, tx, export, prep)
	if err != nil {
		return Report{}, err
	}

	if opts.DryRun {
		return report, nil
	}
	if !report.OK() {
		return report, ErrChecksFailed
	}
	if opts.BeforeCommit != nil {
		if err := opts.BeforeCommit(ctx, tx, prep.users); err != nil {
			return report, err
		}
	}
	if err := tx.Commit(); err != nil {
		return Report{}, fmt.Errorf("commit import: %w", err)
	}
	if err := optimize(ctx, db); err != nil {
		// The rows are committed; only the housekeeping failed.
		return report, fmt.Errorf("%w: %v", ErrMaintenance, err)
	}

	return report, nil
}

// ensureImportable refuses a database that already holds accounts unless the
// operator forced the run.

// ensureImportable refuses a database that already holds accounts unless the
// operator forced the run.
func ensureImportable(ctx context.Context, tx *sql.Tx, force bool) error {
	var users int
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM users").Scan(&users); err != nil {
		return fmt.Errorf("count users: %w", err)
	}
	if users > 0 && !force {
		return fmt.Errorf("%w (%d); re-run with --force to import anyway", ErrUsersPresent, users)
	}
	return nil
}

// unusableHashes gives every imported account a well-formed argon2id hash of a
// value nobody knows. The exported hash is deliberately not imported, and
// must_reset makes the reset link the way in.

// unusableHashes gives every imported account a well-formed argon2id hash of a
// value nobody knows. The exported hash is deliberately not imported, and
// must_reset makes the reset link the way in.
func unusableHashes(users []User) ([]string, error) {
	hashes := make([]string, len(users))
	for i := range users {
		hash, err := auth.HashPassword(ids.New())
		if err != nil {
			return nil, fmt.Errorf("hash password for %s: %w", users[i].Email, err)
		}
		hashes[i] = hash
	}
	return hashes, nil
}

// optimize brings the file back to its steady state after a large write.

// optimize brings the file back to its steady state after a large write.
func optimize(ctx context.Context, db *store.Store) error {
	if err := db.Optimize(ctx); err != nil {
		return err
	}
	if _, err := db.Writer().ExecContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)"); err != nil {
		return fmt.Errorf("checkpoint database: %w", err)
	}
	return nil
}

// prepare validates the export and decides what will be written.

// write inserts the prepared rows in foreign key order.
func write(ctx context.Context, tx *sql.Tx, prep prepared, hashes []string) error {
	tagIDs, err := insertTags(ctx, tx, prep.tags)
	if err != nil {
		return err
	}
	if err := insertLocations(ctx, tx, prep.locations); err != nil {
		return err
	}
	if err := insertUsers(ctx, tx, prep.users, hashes); err != nil {
		return err
	}
	if err := insertItems(ctx, tx, prep.items); err != nil {
		return err
	}
	if err := insertItemTags(ctx, tx, prep.items, prep.itemTags, tagIDs); err != nil {
		return err
	}
	return insertBatches(ctx, tx, prep.batches)
}

// insertTags writes the merged tag names and returns their ids by lower-cased
// name. A retry finds the existing row instead of failing on the unique name.
