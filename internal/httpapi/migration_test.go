package httpapi

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marcelorodrigo/freshguard/internal/auth"
	"github.com/marcelorodrigo/freshguard/internal/store"
)

// validExportDir is the importer's canonical fixture: two accounts, three
// locations, three items and four batches. Reusing it keeps one definition of
// what a good export looks like.
const validExportDir = "../importer/testdata/valid"

// migrationServer builds the root handler with the store the migration screen
// needs, and returns the store so a test can look inside afterwards.
func migrationServer(t *testing.T) (http.Handler, *store.Store) {
	t.Helper()

	clock := &testClock{now: testNow}
	accounts, stock, st := testAuth(t, clock)

	return New(Options{
		Version:   "1.0.0",
		Logger:    slog.New(slog.DiscardHandler),
		Web:       testWeb(),
		Auth:      accounts,
		Inventory: stock,
		Barcode:   testBarcodeClient("http://127.0.0.1:1"),
		Store:     st,
		BaseURL:   "https://freshguard.test",
		Now:       clock.Now,
	}), st
}

// exportArchive returns a zip holding the five files of the valid export.
func exportArchive(t *testing.T) []byte {
	t.Helper()

	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for _, name := range migrationExportFiles() {
		body, err := os.ReadFile(filepath.Join(validExportDir, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		entry, err := writer.Create(name)
		if err != nil {
			t.Fatalf("zip %s: %v", name, err)
		}
		if _, err := entry.Write(body); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close archive: %v", err)
	}

	return buffer.Bytes()
}

// migrationRequest builds a multipart request carrying the archive or the five
// parts, at the given path.
func migrationUpload(t *testing.T, dryRun bool, archive []byte, parts map[string][]byte) *http.Request {
	t.Helper()

	var body bytes.Buffer
	form := multipart.NewWriter(&body)

	if dryRun {
		if err := form.WriteField("dry_run", "true"); err != nil {
			t.Fatalf("write dry_run: %v", err)
		}
	}

	if archive != nil {
		entry, err := form.CreateFormFile("archive", "export.zip")
		if err != nil {
			t.Fatalf("create archive part: %v", err)
		}
		if _, err := entry.Write(archive); err != nil {
			t.Fatalf("write archive: %v", err)
		}
	}

	for name, content := range parts {
		entry, err := form.CreateFormFile(name, name+".json")
		if err != nil {
			t.Fatalf("create %s part: %v", name, err)
		}
		if _, err := entry.Write(content); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	if err := form.Close(); err != nil {
		t.Fatalf("close form: %v", err)
	}

	request := httptest.NewRequest(http.MethodPost, "/api/v1/migration", &body)
	request.Header.Set("Content-Type", form.FormDataContentType())

	return request
}

// migrationParts loads the five files of the valid export as parts.
func migrationParts(t *testing.T) map[string][]byte {
	t.Helper()

	parts := make(map[string][]byte, len(migrationExportFiles()))
	for _, name := range migrationExportFiles() {
		body, err := os.ReadFile(filepath.Join(validExportDir, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		parts[name] = body
	}

	return parts
}

func decodeMigration(t *testing.T, recorder *httptest.ResponseRecorder) migrationResponse {
	t.Helper()

	var response migrationResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response %q: %v", recorder.Body.String(), err)
	}

	return response
}

func userCount(t *testing.T, st *store.Store) int {
	t.Helper()

	var count int
	if err := st.Reader().QueryRow("SELECT COUNT(*) FROM users").Scan(&count); err != nil {
		t.Fatalf("count users: %v", err)
	}

	return count
}

func TestMigrationDryRunWritesNothing(t *testing.T) {
	t.Parallel()

	handler, st := migrationServer(t)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, migrationUpload(t, true, exportArchive(t), nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", recorder.Code, recorder.Body.String())
	}

	response := decodeMigration(t, recorder)
	if !response.DryRun || !response.OK {
		t.Errorf("dry_run/ok = %v/%v, want true/true", response.DryRun, response.OK)
	}
	if response.Accounts != nil {
		t.Errorf("accounts = %v, want null on a dry run", response.Accounts)
	}
	if got := userCount(t, st); got != 0 {
		t.Errorf("users = %d after a dry run, want 0", got)
	}
}

// importedReport runs a real import of the archive and returns the decoded
// report, failing when the run was refused.
func importedReport(t *testing.T, handler http.Handler) migrationResponse {
	t.Helper()

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, migrationUpload(t, false, exportArchive(t), nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", recorder.Code, recorder.Body.String())
	}

	return decodeMigration(t, recorder)
}

func TestMigrationImportsAndReturnsResetLinks(t *testing.T) {
	t.Parallel()

	handler, st := migrationServer(t)
	response := importedReport(t, handler)

	if !response.OK || response.DryRun {
		t.Fatalf("ok/dry_run = %v/%v, want true/false", response.OK, response.DryRun)
	}
	if got := userCount(t, st); got != 2 {
		t.Errorf("users = %d, want 2", got)
	}

	if len(response.Accounts) != 2 {
		t.Fatalf("accounts = %d, want one reset link per imported account", len(response.Accounts))
	}
	for _, account := range response.Accounts {
		if !strings.HasPrefix(account.ResetURL, "https://freshguard.test/password-reset/") {
			t.Errorf("reset_url = %q, want the configured base URL", account.ResetURL)
		}
		if account.Email == "" {
			t.Error("account has no email")
		}
	}
}

func TestMigrationReportCountsEveryTable(t *testing.T) {
	t.Parallel()

	handler, _ := migrationServer(t)
	response := importedReport(t, handler)

	wantTables := map[string]int{"users": 2, "locations": 3, "items": 3, "batches": 4}
	for _, table := range response.Tables {
		want, ok := wantTables[table.Table]
		if !ok {
			continue
		}
		if table.Imported != want || table.Status != "ok" {
			t.Errorf("table %s = %+v, want imported %d and status ok", table.Table, table, want)
		}
	}
	if response.Quantity.Checked != 3 {
		t.Errorf("quantity checked = %d, want 3 items compared", response.Quantity.Checked)
	}
}

func TestMigrationRefusesASecondRun(t *testing.T) {
	t.Parallel()

	handler, _ := migrationServer(t)
	importedReport(t, handler)

	second := httptest.NewRecorder()
	handler.ServeHTTP(second, migrationUpload(t, true, exportArchive(t), nil))

	if second.Code != http.StatusConflict {
		t.Fatalf("second run = %d, want 409: %s", second.Code, second.Body.String())
	}
	if !strings.Contains(second.Body.String(), `"conflict"`) {
		t.Errorf("second run body = %s, want the conflict code", second.Body.String())
	}
}

func TestMigrationAcceptsTheFiveParts(t *testing.T) {
	t.Parallel()

	handler, _ := migrationServer(t)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, migrationUpload(t, true, nil, migrationParts(t)))

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", recorder.Code, recorder.Body.String())
	}
	if !decodeMigration(t, recorder).OK {
		t.Errorf("report failed: %s", recorder.Body.String())
	}
}

func TestMigrationRefusesWhenAccountsExist(t *testing.T) {
	t.Parallel()

	clock := &testClock{now: testNow}
	accounts, stock, st := testAuth(t, clock)
	if _, err := accounts.FirstAdmin(t.Context(), auth.CreateUserInput{
		Name: "Marcelo", Email: "m@example.com", Password: "correct horse battery",
	}); err != nil {
		t.Fatalf("FirstAdmin: %v", err)
	}

	handler := New(Options{
		Version:   "1.0.0",
		Logger:    slog.New(slog.DiscardHandler),
		Web:       testWeb(),
		Auth:      accounts,
		Inventory: stock,
		Barcode:   testBarcodeClient("http://127.0.0.1:1"),
		Store:     st,
		Now:       clock.Now,
	})

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, migrationUpload(t, true, exportArchive(t), nil))

	if recorder.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409: %s", recorder.Code, recorder.Body.String())
	}
}

func TestMigrationReportsAnUnreachableDatabase(t *testing.T) {
	t.Parallel()

	handler, st := migrationServer(t)
	body := `{"dry_run":true,"source":{"kind":"mysql","host":"127.0.0.1","port":1,` +
		`"database":"freshguard","username":"freshguard","password":"s3cret-passphrase"}}`

	request := httptest.NewRequest(http.MethodPost, "/api/v1/migration", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422: %s", recorder.Code, recorder.Body.String())
	}

	var envelope errorResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("decode envelope: %v", err)
	}
	if envelope.Error.Code != CodeDatabaseUnreachable {
		t.Errorf("code = %q, want %q", envelope.Error.Code, CodeDatabaseUnreachable)
	}
	if strings.Contains(recorder.Body.String(), "s3cret-passphrase") {
		t.Errorf("the response leaks the password: %s", recorder.Body.String())
	}
	if got := userCount(t, st); got != 0 {
		t.Errorf("users = %d, want 0", got)
	}
}

func TestMigrationRejectsJSONWithoutASource(t *testing.T) {
	t.Parallel()

	handler, _ := migrationServer(t)
	request := httptest.NewRequest(http.MethodPost, "/api/v1/migration", strings.NewReader(`{"dry_run":true}`))
	request.Header.Set("Content-Type", "application/json")

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422: %s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), `"invalid_input"`) {
		t.Errorf("body = %s, want invalid_input", recorder.Body.String())
	}
}

func TestMigrationRejectsAnUnreadableExport(t *testing.T) {
	t.Parallel()

	handler, st := migrationServer(t)
	parts := migrationParts(t)
	parts["manifest.json"] = []byte(`{"format": 2, "app": "freshguard", "tables": {}}`)

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, migrationUpload(t, true, nil, parts))

	if recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422: %s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), CodeInvalidExport) {
		t.Errorf("body = %s, want invalid_export", recorder.Body.String())
	}
	if got := userCount(t, st); got != 0 {
		t.Errorf("users = %d, want 0", got)
	}
}

func TestMigrationNamesTheMissingPart(t *testing.T) {
	t.Parallel()

	handler, _ := migrationServer(t)
	parts := migrationParts(t)
	delete(parts, "batches.json")

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, migrationUpload(t, true, nil, parts))

	if recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422: %s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), "batches") {
		t.Errorf("body = %s, want the missing part named", recorder.Body.String())
	}
}

func TestMigrationRejectsAnIncompleteArchive(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	entry, err := writer.Create("manifest.json")
	if err != nil {
		t.Fatalf("zip manifest: %v", err)
	}
	if _, err := entry.Write([]byte(`{"format":1,"app":"freshguard","tables":{}}`)); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close archive: %v", err)
	}

	handler, _ := migrationServer(t)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, migrationUpload(t, true, buffer.Bytes(), nil))

	if recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422: %s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), "users.json") {
		t.Errorf("body = %s, want the first missing file named", recorder.Body.String())
	}
}

func TestMigrationRejectsAnOversizeUpload(t *testing.T) {
	t.Parallel()

	handler, _ := migrationServer(t)

	// One part of just over the cap, written as a multipart form so the request
	// is well formed: the reader must refuse it before buffering it all.
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	entry, err := form.CreateFormFile("archive", "export.zip")
	if err != nil {
		t.Fatalf("create part: %v", err)
	}
	if _, err := io.Copy(entry, io.LimitReader(repeatReader('x'), maxMigrationBody+1)); err != nil {
		t.Fatalf("write oversize part: %v", err)
	}
	if err := form.Close(); err != nil {
		t.Fatalf("close form: %v", err)
	}

	request := httptest.NewRequest(http.MethodPost, "/api/v1/migration", &body)
	request.Header.Set("Content-Type", form.FormDataContentType())

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413: %s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), CodeTooLarge) {
		t.Errorf("body = %s, want too_large", recorder.Body.String())
	}
}

// repeatReader yields the same byte forever, so an oversize body costs no
// allocation.
type repeatReader byte

func (r repeatReader) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = byte(r)
	}

	return len(p), nil
}
