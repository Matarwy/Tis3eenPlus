package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Matarwy/Tis3eenPlus/backend/internal/config"
	"github.com/Matarwy/Tis3eenPlus/backend/internal/kafka"
	"github.com/Matarwy/Tis3eenPlus/backend/internal/postgres"
	"github.com/Matarwy/Tis3eenPlus/backend/internal/processor"
	matchredis "github.com/Matarwy/Tis3eenPlus/backend/internal/redis"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() (runErr error) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg := config.Load()
	startupCtx, cancelStartup := context.WithTimeout(ctx, 10*time.Second)
	defer cancelStartup()

	pool, err := postgres.NewPool(startupCtx, cfg.PostgresDSN)
	if err != nil {
		return fmt.Errorf("connect consumer to PostgreSQL: %w", err)
	}
	defer pool.Close()

	redisClient, err := matchredis.NewClient(startupCtx, cfg.RedisAddr)
	if err != nil {
		return fmt.Errorf("connect consumer to Redis: %w", err)
	}
	defer func() {
		if err := redisClient.Close(); err != nil {
			runErr = errors.Join(runErr, fmt.Errorf("close consumer Redis client: %w", err))
		}
	}()
	cancelStartup()

	matchRepo := postgres.NewMatchRepository(pool)
	eventProcessor := processor.NewRedisProcessor(redisClient, matchRepo)

	coalescer := processor.NewSnapshotCoalescer(matchRepo, time.Second)
	eventProcessor.SetSnapshotCoalescer(coalescer)

	coalescerDone := make(chan struct{})
	go func() {
		defer close(coalescerDone)
		coalescer.Run(ctx)
	}()

	reader := kafka.NewReader(cfg.KafkaBroker)
	defer func() {
		if err := reader.Close(); err != nil {
			runErr = errors.Join(runErr, fmt.Errorf("close Kafka reader: %w", err))
		}
	}()

	log.Printf("Starting Kafka consumer on %s", cfg.KafkaBroker)
	err = kafka.Run(ctx, reader, eventProcessor)

	stop()
	<-coalescerDone

	flushCtx, cancelFlush := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelFlush()

	if flushErr := coalescer.Flush(flushCtx); flushErr != nil {
		err = errors.Join(err, fmt.Errorf("final snapshot flush: %w", flushErr))
	}

	if ctx.Err() == context.Canceled && errors.Is(err, context.Canceled) {
		log.Print("Kafka consumer shutdown requested")
		return nil
	}

	return err
}
