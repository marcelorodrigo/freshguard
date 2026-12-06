package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"github.com/marcelorodrigo/freshguard/internal/auth"
	"github.com/marcelorodrigo/freshguard/internal/inventory"
)

type itemResponse struct {
	ID                 string   `json:"id"`
	Name               string   `json:"name"`
	Barcode            string   `json:"barcode"`
	Description        string   `json:"description"`
	Tags               []string `json:"tags"`
	Quantity           int      `json:"quantity"`
	EarliestExpiration string   `json:"earliest_expiration"`
	BatchCount         int      `json:"batch_count"`
	CreatedAt          string   `json:"created_at"`
	UpdatedAt          string   `json:"updated_at"`
}

type itemDetailResponse struct {
	itemResponse
	Batches []batchResponse `json:"batches"`
}

type locationRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type batchResponse struct {
	ID        string      `json:"id"`
	ItemID    string      `json:"item_id"`
	Location  locationRef `json:"location"`
	ExpiresAt string      `json:"expires_at"`
	Quantity  int         `json:"quantity"`
	CreatedAt string      `json:"created_at"`
	UpdatedAt string      `json:"updated_at"`
}

// itemsResponse is one page of items: the rows and the links around them.
type itemsResponse struct {
	Items []itemResponse `json:"items"`
	pageLinks
}

type tagResponse struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	ItemCount int    `json:"item_count"`
}

type tagsResponse struct {
	Data []tagResponse `json:"data"`
}

func newItemResponse(item inventory.Item) itemResponse {
	tags := item.Tags
	if tags == nil {
		tags = []string{}
	}

	return itemResponse{
		ID:                 item.ID,
		Name:               item.Name,
		Barcode:            item.Barcode,
		Description:        item.Description,
		Tags:               tags,
		Quantity:           item.Quantity,
		EarliestExpiration: item.EarliestExpiration,
		BatchCount:         item.BatchCount,
		CreatedAt:          formatTimestamp(item.CreatedAt),
		UpdatedAt:          formatTimestamp(item.UpdatedAt),
	}
}

func newItemDetailResponse(item inventory.Item) itemDetailResponse {
	batches := make([]batchResponse, len(item.Batches))
	for i, batch := range item.Batches {
		batches[i] = newBatchResponse(batch)
	}

	return itemDetailResponse{
		itemResponse: newItemResponse(item),
		Batches:      batches,
	}
}

func (s *server) listItems(w http.ResponseWriter, r *http.Request, _ auth.User) {
	page, err := s.inventory.ListItems(r.Context(), collectionQuery(r, "location", "tag"))
	if err != nil {
		if writePaginationError(w, err) {
			return
		}
		s.internal(w, r, "list items", err)
		return
	}

	items := make([]itemResponse, len(page.Items))
	for i, item := range page.Items {
		items[i] = newItemResponse(item)
	}

	writeJSON(w, http.StatusOK, itemsResponse{
		Items:     items,
		pageLinks: s.newPageLinks(r, page.Page, page.Q, page.Filters),
	})
}

func (s *server) getItem(w http.ResponseWriter, r *http.Request, _ auth.User) {
	item, err := s.inventory.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		if writeInventoryError(w, r, err) {
			return
		}
		s.internal(w, r, "get item", err)
		return
	}

	writeJSON(w, http.StatusOK, newItemDetailResponse(item))
}

type createBatchRequest struct {
	LocationID string `json:"location_id"`
	ExpiresAt  string `json:"expires_at"`
	Quantity   int    `json:"quantity"`
}

type createItemRequest struct {
	ID          string              `json:"id"`
	Name        string              `json:"name"`
	Barcode     string              `json:"barcode"`
	Description string              `json:"description"`
	Tags        []string            `json:"tags"`
	Batch       *createBatchRequest `json:"batch"`
}

func (s *server) createItem(w http.ResponseWriter, r *http.Request, _ auth.User) {
	var req createItemRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	input := inventory.ItemInput{
		ID:          req.ID,
		Name:        req.Name,
		Barcode:     req.Barcode,
		Description: req.Description,
		Tags:        req.Tags,
	}
	if req.Batch != nil {
		input.Batch = &inventory.BatchInput{
			LocationID: req.Batch.LocationID,
			ExpiresAt:  req.Batch.ExpiresAt,
			Quantity:   req.Batch.Quantity,
		}
	}

	item, created, err := s.inventory.CreateItem(r.Context(), input)
	if err != nil {
		if writeInventoryError(w, r, err) {
			return
		}
		s.internal(w, r, "create item", err)
		return
	}

	if !created {
		// A repeated client id answers the original item and writes nothing;
		// nothing was created, so there is no Location to point at.
		writeJSON(w, http.StatusOK, newItemDetailResponse(item))
		return
	}

	s.created(w, "/api/items/"+item.ID, newItemDetailResponse(item))
}

type updateItemRequest struct {
	Name        *string   `json:"name"`
	Barcode     *string   `json:"barcode"`
	Description *string   `json:"description"`
	Tags        *[]string `json:"tags"`
}

func (s *server) updateItem(w http.ResponseWriter, r *http.Request, _ auth.User) {
	var req updateItemRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	item, err := s.inventory.UpdateItem(r.Context(), r.PathValue("id"), inventory.ItemPatch{
		Name:        req.Name,
		Barcode:     req.Barcode,
		Description: req.Description,
		Tags:        req.Tags,
	})
	if err != nil {
		if writeInventoryError(w, r, err) {
			return
		}
		s.internal(w, r, "update item", err)
		return
	}

	writeJSON(w, http.StatusOK, newItemDetailResponse(item))
}

func (s *server) deleteItem(w http.ResponseWriter, r *http.Request, _ auth.User) {
	if err := s.inventory.DeleteItem(r.Context(), r.PathValue("id")); err != nil {
		if writeInventoryError(w, r, err) {
			return
		}
		s.internal(w, r, "delete item", err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (s *server) listTags(w http.ResponseWriter, r *http.Request, _ auth.User) {
	tags, err := s.inventory.Tags(r.Context())
	if err != nil {
		s.internal(w, r, "list tags", err)
		return
	}

	data := make([]tagResponse, len(tags))
	for i, tag := range tags {
		data[i] = tagResponse{ID: tag.ID, Name: tag.Name, ItemCount: tag.ItemCount}
	}

	writeJSON(w, http.StatusOK, tagsResponse{Data: data})
}

// writeInventoryError maps an inventory rule to a problem. It reports false for
// an unexpected error, which the caller logs and answers as 500.
func writeInventoryError(w http.ResponseWriter, r *http.Request, err error) bool {
	var fieldErr *inventory.FieldError
	var hasBatches *inventory.LocationHasBatchesError

	switch {
	case errors.As(err, &fieldErr):
		newProblem(problemInvalidInput).
			withViolations(violation{Field: fieldErr.Field, Rule: fieldErr.Rule}).
			write(w)
	case errors.As(err, &hasBatches):
		// A bulk delete can name several offenders, so instance stays the
		// request target and detail carries the ids the client must empty.
		newProblem(problemLocationHasBatches).
			at(r).
			because("still holds batches: " + strings.Join(hasBatches.IDs, ", ")).
			write(w)
	case errors.Is(err, inventory.ErrBatchUnavailable):
		newProblem(problemBatchUnavailable).at(r).write(w)
	case errors.Is(err, inventory.ErrItemNotFound),
		errors.Is(err, inventory.ErrBatchNotFound),
		errors.Is(err, inventory.ErrLocationNotFound):
		writeProblem(w, problemNotFound)
	default:
		return false
	}

	return true
}
