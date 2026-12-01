package httpapi

import (
	"net/http"

	"github.com/marcelorodrigo/freshguard/internal/auth"
	"github.com/marcelorodrigo/freshguard/internal/inventory"
)

// reminderResponse is one row of GET /api/v1/reminders: enough for the client
// to group a digest by day without a second request, and no timestamps the
// digest cannot show.
type reminderResponse struct {
	ID        string  `json:"id"`
	Item      itemRef `json:"item"`
	Location  itemRef `json:"location"`
	ExpiresAt string  `json:"expires_at"`
	Quantity  int     `json:"quantity"`
}

type remindersResponse struct {
	Data []reminderResponse `json:"data"`
}

func newReminderResponse(reminder inventory.Reminder) reminderResponse {
	return reminderResponse{
		ID:        reminder.ID,
		Item:      itemRef{ID: reminder.ItemID, Name: reminder.ItemName},
		Location:  itemRef{ID: reminder.LocationID, Name: reminder.LocationName},
		ExpiresAt: reminder.ExpiresAt,
		Quantity:  reminder.Quantity,
	}
}

// reminders lists what is expiring inside each location's own window. The
// client decides when to remind: this endpoint has no side effects, so it is
// safe for the app to call it on every load.
func (s *server) reminders(w http.ResponseWriter, r *http.Request, _ auth.User) {
	found, err := s.inventory.Reminders(r.Context())
	if err != nil {
		s.internal(w, r, "reminders", err)
		return
	}

	data := make([]reminderResponse, len(found))
	for i, reminder := range found {
		data[i] = newReminderResponse(reminder)
	}

	writeJSON(w, http.StatusOK, remindersResponse{Data: data})
}
