// Package ids generates the identifiers the database uses.
//
// Every table keys on a UUIDv7 text value: sortable by creation time, stable
// through an import, and usable in a URL without a lookup.
package ids

import "github.com/google/uuid"

// New returns a fresh UUIDv7 in its canonical text form.
//
// It panics when the system random source fails, which is the condition
// crypto/rand reports as unrecoverable; the server has no sensible fallback.
func New() string {
	return uuid.Must(uuid.NewV7()).String()
}

// Valid reports whether s is a UUID in its canonical text form. The canonical
// shape is what a header may carry: the parser's other spellings (a urn: prefix,
// braces, no hyphens) are accepted by uuid.Parse but are not what this app
// writes, and a value that is echoed and logged should have one shape.
func Valid(s string) bool {
	if len(s) != 36 {
		return false
	}

	_, err := uuid.Parse(s)

	return err == nil
}

// ValidV7 reports whether s is a canonical UUIDv7. It is the shape
// POST /api/items accepts as a client-generated id: the keys this app writes,
// so text order still means creation order.
func ValidV7(s string) bool {
	if !Valid(s) {
		return false
	}

	parsed, err := uuid.Parse(s)

	return err == nil && parsed.Version() == 7
}
