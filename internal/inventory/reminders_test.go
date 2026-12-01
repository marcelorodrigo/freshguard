package inventory

import (
	"context"
	"fmt"
	"testing"
)

// addNotifyingLocation inserts a location with its own notification window.
func (e *testEnv) addNotifyingLocation(t *testing.T, locationID, name string, notifyDays int) {
	t.Helper()

	_, err := e.db.Writer().ExecContext(context.Background(), `INSERT INTO locations
		(id, name, description, expiration_notify_days, parent_id, created_at, updated_at)
		VALUES (?, ?, NULL, ?, NULL, ?, ?)`,
		locationID, name, notifyDays, formatTime(testNow), formatTime(testNow))
	if err != nil {
		t.Fatalf("insert location %s: %v", name, err)
	}
}

func TestRemindersRespectEachLocationsWindow(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	env.addNotifyingLocation(t, "loc-fridge", "Fridge", 14)
	env.addNotifyingLocation(t, "loc-freezer", "Freezer", 2)

	// Today is 2026-01-24. The same date is a reminder in the fridge window and
	// silent in the freezer one.
	item := createItem(t, env, ItemInput{Name: "Whole milk"})
	for _, batch := range []struct {
		location string
		expires  string
	}{
		{"loc-fridge", "2026-02-05"},
		{"loc-freezer", "2026-02-05"},
	} {
		if _, err := env.service.CreateBatch(context.Background(), item.ID, BatchInput{
			LocationID: batch.location, ExpiresAt: batch.expires, Quantity: 1,
		}); err != nil {
			t.Fatalf("CreateBatch(%s): %v", batch.location, err)
		}
	}

	got, err := env.service.Reminders(context.Background())
	if err != nil {
		t.Fatalf("Reminders: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("rows = %d, want only the 14-day location's batch", len(got))
	}
	if got[0].LocationName != "Fridge" {
		t.Errorf("location = %q, want Fridge", got[0].LocationName)
	}
	if got[0].ItemName != "Whole milk" || got[0].ItemID != item.ID {
		t.Errorf("row = %+v, want its item name and id", got[0])
	}
	if got[0].ExpiresAt != "2026-02-05" || got[0].Quantity != 1 {
		t.Errorf("row = %+v, want the batch's date and quantity", got[0])
	}
}

func TestRemindersWindowBoundaries(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	env.addNotifyingLocation(t, "loc-fridge", "Fridge", 3)

	item := createItem(t, env, ItemInput{Name: "Yogurt"})
	add := func(expires string, quantity int) {
		t.Helper()
		if _, err := env.service.CreateBatch(context.Background(), item.ID, BatchInput{
			LocationID: "loc-fridge", ExpiresAt: expires, Quantity: quantity,
		}); err != nil {
			t.Fatalf("CreateBatch(%s): %v", expires, err)
		}
	}

	add("2026-01-23", 1) // yesterday: expired, not expiring
	add("2026-01-24", 2) // today: a reminder
	add("2026-01-27", 3) // the last day inside a three-day window
	add("2026-01-28", 4) // one day outside it

	got, err := env.service.Reminders(context.Background())
	if err != nil {
		t.Fatalf("Reminders: %v", err)
	}

	want := []string{"2026-01-24", "2026-01-27"}
	if len(got) != len(want) {
		t.Fatalf("rows = %d, want %d", len(got), len(want))
	}
	for i, expires := range want {
		if got[i].ExpiresAt != expires {
			t.Errorf("row %d expires %s, want %s", i, got[i].ExpiresAt, expires)
		}
	}
}

func TestRemindersZeroDayWindowMeansToday(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	env.addNotifyingLocation(t, "loc-fridge", "Fridge", 0)

	item := createItem(t, env, ItemInput{Name: "Bread"})
	for _, expires := range []string{"2026-01-24", "2026-01-25"} {
		if _, err := env.service.CreateBatch(context.Background(), item.ID, BatchInput{
			LocationID: "loc-fridge", ExpiresAt: expires, Quantity: 1,
		}); err != nil {
			t.Fatalf("CreateBatch(%s): %v", expires, err)
		}
	}

	got, err := env.service.Reminders(context.Background())
	if err != nil {
		t.Fatalf("Reminders: %v", err)
	}
	if len(got) != 1 || got[0].ExpiresAt != "2026-01-24" {
		t.Fatalf("rows = %+v, want only the batch expiring today", got)
	}
}

func TestRemindersCapAndOrder(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	env.addNotifyingLocation(t, "loc-fridge", "Fridge", 90)

	item := createItem(t, env, ItemInput{Name: "Sauce"})
	// Sixty batches inside one window, newest first by creation date so the
	// ordering under test cannot come from insertion order.
	for i := range 60 {
		expires := fmt.Sprintf("2026-02-%02d", (i%28)+1)
		if _, err := env.service.CreateBatch(context.Background(), item.ID, BatchInput{
			LocationID: "loc-fridge", ExpiresAt: expires, Quantity: 1,
		}); err != nil {
			t.Fatalf("CreateBatch(%s): %v", expires, err)
		}
	}

	got, err := env.service.Reminders(context.Background())
	if err != nil {
		t.Fatalf("Reminders: %v", err)
	}
	if len(got) != remindersLimit {
		t.Fatalf("rows = %d, want the %d-row cap", len(got), remindersLimit)
	}
	for i := 1; i < len(got); i++ {
		prev, current := got[i-1], got[i]
		if prev.ExpiresAt > current.ExpiresAt {
			t.Fatalf("row %d expires %s after row %d's %s, want ascending",
				i, current.ExpiresAt, i-1, prev.ExpiresAt)
		}
		if prev.ExpiresAt == current.ExpiresAt && prev.ID >= current.ID {
			t.Fatalf("rows %d and %d tie on %s without ascending ids", i-1, i, prev.ExpiresAt)
		}
	}
}

func TestRemindersEmptyHousehold(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	env.addNotifyingLocation(t, "loc-fridge", "Fridge", 7)

	got, err := env.service.Reminders(context.Background())
	if err != nil {
		t.Fatalf("Reminders: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("rows = %+v, want none", got)
	}
	if got == nil {
		t.Error("rows is nil, want an empty slice so the API answers []")
	}
}
