package importer

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
)

// timestampLayout is Carbon's toIso8601String(), which is what the artisan
// export writes. Formatting the database's timestamps the same way makes a
// database read and a file read store identical bytes.
const timestampLayout = "2006-01-02T15:04:05+00:00"

const (
	// sourceConnectTimeout bounds the dial so a wrong host fails in a browser
	// request rather than hanging it.
	sourceConnectTimeout = 10 * time.Second
	// sourceReadTimeout bounds one table read; a household database is small,
	// and a stalled packet must not hold the request open forever.
	sourceReadTimeout = 60 * time.Second
)

// MySQL reads the four tables straight out of the Laravel database. It exists
// because the production install is hosted where no shell can run
// `php artisan freshguard:export`: the migration screen hands it credentials
// instead of files, and the rest of the pipeline is unchanged.
//
// Every statement runs inside one read-only transaction, so the four tables are
// read from a single snapshot and nothing can be written.
type MySQL struct {
	// Host and Port are the database's address, as reachable from the server
	// container.
	Host string
	// Port is the database's port; zero means 3306.
	Port int
	// Database is the schema holding the Laravel tables.
	Database string
	// Username and Password are the credentials. They are never logged.
	Username string
	Password string

	// open overrides the driver in tests, which run the same SQL against an
	// in-memory stand-in holding the Laravel column shapes. Nil opens MySQL.
	open func(ctx context.Context, dsn string) (*sql.DB, error)
}

// Export reads the four tables and presents them as the export a file would
// have produced.
func (m MySQL) Export(ctx context.Context) (Export, error) {
	db, err := m.connect(ctx)
	if err != nil {
		return Export{}, err
	}
	defer func() { _ = db.Close() }()

	// REPEATABLE READ is stated rather than inherited: the four tables must come
	// from one snapshot whatever the server's default is.
	tx, err := db.BeginTx(ctx, &sql.TxOptions{
		Isolation: sql.LevelRepeatableRead,
		ReadOnly:  true,
	})
	if err != nil {
		return Export{}, fmt.Errorf("%w: begin read-only transaction: %v", ErrSourceUnavailable, err)
	}
	defer func() { _ = tx.Rollback() }()

	export := Export{Manifest: Manifest{
		Format:     Format,
		App:        App,
		AppVersion: "laravel",
		ExportedAt: time.Now().UTC().Format(time.RFC3339),
		Tables:     make(map[string]int, 5),
	}}

	if export.Users, err = readUsers(ctx, tx); err != nil {
		return Export{}, err
	}
	if export.Locations, err = readLocations(ctx, tx); err != nil {
		return Export{}, err
	}
	if export.Items, err = readItems(ctx, tx); err != nil {
		return Export{}, err
	}
	if export.Batches, err = readBatches(ctx, tx); err != nil {
		return Export{}, err
	}

	export.Manifest.Tables["users"] = len(export.Users)
	export.Manifest.Tables["locations"] = len(export.Locations)
	export.Manifest.Tables["items"] = len(export.Items)
	export.Manifest.Tables["batches"] = len(export.Batches)
	export.Manifest.Tables["tags"] = distinctTags(export.Items)

	return export, nil
}

// connect opens the driver, translating both the dial and the first query
// failure into ErrSourceUnavailable.
func (m MySQL) connect(ctx context.Context) (*sql.DB, error) {
	dsn := m.dsn()
	open := m.open
	if open == nil {
		open = openMySQL
	}

	db, err := open(ctx, dsn)
	if err != nil {
		return nil, fmt.Errorf("%w: %s", ErrSourceUnavailable, m.redact(err.Error()))
	}

	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("%w: %s", ErrSourceUnavailable, m.redact(err.Error()))
	}

	return db, nil
}

// redact keeps the password out of an error that travels to a browser. A
// driver is free to echo part of what it was given, so nothing leaves here
// without the credential removed.
func (m MySQL) redact(message string) string {
	if m.Password == "" {
		return message
	}

	return strings.ReplaceAll(message, m.Password, "***")
}

// dsn builds the connection string through the driver's own encoder, so a
// password holding a colon, an at sign or a slash needs no escaping here.
func (m MySQL) dsn() string {
	port := m.Port
	if port == 0 {
		port = 3306
	}

	cfg := mysql.NewConfig()
	cfg.User = m.Username
	cfg.Passwd = m.Password
	cfg.Net = "tcp"
	cfg.Addr = net.JoinHostPort(m.Host, strconv.Itoa(port))
	cfg.DBName = m.Database
	cfg.ParseTime = true
	cfg.Loc = time.UTC
	cfg.Timeout = sourceConnectTimeout
	cfg.ReadTimeout = sourceReadTimeout

	return cfg.FormatDSN()
}

func openMySQL(_ context.Context, dsn string) (*sql.DB, error) {
	return sql.Open("mysql", dsn)
}

// readUsers reads the accounts. users.id is a bigint in the old schema, so the
// id becomes its decimal text: the importer stores every id as text and the
// export command wrote the same value as a JSON number.
func readUsers(ctx context.Context, tx *sql.Tx) ([]User, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id, name, email, is_admin, created_at, updated_at
		FROM users ORDER BY id`)
	if err != nil {
		return nil, readFailure("users", err)
	}
	defer func() { _ = rows.Close() }()

	users := make([]User, 0)
	for rows.Next() {
		var (
			id                 int64
			name, email        string
			isAdmin            int64
			createdAt, updated any
		)
		if err := rows.Scan(&id, &name, &email, &isAdmin, &createdAt, &updated); err != nil {
			return nil, readFailure("users", err)
		}

		user := User{ID: ID(strconv.FormatInt(id, 10)), Name: name, Email: email, IsAdmin: isAdmin != 0}
		if user.CreatedAt, err = toTimestamp(createdAt); err != nil {
			return nil, timestampFailure("users", "created_at", err)
		}
		if user.UpdatedAt, err = toTimestamp(updated); err != nil {
			return nil, timestampFailure("users", "updated_at", err)
		}

		users = append(users, user)
	}

	return users, rowsFailure("users", rows.Err())
}

// readLocations reads the storage places, keeping the parent link for the
// second pass prepare already does.
func readLocations(ctx context.Context, tx *sql.Tx) ([]Location, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id, name, description, expiration_notify_days,
		parent_id, created_at, updated_at FROM locations ORDER BY id`)
	if err != nil {
		return nil, readFailure("locations", err)
	}
	defer func() { _ = rows.Close() }()

	locations := make([]Location, 0)
	for rows.Next() {
		var (
			id                    string
			name                  string
			description, parentID sql.NullString
			notifyDays            sql.NullInt64
			createdAt, updatedAt  any
		)
		if err := rows.Scan(&id, &name, &description, &notifyDays, &parentID, &createdAt, &updatedAt); err != nil {
			return nil, readFailure("locations", err)
		}

		location := Location{
			ID:                   ID(id),
			Name:                 name,
			Description:          nullableString(description),
			ExpirationNotifyDays: int(notifyDays.Int64),
			ParentID:             ID(strings.TrimSpace(parentID.String)),
		}
		if location.CreatedAt, err = toTimestamp(createdAt); err != nil {
			return nil, timestampFailure("locations", "created_at", err)
		}
		if location.UpdatedAt, err = toTimestamp(updatedAt); err != nil {
			return nil, timestampFailure("locations", "updated_at", err)
		}

		locations = append(locations, location)
	}

	return locations, rowsFailure("locations", rows.Err())
}

// readItems reads the products, decoding the JSON tags column into the list the
// export command wrote.
func readItems(ctx context.Context, tx *sql.Tx) ([]Item, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id, name, barcode, description, tags, quantity,
		created_at, updated_at FROM items ORDER BY id`)
	if err != nil {
		return nil, readFailure("items", err)
	}
	defer func() { _ = rows.Close() }()

	items := make([]Item, 0)
	for rows.Next() {
		var (
			id                   string
			name                 string
			barcode, description sql.NullString
			tags                 sql.NullString
			quantity             int64
			createdAt, updatedAt any
		)
		if err := rows.Scan(&id, &name, &barcode, &description, &tags, &quantity, &createdAt, &updatedAt); err != nil {
			return nil, readFailure("items", err)
		}

		decoded, err := decodeTags(tags)
		if err != nil {
			return nil, fmt.Errorf("items: %s: %w", id, err)
		}

		item := Item{
			ID:          ID(id),
			Name:        name,
			Barcode:     nullableString(barcode),
			Description: nullableString(description),
			Tags:        decoded,
			Quantity:    int(quantity),
		}
		if item.CreatedAt, err = toTimestamp(createdAt); err != nil {
			return nil, timestampFailure("items", "created_at", err)
		}
		if item.UpdatedAt, err = toTimestamp(updatedAt); err != nil {
			return nil, timestampFailure("items", "updated_at", err)
		}

		items = append(items, item)
	}

	return items, rowsFailure("items", rows.Err())
}

// readBatches reads the stock. expires_at is a DATE, so it is rendered as
// YYYY-MM-DD; prepare drops the ones that are not a usable date.
func readBatches(ctx context.Context, tx *sql.Tx) ([]Batch, error) {
	// expires_at is read as text: the driver's ParseTime would refuse a legacy
	// zero date such as 0000-00-00 outright, and a row the schema forbids must
	// be repaired and counted, not turn the whole read into a failure.
	rows, err := tx.QueryContext(ctx, `SELECT id, item_id, location_id,
		CAST(expires_at AS CHAR), quantity, created_at, updated_at FROM batches ORDER BY id`)
	if err != nil {
		return nil, readFailure("batches", err)
	}
	defer func() { _ = rows.Close() }()

	batches := make([]Batch, 0)
	for rows.Next() {
		var (
			id, itemID, locationID string
			expiresAt              any
			quantity               int64
			createdAt, updatedAt   any
		)
		if err := rows.Scan(&id, &itemID, &locationID, &expiresAt, &quantity,
			&createdAt, &updatedAt); err != nil {
			return nil, readFailure("batches", err)
		}

		batch := Batch{ID: ID(id), ItemID: ID(itemID), LocationID: ID(locationID), Quantity: int(quantity)}
		if batch.ExpiresAt, err = toDate(expiresAt); err != nil {
			return nil, timestampFailure("batches", "expires_at", err)
		}
		if batch.CreatedAt, err = toTimestamp(createdAt); err != nil {
			return nil, timestampFailure("batches", "created_at", err)
		}
		if batch.UpdatedAt, err = toTimestamp(updatedAt); err != nil {
			return nil, timestampFailure("batches", "updated_at", err)
		}

		batches = append(batches, batch)
	}

	return batches, rowsFailure("batches", rows.Err())
}

// decodeTags turns the JSON tags column into a list, treating null and an empty
// string as no tags at all.
func decodeTags(tags sql.NullString) ([]string, error) {
	if !tags.Valid || strings.TrimSpace(tags.String) == "" {
		return nil, nil
	}

	var decoded []string
	if err := json.Unmarshal([]byte(tags.String), &decoded); err != nil {
		return nil, fmt.Errorf("tags: expected a JSON list: %w", err)
	}

	return decoded, nil
}

// toTimestamp normalises a driver's timestamp value to the layout the export
// command wrote. The driver returns time.Time for MySQL, while the stand-in
// used by the tests returns text, so both shapes are accepted.
func toTimestamp(value any) (string, error) {
	switch v := value.(type) {
	case nil:
		// The old timestamps columns allow NULL; the file pipeline normalises an
		// empty value, so an absent one is passed through the same way.
		return "", nil
	case time.Time:
		return v.UTC().Format(timestampLayout), nil
	case string:
		return parseTimestamp(v)
	case []byte:
		return parseTimestamp(string(v))
	}

	return "", fmt.Errorf("unexpected %T", value)
}

// parseTimestamp accepts the shapes a database column may hold and rewrites
// them as the export's layout.
func parseTimestamp(value string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", fmt.Errorf("empty timestamp")
	}

	for _, layout := range []string{
		time.RFC3339Nano,
		"2006-01-02T15:04:05.999999",
		"2006-01-02 15:04:05.999999",
		"2006-01-02 15:04:05",
		"2006-01-02",
	} {
		if parsed, err := time.Parse(layout, trimmed); err == nil {
			return parsed.UTC().Format(timestampLayout), nil
		}
	}

	return "", fmt.Errorf("unreadable timestamp %q", trimmed)
}

// toDate normalises a DATE column to YYYY-MM-DD. Anything unusable is passed
// through for prepare to repair and count, so the report says so.
func toDate(value any) (string, error) {
	switch v := value.(type) {
	case nil:
		return "", nil
	case time.Time:
		return v.Format(dateLayout), nil
	case string:
		return dateText(v), nil
	case []byte:
		return dateText(string(v)), nil
	}

	return "", fmt.Errorf("unexpected %T", value)
}

func dateText(value string) string {
	trimmed := strings.TrimSpace(value)
	if len(trimmed) >= len(dateLayout) {
		return trimmed[:len(dateLayout)]
	}

	return trimmed
}

// nullableString maps the driver's NULL to a nil pointer, which is the shape
// the JSON export used.
func nullableString(value sql.NullString) *string {
	if !value.Valid {
		return nil
	}

	text := value.String
	return &text
}

// distinctTags counts the tag strings a manifest reports. The merged count is
// the importer's own business, so this stays informational.
func distinctTags(items []Item) int {
	seen := make(map[string]struct{}, len(items))
	for _, item := range items {
		for _, tag := range item.Tags {
			trimmed := strings.TrimSpace(tag)
			if trimmed == "" {
				continue
			}
			seen[strings.ToLower(trimmed)] = struct{}{}
		}
	}

	return len(seen)
}

func readFailure(table string, err error) error {
	return fmt.Errorf("%w: read %s: %v", ErrSourceUnavailable, table, err)
}

func timestampFailure(table, column string, err error) error {
	return fmt.Errorf("read %s.%s: %w", table, column, err)
}

func rowsFailure(table string, err error) error {
	if err == nil {
		return nil
	}

	return fmt.Errorf("%w: read %s: %v", ErrSourceUnavailable, table, err)
}
