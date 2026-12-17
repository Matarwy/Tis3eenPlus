package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/Matarwy/Tis3eenPlus/backend/internal/config"
	"github.com/Matarwy/Tis3eenPlus/backend/internal/kafka"
	"github.com/Matarwy/Tis3eenPlus/backend/internal/models"
)

type pendingProcessor struct{}

func (pendingProcessor) ProcessEvent(_ context.Context, _ models.Event) error {
	return errors.New("event processor is not configured")
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() (runErr error) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg := config.Load()
	reader := kafka.NewReader(cfg.KafkaBroker)
	defer func() {
		if err := reader.Close(); err != nil {
			runErr = errors.Join(runErr, fmt.Errorf("close Kafka reader: %w", err))
		}
	}()

	log.Printf("Starting Kafka consumer on %s", cfg.KafkaBroker)
	err := kafka.Run(ctx, reader, pendingProcessor{})
	if ctx.Err() == context.Canceled && errors.Is(err, context.Canceled) {
		log.Print("Kafka consumer shutdown requested")
		return nil
	}
	return err
}
