package handlers

import (
	"encoding/json"
	"net/http"

	"github.com/Matarwy/Tis3eenPlus/backend/internal/models"
)

func RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/matches", unavailable)
	mux.HandleFunc("GET /api/v1/matches", unavailable)
	mux.HandleFunc("GET /api/v1/matches/{match_id}", unavailable)
	mux.HandleFunc("GET /api/v1/matches/{match_id}/score", unavailable)
	mux.HandleFunc("GET /api/v1/matches/{match_id}/events", unavailable)
	mux.HandleFunc("POST /api/v1/events", unavailable)
	mux.HandleFunc("POST /api/v1/events/batch", unavailable)
	mux.HandleFunc("GET /api/v1/health", unavailable)
	mux.HandleFunc("GET /api/v1/stats", unavailable)
}

func unavailable(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusServiceUnavailable)

	_ = json.NewEncoder(w).Encode(models.ErrorResponse{
		Status:  "error",
		Code:    "UNAVAILABLE",
		Message: "endpoint is not ready",
	})
}
