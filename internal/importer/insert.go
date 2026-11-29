package importer

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/marcelorodrigo/freshguard/internal/ids"
)

// insertTags writes the merged tag names and returns their ids by lower-cased
// name. A retry finds the existing row instead of failing on the unique name.
func insertTags(ctx context.Context, tx *sql.Tx, names []string) (map[string]ID, error) {
	tagIDs := make(map[string]ID, len(names))
	for _, name := range names {
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO tags (id, name) VALUES (?, ?) ON CONFLICT DO NOTHING",
			ids.New(), name); err != nil {
			return nil, fmt.Errorf("insert tag %q: %w", name, err)
		}

		var id string
		if err := tx.QueryRowContext(ctx, "SELECT id FROM tags WHERE name = ?", name).Scan(&id); err != nil {
			return nil, fmt.Errorf("resolve tag %q: %w", name, err)
		}
		tagIDs[strings.ToLower(name)] = ID(id)
	}
	return tagIDs, nil
}

// insertLocations writes every location as a root first, then sets the parents
// that survived the cycle check in a second pass, when all rows exist.

// insertLocations writes every location as a root first, then sets the parents
// that survived the cycle check in a second pass, when all rows exist.
func insertLocations(ctx context.Context, tx *sql.Tx, locations []Location) error {
	for _, location := range locations {
		if _, err := tx.ExecContext(ctx, `INSERT INTO locations
			(id, name, description, expiration_notify_days, parent_id, created_at, updated_at)
			VALUES (?, ?, ?, ?, NULL, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
				name = excluded.name,
				description = excluded.description,
				expiration_notify_days = excluded.expiration_notify_days,
				parent_id = NULL,
				created_at = excluded.created_at,
				updated_at = excluded.updated_at`,
			string(location.ID), location.Name, location.Description,
			location.ExpirationNotifyDays, location.CreatedAt, location.UpdatedAt); err != nil {
			return fmt.Errorf("insert location %s: %w", location.ID, err)
		}
	}

	for _, location := range locations {
		if location.ParentID == "" {
			continue
		}
		if _, err := tx.ExecContext(ctx,
			"UPDATE locations SET parent_id = ? WHERE id = ?",
			string(location.ParentID), string(location.ID)); err != nil {
			return fmt.Errorf("set parent of location %s: %w", location.ID, err)
		}
	}

	return nil
}

// insertUsers writes the accounts. A retry leaves the hash and the must_reset
// flag alone, so an account that already reset its password keeps it.

// insertUsers writes the accounts. A retry leaves the hash and the must_reset
// flag alone, so an account that already reset its password keeps it.
func insertUsers(ctx context.Context, tx *sql.Tx, users []User, hashes []string) error {
	for i, user := range users {
		if _, err := tx.ExecContext(ctx, `INSERT INTO users
			(id, name, email, password_hash, is_admin, must_reset, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, 1, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
				name = excluded.name,
				email = excluded.email,
				is_admin = excluded.is_admin,
				created_at = excluded.created_at,
				updated_at = excluded.updated_at`,
			string(user.ID), user.Name, user.Email, hashes[i], user.IsAdmin,
			user.CreatedAt, user.UpdatedAt); err != nil {
			return fmt.Errorf("insert user %s: %w", user.Email, err)
		}
	}
	return nil
}

func insertItems(ctx context.Context, tx *sql.Tx, items []Item) error {
	for _, item := range items {
		if _, err := tx.ExecContext(ctx, `INSERT INTO items
			(id, name, barcode, description, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
				name = excluded.name,
				barcode = excluded.barcode,
				description = excluded.description,
				created_at = excluded.created_at,
				updated_at = excluded.updated_at`,
			string(item.ID), item.Name, item.Barcode, item.Description,
			item.CreatedAt, item.UpdatedAt); err != nil {
			return fmt.Errorf("insert item %s: %w", item.ID, err)
		}
	}
	return nil
}

func insertItemTags(ctx context.Context, tx *sql.Tx, items []Item, itemTags map[ID][]string, tagIDs map[string]ID) error {
	for _, item := range items {
		for _, name := range itemTags[item.ID] {
			tagID, ok := tagIDs[strings.ToLower(name)]
			if !ok {
				return fmt.Errorf("item %s: tag %q was not inserted", item.ID, name)
			}
			if _, err := tx.ExecContext(ctx,
				"INSERT INTO item_tags (item_id, tag_id) VALUES (?, ?) ON CONFLICT DO NOTHING",
				string(item.ID), string(tagID)); err != nil {
				return fmt.Errorf("tag item %s with %q: %w", item.ID, name, err)
			}
		}
	}
	return nil
}

func insertBatches(ctx context.Context, tx *sql.Tx, batches []Batch) error {
	for _, batch := range batches {
		if _, err := tx.ExecContext(ctx, `INSERT INTO batches
			(id, item_id, location_id, expires_at, quantity, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
				item_id = excluded.item_id,
				location_id = excluded.location_id,
				expires_at = excluded.expires_at,
				quantity = excluded.quantity,
				created_at = excluded.created_at,
				updated_at = excluded.updated_at`,
			string(batch.ID), string(batch.ItemID), string(batch.LocationID),
			batch.ExpiresAt, batch.Quantity, batch.CreatedAt, batch.UpdatedAt); err != nil {
			return fmt.Errorf("insert batch %s: %w", batch.ID, err)
		}
	}
	return nil
}

// verify reads the written rows back inside the open transaction and builds the
// report. It never trusts the insert count alone: every check re-reads.
