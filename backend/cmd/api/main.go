package main

import (
	"log"
	"net/http"
	"time"

	"github.com/Matarwy/Tis3eenPlus/backend/internal/config"
	"github.com/Matarwy/Tis3eenPlus/backend/internal/handlers"
	"github.com/Matarwy/Tis3eenPlus/backend/internal/health"
)

func main() {
	cfg := config.Load()
	mux := http.NewServeMux()
	handlers.RegisterRoutes(mux)
	handlers.RegisterHealth(mux, health.FromConfig(cfg))

	server := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	log.Printf("HTTP server listening on %s", server.Addr)
	if err := server.ListenAndServe(); err != nil {
		log.Fatal(err)
	}
}
