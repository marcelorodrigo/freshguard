package httpapi

import (
	"net/http"
	"testing"

	"github.com/marcelorodrigo/freshguard/internal/inventory"
)

type reminderBody struct {
	ID        string      `json:"id"`
	Item      itemRefBody `json:"item"`
	Location  itemRefBody `json:"location"`
	ExpiresAt string      `json:"expires_at"`
	Quantity  int         `json:"quantity"`
}

type remindersBody struct {
	Data []reminderBody `json:"data"`
}

func seedReminders(t *testing.T, env *testEnv) {
	t.Helper()

	ctx := t.Context()
	fridge, err := env.inventory.CreateLocation(ctx, inventory.LocationInput{
		Name: "Fridge", ExpirationNotifyDays: 14,
	})
	if err != nil {
		t.Fatalf("CreateLocation(Fridge): %v", err)
	}
	freezer, err := env.inventory.CreateLocation(ctx, inventory.LocationInput{
		Name: "Freezer", ExpirationNotifyDays: 2,
	})
	if err != nil {
		t.Fatalf("CreateLocation(Freezer): %v", err)
	}

	// The clock is 2026-01-24, so the fridge window is 2026-01-24..2026-02-07
	// and the freezer window is 2026-01-24..2026-01-26.
	for _, batch := range []struct {
		name     string
		location string
		expires  string
	}{
		{"Whole milk", fridge.ID, "2026-01-26"},
		{"Frozen peas", freezer.ID, "2026-02-05"},
		{"Yogurt", fridge.ID, "2026-01-30"},
	} {
		item, err := env.inventory.CreateItem(ctx, inventory.ItemInput{Name: batch.name})
		if err != nil {
			t.Fatalf("CreateItem(%s): %v", batch.name, err)
		}
		if _, err := env.inventory.CreateBatch(ctx, item.ID, inventory.BatchInput{
			LocationID: batch.location, ExpiresAt: batch.expires, Quantity: 2,
		}); err != nil {
			t.Fatalf("CreateBatch(%s): %v", batch.name, err)
		}
	}
}

func TestRemindersHTTP(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	cookie, _ := env.setup(t)
	seedReminders(t, env)

	rec := env.send(t, request{
		method: http.MethodGet, path: "/api/v1/reminders", cookie: cookie,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
		t.Errorf("Content-Type = %q", got)
	}

	body := decodeBody[remindersBody](t, rec)
	// The freezer's frozen peas are five days out and its window is two days,
	// so the same shape of row is silent there.
	if len(body.Data) != 2 {
		t.Fatalf("rows = %d, want the two inside their own window: %+v", len(body.Data), body.Data)
	}
	if body.Data[0].ExpiresAt != "2026-01-26" || body.Data[1].ExpiresAt != "2026-01-30" {
		t.Errorf("dates = %s, %s, want ascending", body.Data[0].ExpiresAt, body.Data[1].ExpiresAt)
	}
	first := body.Data[0]
	if first.Item.Name != "Whole milk" || first.Item.ID == "" {
		t.Errorf("item = %+v, want the joined item", first.Item)
	}
	if first.Location.Name != "Fridge" || first.Location.ID == "" {
		t.Errorf("location = %+v, want the joined location", first.Location)
	}
	if first.ID == "" || first.Quantity != 2 {
		t.Errorf("row = %+v, want its id and quantity", first)
	}
}

func TestRemindersHTTPRequiresSession(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	rec := env.send(t, request{method: http.MethodGet, path: "/api/v1/reminders"})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
}

func TestRemindersHTTPEmptyIsAnArray(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	cookie, _ := env.setup(t)

	rec := env.send(t, request{
		method: http.MethodGet, path: "/api/v1/reminders", cookie: cookie,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if body := rec.Body.String(); body != `{"data":[]}` {
		t.Errorf("body = %s, want an empty data array", body)
	}
}

func TestRemindersHTTPNeedsNoOriginHeader(t *testing.T) {
	t.Parallel()

	// A GET is exempt from the origin check, which is what lets the shell probe
	// and the reminders read happen without a same-origin header dance.
	env := newTestEnv(t)
	cookie, _ := env.setup(t)

	rec := env.send(t, request{
		method: http.MethodGet, path: "/api/v1/reminders", cookie: cookie,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 without an Origin", rec.Code)
	}
}
