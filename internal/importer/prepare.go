package importer

import (
	"fmt"
	"strings"
	"time"
)

// Repairs counts every row and edge the importer had to fix. The report prints
// the non-zero ones, so a run never repairs quietly.
type Repairs struct {
	ParentsCleared  int
	NonPositive     int
	MissingItem     int
	MissingLocation int
	UnusableDate    int
}

// Repair is one repair that happened, named once for the CLI report and the
// migration screen, so the two can never drift apart.
type Repair struct {
	// Code is the stable identifier the API answers; the screen translates it.
	Code string
	// Label is the English sentence the CLI prints.
	Label string
	Count int
}

// List returns the repairs that happened, in the order the report prints them.
func (r Repairs) List() []Repair {
	named := []Repair{
		{"location_parents_cleared", "location parents cleared", r.ParentsCleared},
		{"batches_quantity_non_positive", "batches quantity non-positive", r.NonPositive},
		{"batches_missing_item", "batches missing item", r.MissingItem},
		{"batches_missing_location", "batches missing location", r.MissingLocation},
		{"batches_unusable_date", "batches unusable date", r.UnusableDate},
	}

	listed := make([]Repair, 0, len(named))
	for _, repair := range named {
		if repair.Count > 0 {
			listed = append(listed, repair)
		}
	}

	return listed
}

// Dropped is the number of batches the run threw away.

// Dropped is the number of batches the run threw away.
func (r Repairs) Dropped() int {
	return r.NonPositive + r.MissingItem + r.MissingLocation + r.UnusableDate
}

// Total is every repair of any kind.

// Total is every repair of any kind.
func (r Repairs) Total() int {
	return r.Dropped() + r.ParentsCleared
}

// prepared is the export after validation: the rows that will be written, the
// counts the report compares, and what had to be fixed on the way.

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

// normalizePair normalizes created_at and updated_at together, because the
// second falls back to the first.
func normalizePair(createdAt, updatedAt, now string) (string, string) {
	created := timestamp(createdAt, now)
	return created, timestamp(updatedAt, created)
}

// timestamp parses the ISO 8601 the exporter writes, or the MySQL
// "2006-01-02 15:04:05" an old row can still hold, and returns fallback when
// neither parses.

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
