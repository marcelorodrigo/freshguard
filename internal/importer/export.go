package importer

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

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

// ID is a primary key decoded from either a JSON string (the uuid tables) or a
// JSON number, which is how the old users table exported its bigint ids.
type ID string

// UnmarshalJSON accepts a string, a number, or null.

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
