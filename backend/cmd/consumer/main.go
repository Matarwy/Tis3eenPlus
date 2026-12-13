package main

import (
	"log"

	"github.com/Matarwy/Tis3eenPlus/backend/internal/config"
)

func main() {
	cfg := config.Load()
	log.Printf("Consumer entry point ready. Configured Kafka broker: %s", cfg.KafkaBroker)
}
