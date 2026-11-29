package importer

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"testing"

	"github.com/go-sql-driver/mysql"
	_ "modernc.org/sqlite"
)

// openStandIn builds a database holding the Laravel column shapes the MySQL
// source reads, so the same statements run without a server. It is a stand-in,
// not a mock: the SQL, the column order, the nullability and the JSON tags
// column are all the real ones.
func openStandIn(t *testing.T) *sql.DB {
	t.Helper()

	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open stand-in: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	for _, statement := range []string{
		`CREATE TABLE users (
			id INTEGER PRIMARY KEY, name TEXT NOT NULL, email TEXT NOT NULL UNIQUE,
			is_admin INTEGER NOT NULL DEFAULT 0, created_at TEXT, updated_at TEXT)`,
		`CREATE TABLE locations (
			id TEXT PRIMARY KEY, name TEXT NOT NULL, description TEXT,
			expiration_notify_days INTEGER NOT NULL DEFAULT 0, parent_id TEXT,
			created_at TEXT, updated_at TEXT)`,
		`CREATE TABLE items (
			id TEXT PRIMARY KEY, name TEXT NOT NULL, barcode TEXT, description TEXT,
			tags TEXT, quantity INTEGER NOT NULL DEFAULT 0,
			created_at TEXT, updated_at TEXT)`,
		`CREATE TABLE batches (
			id TEXT PRIMARY KEY, item_id TEXT NOT NULL, location_id TEXT NOT NULL,
			expires_at TEXT NOT NULL, quantity INTEGER NOT NULL,
			created_at TEXT, updated_at TEXT)`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("create table: %v", err)
		}
	}

	return db
}

// seedStandIn writes the rows of testdata/valid, so a database read and a file
// read of the same household can be compared line for line.
func seedStandIn(t *testing.T, db *sql.DB) {
	t.Helper()

	const at = "2025-06-01T10:00:00Z"

	for _, statement := range []struct {
		query string
		args  []any
	}{
		{`INSERT INTO users (id, name, email, is_admin, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
			[]any{1, "Marcelo", "m@example.com", 1, at, "2025-06-02T11:30:00Z"}},
		{`INSERT INTO users (id, name, email, is_admin, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
			[]any{2, "Ana", "a@example.com", 0, at, at}},
		{`INSERT INTO locations (id, name, description, expiration_notify_days, parent_id, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`,
			[]any{validKitchen, "Kitchen", nil, 3, nil, at, at}},
		{`INSERT INTO locations (id, name, description, expiration_notify_days, parent_id, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`,
			[]any{validPantry, "Pantry", "Dry goods", 7, validKitchen, at, at}},
		{`INSERT INTO locations (id, name, description, expiration_notify_days, parent_id, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`,
			[]any{"0197f1b2-0000-7000-8000-000000000003", "Freezer", nil, 0, nil, at, at}},
		{`INSERT INTO items (id, name, barcode, description, tags, quantity, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			[]any{validMilk, "Whole milk", "7891000100103", "1 L", `["dairy", "fridge"]`, 3, at, at}},
		{`INSERT INTO items (id, name, barcode, description, tags, quantity, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			[]any{"0197f1b3-0000-7000-8000-000000000002", "Rice", nil, nil, `["Dairy"]`, 2, at, at}},
		{`INSERT INTO items (id, name, barcode, description, tags, quantity, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			[]any{validSalt, "Salt", nil, nil, nil, 5, at, at}},
		{`INSERT INTO batches (id, item_id, location_id, expires_at, quantity, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`,
			[]any{"0197f1b4-0000-7000-8000-000000000001", validMilk, validPantry, "2026-02-01", 2, at, at}},
		{`INSERT INTO batches (id, item_id, location_id, expires_at, quantity, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`,
			[]any{"0197f1b4-0000-7000-8000-000000000002", validMilk, "0197f1b2-0000-7000-8000-000000000003", "2026-03-01", 1, at, at}},
		{`INSERT INTO batches (id, item_id, location_id, expires_at, quantity, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`,
			[]any{"0197f1b4-0000-7000-8000-000000000003", "0197f1b3-0000-7000-8000-000000000002", validPantry, "2027-01-01", 2, at, at}},
		{`INSERT INTO batches (id, item_id, location_id, expires_at, quantity, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`,
			[]any{"0197f1b4-0000-7000-8000-000000000004", validSalt, validKitchen, "2030-01-01", 1, at, at}},
	} {
		if _, err := db.Exec(statement.query, statement.args...); err != nil {
			t.Fatalf("seed stand-in: %v", err)
		}
	}
}

// standInSource points the MySQL source at the in-memory stand-in instead of a
// server, leaving every statement and every scan untouched.
func standInSource(db *sql.DB) MySQL {
	return MySQL{
		Host:     "127.0.0.1",
		Database: "freshguard",
		Username: "freshguard",
		open: func(context.Context, string) (*sql.DB, error) {
			return db, nil
		},
	}
}

func TestMySQLSourceMatchesTheFileSource(t *testing.T) {
	t.Parallel()

	standIn := openStandIn(t)
	seedStandIn(t, standIn)

	fromFiles, err := Import(context.Background(), openStore(t), Files{Dir: "testdata/valid"}, Options{})
	if err != nil {
		t.Fatalf("import from files: %v", err)
	}

	fromDatabase, err := Import(context.Background(), openStore(t), standInSource(standIn), Options{})
	if err != nil {
		t.Fatalf("import from database: %v", err)
	}

	if !fromDatabase.OK() {
		t.Fatalf("database report failed: %s", reportText(t, fromDatabase))
	}
	if !reflect.DeepEqual(fromFiles, fromDatabase) {
		t.Errorf("database report differs from the file report:\nfiles:\n%s\ndatabase:\n%s",
			reportText(t, fromFiles), reportText(t, fromDatabase))
	}
}

// exportFromStandIn reads the seeded stand-in once, for the tests that only
// look at what came back.
func exportFromStandIn(t *testing.T) Export {
	t.Helper()

	standIn := openStandIn(t)
	seedStandIn(t, standIn)

	export, err := standInSource(standIn).Export(context.Background())
	if err != nil {
		t.Fatalf("Export: %v", err)
	}

	return export
}

func TestMySQLDryRunWritesNothing(t *testing.T) {
	t.Parallel()

	standIn := openStandIn(t)
	seedStandIn(t, standIn)

	db := openStore(t)
	report, err := Import(context.Background(), db, standInSource(standIn), Options{DryRun: true})
	if err != nil {
		t.Fatalf("Import: %v", err)
	}
	if !report.OK() {
		t.Fatalf("report failed: %s", reportText(t, report))
	}

	var users int
	if err := db.Reader().QueryRow("SELECT COUNT(*) FROM users").Scan(&users); err != nil {
		t.Fatalf("count users: %v", err)
	}
	if users != 0 {
		t.Errorf("users = %d after a dry run, want 0", users)
	}
}

func TestMySQLSourceReadsTheAccounts(t *testing.T) {
	t.Parallel()

	export := exportFromStandIn(t)

	if export.Manifest.Format != Format || export.Manifest.App != App {
		t.Errorf("manifest = %+v, want format %d app %q", export.Manifest, Format, App)
	}
	if got := export.Manifest.Tables["users"]; got != 2 {
		t.Errorf("manifest users = %d, want 2", got)
	}
	if got := export.Manifest.Tables["tags"]; got != 2 {
		t.Errorf("manifest tags = %d, want 2 distinct lower-cased tags", got)
	}

	// users.id is a bigint in the old schema; the importer stores it as text.
	if export.Users[0].ID != "1" || export.Users[0].Email != "m@example.com" || !export.Users[0].IsAdmin {
		t.Errorf("user[0] = %+v, want id 1, admin", export.Users[0])
	}
	if export.Users[1].IsAdmin {
		t.Errorf("user[1] = %+v, want a member", export.Users[1])
	}
	if got, want := export.Users[0].CreatedAt, "2025-06-01T10:00:00+00:00"; got != want {
		t.Errorf("created_at = %q, want %q (the export's layout)", got, want)
	}
}

func TestMySQLSourceReadsLocationsItemsAndBatches(t *testing.T) {
	t.Parallel()

	export := exportFromStandIn(t)

	var pantry Location
	for _, location := range export.Locations {
		if location.ID == validPantry {
			pantry = location
		}
	}
	if pantry.ParentID != validKitchen || pantry.ExpirationNotifyDays != 7 {
		t.Errorf("pantry = %+v, want a child of the kitchen with 7 days", pantry)
	}
	if pantry.Description == nil || *pantry.Description != "Dry goods" {
		t.Errorf("pantry description = %v, want %q", pantry.Description, "Dry goods")
	}

	if got := export.Items[0].Tags; !reflect.DeepEqual(got, []string{"dairy", "fridge"}) {
		t.Errorf("milk tags = %v, want the decoded JSON list", got)
	}
	if export.Items[2].Tags != nil {
		t.Errorf("salt tags = %v, want nil for a null column", export.Items[2].Tags)
	}
	if export.Items[1].Barcode != nil {
		t.Errorf("rice barcode = %v, want nil", *export.Items[1].Barcode)
	}

	if got, want := export.Batches[0].ExpiresAt, "2026-02-01"; got != want {
		t.Errorf("expires_at = %q, want %q", got, want)
	}
}

func TestMySQLSourceAcceptsANullTimestamp(t *testing.T) {
	t.Parallel()

	standIn := openStandIn(t)
	seedStandIn(t, standIn)
	if _, err := standIn.Exec("UPDATE items SET updated_at = NULL WHERE id = ?", validSalt); err != nil {
		t.Fatalf("null the timestamp: %v", err)
	}

	export, err := standInSource(standIn).Export(context.Background())
	if err != nil {
		t.Fatalf("Export: %v", err)
	}
	for _, item := range export.Items {
		if string(item.ID) == validSalt && item.UpdatedAt != "" {
			t.Errorf("salt updated_at = %q, want an empty value for a NULL column", item.UpdatedAt)
		}
	}
}

func TestMySQLSourceKeepsAZeroDateForRepair(t *testing.T) {
	t.Parallel()

	standIn := openStandIn(t)
	seedStandIn(t, standIn)
	zeroed := "0197f1b4-0000-7000-8000-000000000004"
	if _, err := standIn.Exec("UPDATE batches SET expires_at = '0000-00-00' WHERE id = ?", zeroed); err != nil {
		t.Fatalf("zero the date: %v", err)
	}

	// The read must survive the zero date and the repair must count it, rather
	// than the driver refusing the row and failing the whole migration.
	report, err := Import(context.Background(), openStore(t), standInSource(standIn), Options{DryRun: true})
	if err != nil {
		t.Fatalf("Import: %v", err)
	}
	if report.Repairs.UnusableDate != 1 {
		t.Errorf("unusable dates = %d, want the zero date repaired and counted", report.Repairs.UnusableDate)
	}
}

func TestMySQLSourceRefusesAnUnreachableHost(t *testing.T) {
	t.Parallel()

	source := MySQL{Host: "127.0.0.1", Port: 1, Database: "freshguard", Username: "u", Password: "p"}
	_, err := source.Export(context.Background())
	if !errors.Is(err, ErrSourceUnavailable) {
		t.Fatalf("Export(unreachable) = %v, want ErrSourceUnavailable", err)
	}
}

func TestMySQLSourceReportsAMissingTable(t *testing.T) {
	t.Parallel()

	standIn := openStandIn(t)
	seedStandIn(t, standIn)
	if _, err := standIn.Exec("DROP TABLE batches"); err != nil {
		t.Fatalf("drop batches: %v", err)
	}

	_, err := standInSource(standIn).Export(context.Background())
	if !errors.Is(err, ErrSourceUnavailable) {
		t.Fatalf("Export(missing table) = %v, want ErrSourceUnavailable", err)
	}
}

func TestMySQLSourceRefusesUnreadableTags(t *testing.T) {
	t.Parallel()

	standIn := openStandIn(t)
	seedStandIn(t, standIn)
	if _, err := standIn.Exec("UPDATE items SET tags = 'dairy, fridge' WHERE id = ?", validMilk); err != nil {
		t.Fatalf("corrupt tags: %v", err)
	}

	_, err := standInSource(standIn).Export(context.Background())
	if err == nil || errors.Is(err, ErrSourceUnavailable) {
		t.Fatalf("Export(corrupt tags) = %v, want a parse error rather than a missing source", err)
	}
}

func TestMySQLDSNEscapesCredentials(t *testing.T) {
	t.Parallel()

	source := MySQL{Host: "mysql-abc", Port: 3307, Database: "freshguard", Username: "u", Password: "p@ss:word/1"}
	parsed, err := mysql.ParseDSN(source.dsn())
	if err != nil {
		t.Fatalf("ParseDSN: %v", err)
	}

	if parsed.Passwd != source.Password {
		t.Errorf("password = %q, want %q", parsed.Passwd, source.Password)
	}
	if parsed.Addr != "mysql-abc:3307" || parsed.DBName != "freshguard" {
		t.Errorf("addr/db = %q/%q, want mysql-abc:3307/freshguard", parsed.Addr, parsed.DBName)
	}
	if !parsed.ParseTime || parsed.Loc == nil {
		t.Errorf("parseTime/loc = %v/%v, want true/UTC", parsed.ParseTime, parsed.Loc)
	}
}

func TestTimestampNormalisation(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		in      any
		want    string
		wantErr bool
	}{
		"rfc3339":        {in: "2025-06-01T10:00:00Z", want: "2025-06-01T10:00:00+00:00"},
		"offset":         {in: "2025-06-01T10:00:00+00:00", want: "2025-06-01T10:00:00+00:00"},
		"fractional":     {in: "2025-06-01T10:00:00.500Z", want: "2025-06-01T10:00:00+00:00"},
		"space":          {in: "2025-06-01 10:00:00", want: "2025-06-01T10:00:00+00:00"},
		"space fraction": {in: "2025-06-01 10:00:00.250", want: "2025-06-01T10:00:00+00:00"},
		"date only":      {in: "2025-06-01", want: "2025-06-01T00:00:00+00:00"},
		"bytes":          {in: []byte("2025-06-01 10:00:00"), want: "2025-06-01T10:00:00+00:00"},
		"empty":          {in: "", wantErr: true},
		"nonsense":       {in: "yesterday", wantErr: true},
		"wrong type":     {in: 42, wantErr: true},
		"null":           {in: nil, want: ""},
	}

	for name, testCase := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got, err := toTimestamp(testCase.in)
			if testCase.wantErr {
				if err == nil {
					t.Fatalf("toTimestamp(%v) = %q, want an error", testCase.in, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("toTimestamp(%v): %v", testCase.in, err)
			}
			if got != testCase.want {
				t.Errorf("toTimestamp(%v) = %q, want %q", testCase.in, got, testCase.want)
			}
		})
	}
}

func TestDateNormalisation(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		in      any
		want    string
		wantErr bool
	}{
		"text date":       {in: "2026-02-01", want: "2026-02-01"},
		"text timestamp":  {in: "2026-02-01 00:00:00", want: "2026-02-01"},
		"bytes":           {in: []byte("2026-02-01"), want: "2026-02-01"},
		"unusable passes": {in: "not-a-date", want: "not-a-date"},
		"wrong type":      {in: 42, wantErr: true},
	}

	for name, testCase := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got, err := toDate(testCase.in)
			if testCase.wantErr {
				if err == nil {
					t.Fatalf("toDate(%v) = %q, want an error", testCase.in, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("toDate(%v): %v", testCase.in, err)
			}
			if got != testCase.want {
				t.Errorf("toDate(%v) = %q, want %q", testCase.in, got, testCase.want)
			}
		})
	}
}
