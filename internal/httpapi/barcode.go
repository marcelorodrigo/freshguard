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
// of the body so the form never overwrites something with an empty string; a
// barcode no product answers is a 404 about the code, not an empty success.
func (s *server) barcodeLookup(w http.ResponseWriter, r *http.Request, user auth.User) {
	if allowed, retryAfter := s.barcodeLimiter.allow(user.ID, s.now()); !allowed {
		writeRateLimited(w, retryAfter)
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
		newProblem(problemNotFound).because("no product is named by this barcode").write(w)
	case barcode.StatusInvalid:
		newProblem(problemInvalidBarcode).because("a barcode must be 8 to 14 digits").write(w)
	default:
		writeProblem(w, problemUpstreamUnavailable)
	}
}
