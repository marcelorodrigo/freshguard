package inventory

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/marcelorodrigo/freshguard/internal/ids"
	"github.com/marcelorodrigo/freshguard/internal/pagination"
)

const (
	// The SUM is safe because batch writes reject an item total beyond the
	// signed 64-bit range in the same transaction as the insert or update.
	itemSelect = `SELECT
	i.id, i.name, COALESCE(i.barcode, ''), COALESCE(i.description, ''),
	COALESCE(SUM(b.quantity), 0) AS quantity,
	MIN(b.expires_at)           AS earliest_expiration,
	COUNT(b.id)                 AS batch_count,
	i.created_at, i.updated_at
FROM items i
LEFT JOIN batches b ON b.item_id = i.id`
)

// itemSortable is the sort surface of GET /api/items. The quantity and
// earliest_expiration expressions are the select list's aliases, which SQLite
// resolves in both ORDER BY and HAVING, so one definition serves both clauses.
func itemSortable() pagination.Sortable {
	return pagination.Sortable{
		Fields: []pagination.Field{
			{Name: "name", Expr: "i.name"},
			{Name: "quantity", Expr: "quantity", Integer: true},
			{Name: "earliest_expiration", Expr: "earliest_expiration", Nullable: true},
			{Name: "created_at", Expr: "i.created_at"},
			{Name: "updated_at", Expr: "i.updated_at"},
		},
		Default: "+name",
		ID:      pagination.Field{Name: "id", Expr: "i.id"},
	}
}

// itemKey renders one item's value for a sort field, as a cursor stores it.
func itemKey(field string, item Item) pagination.Value {
	switch field {
	case "quantity":
		return pagination.Number(int64(item.Quantity))
	case "created_at":
		return pagination.Text(formatTime(item.CreatedAt))
	case "updated_at":
		return pagination.Text(formatTime(item.UpdatedAt))
	case "name":
		return pagination.Text(item.Name)
	default:
		// An item with no batch has no earliest expiration.
		return nullableText(item.EarliestExpiration)
	}
}

// itemKeys renders the sort-key values of one row of a page, id last. It is nil
// for a row the page does not have, which is how an empty page asks for no
// links.
func itemKeys(spec []pagination.Key, items []Item, index int) []pagination.Value {
	if index < 0 || index >= len(items) {
		return nil
	}

	values := make([]pagination.Value, 0, len(spec)+1)
	for _, key := range spec {
		values = append(values, itemKey(key.Field.Name, items[index]))
	}

	return append(values, pagination.Text(items[index].ID))
}

// ListItems returns one page with computed quantity and earliest expiration.
func (s *Service) ListItems(ctx context.Context, query pagination.Query) (ItemPage, error) {
	request, err := query.Parse(itemSortable())
	if err != nil {
		return ItemPage{}, err
	}

	tagNames, err := s.storedTagNames(ctx, request.Filters)
	if err != nil {
		return ItemPage{}, err
	}

	items, span, err := s.itemPage(ctx, request, tagNames)
	if err != nil {
		return ItemPage{}, err
	}

	final, err := s.itemTail(ctx, request, span, tagNames)
	if err != nil {
		return ItemPage{}, err
	}

	if err := s.attachItemTags(ctx, items); err != nil {
		return ItemPage{}, err
	}

	return ItemPage{
		Items:   items,
		Q:       request.Filter,
		Filters: request.Filters,
		Page: span.Page(request,
			itemKeys(request.Sort, items, 0),
			itemKeys(request.Sort, items, len(items)-1),
			final),
	}, nil
}

// itemPage reads one page of items in the direction the request travels.
func (s *Service) itemPage(ctx context.Context, request pagination.Request, tagNames []string) ([]Item, pagination.Span, error) {
	where, filterArgs := itemFilter(request.Filter, request.Filters, tagNames)
	predicate, predicateArgs := pagination.Where(request.Cursor, itemSortable().ID)

	statement := itemSelect + " " + where + " GROUP BY i.id"
	if predicate != "" {
		statement += " HAVING " + predicate
	}
	statement += " ORDER BY " +
		pagination.Order(request.Sort, itemSortable().ID, request.Backward()) + " LIMIT ?"

	// One row beyond the page tells the page whether another one follows.
	args := slices.Concat(filterArgs, predicateArgs, []any{request.Limit + 1})
	items, err := s.readItems(ctx, statement, args)
	if err != nil {
		return nil, pagination.Span{}, err
	}

	span := pagination.Span{
		Limit:    request.Limit,
		Rows:     len(items),
		Resumed:  request.Resumed(),
		Backward: request.Backward(),
	}

	return pagination.Cut(items, span), span, nil
}

// itemTail reads the collection from its end to find where its final page
// starts, which is what the `last` link points at. It runs only when a page
// follows the one being answered, so the result always has a row to name.
func (s *Service) itemTail(ctx context.Context, request pagination.Request, span pagination.Span, tagNames []string) ([]pagination.Value, error) {
	if span.Ends() {
		return nil, nil
	}

	where, filterArgs := itemFilter(request.Filter, request.Filters, tagNames)
	statement := itemSelect + " " + where + " GROUP BY i.id ORDER BY " +
		pagination.Order(request.Sort, itemSortable().ID, true) + " LIMIT ?"

	items, err := s.readItems(ctx, statement, slices.Concat(filterArgs, []any{request.Limit + 1}))
	if err != nil {
		return nil, err
	}

	// The cursor resumes after the row it names, so the final page starts one
	// row past the one named here.
	return itemKeys(request.Sort, items, request.Limit), nil
}

// readItems runs one page query and scans its rows in order.
func (s *Service) readItems(ctx context.Context, statement string, args []any) ([]Item, error) {
	rows, err := s.db.Reader().QueryContext(ctx, statement, args...)
	if err != nil {
		return nil, fmt.Errorf("list items: %w", err)
	}
	defer func() { _ = rows.Close() }()

	items := []Item{}
	for rows.Next() {
		item, err := scanItem(rows)
		if err != nil {
			return nil, fmt.Errorf("scan item: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read items: %w", err)
	}

	return items, nil
}

// attachItemTags fills in the tags of one page in a single read.
func (s *Service) attachItemTags(ctx context.Context, items []Item) error {
	if len(items) == 0 {
		return nil
	}

	itemIDs := make([]string, len(items))
	for i := range items {
		itemIDs[i] = items[i].ID
	}

	tags, err := s.tagsForItems(ctx, s.db.Reader(), itemIDs)
	if err != nil {
		return err
	}

	for i := range items {
		items[i].Tags = tags[items[i].ID]
		if items[i].Tags == nil {
			items[i].Tags = []string{}
		}
	}

	return nil
}

// Get returns one item with its tags and batches. One read-only transaction
// keeps the item, its tags and its batches on the same snapshot.
func (s *Service) Get(ctx context.Context, itemID string) (Item, error) {
	tx, err := s.db.Reader().BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return Item{}, fmt.Errorf("begin read item %s: %w", itemID, err)
	}
	defer func() { _ = tx.Rollback() }()

	item, err := scanItem(tx.QueryRowContext(ctx,
		itemSelect+" WHERE i.id = ? GROUP BY i.id", itemID))
	if errors.Is(err, sql.ErrNoRows) {
		return Item{}, ErrItemNotFound
	}
	if err != nil {
		return Item{}, fmt.Errorf("read item %s: %w", itemID, err)
	}

	tags, err := s.tagsForItems(ctx, tx, []string{itemID})
	if err != nil {
		return Item{}, err
	}
	item.Tags = tags[itemID]
	if item.Tags == nil {
		item.Tags = []string{}
	}

	batches, err := s.batchesForItem(ctx, tx, itemID)
	if err != nil {
		return Item{}, err
	}
	item.Batches = batches

	if err := tx.Commit(); err != nil {
		return Item{}, fmt.Errorf("commit read item %s: %w", itemID, err)
	}

	return item, nil
}

// CreateItem inserts an item, its optional first batch and its tags in one
// transaction. It reports whether the item was created: a request naming an id
// that already exists answers the original item and writes nothing.
func (s *Service) CreateItem(ctx context.Context, in ItemInput) (Item, bool, error) {
	if item, found, err := s.existingItem(ctx, in.ID); err != nil {
		return Item{}, false, err
	} else if found {
		return item, false, nil
	}

	in, batch, err := prepareCreateInput(in)
	if err != nil {
		return Item{}, false, err
	}

	tags := normalizeTags(in.Tags)
	now := s.now().UTC()
	itemID := in.ID
	if itemID == "" {
		itemID = ids.New()
	}

	tx, err := s.db.Writer().BeginTx(ctx, nil)
	if err != nil {
		return Item{}, false, fmt.Errorf("begin create item: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	created, err := insertItemRow(ctx, tx, in, itemID, now)
	if err != nil {
		return Item{}, false, err
	}
	if !created {
		if err := tx.Rollback(); err != nil {
			return Item{}, false, fmt.Errorf("close create item: %w", err)
		}

		item, err := s.Get(ctx, itemID)
		return item, false, err
	}

	if batch != nil {
		if err := insertFirstBatch(ctx, tx, itemID, *batch, now); err != nil {
			return Item{}, false, err
		}
	}

	if err := replaceTags(ctx, tx, itemID, tags); err != nil {
		return Item{}, false, err
	}
	if err := sweepUnusedTags(ctx, tx); err != nil {
		return Item{}, false, err
	}

	if err := tx.Commit(); err != nil {
		return Item{}, false, fmt.Errorf("commit create item: %w", err)
	}

	item, err := s.Get(ctx, itemID)
	return item, true, err
}

// existingItem finds the item a client-named id already created, so a retried
// save answers the original before its stale body is validated. A malformed id
// is left for prepareCreateInput to refuse with `format`.
func (s *Service) existingItem(ctx context.Context, id string) (Item, bool, error) {
	if id == "" || !ids.ValidV7(id) {
		return Item{}, false, nil
	}

	item, err := s.Get(ctx, id)
	if errors.Is(err, ErrItemNotFound) {
		return Item{}, false, nil
	}
	if err != nil {
		return Item{}, false, err
	}

	return item, true, nil
}

// prepareCreateInput trims the fields, validates them and returns the batch
// the create carries, if any.
func prepareCreateInput(in ItemInput) (ItemInput, *BatchInput, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.Barcode = strings.TrimSpace(in.Barcode)
	in.Description = strings.TrimSpace(in.Description)

	if in.ID != "" && !ids.ValidV7(in.ID) {
		return in, nil, fieldError("id", "format")
	}
	if err := validateItem(in.Name, in.Barcode, in.Description); err != nil {
		return in, nil, err
	}

	if in.Batch == nil {
		return in, nil, nil
	}

	batch := BatchInput{
		LocationID: strings.TrimSpace(in.Batch.LocationID),
		ExpiresAt:  strings.TrimSpace(in.Batch.ExpiresAt),
		Quantity:   in.Batch.Quantity,
	}
	if err := validateBatch(batch.LocationID, batch.ExpiresAt, batch.Quantity); err != nil {
		return in, nil, err
	}

	return in, &batch, nil
}

// insertItemRow writes the item and reports whether it was new. A client-named
// id is inserted with one statement, so two concurrent retries cannot both
// create.
func insertItemRow(ctx context.Context, tx *sql.Tx, in ItemInput, itemID string, now time.Time) (bool, error) {
	statement := `INSERT INTO items
		(id, name, barcode, description, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)`
	if in.ID != "" {
		statement += " ON CONFLICT (id) DO NOTHING"
	}

	result, err := tx.ExecContext(ctx, statement,
		itemID, in.Name, nullable(in.Barcode), nullable(in.Description),
		formatTime(now), formatTime(now))
	if err != nil {
		return false, fmt.Errorf("insert item: %w", err)
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("read insert result: %w", err)
	}

	return affected > 0, nil
}

// insertFirstBatch writes the batch a create carries, validating the location
// in the same transaction as the item it belongs to.
func insertFirstBatch(ctx context.Context, tx *sql.Tx, itemID string, in BatchInput, now time.Time) error {
	found, err := rowExists(ctx, tx, "locations", in.LocationID)
	if err != nil {
		return fmt.Errorf("read location %s: %w", in.LocationID, err)
	}
	if !found {
		return fieldError("location_id", "exists")
	}

	if _, err := tx.ExecContext(ctx, `INSERT INTO batches
		(id, item_id, location_id, expires_at, quantity, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		ids.New(), itemID, in.LocationID, in.ExpiresAt, in.Quantity,
		formatTime(now), formatTime(now)); err != nil {
		return fmt.Errorf("insert first batch: %w", err)
	}

	return nil
}

// UpdateItem changes the submitted fields, replaces tags when present and
// sweeps tags that no longer belong to an item.
func (s *Service) UpdateItem(ctx context.Context, itemID string, patch ItemPatch) (Item, error) {
	tx, err := s.db.Writer().BeginTx(ctx, nil)
	if err != nil {
		return Item{}, fmt.Errorf("begin update item: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var (
		name        string
		barcode     string
		description string
	)
	if err := tx.QueryRowContext(ctx, `SELECT
			name, COALESCE(barcode, ''), COALESCE(description, '')
		FROM items WHERE id = ?`, itemID).Scan(&name, &barcode, &description); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Item{}, ErrItemNotFound
		}
		return Item{}, fmt.Errorf("read item %s for update: %w", itemID, err)
	}

	if patch.Name != nil {
		name = strings.TrimSpace(*patch.Name)
	}
	if patch.Barcode != nil {
		barcode = strings.TrimSpace(*patch.Barcode)
	}
	if patch.Description != nil {
		description = strings.TrimSpace(*patch.Description)
	}

	if err := validateItem(name, barcode, description); err != nil {
		return Item{}, err
	}

	now := s.now().UTC()
	if _, err := tx.ExecContext(ctx, `UPDATE items
		SET name = ?, barcode = ?, description = ?, updated_at = ?
		WHERE id = ?`,
		name, nullable(barcode), nullable(description), formatTime(now), itemID); err != nil {
		return Item{}, fmt.Errorf("update item %s: %w", itemID, err)
	}

	if patch.Tags != nil {
		if err := replaceTags(ctx, tx, itemID, normalizeTags(*patch.Tags)); err != nil {
			return Item{}, err
		}
		if err := sweepUnusedTags(ctx, tx); err != nil {
			return Item{}, err
		}
	}

	if err := tx.Commit(); err != nil {
		return Item{}, fmt.Errorf("commit update item: %w", err)
	}

	return s.Get(ctx, itemID)
}

// DeleteItem removes one item; batches and item_tags cascade in the schema.
func (s *Service) DeleteItem(ctx context.Context, itemID string) error {
	tx, err := s.db.Writer().BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin delete item: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	result, err := tx.ExecContext(ctx, "DELETE FROM items WHERE id = ?", itemID)
	if err != nil {
		return fmt.Errorf("delete item %s: %w", itemID, err)
	}
	deleted, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("count deleted items: %w", err)
	}
	if deleted == 0 {
		return ErrItemNotFound
	}

	if err := sweepUnusedTags(ctx, tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit delete item: %w", err)
	}
	return nil
}

func (s *Service) tagsForItems(ctx context.Context, q queryer, itemIDs []string) (map[string][]string, error) {
	tags := make(map[string][]string, len(itemIDs))
	if len(itemIDs) == 0 {
		return tags, nil
	}

	args := make([]any, len(itemIDs))
	for i, itemID := range itemIDs {
		args[i] = itemID
	}

	rows, err := q.QueryContext(ctx, `SELECT it.item_id, t.name
		FROM item_tags it
		JOIN tags t ON t.id = it.tag_id
		WHERE it.item_id IN (`+placeholders(len(itemIDs))+`)
		ORDER BY t.name`, args...)
	if err != nil {
		return nil, fmt.Errorf("read item tags: %w", err)
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var (
			itemID string
			name   string
		)
		if err := rows.Scan(&itemID, &name); err != nil {
			return nil, fmt.Errorf("scan item tag: %w", err)
		}
		tags[itemID] = append(tags[itemID], name)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read item tags: %w", err)
	}

	return tags, nil
}

func (s *Service) batchesForItem(ctx context.Context, q queryer, itemID string) ([]Batch, error) {
	rows, err := q.QueryContext(ctx, `SELECT
			b.id, b.item_id, l.id, l.name, b.expires_at, b.quantity,
			b.created_at, b.updated_at
		FROM batches b
		JOIN locations l ON l.id = b.location_id
		WHERE b.item_id = ?
		ORDER BY b.expires_at, b.id`, itemID)
	if err != nil {
		return nil, fmt.Errorf("read item batches: %w", err)
	}
	defer func() { _ = rows.Close() }()

	batches := make([]Batch, 0)
	for rows.Next() {
		batch, err := scanBatch(rows)
		if err != nil {
			return nil, fmt.Errorf("scan item batch: %w", err)
		}
		batches = append(batches, batch)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read item batches: %w", err)
	}

	return batches, nil
}

// scanBatch reads the batch columns shared by batchesForItem and batch.
func scanBatch(row rowScanner, extra ...any) (Batch, error) {
	var (
		batch     Batch
		createdAt string
		updatedAt string
	)

	dest := []any{
		&batch.ID, &batch.ItemID, &batch.LocationID, &batch.LocationName,
		&batch.ExpiresAt, &batch.Quantity, &createdAt, &updatedAt,
	}
	if err := row.Scan(append(dest, extra...)...); err != nil {
		return Batch{}, err
	}

	created, err := parseTime(createdAt)
	if err != nil {
		return Batch{}, err
	}
	updated, err := parseTime(updatedAt)
	if err != nil {
		return Batch{}, err
	}
	batch.CreatedAt, batch.UpdatedAt = created, updated

	return batch, nil
}

// queryer is the read surface shared by *sql.DB and *sql.Tx.
type queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func scanItem(row rowScanner) (Item, error) {
	var (
		item      Item
		earliest  sql.NullString
		createdAt string
		updatedAt string
	)

	if err := row.Scan(&item.ID, &item.Name, &item.Barcode, &item.Description,
		&item.Quantity, &earliest, &item.BatchCount, &createdAt, &updatedAt); err != nil {
		return Item{}, err
	}
	item.EarliestExpiration = earliest.String

	created, err := parseTime(createdAt)
	if err != nil {
		return Item{}, err
	}
	updated, err := parseTime(updatedAt)
	if err != nil {
		return Item{}, err
	}
	item.CreatedAt, item.UpdatedAt = created, updated
	item.Tags = []string{}

	return item, nil
}

// storedTagNames resolves the tag filter against the spellings the tags table
// holds. The comparison happens in Go because SQLite's LOWER folds ASCII only,
// so a stored "ÓLEO" would never equal a query of "óleo" in SQL. It returns nil
// when the request names no tag, and an empty slice when it names one the
// household does not have.
func (s *Service) storedTagNames(ctx context.Context, filters map[string]string) ([]string, error) {
	tag := strings.TrimSpace(filters["tag"])
	if tag == "" {
		return nil, nil
	}

	rows, err := s.db.Reader().QueryContext(ctx, "SELECT name FROM tags")
	if err != nil {
		return nil, fmt.Errorf("read tag names: %w", err)
	}
	defer func() { _ = rows.Close() }()

	names := []string{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, fmt.Errorf("scan tag name: %w", err)
		}
		if strings.EqualFold(name, tag) {
			names = append(names, name)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read tag names: %w", err)
	}

	return names, nil
}

// itemFilter renders the WHERE of the item collection: the substring search
// and the exact filters, each narrowing the last.
func itemFilter(term string, filters map[string]string, tagNames []string) (string, []any) {
	conditions := []string{}
	args := []any{}

	if term = strings.TrimSpace(term); term != "" {
		pattern := "%" + escapeLike(strings.ToLower(term)) + "%"
		conditions = append(conditions, `(
		LOWER(i.name) LIKE ? ESCAPE '\'
		OR LOWER(COALESCE(i.description, '')) LIKE ? ESCAPE '\'
		OR LOWER(COALESCE(i.barcode, '')) LIKE ? ESCAPE '\'
		OR EXISTS (
			SELECT 1 FROM item_tags it
			JOIN tags t ON t.id = it.tag_id
			WHERE it.item_id = i.id AND LOWER(t.name) LIKE ? ESCAPE '\'
		)
	)`)
		args = append(args, pattern, pattern, pattern, pattern)
	}

	// Both filters are exact: a location is the id of a batch's location, and a
	// tag is a name. An unknown value matches no row, which is the empty page a
	// stale view asked for.
	if location := strings.TrimSpace(filters["location"]); location != "" {
		conditions = append(conditions, `EXISTS (
			SELECT 1 FROM batches bs WHERE bs.item_id = i.id AND bs.location_id = ?
		)`)
		args = append(args, location)
	}

	// tagNames is nil when the request names no tag, and empty when it names a
	// tag the household does not have, which matches no row.
	if tagNames != nil {
		if len(tagNames) == 0 {
			conditions = append(conditions, "1 = 0")
		} else {
			placeholders := strings.TrimSuffix(strings.Repeat("?,", len(tagNames)), ",")
			conditions = append(conditions, `EXISTS (
				SELECT 1 FROM item_tags its
				JOIN tags ts ON ts.id = its.tag_id
				WHERE its.item_id = i.id AND ts.name IN (`+placeholders+`)
			)`)
			for _, name := range tagNames {
				args = append(args, name)
			}
		}
	}

	if len(conditions) == 0 {
		return "", nil
	}

	return "WHERE (" + strings.Join(conditions, " AND ") + ")", args
}

func escapeLike(value string) string {
	replacer := strings.NewReplacer(
		`\`, `\\`,
		`%`, `\%`,
		`_`, `\_`,
	)
	return replacer.Replace(value)
}

func placeholders(count int) string {
	if count <= 0 {
		return ""
	}
	return strings.TrimSuffix(strings.Repeat("?,", count), ",")
}

func nullable(value string) any {
	if value == "" {
		return nil
	}
	return value
}
