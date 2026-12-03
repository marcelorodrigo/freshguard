package inventory

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/marcelorodrigo/freshguard/internal/ids"
	"github.com/marcelorodrigo/freshguard/internal/pagination"
)

// locationSelect reads a location with its parent's name and batch count. The
// list adds a WHERE and GROUP BY; the single read adds an id predicate.
const locationSelect = `SELECT
	l.id, l.name, COALESCE(l.description, ''), l.expiration_notify_days,
	COALESCE(l.parent_id, ''), COALESCE(p.name, ''),
	COUNT(b.id) AS batch_count,
	l.created_at, l.updated_at
FROM locations l
LEFT JOIN locations p ON p.id = l.parent_id
LEFT JOIN batches b ON b.location_id = l.id`

// locationSortable is the sort surface of GET /api/v1/locations.
func locationSortable() pagination.Sortable {
	return pagination.Sortable{
		Fields: []pagination.Field{
			{Name: "name", Expr: "l.name"},
			{Name: "created_at", Expr: "l.created_at"},
			{Name: "updated_at", Expr: "l.updated_at"},
		},
		Default: "+name",
		ID:      pagination.Field{Name: "id", Expr: "l.id"},
	}
}

// locationKey renders one location's value for a sort field.
func locationKey(field string, location Location) pagination.Value {
	switch field {
	case "created_at":
		return pagination.Text(formatTime(location.CreatedAt))
	case "updated_at":
		return pagination.Text(formatTime(location.UpdatedAt))
	default:
		return pagination.Text(location.Name)
	}
}

// locationKeys renders the sort-key values of one row of a page, id last.
func locationKeys(spec []pagination.Key, locations []Location, index int) []pagination.Value {
	if index < 0 || index >= len(locations) {
		return nil
	}

	values := make([]pagination.Value, 0, len(spec)+1)
	for _, key := range spec {
		values = append(values, locationKey(key.Field.Name, locations[index]))
	}

	return append(values, pagination.Text(locations[index].ID))
}

// ListLocations returns one page of locations with their parent name and the
// number of batches each holds.
func (s *Service) ListLocations(ctx context.Context, query pagination.Query) (LocationPage, error) {
	request, err := query.Parse(locationSortable())
	if err != nil {
		return LocationPage{}, err
	}

	locations, span, err := s.locationPage(ctx, request)
	if err != nil {
		return LocationPage{}, err
	}

	final, err := s.locationTail(ctx, request, span)
	if err != nil {
		return LocationPage{}, err
	}

	return LocationPage{
		Locations: locations,
		Q:         request.Filter,
		Page: span.Page(request,
			locationKeys(request.Sort, locations, 0),
			locationKeys(request.Sort, locations, len(locations)-1),
			final),
	}, nil
}

// locationPage reads one page of locations in the direction the request
// travels.
func (s *Service) locationPage(ctx context.Context, request pagination.Request) ([]Location, pagination.Span, error) {
	where, filterArgs := locationFilter(request.Filter)
	predicate, predicateArgs := pagination.Where(request.Cursor, locationSortable().ID)

	statement := locationSelect + "\n" + where + " GROUP BY l.id"
	if predicate != "" {
		statement += " HAVING " + predicate
	}
	statement += " ORDER BY " +
		pagination.Order(request.Sort, locationSortable().ID, request.Backward()) + " LIMIT ?"

	// One row beyond the page tells the page whether another one follows.
	args := slices.Concat(filterArgs, predicateArgs, []any{request.Limit + 1})
	locations, err := s.readLocations(ctx, statement, args)
	if err != nil {
		return nil, pagination.Span{}, err
	}

	span := pagination.Span{
		Limit:    request.Limit,
		Rows:     len(locations),
		Resumed:  request.Resumed(),
		Backward: request.Backward(),
	}

	return pagination.Cut(locations, span), span, nil
}

// locationTail reads the collection from its end to find where its final page
// starts, which is what the `last` link points at.
func (s *Service) locationTail(ctx context.Context, request pagination.Request, span pagination.Span) ([]pagination.Value, error) {
	if !span.More() {
		return nil, nil
	}

	where, filterArgs := locationFilter(request.Filter)
	statement := locationSelect + "\n" + where + " GROUP BY l.id ORDER BY " +
		pagination.Order(request.Sort, locationSortable().ID, true) + " LIMIT ?"

	locations, err := s.readLocations(ctx, statement, slices.Concat(filterArgs, []any{request.Limit + 1}))
	if err != nil {
		return nil, err
	}

	// The cursor resumes after the row it names, so the final page starts one
	// row past the one named here.
	return locationKeys(request.Sort, locations, request.Limit), nil
}

// readLocations runs one page query and scans its rows in order.
func (s *Service) readLocations(ctx context.Context, statement string, args []any) ([]Location, error) {
	rows, err := s.db.Reader().QueryContext(ctx, statement, args...)
	if err != nil {
		return nil, fmt.Errorf("list locations: %w", err)
	}
	defer func() { _ = rows.Close() }()

	locations := []Location{}
	for rows.Next() {
		location, err := scanLocation(rows)
		if err != nil {
			return nil, fmt.Errorf("scan location: %w", err)
		}
		locations = append(locations, location)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read locations: %w", err)
	}

	return locations, nil
}

// CreateLocation inserts one location and links its parent, one transaction.
func (s *Service) CreateLocation(ctx context.Context, in LocationInput) (Location, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.Description = strings.TrimSpace(in.Description)
	in.ParentID = strings.TrimSpace(in.ParentID)

	if err := validateLocation(in.Name, in.Description, in.ExpirationNotifyDays); err != nil {
		return Location{}, err
	}

	now := s.now().UTC()
	locationID := ids.New()

	tx, err := s.db.Writer().BeginTx(ctx, nil)
	if err != nil {
		return Location{}, fmt.Errorf("begin create location: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if err := checkLocationParent(ctx, tx, locationID, in.ParentID); err != nil {
		return Location{}, err
	}

	if _, err := tx.ExecContext(ctx, `INSERT INTO locations
		(id, name, description, expiration_notify_days, parent_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		locationID, in.Name, nullable(in.Description), in.ExpirationNotifyDays,
		nullable(in.ParentID), formatTime(now), formatTime(now)); err != nil {
		return Location{}, fmt.Errorf("insert location: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return Location{}, fmt.Errorf("commit create location: %w", err)
	}

	return s.location(ctx, locationID)
}

// UpdateLocation changes the submitted fields. A nil patch field keeps the
// stored value; an empty parent_id makes the location a root location.
func (s *Service) UpdateLocation(ctx context.Context, locationID string, patch LocationPatch) (Location, error) {
	tx, err := s.db.Writer().BeginTx(ctx, nil)
	if err != nil {
		return Location{}, fmt.Errorf("begin update location: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var (
		name        string
		description string
		days        int
		parent      sql.NullString
	)
	if err := tx.QueryRowContext(ctx, `SELECT
			name, COALESCE(description, ''), expiration_notify_days, parent_id
		FROM locations WHERE id = ?`, locationID).Scan(&name, &description, &days, &parent); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Location{}, ErrLocationNotFound
		}
		return Location{}, fmt.Errorf("read location %s for update: %w", locationID, err)
	}

	parentID := parent.String
	if patch.Name != nil {
		name = strings.TrimSpace(*patch.Name)
	}
	if patch.Description != nil {
		description = strings.TrimSpace(*patch.Description)
	}
	if patch.ExpirationNotifyDays != nil {
		days = *patch.ExpirationNotifyDays
	}
	if patch.ParentID != nil {
		parentID = strings.TrimSpace(*patch.ParentID)
	}

	if err := validateLocation(name, description, days); err != nil {
		return Location{}, err
	}
	if err := checkLocationParent(ctx, tx, locationID, parentID); err != nil {
		return Location{}, err
	}

	if _, err := tx.ExecContext(ctx, `UPDATE locations
		SET name = ?, description = ?, expiration_notify_days = ?, parent_id = ?, updated_at = ?
		WHERE id = ?`,
		name, nullable(description), days, nullable(parentID),
		formatTime(s.now().UTC()), locationID); err != nil {
		return Location{}, fmt.Errorf("update location %s: %w", locationID, err)
	}

	if err := tx.Commit(); err != nil {
		return Location{}, fmt.Errorf("commit update location: %w", err)
	}

	return s.location(ctx, locationID)
}

// DeleteLocation removes one location. Children become root locations through
// parent_id's ON DELETE SET NULL; a location that still holds batches is
// refused, matching the foreign key that protects the row too.
func (s *Service) DeleteLocation(ctx context.Context, locationID string) error {
	tx, err := s.db.Writer().BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin delete location: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	found, err := rowExists(ctx, tx, "locations", locationID)
	if err != nil {
		return fmt.Errorf("read location %s: %w", locationID, err)
	}
	if !found {
		return ErrLocationNotFound
	}

	inUse, err := locationsWithBatches(ctx, tx, []string{locationID})
	if err != nil {
		return err
	}
	if len(inUse) > 0 {
		return &LocationHasBatchesError{IDs: inUse}
	}

	if _, err := tx.ExecContext(ctx, "DELETE FROM locations WHERE id = ?", locationID); err != nil {
		return fmt.Errorf("delete location %s: %w", locationID, err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit delete location: %w", err)
	}
	return nil
}

// BulkDeleteLocations deletes every listed location in one transaction. One
// location that still holds batches refuses the whole selection, matching the
// old bulk action; missing and duplicate ids are ignored.
func (s *Service) BulkDeleteLocations(ctx context.Context, locationIDs []string) (int, error) {
	unique := uniqueNonEmpty(locationIDs)
	if len(unique) == 0 {
		return 0, nil
	}

	tx, err := s.db.Writer().BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("begin bulk delete locations: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	inUse, err := locationsWithBatches(ctx, tx, unique)
	if err != nil {
		return 0, err
	}
	if len(inUse) > 0 {
		return 0, &LocationHasBatchesError{IDs: inUse}
	}

	selected, err := jsonIDs(unique)
	if err != nil {
		return 0, err
	}

	result, err := tx.ExecContext(ctx,
		"DELETE FROM locations WHERE id IN (SELECT value FROM json_each(?))", selected)
	if err != nil {
		return 0, fmt.Errorf("bulk delete locations: %w", err)
	}
	deleted, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("count bulk deleted locations: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit bulk delete locations: %w", err)
	}

	return int(deleted), nil
}

// location reads one location with its parent name and batch count.
func (s *Service) location(ctx context.Context, locationID string) (Location, error) {
	location, err := scanLocation(s.db.Reader().QueryRowContext(ctx,
		locationSelect+" WHERE l.id = ? GROUP BY l.id", locationID))
	if errors.Is(err, sql.ErrNoRows) {
		return Location{}, ErrLocationNotFound
	}
	if err != nil {
		return Location{}, fmt.Errorf("read location %s: %w", locationID, err)
	}
	return location, nil
}

func validateLocation(name, description string, days int) error {
	switch {
	case name == "":
		return fieldError("name", "required")
	case utf8.RuneCountInString(name) > MaxNameLength:
		return fieldError("name", "max")
	}

	if utf8.RuneCountInString(description) > MaxLocationDescriptionLength {
		return fieldError("description", "max")
	}
	if days < 0 {
		return fieldError("expiration_notify_days", "min")
	}
	return nil
}

// checkLocationParent rejects a parent that does not exist and one that would
// make the location its own ancestor. The walk is bounded by a seen set so a
// corrupt pre-existing loop cannot hang the request.
func checkLocationParent(ctx context.Context, tx *sql.Tx, locationID, parentID string) error {
	if parentID == "" {
		return nil
	}

	found, err := rowExists(ctx, tx, "locations", parentID)
	if err != nil {
		return fmt.Errorf("read parent location %s: %w", parentID, err)
	}
	if !found {
		return fieldError("parent_id", "exists")
	}

	seen := make(map[string]struct{})
	for current := parentID; current != ""; {
		if current == locationID {
			return fieldError("parent_id", "cycle")
		}
		if _, exists := seen[current]; exists {
			return fieldError("parent_id", "cycle")
		}
		seen[current] = struct{}{}

		var next sql.NullString
		if err := tx.QueryRowContext(ctx,
			"SELECT parent_id FROM locations WHERE id = ?", current).Scan(&next); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil
			}
			return fmt.Errorf("read parent of location %s: %w", current, err)
		}
		current = next.String
	}

	return nil
}

// locationsWithBatches returns the sorted ids in the selection that still hold
// at least one batch.
func locationsWithBatches(ctx context.Context, tx *sql.Tx, locationIDs []string) ([]string, error) {
	if len(locationIDs) == 0 {
		return nil, nil
	}

	selected, err := jsonIDs(locationIDs)
	if err != nil {
		return nil, err
	}

	rows, err := tx.QueryContext(ctx, `SELECT DISTINCT b.location_id
		FROM batches b
		WHERE b.location_id IN (SELECT value FROM json_each(?))`, selected)
	if err != nil {
		return nil, fmt.Errorf("read locations with batches: %w", err)
	}
	defer func() { _ = rows.Close() }()

	inUse := make([]string, 0)
	for rows.Next() {
		var locationID string
		if err := rows.Scan(&locationID); err != nil {
			return nil, fmt.Errorf("scan location with batches: %w", err)
		}
		inUse = append(inUse, locationID)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read locations with batches: %w", err)
	}

	slices.Sort(inUse)
	return inUse, nil
}

func scanLocation(row rowScanner) (Location, error) {
	var (
		location  Location
		createdAt string
		updatedAt string
	)
	if err := row.Scan(&location.ID, &location.Name, &location.Description,
		&location.ExpirationNotifyDays, &location.ParentID, &location.ParentName,
		&location.BatchCount, &createdAt, &updatedAt); err != nil {
		return Location{}, err
	}

	created, err := parseTime(createdAt)
	if err != nil {
		return Location{}, err
	}
	updated, err := parseTime(updatedAt)
	if err != nil {
		return Location{}, err
	}
	location.CreatedAt, location.UpdatedAt = created, updated

	return location, nil
}

func locationFilter(term string) (string, []any) {
	term = strings.TrimSpace(term)
	if term == "" {
		return "", nil
	}

	pattern := "%" + escapeLike(strings.ToLower(term)) + "%"
	where := `WHERE (
		LOWER(l.name) LIKE ? ESCAPE '\'
		OR LOWER(COALESCE(l.description, '')) LIKE ? ESCAPE '\'
		OR LOWER(COALESCE(p.name, '')) LIKE ? ESCAPE '\'
	)`

	return where, []any{pattern, pattern, pattern}
}
