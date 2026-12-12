package config

import "os"

type Config struct {
	HTTPAddr    string
	KafkaBroker string
	RedisAddr   string
	PostgresDSN string
}

func Load() Config {
	return Config{
		HTTPAddr:    envOrDefault("HTTP_ADDR", ":8000"),
		KafkaBroker: envOrDefault("KAFKA_BROKER", "localhost:9092"),
		RedisAddr:   envOrDefault("REDIS_ADDR", "localhost:6379"),
		PostgresDSN: envOrDefault("POSTGRES_DSN", "postgres://tis3een:tis3een@localhost:5432/tis3een?sslmode=disable"),
	}
}

func envOrDefault(key, fallback string) string {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	return value
}
