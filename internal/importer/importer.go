// Package importer loads the one-shot JSON export written by the Laravel app
// and writes it into a fresh SQLite database.
//
// It is a migration tool, not a feature: docs/import.md is its contract, and
// it is deleted together with the export command after cutover (step 10 of
// docs/REWRITE.md). Every run writes one transaction and prints a report
// proving that nothing was lost or silently changed.
package importer

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/marcelorodrigo/freshguard/internal/auth"
	"github.com/marcelorodrigo/freshguard/internal/ids"
	"github.com/marcelorodrigo/freshguard/internal/store"
)

const (
	// Format is the only export layout this importer understands.
	Format = 1
	// App is the only application a manifest may name.
	App = "freshguard"

	// idChunk bounds the ids one IN (...) clause carries, under SQLite's
	// default limit of 999 bound variables.
	idChunk = 500

	// dateLayout is the only shape batches.expires_at accepts.
	dateLayout = "2006-01-02"
)

// ErrUsersPresent reports a target database that already holds accounts. A
// stray retry must not seed a live install twice, so the run refuses unless the
// operator passes Force.
var ErrUsersPresent = errors.New("importer: database already has users")

// ErrChecksFailed reports a verification that did not add up. The run is rolled
// back; the report says which line failed.
var ErrChecksFailed = errors.New("importer: verification failed")

// Options configures one run.
type Options struct {
	// Dir is the export directory holding manifest.json and the four tables.
	Dir string
	// DryRun writes nothing: the transaction is rolled back and the report is
	// the same one the real run prints.
	DryRun bool
	// Force permits a database that already has users, so a second run over the
	// same file is possible when a cutover needs it.
	Force bool
}

// Manifest is manifest.json: what produced the export and how much it holds.
type Manifest struct {
	Format     int            `json:"format"`
	App        string         `json:"app"`
	AppVersion string         `json:"app_version"`
	ExportedAt string         `json:"exported_at"`
	Tables     map[string]int `json:"tables"`
}

// ID is a primary key decoded from either a JSON string (the uuid tables) or a
// JSON number, which is how the old users table exported its bigint ids.
type ID string

// UnmarshalJSON accepts a string, a number, or null.
func (id *ID) UnmarshalJSON(data []byte) error {
	if bytes.Equal(data, []byte("null")) {
		*id = ""
		return nil
	}

	var text string
	if err := json.Unmarshal(data, &text); err == nil {
		*id = ID(strings.TrimSpace(text))
		return nil
	}

	var number json.Number
	if err := json.Unmarshal(data, &number); err != nil {
		return fmt.Errorf("id: expected a string or a number, got %s", data)
	}
	*id = ID(number.String())

	return nil
}

// User is one account without its password: the exporter writes the hash for
// the record, and the importer ignores it.
type User struct {
	ID        ID     `json:"id"`
	Name      string `json:"name"`
	Email     string `json:"email"`
	IsAdmin   bool   `json:"is_admin"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

// Location is one storage place. ParentID is empty for a root location.
type Location struct {
	ID                   ID      `json:"id"`
	Name                 string  `json:"name"`
	Description          *string `json:"description"`
	ExpirationNotifyDays int     `json:"expiration_notify_days"`
	ParentID             ID      `json:"parent_id"`
	CreatedAt            string  `json:"created_at"`
	UpdatedAt            string  `json:"updated_at"`
}

// Item is one product. Quantity is the old stored column, kept only so the
// report can compare it with the sum of the item's batches.
type Item struct {
	ID          ID       `json:"id"`
	Name        string   `json:"name"`
	Barcode     *string  `json:"barcode"`
	Description *string  `json:"description"`
	Tags        []string `json:"tags"`
	Quantity    int      `json:"quantity"`
	CreatedAt   string   `json:"created_at"`
	UpdatedAt   string   `json:"updated_at"`
}

// Batch is one lot of an item in a location.
type Batch struct {
	ID         ID     `json:"id"`
	ItemID     ID     `json:"item_id"`
	LocationID ID     `json:"location_id"`
	ExpiresAt  string `json:"expires_at"`
	Quantity   int    `json:"quantity"`
	CreatedAt  string `json:"created_at"`
	UpdatedAt  string `json:"updated_at"`
}

// Export is the parsed contents of an export directory.
type Export struct {
	Manifest  Manifest
	Users     []User
	Locations []Location
	Items     []Item
	Batches   []Batch
}

// Load reads and validates the five files of an export directory. The manifest
// is read first, so a directory that is not a format 1 FreshGuard export is
// refused before anything else is parsed.
func Load(dir string) (Export, error) {
	var manifest Manifest
	if err := readJSON(filepath.Join(dir, "manifest.json"), &manifest); err != nil {
		return Export{}, err
	}
	if manifest.Format != Format {
		return Export{}, fmt.Errorf("manifest.json: unsupported format %d, want %d", manifest.Format, Format)
	}
	if !strings.EqualFold(manifest.App, App) {
		return Export{}, fmt.Errorf("manifest.json: app %q, want %q", manifest.App, App)
	}

	export := Export{Manifest: manifest}
	for _, file := range []struct {
		name string
		dest any
	}{
		{"users.json", &export.Users},
		{"locations.json", &export.Locations},
		{"items.json", &export.Items},
		{"batches.json", &export.Batches},
	} {
		if err := readJSON(filepath.Join(dir, file.name), file.dest); err != nil {
			return Export{}, err
		}
	}

	return export, nil
}

// readJSON parses one export file, naming it in the error.
func readJSON(path string, dest any) error {
	body, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read %s: %w", filepath.Base(path), err)
	}
	if err := json.Unmarshal(body, dest); err != nil {
		return fmt.Errorf("parse %s: %w", filepath.Base(path), err)
	}
	return nil
}

// Repairs counts every row and edge the importer had to fix. The report prints
// the non-zero ones, so a run never repairs quietly.
type Repairs struct {
	ParentsCleared  int
	NonPositive     int
	MissingItem     int
	MissingLocation int
	UnusableDate    int
}

// Dropped is the number of batches the run threw away.
func (r Repairs) Dropped() int {
	return r.NonPositive + r.MissingItem + r.MissingLocation + r.UnusableDate
}

// Total is every repair of any kind.
func (r Repairs) Total() int {
	return r.Dropped() + r.ParentsCleared
}

// prepared is the export after validation: the rows that will be written, the
// counts the report compares, and what had to be fixed on the way.
type prepared struct {
	users     []User
	locations []Location
	items     []Item
	batches   []Batch
	tags      []string
	itemTags  map[ID][]string
	// rawTags is how many distinct tag strings the export held, before
	// merging case-insensitively.
	rawTags int
	repairs Repairs
}

// Import loads the export in opts.Dir and writes it into db in one transaction.
// It returns the verification report whether or not every check passed.
func Import(ctx context.Context, db *store.Store, opts Options) (Report, error) {
	export, err := Load(opts.Dir)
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
	if err := tx.Commit(); err != nil {
		return Report{}, fmt.Errorf("commit import: %w", err)
	}
	if err := optimize(ctx, db); err != nil {
		return Report{}, err
	}

	return report, nil
}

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
func prepare(export Export) (prepared, error) {
	if err := validateRows(export); err != nil {
		return prepared{}, err
	}

	prep := prepared{
		users:     append([]User(nil), export.Users...),
		locations: append([]Location(nil), export.Locations...),
		items:     append([]Item(nil), export.Items...),
	}
	prep.tags, prep.itemTags, prep.rawTags = mergeTags(export.Items)
	prep.repairs.ParentsCleared = clearParents(prep.locations)
	prep.batches, prep.repairs = usableBatches(export.Batches, export.Items, export.Locations, prep.repairs)
	normalizeTimestamps(prep.users, prep.locations, prep.items, prep.batches)

	return prep, nil
}

// validateRows refuses an export that cannot be imported at all. Everything
// else is repaired or dropped and counted.
func validateRows(export Export) error {
	for i, user := range export.Users {
		if user.ID == "" || strings.TrimSpace(user.Name) == "" || strings.TrimSpace(user.Email) == "" {
			return fmt.Errorf("users.json[%d]: id, name and email are required", i)
		}
	}
	for i, location := range export.Locations {
		if location.ID == "" || strings.TrimSpace(location.Name) == "" {
			return fmt.Errorf("locations.json[%d]: id and name are required", i)
		}
	}
	for i, item := range export.Items {
		if item.ID == "" || strings.TrimSpace(item.Name) == "" {
			return fmt.Errorf("items.json[%d]: id and name are required", i)
		}
	}
	for i, batch := range export.Batches {
		if batch.ID == "" {
			return fmt.Errorf("batches.json[%d]: id is required", i)
		}
	}
	return nil
}

// mergeTags returns the names to insert (first seen casing wins), the tags each
// item keeps, and the number of distinct raw strings the export held.
func mergeTags(items []Item) ([]string, map[ID][]string, int) {
	raw := make(map[string]struct{})
	merged := make(map[string]string)
	names := make([]string, 0)
	itemTags := make(map[ID][]string, len(items))

	for _, item := range items {
		kept := make(map[string]struct{}, len(item.Tags))
		for _, tag := range item.Tags {
			name := strings.TrimSpace(tag)
			if name == "" {
				continue
			}

			key := strings.ToLower(name)
			raw[name] = struct{}{}
			if _, ok := merged[key]; !ok {
				merged[key] = name
				names = append(names, name)
			}
			if _, ok := kept[key]; ok {
				continue
			}
			kept[key] = struct{}{}
			itemTags[item.ID] = append(itemTags[item.ID], merged[key])
		}
	}

	return names, itemTags, len(raw)
}

// clearParents nulls a parent that does not exist or would form a cycle, and
// reports how many edges it dropped.
func clearParents(locations []Location) int {
	known := make(map[ID]struct{}, len(locations))
	parentOf := make(map[ID]ID, len(locations))
	for _, location := range locations {
		known[location.ID] = struct{}{}
		if location.ParentID != "" {
			parentOf[location.ID] = location.ParentID
		}
	}

	cleared := 0
	for i := range locations {
		location := &locations[i]
		if location.ParentID == "" {
			continue
		}
		if !has(known, location.ParentID) {
			location.ParentID = ""
			cleared++
			continue
		}
		if reachesParent(location.ID, location.ParentID, parentOf) {
			location.ParentID = ""
			cleared++
		}
	}

	return cleared
}

// reachesParent reports whether from's ancestor chain runs into start. The
// visited set keeps a cycle elsewhere in the export from looping forever.
func reachesParent(start, from ID, parentOf map[ID]ID) bool {
	visited := make(map[ID]struct{}, len(parentOf))
	for current := from; current != ""; current = parentOf[current] {
		if current == start {
			return true
		}
		if _, seen := visited[current]; seen {
			return false
		}
		visited[current] = struct{}{}
	}
	return false
}

// usableBatches keeps only the batches the new schema can hold, counting every
// one it drops and why.
func usableBatches(batches []Batch, items []Item, locations []Location, repairs Repairs) ([]Batch, Repairs) {
	itemIDs := make(map[ID]struct{}, len(items))
	for _, item := range items {
		itemIDs[item.ID] = struct{}{}
	}
	locationIDs := make(map[ID]struct{}, len(locations))
	for _, location := range locations {
		locationIDs[location.ID] = struct{}{}
	}

	kept := make([]Batch, 0, len(batches))
	for _, batch := range batches {
		switch {
		case batch.Quantity <= 0:
			repairs.NonPositive++
		case !has(itemIDs, batch.ItemID):
			repairs.MissingItem++
		case !has(locationIDs, batch.LocationID):
			repairs.MissingLocation++
		case !validDate(batch.ExpiresAt):
			repairs.UnusableDate++
		default:
			kept = append(kept, batch)
		}
	}

	return kept, repairs
}

func has(set map[ID]struct{}, id ID) bool {
	_, ok := set[id]
	return ok
}

// validDate reports whether value is a real YYYY-MM-DD date. The GLOB in the
// schema would accept 2026-02-30; only a calendar can refuse it.
func validDate(value string) bool {
	_, err := time.Parse(dateLayout, value)
	return err == nil
}

// normalizeTimestamps rewrites every timestamp as RFC3339 UTC, the shape the
// schema documents. The columns are NOT NULL, so an unparseable created_at
// becomes now and an unparseable updated_at becomes created_at: the row then
// reads as untouched rather than freshly edited.
func normalizeTimestamps(users []User, locations []Location, items []Item, batches []Batch) {
	now := time.Now().UTC().Format(time.RFC3339)

	for i := range users {
		users[i].CreatedAt, users[i].UpdatedAt = normalizePair(users[i].CreatedAt, users[i].UpdatedAt, now)
	}
	for i := range locations {
		locations[i].CreatedAt, locations[i].UpdatedAt = normalizePair(locations[i].CreatedAt, locations[i].UpdatedAt, now)
	}
	for i := range items {
		items[i].CreatedAt, items[i].UpdatedAt = normalizePair(items[i].CreatedAt, items[i].UpdatedAt, now)
	}
	for i := range batches {
		batches[i].CreatedAt, batches[i].UpdatedAt = normalizePair(batches[i].CreatedAt, batches[i].UpdatedAt, now)
	}
}

// normalizePair normalizes created_at and updated_at together, because the
// second falls back to the first.
func normalizePair(createdAt, updatedAt, now string) (string, string) {
	created := timestamp(createdAt, now)
	return created, timestamp(updatedAt, created)
}

// timestamp parses the ISO 8601 the exporter writes, or the MySQL
// "2006-01-02 15:04:05" an old row can still hold, and returns fallback when
// neither parses.
func timestamp(value, fallback string) string {
	value = strings.TrimSpace(value)
	for _, layout := range []string{time.RFC3339, "2006-01-02 15:04:05"} {
		parsed, err := time.Parse(layout, value)
		if err == nil {
			return parsed.UTC().Format(time.RFC3339)
		}
	}
	return fallback
}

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
func insertTags(ctx context.Context, tx *sql.Tx, names []string) (map[string]ID, error) {
	tagIDs := make(map[string]ID, len(names))
	for _, name := range names {
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO tags (id, name) VALUES (?, ?) ON CONFLICT DO NOTHING",
			ids.New(), name); err != nil {
			return nil, fmt.Errorf("insert tag %q: %w", name, err)
		}

		var id string
		if err := tx.QueryRowContext(ctx, "SELECT id FROM tags WHERE name = ?", name).Scan(&id); err != nil {
			return nil, fmt.Errorf("resolve tag %q: %w", name, err)
		}
		tagIDs[strings.ToLower(name)] = ID(id)
	}
	return tagIDs, nil
}

// insertLocations writes every location as a root first, then sets the parents
// that survived the cycle check in a second pass, when all rows exist.
func insertLocations(ctx context.Context, tx *sql.Tx, locations []Location) error {
	for _, location := range locations {
		if _, err := tx.ExecContext(ctx, `INSERT INTO locations
			(id, name, description, expiration_notify_days, parent_id, created_at, updated_at)
			VALUES (?, ?, ?, ?, NULL, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
				name = excluded.name,
				description = excluded.description,
				expiration_notify_days = excluded.expiration_notify_days,
				parent_id = NULL,
				created_at = excluded.created_at,
				updated_at = excluded.updated_at`,
			string(location.ID), location.Name, location.Description,
			location.ExpirationNotifyDays, location.CreatedAt, location.UpdatedAt); err != nil {
			return fmt.Errorf("insert location %s: %w", location.ID, err)
		}
	}

	for _, location := range locations {
		if location.ParentID == "" {
			continue
		}
		if _, err := tx.ExecContext(ctx,
			"UPDATE locations SET parent_id = ? WHERE id = ?",
			string(location.ParentID), string(location.ID)); err != nil {
			return fmt.Errorf("set parent of location %s: %w", location.ID, err)
		}
	}

	return nil
}

// insertUsers writes the accounts. A retry leaves the hash and the must_reset
// flag alone, so an account that already reset its password keeps it.
func insertUsers(ctx context.Context, tx *sql.Tx, users []User, hashes []string) error {
	for i, user := range users {
		if _, err := tx.ExecContext(ctx, `INSERT INTO users
			(id, name, email, password_hash, is_admin, must_reset, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, 1, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
				name = excluded.name,
				email = excluded.email,
				is_admin = excluded.is_admin,
				created_at = excluded.created_at,
				updated_at = excluded.updated_at`,
			string(user.ID), user.Name, user.Email, hashes[i], user.IsAdmin,
			user.CreatedAt, user.UpdatedAt); err != nil {
			return fmt.Errorf("insert user %s: %w", user.Email, err)
		}
	}
	return nil
}

func insertItems(ctx context.Context, tx *sql.Tx, items []Item) error {
	for _, item := range items {
		if _, err := tx.ExecContext(ctx, `INSERT INTO items
			(id, name, barcode, description, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
				name = excluded.name,
				barcode = excluded.barcode,
				description = excluded.description,
				created_at = excluded.created_at,
				updated_at = excluded.updated_at`,
			string(item.ID), item.Name, item.Barcode, item.Description,
			item.CreatedAt, item.UpdatedAt); err != nil {
			return fmt.Errorf("insert item %s: %w", item.ID, err)
		}
	}
	return nil
}

func insertItemTags(ctx context.Context, tx *sql.Tx, items []Item, itemTags map[ID][]string, tagIDs map[string]ID) error {
	for _, item := range items {
		for _, name := range itemTags[item.ID] {
			tagID, ok := tagIDs[strings.ToLower(name)]
			if !ok {
				return fmt.Errorf("item %s: tag %q was not inserted", item.ID, name)
			}
			if _, err := tx.ExecContext(ctx,
				"INSERT INTO item_tags (item_id, tag_id) VALUES (?, ?) ON CONFLICT DO NOTHING",
				string(item.ID), string(tagID)); err != nil {
				return fmt.Errorf("tag item %s with %q: %w", item.ID, name, err)
			}
		}
	}
	return nil
}

func insertBatches(ctx context.Context, tx *sql.Tx, batches []Batch) error {
	for _, batch := range batches {
		if _, err := tx.ExecContext(ctx, `INSERT INTO batches
			(id, item_id, location_id, expires_at, quantity, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
				item_id = excluded.item_id,
				location_id = excluded.location_id,
				expires_at = excluded.expires_at,
				quantity = excluded.quantity,
				created_at = excluded.created_at,
				updated_at = excluded.updated_at`,
			string(batch.ID), string(batch.ItemID), string(batch.LocationID),
			batch.ExpiresAt, batch.Quantity, batch.CreatedAt, batch.UpdatedAt); err != nil {
			return fmt.Errorf("insert batch %s: %w", batch.ID, err)
		}
	}
	return nil
}

// verify reads the written rows back inside the open transaction and builds the
// report. It never trusts the insert count alone: every check re-reads.
func verify(ctx context.Context, tx *sql.Tx, export Export, prep prepared) (Report, error) {
	users, err := presentIDs(ctx, tx, "users", userIDs(export.Users))
	if err != nil {
		return Report{}, err
	}
	locations, err := presentIDs(ctx, tx, "locations", locationIDs(export.Locations))
	if err != nil {
		return Report{}, err
	}
	items, err := presentIDs(ctx, tx, "items", itemIDs(export.Items))
	if err != nil {
		return Report{}, err
	}
	tags, err := countTagNames(ctx, tx, prep.tags)
	if err != nil {
		return Report{}, err
	}
	batches, err := presentIDs(ctx, tx, "batches", batchIDs(prep.batches))
	if err != nil {
		return Report{}, err
	}

	report := Report{
		Tables: []TableReport{
			{Name: "users", Exported: export.Manifest.Tables["users"], Imported: users},
			{Name: "locations", Exported: export.Manifest.Tables["locations"], Imported: locations},
			{Name: "items", Exported: export.Manifest.Tables["items"], Imported: items},
			{Name: "tags", Exported: prep.rawTags, Imported: tags, Dropped: prep.rawTags - len(prep.tags)},
			{Name: "batches", Exported: export.Manifest.Tables["batches"], Imported: batches, Dropped: prep.repairs.Dropped()},
		},
		Repairs: prep.repairs,
	}
	if report.Quantity, err = quantityCheck(ctx, tx, export.Items); err != nil {
		return Report{}, err
	}
	if report.Orphans, err = orphanCheck(ctx, tx); err != nil {
		return Report{}, err
	}
	if report.Locations, err = locationsCheck(ctx, tx, export.Locations, prep.batches); err != nil {
		return Report{}, err
	}

	return report, nil
}

// presentIDs counts how many of ids exist in table, in chunks small enough for
// one IN (...) clause.
func presentIDs(ctx context.Context, tx *sql.Tx, table string, ids []string) (int, error) {
	total := 0
	for start := 0; start < len(ids); start += idChunk {
		end := min(start+idChunk, len(ids))
		query := "SELECT COUNT(*) FROM " + table + " WHERE id IN (" + placeholders(end-start) + ")"

		var found int
		if err := tx.QueryRowContext(ctx, query, stringsToAny(ids[start:end])...).Scan(&found); err != nil {
			return 0, fmt.Errorf("count %s by id: %w", table, err)
		}
		total += found
	}
	return total, nil
}

// countTagNames counts the merged tags that are in the database.
func countTagNames(ctx context.Context, tx *sql.Tx, names []string) (int, error) {
	found := 0
	for _, name := range names {
		var exists int
		if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM tags WHERE name = ?", name).Scan(&exists); err != nil {
			return 0, fmt.Errorf("count tag %q: %w", name, err)
		}
		found += exists
	}
	return found, nil
}

func placeholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

func stringsToAny(values []string) []any {
	args := make([]any, len(values))
	for i, value := range values {
		args[i] = value
	}
	return args
}

// quantityCheck compares the old stored quantity of every item with the sum of
// its batches. Drift is reported, never corrected.
func quantityCheck(ctx context.Context, tx *sql.Tx, items []Item) (QuantityReport, error) {
	rows, err := tx.QueryContext(ctx,
		"SELECT item_id, COALESCE(SUM(quantity), 0) FROM batches GROUP BY item_id")
	if err != nil {
		return QuantityReport{}, fmt.Errorf("sum batches per item: %w", err)
	}
	defer func() { _ = rows.Close() }()

	sums := make(map[ID]int)
	for rows.Next() {
		var (
			itemID ID
			sum    int
		)
		if err := rows.Scan(&itemID, &sum); err != nil {
			return QuantityReport{}, fmt.Errorf("scan batch sum: %w", err)
		}
		sums[itemID] = sum
	}
	if err := rows.Err(); err != nil {
		return QuantityReport{}, fmt.Errorf("read batch sums: %w", err)
	}

	report := QuantityReport{Checked: len(items)}
	for _, item := range items {
		if sums[item.ID] == item.Quantity {
			continue
		}
		report.Mismatches = append(report.Mismatches, QuantityMismatch{
			ItemID:   string(item.ID),
			ItemName: item.Name,
			Exported: item.Quantity,
			Imported: sums[item.ID],
		})
	}

	return report, nil
}

// orphanCheck looks for rows that point nowhere, and for items with no stock.
func orphanCheck(ctx context.Context, tx *sql.Tx) ([]OrphanReport, error) {
	checks := []struct {
		name   string
		query  string
		inform bool
	}{
		{
			name:  "batches without item",
			query: "SELECT COUNT(*) FROM batches b WHERE NOT EXISTS (SELECT 1 FROM items i WHERE i.id = b.item_id)",
		},
		{
			name:  "batches without location",
			query: "SELECT COUNT(*) FROM batches b WHERE NOT EXISTS (SELECT 1 FROM locations l WHERE l.id = b.location_id)",
		},
		{
			name:   "items without batches",
			query:  "SELECT COUNT(*) FROM items i WHERE NOT EXISTS (SELECT 1 FROM batches b WHERE b.item_id = i.id)",
			inform: true,
		},
	}

	reports := make([]OrphanReport, 0, len(checks))
	for _, check := range checks {
		var count int
		if err := tx.QueryRowContext(ctx, check.query).Scan(&count); err != nil {
			return nil, fmt.Errorf("count %s: %w", check.name, err)
		}
		reports = append(reports, OrphanReport{Name: check.name, Count: count, Inform: check.inform})
	}

	return reports, nil
}

// locationsCheck compares each location's exported batch count with the batches
// that landed under it.
func locationsCheck(ctx context.Context, tx *sql.Tx, locations []Location, batches []Batch) ([]LocationReport, error) {
	exported := make(map[ID]int, len(locations))
	idsByLocation := make(map[ID][]string, len(locations))
	for _, batch := range batches {
		exported[batch.LocationID]++
		idsByLocation[batch.LocationID] = append(idsByLocation[batch.LocationID], string(batch.ID))
	}

	imported := make(map[ID]int, len(locations))
	for locationID, ids := range idsByLocation {
		count, err := presentIDs(ctx, tx, "batches", ids)
		if err != nil {
			return nil, err
		}
		imported[locationID] = count
	}

	return locationReports(locations, exported, imported), nil
}

func userIDs(users []User) []string {
	ids := make([]string, len(users))
	for i, user := range users {
		ids[i] = string(user.ID)
	}
	return ids
}

func locationIDs(locations []Location) []string {
	ids := make([]string, len(locations))
	for i, location := range locations {
		ids[i] = string(location.ID)
	}
	return ids
}

func itemIDs(items []Item) []string {
	ids := make([]string, len(items))
	for i, item := range items {
		ids[i] = string(item.ID)
	}
	return ids
}

func batchIDs(batches []Batch) []string {
	ids := make([]string, len(batches))
	for i, batch := range batches {
		ids[i] = string(batch.ID)
	}
	return ids
}
