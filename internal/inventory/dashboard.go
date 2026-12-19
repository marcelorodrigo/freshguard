package inventory

import (
	"context"
	"fmt"
)

// ExpiredBatch is a batch that expired before today, with its item and
// location names for the dashboard table.
type ExpiredBatch struct {
	Batch
	ItemName string
}

// RecentlyExpired returns every batch whose expiry is before today, most
// recently expired first. A batch expiring today is not expired yet.
// shortcut: no paging on the expired list, add a keyset page if a household
// can accumulate hundreds of expired batches.
func (s *Service) RecentlyExpired(ctx context.Context) ([]ExpiredBatch, error) {
	rows, err := s.db.Reader().QueryContext(ctx, `SELECT
			b.id, b.item_id, l.id, l.name, b.expires_at, b.quantity,
			b.created_at, b.updated_at, i.name
		FROM batches b
		JOIN items i ON i.id = b.item_id
		JOIN locations l ON l.id = b.location_id
		WHERE b.expires_at < ?
		ORDER BY b.expires_at DESC, b.id ASC`, s.now().Format(dateLayout))
	if err != nil {
		return nil, fmt.Errorf("list recently expired batches: %w", err)
	}
	defer func() { _ = rows.Close() }()

	batches := make([]ExpiredBatch, 0)
	for rows.Next() {
		var itemName string
		batch, err := scanBatch(rows, &itemName)
		if err != nil {
			return nil, fmt.Errorf("scan recently expired batch: %w", err)
		}
		batches = append(batches, ExpiredBatch{Batch: batch, ItemName: itemName})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read recently expired batches: %w", err)
	}

	return batches, nil
}
