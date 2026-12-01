package inventory

import (
	"context"
	"fmt"
)

// remindersLimit is the number of rows GET /api/v1/reminders returns, fixed by
// docs/api.md.
const remindersLimit = 50

// Reminder is a batch that is about to expire, with the names a digest needs.
//
// It is not an ExpiredBatch: the two endpoints answer different questions at
// different ends of the expiry date, and sharing a type would suggest one is a
// filter of the other.
type Reminder struct {
	Batch
	ItemName string
}

// Reminders returns up to fifty batches with quantity left whose expiry falls
// inside their own location's notification window.
//
// The window is per location, so the same date can be a reminder in a location
// that notifies fourteen days ahead and silent in one that notifies two. A
// batch expiring today is a reminder; one that expired yesterday is not — it is
// expired, and the dashboard owns that list.
func (s *Service) Reminders(ctx context.Context) ([]Reminder, error) {
	rows, err := s.db.Reader().QueryContext(ctx, `SELECT
			b.id, b.item_id, l.id, l.name, b.expires_at, b.quantity,
			b.created_at, b.updated_at, i.name
		FROM batches b
		JOIN items i ON i.id = b.item_id
		JOIN locations l ON l.id = b.location_id
		WHERE b.quantity > 0
			AND b.expires_at >= ?
			AND b.expires_at <= date(?, '+' || l.expiration_notify_days || ' days')
		ORDER BY b.expires_at ASC, b.id ASC
		LIMIT ?`,
		s.now().Format(dateLayout), s.now().Format(dateLayout), remindersLimit)
	if err != nil {
		return nil, fmt.Errorf("list reminders: %w", err)
	}
	defer func() { _ = rows.Close() }()

	reminders := make([]Reminder, 0, remindersLimit)
	for rows.Next() {
		var itemName string
		batch, err := scanBatch(rows, &itemName)
		if err != nil {
			return nil, fmt.Errorf("scan reminder: %w", err)
		}
		reminders = append(reminders, Reminder{Batch: batch, ItemName: itemName})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read reminders: %w", err)
	}

	return reminders, nil
}
