package importer

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marcelorodrigo/freshguard/internal/auth"
	"github.com/marcelorodrigo/freshguard/internal/store"
)

const (
	validKitchen = "0197f1b2-0000-7000-8000-000000000001"
	validPantry  = "0197f1b2-0000-7000-8000-000000000002"
	validMilk    = "0197f1b3-0000-7000-8000-000000000001"
	validSalt    = "0197f1b3-0000-7000-8000-000000000003"

	dirtyKitchen = "0197d1b2-0000-7000-8000-000000000001"
	dirtyPantry  = "0197d1b2-0000-7000-8000-000000000002"
	dirtyOrphan  = "0197d1b2-0000-7000-8000-000000000003"
	dirtyLoopA   = "0197d1b2-0000-7000-8000-000000000004"
	dirtyLoopB   = "0197d1b2-0000-7000-8000-000000000005"
	dirtyMilk    = "0197d1b3-0000-7000-8000-000000000001"
	dirtySoap    = "0197d1b3-0000-7000-8000-000000000002"
)

// openStore returns a store in a fresh directory and closes it with the test.
func openStore(t *testing.T) *store.Store {
	t.Helper()

	db, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	return db
}

// queryValue reads one value through the writer pool, so a read never races
// the WAL.
func queryValue[T any](t *testing.T, db *store.Store, query string, args ...any) T {
	t.Helper()

	var value T
	if err := db.Writer().QueryRow(query, args...).Scan(&value); err != nil {
		t.Fatalf("query %q: %v", query, err)
	}
	return value
}

func countRows(t *testing.T, db *store.Store, table string) int {
	t.Helper()

	return queryValue[int](t, db, "SELECT COUNT(*) FROM "+table)
}

// rowExists reports whether table holds a row with the given id.
func rowExists(t *testing.T, db *store.Store, table, id string) bool {
	t.Helper()

	return queryValue[int](t, db, "SELECT COUNT(*) FROM "+table+" WHERE id = ?", id) == 1
}

// copyExport copies a fixture directory into a temporary one a test may edit.
func copyExport(t *testing.T, src string) string {
	t.Helper()

	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(src)); err != nil {
		t.Fatalf("copy export %s: %v", src, err)
	}
	return dir
}

// rewriteJSON replaces one fixture file with the encoded value.
func rewriteJSON(t *testing.T, dir, name string, value any) {
	t.Helper()

	body, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("encode %s: %v", name, err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), body, 0o600); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
}

// reportText renders a report the way the CLI prints it.
func reportText(t *testing.T, report Report) string {
	t.Helper()

	var out bytes.Buffer
	if err := report.Write(&out); err != nil {
		t.Fatalf("write report: %v", err)
	}
	return out.String()
}

// tableReport finds one table row of the report.
func tableReport(t *testing.T, report Report, name string) TableReport {
	t.Helper()

	for _, table := range report.Tables {
		if table.Name == name {
			return table
		}
	}
	t.Fatalf("report has no %q table row: %s", name, reportText(t, report))
	return TableReport{}
}

// lineWith returns the first rendered line containing fragment.
func lineWith(t *testing.T, text, fragment string) string {
	t.Helper()

	for _, line := range strings.Split(text, "\n") {
		if strings.Contains(line, fragment) {
			return line
		}
	}
	t.Fatalf("no line contains %q in:\n%s", fragment, text)
	return ""
}

func TestLoadValidExport(t *testing.T) {
	t.Parallel()

	export, err := Load("testdata/valid")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if export.Manifest.Format != Format {
		t.Errorf("format = %d, want %d", export.Manifest.Format, Format)
	}
	if export.Manifest.AppVersion != "1.4.0" {
		t.Errorf("app version = %q, want 1.4.0", export.Manifest.AppVersion)
	}
	if got := len(export.Users); got != 2 {
		t.Fatalf("users = %d, want 2", got)
	}
	if got := len(export.Locations); got != 3 {
		t.Errorf("locations = %d, want 3", got)
	}
	if got := len(export.Items); got != 3 {
		t.Errorf("items = %d, want 3", got)
	}
	if got := len(export.Batches); got != 4 {
		t.Errorf("batches = %d, want 4", got)
	}

	// The old users table keyed on a bigint, the rest on uuid text. Both are
	// ids, and the exporter writes each as it is stored.
	if export.Users[0].ID != "1" {
		t.Errorf("numeric user id = %q, want \"1\"", export.Users[0].ID)
	}
	if export.Locations[1].ParentID != validKitchen {
		t.Errorf("pantry parent = %q, want %q", export.Locations[1].ParentID, validKitchen)
	}
	if export.Items[2].Tags != nil {
		t.Errorf("salt tags = %v, want nil", export.Items[2].Tags)
	}
}

func TestLoadRejectsWrongFormat(t *testing.T) {
	t.Parallel()

	_, err := Load("testdata/wrong-format")
	if err == nil {
		t.Fatal("Load(wrong-format) = nil error, want a refusal")
	}
	if !strings.Contains(err.Error(), "unsupported format 2") {
		t.Errorf("error = %v, want it to name the unsupported format", err)
	}
}

func TestLoadRejectsWrongApp(t *testing.T) {
	t.Parallel()

	dir := copyExport(t, "testdata/valid")
	rewriteJSON(t, dir, "manifest.json", map[string]any{"format": 1, "app": "inventory"})

	_, err := Load(dir)
	if err == nil || !strings.Contains(err.Error(), "inventory") {
		t.Fatalf("Load(wrong app) = %v, want an error naming the app", err)
	}
}

func TestLoadRejectsMissingFile(t *testing.T) {
	t.Parallel()

	dir := copyExport(t, "testdata/valid")
	if err := os.Remove(filepath.Join(dir, "items.json")); err != nil {
		t.Fatalf("remove items.json: %v", err)
	}

	_, err := Load(dir)
	if err == nil || !strings.Contains(err.Error(), "items.json") {
		t.Fatalf("Load(missing file) = %v, want an error naming items.json", err)
	}
}

func TestImportWritesEverything(t *testing.T) {
	t.Parallel()

	db := openStore(t)

	report, err := Import(context.Background(), db, Files{Dir: "testdata/valid"}, Options{})
	if err != nil {
		t.Fatalf("Import: %v", err)
	}
	if !report.OK() {
		t.Fatalf("report failed: %s", reportText(t, report))
	}

	assertCounts(t, db, map[string]int{
		"users": 2, "locations": 3, "items": 3, "tags": 2, "item_tags": 3, "batches": 4,
	})
	// Three distinct tag strings collapse into two: "Dairy" merges into "dairy".
	assertTableRows(t, report, []tableWant{
		{"users", 2, 2, 0},
		{"locations", 3, 3, 0},
		{"items", 3, 3, 0},
		{"tags", 3, 2, 1},
		{"batches", 4, 4, 0},
	})
	assertMergedTags(t, db)
	assertPantryParent(t, db)
	assertItemTimestamps(t, db)

	for _, want := range []struct{ id, email, created string }{
		{"1", "m@example.com", "2025-06-01T10:00:00Z"},
		{"2", "a@example.com", "2025-06-01T10:00:00Z"},
	} {
		assertImportedUser(t, db, want.id, want.email, want.created)
	}

	if got := queryValue[int](t, db, "SELECT is_admin FROM users WHERE id = 1"); got != 1 {
		t.Errorf("admin flag = %d, want 1", got)
	}

	// Salt's stored quantity drifted from its batches in the old app. That is
	// reported for inspection, not treated as a failure.
	if report.Quantity.Checked != 3 || len(report.Quantity.Mismatches) != 1 {
		t.Fatalf("quantity check = %d checked, %d mismatched, want 3 and 1",
			report.Quantity.Checked, len(report.Quantity.Mismatches))
	}
	if got := report.Quantity.Mismatches[0]; got.ItemID != validSalt || got.Exported != 5 || got.Imported != 1 {
		t.Errorf("mismatch = %+v, want salt 5 exported and 1 computed", got)
	}
}

func TestImportDryRunWritesNothing(t *testing.T) {
	t.Parallel()

	dry := openStore(t)
	dryReport, err := Import(context.Background(), dry, Files{Dir: "testdata/valid"}, Options{DryRun: true})
	if err != nil {
		t.Fatalf("dry-run import: %v", err)
	}

	for _, table := range []string{"users", "locations", "items", "tags", "item_tags", "batches"} {
		if got := countRows(t, dry, table); got != 0 {
			t.Errorf("dry run wrote %d %s rows", got, table)
		}
	}

	live := openStore(t)
	liveReport, err := Import(context.Background(), live, Files{Dir: "testdata/valid"}, Options{})
	if err != nil {
		t.Fatalf("import: %v", err)
	}

	if got, want := reportText(t, dryReport), reportText(t, liveReport); got != want {
		t.Errorf("dry-run report differs from the real run\n--- dry\n%s\n--- live\n%s", got, want)
	}
}

func TestImportRefusesDatabaseWithUsers(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	if _, err := Import(context.Background(), db, Files{Dir: "testdata/valid"}, Options{}); err != nil {
		t.Fatalf("first import: %v", err)
	}

	_, err := Import(context.Background(), db, Files{Dir: "testdata/valid"}, Options{})
	if !errors.Is(err, ErrUsersPresent) {
		t.Fatalf("second import = %v, want ErrUsersPresent", err)
	}
	if !strings.Contains(err.Error(), "--force") {
		t.Errorf("error = %v, want it to name the escape hatch", err)
	}
	if got := countRows(t, db, "users"); got != 2 {
		t.Errorf("refused run changed users: %d", got)
	}
}

func TestImportIsIdempotent(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	for run := 1; run <= 2; run++ {
		if _, err := Import(context.Background(), db, Files{Dir: "testdata/valid"}, Options{Force: true}); err != nil {
			t.Fatalf("import run %d: %v", run, err)
		}
	}

	for table, want := range map[string]int{
		"users": 2, "locations": 3, "items": 3, "tags": 2, "item_tags": 3, "batches": 4,
	} {
		if got := countRows(t, db, table); got != want {
			t.Errorf("after two runs %s rows = %d, want %d", table, got, want)
		}
	}
}

func TestImportRepairsDirtyExport(t *testing.T) {
	t.Parallel()

	db := openStore(t)

	report, err := Import(context.Background(), db, Files{Dir: "testdata/dirty"}, Options{})
	if err != nil {
		t.Fatalf("Import: %v", err)
	}
	if !report.OK() {
		t.Fatalf("report failed: %s", reportText(t, report))
	}

	assertTableRows(t, report, []tableWant{
		{"users", 1, 1, 0},
		{"locations", 5, 5, 0},
		{"items", 2, 2, 0},
		{"tags", 2, 1, 1},
		{"batches", 7, 1, 6},
	})

	want := Repairs{ParentsCleared: 3, NonPositive: 2, MissingItem: 1, MissingLocation: 1, UnusableDate: 2}
	if report.Repairs != want {
		t.Errorf("repairs = %+v, want %+v", report.Repairs, want)
	}

	// The dangling parent and both ends of the cycle become root locations.
	for _, id := range []string{dirtyOrphan, dirtyLoopA, dirtyLoopB} {
		if got := queryValue[sql.NullString](t, db, "SELECT parent_id FROM locations WHERE id = ?", id); got.Valid {
			t.Errorf("location %s parent = %q, want NULL", id, got.String)
		}
	}
	if got := queryValue[string](t, db, "SELECT parent_id FROM locations WHERE id = ?", dirtyPantry); got != dirtyKitchen {
		t.Errorf("pantry parent = %q, want %q", got, dirtyKitchen)
	}

	// Only the one valid batch survives; the item without batches is kept.
	if !rowExists(t, db, "batches", "0197d1b4-0000-7000-8000-000000000001") {
		t.Error("the valid batch was dropped")
	}
	if !rowExists(t, db, "items", dirtySoap) {
		t.Error("an item without batches was dropped")
	}

	if got := queryValue[string](t, db, "SELECT name FROM tags"); got != "Fridge" {
		t.Errorf("tag = %q, want the first seen casing Fridge", got)
	}

	if got := len(report.Orphans); got != 3 {
		t.Fatalf("orphan checks = %d, want 3", got)
	}
	if got := report.Orphans[2]; got.Name != "items without batches" || got.Count != 1 || !got.Inform {
		t.Errorf("item orphan row = %+v, want one informational item", got)
	}
}

func TestImportRollsBackWhenChecksFail(t *testing.T) {
	t.Parallel()

	dir := copyExport(t, "testdata/valid")

	// The manifest says four batches; the file now carries three.
	var batches []Batch
	body, err := os.ReadFile(filepath.Join(dir, "batches.json"))
	if err != nil {
		t.Fatalf("read batches: %v", err)
	}
	if err := json.Unmarshal(body, &batches); err != nil {
		t.Fatalf("parse batches: %v", err)
	}
	rewriteJSON(t, dir, "batches.json", batches[:len(batches)-1])

	db := openStore(t)
	report, err := Import(context.Background(), db, Files{Dir: dir}, Options{})
	if !errors.Is(err, ErrChecksFailed) {
		t.Fatalf("Import = %v, want ErrChecksFailed", err)
	}
	if report.OK() {
		t.Fatal("report passed a run that lost a batch")
	}
	if got := tableReport(t, report, "batches"); got.Exported != 4 || got.Imported != 3 || got.Dropped != 0 {
		t.Errorf("batches row = %d/%d/%d, want 4/3/0", got.Exported, got.Imported, got.Dropped)
	}

	// A run that cannot prove itself leaves the database untouched.
	for _, table := range []string{"users", "locations", "items", "tags", "batches"} {
		if got := countRows(t, db, table); got != 0 {
			t.Errorf("failed run wrote %d %s rows", got, table)
		}
	}
}

func TestReportText(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	report, err := Import(context.Background(), db, Files{Dir: "testdata/dirty"}, Options{})
	if err != nil {
		t.Fatalf("Import: %v", err)
	}
	text := reportText(t, report)

	for _, block := range []string{"table", "quantity", "orphans", "repairs", "per location"} {
		if !strings.Contains(text, block) {
			t.Errorf("report has no %q block:\n%s", block, text)
		}
	}

	if got := strings.Fields(lineWith(t, text, "batches ")); len(got) != 5 || got[4] != "ok" {
		t.Errorf("batches line = %v, want 5 fields ending in ok", got)
	}
	if got := strings.Fields(lineWith(t, text, "location parents cleared")); len(got) != 4 || got[3] != "3" {
		t.Errorf("parents line = %v, want a count of 3", got)
	}
	if got := strings.Fields(lineWith(t, text, "items without batches")); len(got) != 5 || got[4] != "inform" {
		t.Errorf("orphan line = %v, want inform", got)
	}
}

func TestReportOmitsRepairsWhenNothingWasRepaired(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	report, err := Import(context.Background(), db, Files{Dir: "testdata/valid"}, Options{})
	if err != nil {
		t.Fatalf("Import: %v", err)
	}

	text := reportText(t, report)
	if strings.Contains(text, "repairs") {
		t.Errorf("clean run printed a repairs block:\n%s", text)
	}
	if drift := lineWith(t, text, "Salt"); !strings.Contains(drift, "exported 5") {
		t.Errorf("drift line = %q, want it to name the exported quantity", drift)
	}
}

// tableWant is one expected table row of a report.
type tableWant struct {
	table              string
	exported, imported int
	dropped            int
}

func assertTableRows(t *testing.T, report Report, wants []tableWant) {
	t.Helper()

	for _, want := range wants {
		table := tableReport(t, report, want.table)
		if table.Exported != want.exported || table.Imported != want.imported || table.Dropped != want.dropped {
			t.Errorf("%s = %d/%d/%d, want %d/%d/%d", want.table,
				table.Exported, table.Imported, table.Dropped,
				want.exported, want.imported, want.dropped)
		}
	}
}

func assertCounts(t *testing.T, db *store.Store, wants map[string]int) {
	t.Helper()

	for table, want := range wants {
		if got := countRows(t, db, table); got != want {
			t.Errorf("%s rows = %d, want %d", table, got, want)
		}
	}
}

// assertMergedTags checks that tags keep the first seen casing and that the
// case-insensitive duplicate collapsed.
func assertMergedTags(t *testing.T, db *store.Store) {
	t.Helper()

	names := []string{
		queryValue[string](t, db, "SELECT name FROM tags ORDER BY name LIMIT 1"),
		queryValue[string](t, db, "SELECT name FROM tags ORDER BY name DESC LIMIT 1"),
	}
	if want := []string{"dairy", "fridge"}; names[0] != want[0] || names[1] != want[1] {
		t.Errorf("tags = %v, want %v", names, want)
	}
}

func assertPantryParent(t *testing.T, db *store.Store) {
	t.Helper()

	if got := queryValue[string](t, db, "SELECT parent_id FROM locations WHERE id = ?", validPantry); got != validKitchen {
		t.Errorf("pantry parent = %q, want %q", got, validKitchen)
	}
}

func assertItemTimestamps(t *testing.T, db *store.Store) {
	t.Helper()

	if !rowExists(t, db, "items", validMilk) {
		t.Errorf("item %s missing", validMilk)
	}
	if got := queryValue[string](t, db, "SELECT created_at FROM items WHERE id = ?", validMilk); got != "2025-06-01T10:00:00Z" {
		t.Errorf("item created_at = %q, want 2025-06-01T10:00:00Z", got)
	}
}

// assertImportedUser checks one account keeps its identity but not its
// password.
func assertImportedUser(t *testing.T, db *store.Store, id, email, created string) {
	t.Helper()

	hash := queryValue[string](t, db, "SELECT password_hash FROM users WHERE id = ?", id)
	if !strings.HasPrefix(hash, "$argon2id$") {
		t.Errorf("user %s hash = %q, want an argon2id PHC string", id, hash)
	}
	if strings.Contains(hash, "$2y$") {
		t.Errorf("user %s kept the exported bcrypt hash", id)
	}
	if ok, verifyErr := auth.VerifyPassword("", hash); verifyErr != nil || ok {
		t.Errorf("user %s hash verifies: ok=%v err=%v", id, ok, verifyErr)
	}
	if got := queryValue[int](t, db, "SELECT must_reset FROM users WHERE id = ?", id); got != 1 {
		t.Errorf("user %s must_reset = %d, want 1", id, got)
	}
	if got := queryValue[string](t, db, "SELECT email FROM users WHERE id = ?", id); got != email {
		t.Errorf("user %s email = %q, want %q", id, got, email)
	}
	// "2025-06-01 10:00:00" and "2025-06-01T10:00:00.500Z" both normalize.
	if got := queryValue[string](t, db, "SELECT created_at FROM users WHERE id = ?", id); got != created {
		t.Errorf("user %s created_at = %q, want %q", id, got, created)
	}
}

func TestTimestampNormalization(t *testing.T) {
	t.Parallel()

	const now = "2026-01-24T08:27:26Z"
	tests := []struct {
		name  string
		value string
		want  string
	}{
		{"iso utc", "2025-06-01T10:00:00Z", "2025-06-01T10:00:00Z"},
		{"offset", "2025-06-01T12:00:00+02:00", "2025-06-01T10:00:00Z"},
		{"fraction", "2025-06-01T10:00:00.500Z", "2025-06-01T10:00:00Z"},
		{"mysql", "2025-06-01 10:00:00", "2025-06-01T10:00:00Z"},
		{"padded", "  2025-06-01T10:00:00Z  ", "2025-06-01T10:00:00Z"},
		{"empty", "", now},
		{"garbage", "yesterday", now},
	}

	for _, test := range tests {
		if got := timestamp(test.value, now); got != test.want {
			t.Errorf("%s: timestamp(%q) = %q, want %q", test.name, test.value, got, test.want)
		}
	}
}

func TestNormalizePairFallsBackToCreatedAt(t *testing.T) {
	t.Parallel()

	created, updated := normalizePair("2025-06-01T10:00:00Z", "", "2026-01-24T08:27:26Z")
	if created != "2025-06-01T10:00:00Z" {
		t.Errorf("created = %q, want 2025-06-01T10:00:00Z", created)
	}
	if updated != created {
		t.Errorf("updated = %q, want the created timestamp %q", updated, created)
	}
}

func TestBeforeCommitErrorRollsTheRunBack(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	users := 0
	report, err := Import(context.Background(), db, Files{Dir: "testdata/valid"}, Options{
		BeforeCommit: func(_ context.Context, _ *sql.Tx, prepared []User) error {
			users = len(prepared)
			return errors.New("reset link could not be minted")
		},
	})

	if err == nil {
		t.Fatal("Import with a failing BeforeCommit = nil, want the error back")
	}
	if users != 2 {
		t.Errorf("hook saw %d users, want the two in the export", users)
	}
	if !report.OK() {
		t.Errorf("report was discarded: %s", reportText(t, report))
	}
	assertCounts(t, db, map[string]int{
		"users": 0, "locations": 0, "items": 0, "batches": 0,
	})
}
