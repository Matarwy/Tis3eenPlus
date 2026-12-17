package handlers

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/Matarwy/Tis3eenPlus/backend/internal/health"
	"github.com/Matarwy/Tis3eenPlus/backend/internal/models"
)

// healthTimeout is the longest the whole health check may take.
const healthTimeout = 2 * time.Second

// RegisterHealth registers GET /api/v1/health.
func RegisterHealth(mux *http.ServeMux, checkers []health.Checker) {
	mux.HandleFunc("GET /api/v1/health", healthHandler(checkers, healthTimeout))
}

func healthHandler(checkers []health.Checker, timeout time.Duration) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), timeout)
		defer cancel()

		var down []string
		for _, result := range health.Run(ctx, checkers) {
			if result.Err != nil {
				// The reason goes to the server log only, not to the client.
				log.Printf("health: %s unavailable: %v", result.Name, result.Err)
				down = append(down, result.Name)
			}
		}

		if len(down) > 0 {
			writeHealthJSON(w, http.StatusServiceUnavailable, models.ErrorResponse{
				Status:  "error",
				Code:    "UNAVAILABLE",
				Message: "unavailable dependencies: " + strings.Join(down, ", "),
			})
			return
		}

		writeHealthJSON(w, http.StatusOK, models.HealthResponse{
			Status: "ok",
			Time:   time.Now().UTC().Format(time.RFC3339),
		})
	}
}

func writeHealthJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
