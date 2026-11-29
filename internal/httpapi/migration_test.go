package httpapi

import (
	"archive/zip"
	"bytes"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/marcelorodrigo/freshguard/internal/auth"
	"github.com/marcelorodrigo/freshguard/internal/importer"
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
		entry, err := form.CreateFormFile(partName(name), name)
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

func TestMigrationRefusesWithoutAStore(t *testing.T) {
	t.Parallel()

	// The gate is the setup flag, which the auth service answers from its own
	// pool: a handler built without a store reaches the store check and must
	// say so rather than panic.
	clock := &testClock{now: testNow}
	accounts, stock, _ := testAuth(t, clock)

	handler := New(Options{
		Version:   "1.0.0",
		Logger:    slog.New(slog.DiscardHandler),
		Web:       testWeb(),
		Auth:      accounts,
		Inventory: stock,
		Barcode:   testBarcodeClient("http://127.0.0.1:1"),
		Now:       clock.Now,
	})

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, migrationUpload(t, true, exportArchive(t), nil))

	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500: %s", recorder.Code, recorder.Body.String())
	}
	if code := decodeError(t, recorder).Code; code != CodeInternal {
		t.Errorf("code = %q, want %q", code, CodeInternal)
	}
}

func TestAccountRowReadsAMissingTableAsZero(t *testing.T) {
	t.Parallel()

	report := importer.Report{Tables: []importer.TableReport{{Name: "users", Imported: 2}}}

	if got := accountRow(report, "users"); got != 2 {
		t.Errorf("accountRow(users) = %d, want 2", got)
	}
	if got := accountRow(report, "batches"); got != 0 {
		t.Errorf("accountRow(batches) = %d, want 0 for a table the report omits", got)
	}
}

func TestWriteMigrationErrorMapsEveryCause(t *testing.T) {
	t.Parallel()

	srv := &server{}
	cases := []struct {
		name   string
		err    error
		status int
		code   string
	}{
		{"users present", importer.ErrUsersPresent, http.StatusConflict, CodeConflict},
		{"source unavailable", importer.ErrSourceUnavailable, http.StatusUnprocessableEntity, CodeDatabaseUnreachable},
		{"unreadable export", errors.New("manifest is not JSON"), http.StatusUnprocessableEntity, CodeInvalidExport},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			recorder := httptest.NewRecorder()
			srv.writeMigrationError(recorder, httptest.NewRequest(http.MethodPost, "/api/v1/migration", nil), tc.err)

			if recorder.Code != tc.status {
				t.Errorf("status = %d, want %d", recorder.Code, tc.status)
			}
			if code := decodeError(t, recorder).Code; code != tc.code {
				t.Errorf("code = %q, want %q", code, tc.code)
			}
		})
	}
}

func TestPublicBaseURL(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		baseURL   string
		host      string
		forwarded string
		tls       bool
		want      string
	}{
		{"configured wins", "https://freshguard.test/", "127.0.0.1:8080", "", false, "https://freshguard.test"},
		{"plain request", "", "127.0.0.1:8080", "", false, "http://127.0.0.1:8080"},
		{"tls request", "", "freshguard.test", "", true, "https://freshguard.test"},
		{"first forwarded proto", "", "freshguard.test", "https, http", false, "https://freshguard.test"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			request := httptest.NewRequest(http.MethodPost, "http://"+tc.host+"/api/v1/migration", nil)
			request.Host = tc.host
			if tc.tls {
				request.TLS = &tls.ConnectionState{}
			}
			if tc.forwarded != "" {
				request.Header.Set("X-Forwarded-Proto", tc.forwarded)
			}

			srv := &server{baseURL: tc.baseURL}
			if got := srv.publicBaseURL(request); got != tc.want {
				t.Errorf("publicBaseURL = %q, want %q", got, tc.want)
			}
		})
	}
}

// migrationJSON posts a JSON body at the endpoint and returns the recorder.
func migrationJSON(t *testing.T, handler http.Handler, body string) *httptest.ResponseRecorder {
	t.Helper()

	request := httptest.NewRequest(http.MethodPost, "/api/v1/migration", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	return recorder
}

func TestMigrationRejectsAnUnknownContentType(t *testing.T) {
	t.Parallel()

	handler, _ := migrationServer(t)
	request := httptest.NewRequest(http.MethodPost, "/api/v1/migration", strings.NewReader("users=2"))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422: %s", recorder.Code, recorder.Body.String())
	}
	if code := decodeError(t, recorder).Code; code != CodeInvalidInput {
		t.Errorf("code = %q, want %q", code, CodeInvalidInput)
	}
}

func TestMigrationRejectsAMalformedJSONBody(t *testing.T) {
	t.Parallel()

	handler, _ := migrationServer(t)
	recorder := migrationJSON(t, handler, `{"dry_run":`)

	if recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422: %s", recorder.Code, recorder.Body.String())
	}
	if code := decodeError(t, recorder).Code; code != CodeInvalidInput {
		t.Errorf("code = %q, want %q", code, CodeInvalidInput)
	}
}

func TestMigrationValidatesTheDatabaseSource(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		body string
	}{
		{"kind", `{"dry_run":true,"source":{"kind":"postgres","host":"db","database":"freshguard"}}`},
		{"host", `{"dry_run":true,"source":{"kind":"mysql","database":"freshguard"}}`},
		{"database", `{"dry_run":true,"source":{"kind":"mysql","host":"db"}}`},
		{"port", `{"dry_run":true,"source":{"kind":"mysql","host":"db","database":"freshguard","port":70000}}`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			handler, st := migrationServer(t)
			recorder := migrationJSON(t, handler, tc.body)

			if recorder.Code != http.StatusUnprocessableEntity {
				t.Fatalf("status = %d, want 422: %s", recorder.Code, recorder.Body.String())
			}
			if code := decodeError(t, recorder).Code; code != CodeInvalidInput {
				t.Errorf("code = %q, want %q", code, CodeInvalidInput)
			}
			if got := userCount(t, st); got != 0 {
				t.Errorf("users = %d, want 0 after a refused request", got)
			}
		})
	}
}

func TestMigrationRejectsAnUnreadableMultipartForm(t *testing.T) {
	t.Parallel()

	handler, _ := migrationServer(t)
	request := httptest.NewRequest(http.MethodPost, "/api/v1/migration", strings.NewReader("not a multipart body"))
	request.Header.Set("Content-Type", `multipart/form-data; boundary=freshguard`)

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422: %s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), "not a readable multipart form") {
		t.Errorf("body = %s, want the multipart message", recorder.Body.String())
	}
}

func TestMigrationRejectsAnInvalidDryRunFlag(t *testing.T) {
	t.Parallel()

	handler, _ := migrationServer(t)

	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	if err := form.WriteField("dry_run", "yes"); err != nil {
		t.Fatalf("write dry_run: %v", err)
	}
	if err := form.Close(); err != nil {
		t.Fatalf("close form: %v", err)
	}

	request := httptest.NewRequest(http.MethodPost, "/api/v1/migration", &body)
	request.Header.Set("Content-Type", form.FormDataContentType())

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422: %s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), "dry_run must be true or false") {
		t.Errorf("body = %s, want the dry_run message", recorder.Body.String())
	}
}

func TestExtractArchiveRejectsANonZip(t *testing.T) {
	t.Parallel()

	err := extractArchive(strings.NewReader("this is not a zip"), t.TempDir())
	if err == nil {
		t.Fatal("extractArchive(garbage) = nil, want an error")
	}
	if !strings.Contains(err.Error(), "readable zip") {
		t.Errorf("error = %v, want the zip message", err)
	}
}

func TestExtractArchiveIgnoresUnrelatedEntries(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	names := append(migrationExportFiles(), "notes.txt")
	for _, name := range names {
		entry, err := writer.Create(name)
		if err != nil {
			t.Fatalf("zip %s: %v", name, err)
		}
		if _, err := entry.Write([]byte(`{"format":1,"app":"freshguard","tables":{}}`)); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close archive: %v", err)
	}

	dir := t.TempDir()
	if err := extractArchive(bytes.NewReader(buffer.Bytes()), dir); err != nil {
		t.Fatalf("extractArchive: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "notes.txt")); !os.IsNotExist(err) {
		t.Errorf("notes.txt was written out of the archive: %v", err)
	}
	for _, name := range migrationExportFiles() {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("%s missing after extraction: %v", name, err)
		}
	}
}

func TestIsExportFile(t *testing.T) {
	t.Parallel()

	if !isExportFile("batches.json") {
		t.Error("isExportFile(batches.json) = false, want true")
	}
	if isExportFile("notes.txt") {
		t.Error("isExportFile(notes.txt) = true, want false")
	}
}

// failingReader is a body that fails mid-copy, so writePart's io.Copy error
// branch is reachable.
type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("the source went away") }

func TestWritePartReportsFailures(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		path string
		body io.Reader
	}{
		{"unwritable destination", filepath.Join(t.TempDir(), "missing", "users.json"), strings.NewReader("{}")},
		{"failing source", filepath.Join(t.TempDir(), "users.json"), failingReader{}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			err := writePart(tc.body, tc.path)
			if err == nil {
				t.Fatal("writePart = nil, want an error")
			}
			if !strings.Contains(err.Error(), "users.json") {
				t.Errorf("error = %v, want the file named", err)
			}
		})
	}
}

func TestNewMigrationResponseListsTheRepairsThatHappened(t *testing.T) {
	t.Parallel()

	report := importer.Report{Repairs: importer.Repairs{ParentsCleared: 2, UnusableDate: 1}}
	response := newMigrationResponse(report, true, nil)

	want := []migrationRepair{
		{Kind: "location_parents_cleared", Count: 2},
		{Kind: "batches_unusable_date", Count: 1},
	}
	if !slices.Equal(response.Repairs, want) {
		t.Errorf("repairs = %+v, want %+v", response.Repairs, want)
	}
}

func TestExtractArchiveRefusesAnUnpackedBomb(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for _, name := range migrationExportFiles() {
		entry, err := writer.Create(name)
		if err != nil {
			t.Fatalf("zip %s: %v", name, err)
		}
		if _, err := io.Copy(entry, io.LimitReader(repeatReader('x'), maxMigrationBody+1)); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close archive: %v", err)
	}

	dir := t.TempDir()
	err := extractArchive(bytes.NewReader(buffer.Bytes()), dir)
	if err == nil {
		t.Fatal("extractArchive(bomb) = nil, want the budget to refuse it")
	}
	if !strings.Contains(err.Error(), "unpacks to more than") {
		t.Errorf("error = %v, want the budget named", err)
	}
}

func TestMigrationReportsAMaintenanceFailureWithoutLosingTheImport(t *testing.T) {
	t.Parallel()

	clock := &testClock{now: testNow}
	accounts, stock, st := testAuth(t, clock)
	handler := New(Options{
		Version:   "1.0.0",
		Logger:    slog.New(slog.DiscardHandler),
		Web:       testWeb(),
		Auth:      accounts,
		Inventory: stock,
		Barcode:   testBarcodeClient("http://127.0.0.1:1"),
		Store:     st,
		BaseURL:   "https://freshguard.test",
		Now:       clock.Now,
	})

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, migrationUpload(t, false, exportArchive(t), nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", recorder.Code, recorder.Body.String())
	}

	response := decodeMigration(t, recorder)
	if !response.OK || len(response.Accounts) != 2 {
		t.Errorf("ok/accounts = %v/%d, want a committed run with both links",
			response.OK, len(response.Accounts))
	}
	if got := userCount(t, st); got != 2 {
		t.Errorf("users = %d, want 2", got)
	}
}
