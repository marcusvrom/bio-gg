package handlers

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/marcusvrom/bio-gg/internal/repository"
)

// GetProfile handles GET /u/{username}.
//
// It delegates to repository.GetFullProfile which issues a single DynamoDB
// Query for the entire user partition (profile + links + riot + comments).
// The JSON response therefore contains all data needed to render a profile
// page in a single round-trip — no N+1 queries.
func GetProfile(db *repository.DynamoClient) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		username := chi.URLParam(r, "username")
		if username == "" {
			http.Error(w, "username required", http.StatusBadRequest)
			return
		}

		full, err := db.GetFullProfile(r.Context(), username)
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		if full == nil {
			http.NotFound(w, r)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(full)
	}
}
