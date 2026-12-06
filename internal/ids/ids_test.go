package ids

import (
	"strings"
	"testing"

	"github.com/google/uuid"
)

// TestNewIsUUIDv7 pins the format decision D6: text keys that sort by creation
// time and survive an import.
func TestNewIsUUIDv7(t *testing.T) {
	t.Parallel()

	id := New()

	parsed, err := uuid.Parse(id)
	if err != nil {
		t.Fatalf("Parse(%q): %v", id, err)
	}
	if got := parsed.Version(); got != 7 {
		t.Errorf("version = %d, want 7", got)
	}
	if got := parsed.Variant(); got != uuid.RFC4122 {
		t.Errorf("variant = %v, want RFC4122", got)
	}
	if New() == id {
		t.Error("two calls returned the same id")
	}
}

func TestValidAcceptsOnlyTheCanonicalShape(t *testing.T) {
	t.Parallel()

	canonical := New()
	parsed, err := uuid.Parse(canonical)
	if err != nil {
		t.Fatalf("Parse(%q): %v", canonical, err)
	}

	cases := map[string]bool{
		canonical:                              true,
		"0190a1b2-0000-7000-8000-0000":         false,
		strings.ToUpper(canonical):             true,
		"urn:uuid:" + canonical:                false,
		"{" + canonical + "}":                  false,
		strings.ReplaceAll(canonical, "-", ""): false,
		"":                                     false,
		"not a uuid and certainly not 36":      false,
	}

	for value, want := range cases {
		if got := Valid(value); got != want {
			t.Errorf("Valid(%q) = %t, want %t", value, got, want)
		}
	}

	if !Valid(parsed.String()) {
		t.Error("a parsed uuid did not validate")
	}
}

func TestValidV7RejectsOtherVersions(t *testing.T) {
	t.Parallel()

	cases := map[string]bool{
		New():                                  true,
		"9f1c1c9e-8b0a-4f0e-9a55-1d2e3f4a5b6c": false,
		"0190a1b2-0000-0000-8000-000000000000": false,
	}

	for value, want := range cases {
		if got := ValidV7(value); got != want {
			t.Errorf("ValidV7(%q) = %t, want %t", value, got, want)
		}
	}
}
