package httpapi

import (
	"net/http"

	"github.com/marcelorodrigo/freshguard/internal/auth"
	"github.com/marcelorodrigo/freshguard/internal/barcode"
)

type barcodeResponse struct {
	Status      string   `json:"status"`
	Name        string   `json:"name,omitempty"`
	Description string   `json:"description,omitempty"`
	Tags        []string `json:"tags,omitempty"`
}

// barcodeLookup answers the form prefill call. Missing product fields stay out
// of the body so the form never overwrites something with an empty string.
func (s *server) barcodeLookup(w http.ResponseWriter, r *http.Request, user auth.User) {
	if !s.barcodeLimiter.allow(user.ID, s.now()) {
		writeError(w, http.StatusTooManyRequests, CodeRateLimited, "too many barcode lookups")
		return
	}

	result := s.barcode.Lookup(r.Context(), r.PathValue("code"))

	switch result.Status {
	case barcode.StatusSuccess:
		writeJSON(w, http.StatusOK, barcodeResponse{
			Status:      string(barcode.StatusSuccess),
			Name:        result.Product.Name,
			Description: result.Product.Description,
			Tags:        result.Product.Tags,
		})
	case barcode.StatusNotFound:
		writeJSON(w, http.StatusOK, barcodeResponse{Status: string(barcode.StatusNotFound)})
	case barcode.StatusInvalid:
		writeError(w, http.StatusUnprocessableEntity, CodeInvalidBarcode, "barcode must be 8 to 14 digits")
	default:
		writeError(w, http.StatusBadGateway, CodeUpstreamUnavailable, "product database unavailable")
	}
}
