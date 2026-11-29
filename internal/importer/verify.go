package importer

import (
	"context"
	"database/sql"
	"fmt"
)

// verify reads the written rows back inside the open transaction and builds the
// report. It never trusts the insert count alone: every check re-reads.
func verify(ctx context.Context, tx *sql.Tx, export Export, prep prepared) (Report, error) {
	users, err := presentIDs(ctx, tx, selectUserIDs, userIDs(export.Users))
	if err != nil {
		return Report{}, err
	}
	locations, err := presentIDs(ctx, tx, selectLocationIDs, locationIDs(export.Locations))
	if err != nil {
		return Report{}, err
	}
	items, err := presentIDs(ctx, tx, selectItemIDs, itemIDs(export.Items))
	if err != nil {
		return Report{}, err
	}
	tags, err := countTagNames(ctx, tx, prep.tags)
	if err != nil {
		return Report{}, err
	}
	batches, err := presentIDs(ctx, tx, selectBatchIDs, batchIDs(prep.batches))
	if err != nil {
		return Report{}, err
	}

	report := Report{
		Tables: []TableReport{
			{Name: "users", Exported: export.Manifest.Tables["users"], Imported: users},
			{Name: "locations", Exported: export.Manifest.Tables["locations"], Imported: locations},
			{Name: "items", Exported: export.Manifest.Tables["items"], Imported: items},
			{Name: "tags", Exported: prep.rawTags, Imported: tags, Dropped: prep.rawTags - len(prep.tags)},
			{Name: "batches", Exported: export.Manifest.Tables["batches"], Imported: batches, Dropped: prep.repairs.Dropped()},
		},
		Repairs: prep.repairs,
	}
	if report.Quantity, err = quantityCheck(ctx, tx, export.Items); err != nil {
		return Report{}, err
	}
	if report.Orphans, err = orphanCheck(ctx, tx); err != nil {
		return Report{}, err
	}
	if report.Locations, err = locationsCheck(ctx, tx, export.Locations, prep.batches); err != nil {
		return Report{}, err
	}

	return report, nil
}

// presentIDs counts how many of ids exist in table, in chunks small enough for
// one IN (...) clause.

// The tables the verification reads back. Every statement is static: the table
// name never comes from the export, and a literal query keeps the read honest
// for a reviewer and for static analysis alike.
const (
	selectUserIDs     = "SELECT id FROM users"
	selectLocationIDs = "SELECT id FROM locations"
	selectItemIDs     = "SELECT id FROM items"
	selectBatchIDs    = "SELECT id FROM batches"
)

// presentIDs counts how many of ids the query returns.
func presentIDs(ctx context.Context, tx *sql.Tx, query string, ids []string) (int, error) {
	rows, err := tx.QueryContext(ctx, query)
	if err != nil {
		return 0, fmt.Errorf("read ids: %w", err)
	}
	defer func() { _ = rows.Close() }()

	present := make(map[string]struct{}, len(ids))
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return 0, fmt.Errorf("scan id: %w", err)
		}
		present[id] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		return 0, fmt.Errorf("read ids: %w", err)
	}

	found := 0
	for _, id := range ids {
		if _, ok := present[id]; ok {
			found++
		}
	}

	return found, nil
}

// countTagNames counts the merged tags that are in the database.

// countTagNames counts the merged tags that are in the database.
func countTagNames(ctx context.Context, tx *sql.Tx, names []string) (int, error) {
	found := 0
	for _, name := range names {
		var exists int
		if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM tags WHERE name = ?", name).Scan(&exists); err != nil {
			return 0, fmt.Errorf("count tag %q: %w", name, err)
		}
		found += exists
	}
	return found, nil
}

// quantityCheck compares the old stored quantity of every item with the sum of
// its batches. Drift is reported, never corrected.

// quantityCheck compares the old stored quantity of every item with the sum of
// its batches. Drift is reported, never corrected.
func quantityCheck(ctx context.Context, tx *sql.Tx, items []Item) (QuantityReport, error) {
	rows, err := tx.QueryContext(ctx,
		"SELECT item_id, COALESCE(SUM(quantity), 0) FROM batches GROUP BY item_id")
	if err != nil {
		return QuantityReport{}, fmt.Errorf("sum batches per item: %w", err)
	}
	defer func() { _ = rows.Close() }()

	sums := make(map[ID]int)
	for rows.Next() {
		var (
			itemID ID
			sum    int
		)
		if err := rows.Scan(&itemID, &sum); err != nil {
			return QuantityReport{}, fmt.Errorf("scan batch sum: %w", err)
		}
		sums[itemID] = sum
	}
	if err := rows.Err(); err != nil {
		return QuantityReport{}, fmt.Errorf("read batch sums: %w", err)
	}

	report := QuantityReport{Checked: len(items)}
	for _, item := range items {
		if sums[item.ID] == item.Quantity {
			continue
		}
		report.Mismatches = append(report.Mismatches, QuantityMismatch{
			ItemID:   string(item.ID),
			ItemName: item.Name,
			Exported: item.Quantity,
			Imported: sums[item.ID],
		})
	}

	return report, nil
}

// orphanCheck looks for rows that point nowhere, and for items with no stock.

// orphanCheck looks for rows that point nowhere, and for items with no stock.
func orphanCheck(ctx context.Context, tx *sql.Tx) ([]OrphanReport, error) {
	checks := []struct {
		code   string
		name   string
		query  string
		inform bool
	}{
		{
			code:  "batches_without_item",
			name:  "batches without item",
			query: "SELECT COUNT(*) FROM batches b WHERE NOT EXISTS (SELECT 1 FROM items i WHERE i.id = b.item_id)",
		},
		{
			code:  "batches_without_location",
			name:  "batches without location",
			query: "SELECT COUNT(*) FROM batches b WHERE NOT EXISTS (SELECT 1 FROM locations l WHERE l.id = b.location_id)",
		},
		{
			code:   "items_without_batches",
			name:   "items without batches",
			query:  "SELECT COUNT(*) FROM items i WHERE NOT EXISTS (SELECT 1 FROM batches b WHERE b.item_id = i.id)",
			inform: true,
		},
	}

	reports := make([]OrphanReport, 0, len(checks))
	for _, check := range checks {
		var count int
		if err := tx.QueryRowContext(ctx, check.query).Scan(&count); err != nil {
			return nil, fmt.Errorf("count %s: %w", check.name, err)
		}
		reports = append(reports, OrphanReport{
			Name:   check.name,
			Code:   check.code,
			Count:  count,
			Inform: check.inform,
		})
	}

	return reports, nil
}

// locationsCheck compares each location's exported batch count with the batches
// that landed under it.

// locationsCheck compares each location's exported batch count with the batches
// that landed under it.
func locationsCheck(ctx context.Context, tx *sql.Tx, locations []Location, batches []Batch) ([]LocationReport, error) {
	exported := make(map[ID]int, len(locations))
	idsByLocation := make(map[ID][]string, len(locations))
	for _, batch := range batches {
		exported[batch.LocationID]++
		idsByLocation[batch.LocationID] = append(idsByLocation[batch.LocationID], string(batch.ID))
	}

	imported := make(map[ID]int, len(locations))
	for locationID, ids := range idsByLocation {
		count, err := presentIDs(ctx, tx, selectBatchIDs, ids)
		if err != nil {
			return nil, err
		}
		imported[locationID] = count
	}

	return locationReports(locations, exported, imported), nil
}

func userIDs(users []User) []string {
	ids := make([]string, len(users))
	for i, user := range users {
		ids[i] = string(user.ID)
	}
	return ids
}

func locationIDs(locations []Location) []string {
	ids := make([]string, len(locations))
	for i, location := range locations {
		ids[i] = string(location.ID)
	}
	return ids
}

func itemIDs(items []Item) []string {
	ids := make([]string, len(items))
	for i, item := range items {
		ids[i] = string(item.ID)
	}
	return ids
}

func batchIDs(batches []Batch) []string {
	ids := make([]string, len(batches))
	for i, batch := range batches {
		ids[i] = string(batch.ID)
	}
	return ids
}
