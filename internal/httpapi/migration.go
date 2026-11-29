package httpapi

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/marcelorodrigo/freshguard/internal/auth"
	"github.com/marcelorodrigo/freshguard/internal/importer"
)

// Envelope codes for the migration screen, documented in docs/api.md.
const (
	// CodeInvalidExport is an export that cannot be read: a bad manifest, an
	// unparsable file, a missing part.
	CodeInvalidExport = "invalid_export"
	// CodeDatabaseUnreachable is a Laravel database that refused the connection
	// or lacks a table.
	CodeDatabaseUnreachable = "database_unreachable"
	// CodeTooLarge is a body above the upload cap.
	CodeTooLarge = "too_large"
)

const (
	// maxMigrationBody bounds an upload. A household export is kilobytes; the
	// ceiling only stops a stray upload from filling the volume.
	maxMigrationBody = 32 << 20
	// maxMigrationFormMemory is what multipart keeps in memory before spilling
	// to the temp directory.
	maxMigrationFormMemory = 4 << 20
	// migrationAccountPage is how many accounts one listing page holds.
	migrationAccountPage = 100
)

// migrationExportFiles are the five names an archive must hold, and the parts a
// multipart upload may carry instead. A function, so the package holds no
// mutable state.
func migrationExportFiles() []string {
	return []string{"manifest.json", "users.json", "locations.json", "items.json", "batches.json"}
}

// migrationRequest is the JSON body for a database source.
type migrationRequest struct {
	DryRun bool             `json:"dry_run"`
	Source *migrationSource `json:"source"`
}

// migrationSource names the Laravel database to read.
type migrationSource struct {
	Kind     string `json:"kind"`
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Database string `json:"database"`
	Username string `json:"username"`
	Password string `json:"password"`
}

// migrationImport runs the one-shot import from the browser. It is the only
// way into the importer on a host where no shell can reach the image, and it is
// deleted with the CLI subcommand after cutover (step 10 of docs/REWRITE.md).
//
// The gate is the setup flag: while the database holds no accounts, whoever can
// reach the server can already claim the first administrator, so this endpoint
// adds no surface the setup form does not. Once an account exists it refuses.
func (s *server) migration(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	required, err := s.auth.SetupRequired(ctx)
	if err != nil {
		s.internal(w, r, "migration gate", err)
		return
	}
	if !required {
		writeError(w, http.StatusConflict, CodeConflict, "this database already has accounts")
		return
	}
	if s.store == nil {
		s.internal(w, r, "migration", errors.New("migration needs a store"))
		return
	}

	dryRun, source, cleanup, inputErr := migrationInput(w, r)
	if inputErr != nil {
		if !inputErr.written {
			writeError(w, inputErr.status, inputErr.code, inputErr.message)
		}
		return
	}
	defer cleanup()

	// The reset tokens are minted inside the import transaction, so a committed
	// database can never be one nobody can sign in to. The secrets are only
	// turned into URLs once that transaction has committed.
	secrets := make(map[string]string, 16)
	options := importer.Options{DryRun: dryRun}
	if !dryRun {
		options.BeforeCommit = s.mintResetLinks(secrets)
	}

	report, importErr := importer.Import(ctx, s.store, source, options)
	if importErr != nil && len(report.Tables) == 0 {
		s.writeMigrationError(w, r, importErr)
		return
	}

	committed := importErr == nil || errors.Is(importErr, importer.ErrMaintenance)
	maintenanceError := ""
	if errors.Is(importErr, importer.ErrMaintenance) {
		maintenanceError = strings.TrimPrefix(importErr.Error(), importer.ErrMaintenance.Error()+": ")
		s.logger.LogAttrs(ctx, slog.LevelWarn, "migration maintenance",
			slog.String("error", maintenanceError))
	}

	// A run that read its source answers with its report even when it rolled
	// back: the report is the point, and every failed line already says why.
	var accounts []migrationAccount
	if committed {
		accounts = s.accountsWithLinks(ctx, r, secrets)
	}

	response := newMigrationResponse(report, dryRun, accounts)
	response.OK = report.OK() && committed
	response.MaintenanceError = maintenanceError

	s.logger.LogAttrs(ctx, slog.LevelInfo, "migration report",
		slog.Bool("dry_run", dryRun),
		slog.Bool("ok", response.OK),
		slog.Bool("committed", committed),
		slog.Int("users", accountRow(report, "users")),
		slog.Int("locations", accountRow(report, "locations")),
		slog.Int("items", accountRow(report, "items")),
		slog.Int("batches", accountRow(report, "batches")),
		slog.Int("repairs", report.Repairs.Total()),
		slog.Int("reset_links", len(accounts)),
	)

	writeJSON(w, http.StatusOK, response)
}

// accountRow reads one imported count from the report without caring whether
// the table was found.
func accountRow(report importer.Report, table string) int {
	for _, row := range report.Tables {
		if row.Name == table {
			return row.Imported
		}
	}

	return 0
}

// writeMigrationError maps an import failure to the envelope.
func (s *server) writeMigrationError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, importer.ErrUsersPresent):
		writeError(w, http.StatusConflict, CodeConflict, "this database already has accounts")
	case errors.Is(err, importer.ErrSourceUnavailable):
		// The driver's reason names the host and the failure, never the
		// credentials.
		writeError(w, http.StatusUnprocessableEntity, CodeDatabaseUnreachable, err.Error())
	default:
		writeError(w, http.StatusUnprocessableEntity, CodeInvalidExport, err.Error())
	}
}

// mintResetLinks returns the hook that creates one single-use token per
// imported account inside the import transaction. A failure rolls the whole
// import back: the importer drops the old password hashes on purpose, and the
// CLI's `user password` command needs a shell this deployment does not have, so
// a committed database without these tokens is one nobody can enter.
func (s *server) mintResetLinks(secrets map[string]string) func(context.Context, *sql.Tx, []importer.User) error {
	return func(ctx context.Context, tx *sql.Tx, users []importer.User) error {
		for _, user := range users {
			token, err := s.auth.CreateResetTokenFor(ctx, tx, string(user.ID))
			if err != nil {
				return fmt.Errorf("reset link for %s: %w", user.Email, err)
			}
			secrets[user.Email] = token.Secret
		}

		return nil
	}
}

// accountsWithLinks pairs every imported account with the token minted inside
// the import transaction, so showing them cannot fail after the commit.
func (s *server) accountsWithLinks(ctx context.Context, r *http.Request, secrets map[string]string) []migrationAccount {
	base := s.publicBaseURL(r)

	var accounts []migrationAccount
	for page := 1; ; page++ {
		result, err := s.auth.ListUsers(ctx, auth.ListUsersParams{Page: page, PerPage: migrationAccountPage})
		if err != nil {
			s.logger.LogAttrs(ctx, slog.LevelError, "migration accounts",
				slog.String("error", err.Error()))
			return accounts
		}

		for _, user := range result.Users {
			account := migrationAccount{Name: user.Name, Email: user.Email, IsAdmin: user.IsAdmin}
			if secret, ok := secrets[user.Email]; ok {
				account.ResetURL = base + "/password-reset/" + secret
			}
			accounts = append(accounts, account)
		}

		if page >= result.Pages || len(result.Users) == 0 {
			return accounts
		}
	}
}

// publicBaseURL prefers the configured base URL, because a link copied out of
// the report must work from any device.
func (s *server) publicBaseURL(r *http.Request) string {
	if s.baseURL != "" {
		return strings.TrimSuffix(s.baseURL, "/")
	}

	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	if forwarded := r.Header.Get("X-Forwarded-Proto"); forwarded != "" {
		scheme = strings.TrimSpace(strings.Split(forwarded, ",")[0])
	}

	return scheme + "://" + r.Host
}

// migrationInputError is a request the handler refuses before importing.
type migrationInputError struct {
	status  int
	code    string
	message string
	// written marks a failure whose response the caller already sent, such as
	// a body that is not JSON at all.
	written bool
}

// migrationInput reads the source and the dry-run flag from either a JSON body
// naming a database or a multipart upload carrying the export files.
func migrationInput(w http.ResponseWriter, r *http.Request) (bool, importer.Source, func(), *migrationInputError) {
	contentType := r.Header.Get("Content-Type")

	switch {
	case strings.HasPrefix(contentType, "application/json"):
		return migrationJSONInput(w, r)
	case strings.HasPrefix(contentType, "multipart/form-data"):
		return migrationMultipartInput(w, r)
	default:
		return false, nil, noCleanup, &migrationInputError{
			status:  http.StatusUnprocessableEntity,
			code:    CodeInvalidInput,
			message: "request body must be JSON naming a database or multipart/form-data with the export files",
		}
	}
}

func migrationJSONInput(w http.ResponseWriter, r *http.Request) (bool, importer.Source, func(), *migrationInputError) {
	var req migrationRequest
	if !decodeJSON(w, r, &req) {
		return false, nil, noCleanup, &migrationInputError{written: true}
	}

	if req.Source == nil || !strings.EqualFold(req.Source.Kind, "mysql") {
		return false, nil, noCleanup, &migrationInputError{
			status:  http.StatusUnprocessableEntity,
			code:    CodeInvalidInput,
			message: `source.kind must be "mysql"`,
		}
	}

	source := req.Source
	if strings.TrimSpace(source.Host) == "" || strings.TrimSpace(source.Database) == "" {
		return false, nil, noCleanup, &migrationInputError{
			status:  http.StatusUnprocessableEntity,
			code:    CodeInvalidInput,
			message: "source.host and source.database are required",
		}
	}
	if source.Port < 0 || source.Port > 65535 {
		return false, nil, noCleanup, &migrationInputError{
			status:  http.StatusUnprocessableEntity,
			code:    CodeInvalidInput,
			message: "source.port must be a port number",
		}
	}

	return req.DryRun, importer.MySQL{
		Host:     strings.TrimSpace(source.Host),
		Port:     source.Port,
		Database: strings.TrimSpace(source.Database),
		Username: source.Username,
		Password: source.Password,
	}, noCleanup, nil
}

func migrationMultipartInput(w http.ResponseWriter, r *http.Request) (bool, importer.Source, func(), *migrationInputError) {
	r.Body = http.MaxBytesReader(w, r.Body, maxMigrationBody)
	if err := r.ParseMultipartForm(maxMigrationFormMemory); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return false, nil, noCleanup, &migrationInputError{
				status:  http.StatusRequestEntityTooLarge,
				code:    CodeTooLarge,
				message: "the upload is larger than 32 MB",
			}
		}

		return false, nil, noCleanup, &migrationInputError{
			status:  http.StatusUnprocessableEntity,
			code:    CodeInvalidInput,
			message: "the upload is not a readable multipart form",
		}
	}

	dryRun, err := strconv.ParseBool(strings.TrimSpace(r.FormValue("dry_run")))
	if err != nil && strings.TrimSpace(r.FormValue("dry_run")) != "" {
		return false, nil, noCleanup, &migrationInputError{
			status:  http.StatusUnprocessableEntity,
			code:    CodeInvalidInput,
			message: "dry_run must be true or false",
		}
	}

	dir, err := os.MkdirTemp("", "freshguard-migration-*")
	if err != nil {
		return false, nil, noCleanup, &migrationInputError{
			status:  http.StatusInternalServerError,
			code:    CodeInternal,
			message: "could not prepare a directory for the upload",
		}
	}
	cleanup := func() { _ = os.RemoveAll(dir) }

	if file, _, err := r.FormFile("archive"); err == nil {
		defer func() { _ = file.Close() }()
		if err := extractArchive(file, dir); err != nil {
			cleanup()
			return false, nil, noCleanup, &migrationInputError{
				status:  http.StatusUnprocessableEntity,
				code:    CodeInvalidExport,
				message: err.Error(),
			}
		}

		return dryRun, importer.Files{Dir: dir}, cleanup, nil
	}

	for _, name := range migrationExportFiles() {
		file, err := exportPart(r, name)
		if err != nil {
			cleanup()
			return false, nil, noCleanup, &migrationInputError{
				status:  http.StatusUnprocessableEntity,
				code:    CodeInvalidExport,
				message: fmt.Sprintf("missing part %q: upload an archive or all five files", partName(name)),
			}
		}
		writeErr := writePart(file, filepath.Join(dir, name))
		_ = file.Close()
		if writeErr != nil {
			cleanup()
			return false, nil, noCleanup, &migrationInputError{
				status:  http.StatusUnprocessableEntity,
				code:    CodeInvalidExport,
				message: writeErr.Error(),
			}
		}
	}

	return dryRun, importer.Files{Dir: dir}, cleanup, nil
}

// partName is the multipart field a file travels in: the bare name, which is
// what the screen sends, without the .json it is written under.
func partName(fileName string) string {
	return strings.TrimSuffix(fileName, ".json")
}

// exportPart finds one export file in the form, accepting the bare field name
// the browser sends and the file name itself for a hand-built upload.
func exportPart(r *http.Request, fileName string) (multipart.File, error) {
	file, _, err := r.FormFile(partName(fileName))
	if err == nil {
		return file, nil
	}

	file, _, err = r.FormFile(fileName)
	if err != nil {
		return nil, err
	}

	return file, nil
}

// extractArchive unpacks the five export files, ignoring everything else in the
// archive. Only those five names are ever written, so an archive cannot name a
// path outside the directory.
func extractArchive(body io.Reader, dir string) error {
	data, err := io.ReadAll(body)
	if err != nil {
		return fmt.Errorf("read the archive: %w", err)
	}

	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return fmt.Errorf("the archive is not a readable zip: %w", err)
	}

	found := make(map[string]bool, len(migrationExportFiles()))
	remaining := int64(maxMigrationBody)
	for _, entry := range reader.File {
		name := filepath.Base(entry.Name)
		if !isExportFile(name) {
			continue
		}

		body, err := entry.Open()
		if err != nil {
			return fmt.Errorf("read %s: %w", name, err)
		}
		// Every entry counts against the budget, including a repeated name, so a
		// duplicate cannot buy extra bytes.
		written, writeErr := writeLimited(body, filepath.Join(dir, name), remaining)
		_ = body.Close()
		remaining -= written
		if writeErr != nil {
			return writeErr
		}
		found[name] = true
	}

	for _, name := range migrationExportFiles() {
		if !found[name] {
			return fmt.Errorf("the archive has no %s", name)
		}
	}

	return nil
}

func isExportFile(name string) bool {
	for _, expected := range migrationExportFiles() {
		if name == expected {
			return true
		}
	}

	return false
}

func writePart(body io.Reader, path string) error {
	_, err := writeLimited(body, path, unlimited)
	return err
}

// unlimited marks a copy with no budget. A negative budget would be read as an
// empty reader by io.LimitReader, so the sentinel stays explicit.
const unlimited int64 = -1

// writeLimited copies at most budget bytes, so a decompressed archive cannot
// grow past the cap it was uploaded under. It returns what it wrote, which the
// caller subtracts from the remaining budget.
func writeLimited(body io.Reader, path string, budget int64) (int64, error) {
	file, err := os.Create(path)
	if err != nil {
		return 0, fmt.Errorf("write %s: %w", filepath.Base(path), err)
	}
	defer func() { _ = file.Close() }()

	limit := int64(math.MaxInt64)
	if budget != unlimited {
		limit = budget + 1
	}

	written, err := io.Copy(file, io.LimitReader(body, limit))
	if err != nil {
		return written, fmt.Errorf("write %s: %w", filepath.Base(path), err)
	}
	if budget != unlimited && written > budget {
		return written, fmt.Errorf("%s: the archive unpacks to more than %d MB", filepath.Base(path), maxMigrationBody>>20)
	}

	return written, nil
}

// noCleanup is the cleanup a request that opened nothing hands back, so the
// handler can always defer one.
func noCleanup() {
	// Nothing was extracted: the JSON path names a database and writes no file.
}
