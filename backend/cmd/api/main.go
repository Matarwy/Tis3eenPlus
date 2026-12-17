package main

import (
	"context"
	"log"
	"net/http"
	"time"

	"github.com/Matarwy/Tis3eenPlus/backend/internal/config"
	"github.com/Matarwy/Tis3eenPlus/backend/internal/handlers"
	"github.com/Matarwy/Tis3eenPlus/backend/internal/health"
	"github.com/Matarwy/Tis3eenPlus/backend/internal/kafka"
	"github.com/Matarwy/Tis3eenPlus/backend/internal/postgres"
	"github.com/Matarwy/Tis3eenPlus/backend/internal/redis"
)

func main() {
	cfg := config.Load()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	pool, err := postgres.NewPool(ctx, cfg.PostgresDSN)
	if err != nil {
		log.Fatalf("failed to connect to PostgreSQL: %v", err)
	}
	defer pool.Close()

	matchRepo := postgres.NewMatchRepository(pool)
	redisClient, err := redis.NewClient(ctx, cfg.RedisAddr)
	if err != nil {
		log.Fatalf("failed to connect to Redis: %v", err)
	}
	defer func() {
		if err := redisClient.Close(); err != nil {
			log.Printf("failed to close Redis client: %v", err)
		}
	}()
	producer := kafka.NewProducer(cfg.KafkaBroker)
	defer func() {
		if err := producer.Close(); err != nil {
			log.Printf("failed to close Kafka producer: %v", err)
		}
	}()

	mux := http.NewServeMux()
	handler := handlers.RegisterRoutes(mux, matchRepo, matchRepo, matchRepo, producer, redisClient)
	handlers.RegisterMatchRoutes(mux, matchRepo)
	handlers.RegisterHealth(mux, health.FromConfig(cfg))

	server := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
	}

	log.Printf("HTTP server listening on %s", server.Addr)

	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Printf("HTTP server error: %v", err)
	}
}
