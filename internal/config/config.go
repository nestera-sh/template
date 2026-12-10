package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

type Config struct {
	HTTPAddr                string
	ShutdownTimeout         time.Duration
	LogLevel                string
	DatabaseURL             string
	DatabaseMaxConns        int
	DatabaseMinConns        int
	DatabaseConnectTimeout  time.Duration
	DatabaseQueryTimeout    time.Duration
	DatabaseMaxConnLifetime time.Duration

	PositionCheckInterval time.Duration
	PositionStaleAfter    time.Duration
	PositionWorkers       int
	PositionQueueSize     int
	PushHTTPURL           string
	PushRequestTimeout    time.Duration

	GRPCAddr             string
	PushGRPCAddr         string
	BrokerBrokers        string
	TripEventsTopic      string
	TripCommandsTopic    string
	TripCommandsDLQTopic string
	ConsumerGroup        string
}

func Load() (*Config, error) {
	cfg := &Config{
		HTTPAddr:             getEnv("HTTP_ADDR", ":8080"),
		LogLevel:             getEnv("LOG_LEVEL", "info"),
		DatabaseURL:          os.Getenv("DATABASE_URL"),
		GRPCAddr:             getEnv("GRPC_ADDR", ":9091"),
		PushGRPCAddr:         os.Getenv("PUSH_GRPC_ADDR"),
		BrokerBrokers:        os.Getenv("BROKER_BROKERS"),
		TripEventsTopic:      getEnv("TRIP_EVENTS_TOPIC", "trip.events.v1"),
		TripCommandsTopic:    getEnv("TRIP_COMMANDS_TOPIC", "trip.commands.v1"),
		TripCommandsDLQTopic: getEnv("TRIP_COMMANDS_DLQ_TOPIC", "trip.commands.v1.dlq"),
		ConsumerGroup:        getEnv("CONSUMER_GROUP", "trip-service"),
	}

	shutdownTimeout, err := getEnvDuration("SHUTDOWN_TIMEOUT", 10*time.Second)
	if err != nil {
		return nil, err
	}
	cfg.ShutdownTimeout = shutdownTimeout

	if cfg.DatabaseURL == "" {
		return nil, fmt.Errorf("DATABASE_URL is required")
	}

	maxConns, err := getEnvInt("DATABASE_MAX_CONNS", 10)
	if err != nil {
		return nil, err
	}
	cfg.DatabaseMaxConns = maxConns

	minConns, err := getEnvInt("DATABASE_MIN_CONNS", 1)
	if err != nil {
		return nil, err
	}
	cfg.DatabaseMinConns = minConns

	connectTimeout, err := getEnvDuration("DATABASE_CONNECT_TIMEOUT", 5*time.Second)
	if err != nil {
		return nil, err
	}
	cfg.DatabaseConnectTimeout = connectTimeout

	queryTimeout, err := getEnvDuration("DATABASE_QUERY_TIMEOUT", 5*time.Second)
	if err != nil {
		return nil, err
	}
	cfg.DatabaseQueryTimeout = queryTimeout

	maxConnLifetime, err := getEnvDuration("DATABASE_MAX_CONN_LIFETIME", time.Hour)
	if err != nil {
		return nil, err
	}
	cfg.DatabaseMaxConnLifetime = maxConnLifetime

	checkInterval, err := getEnvDuration("POSITION_CHECK_INTERVAL", 30*time.Second)
	if err != nil {
		return nil, err
	}
	cfg.PositionCheckInterval = checkInterval

	staleAfter, err := getEnvDuration("POSITION_STALE_AFTER", 60*time.Second)
	if err != nil {
		return nil, err
	}
	cfg.PositionStaleAfter = staleAfter

	workers, err := getEnvInt("POSITION_WORKERS", 4)
	if err != nil {
		return nil, err
	}
	if workers <= 0 {
		return nil, fmt.Errorf("POSITION_WORKERS must be > 0")
	}
	cfg.PositionWorkers = workers

	queueSize, err := getEnvInt("POSITION_QUEUE_SIZE", 100)
	if err != nil {
		return nil, err
	}
	if queueSize <= 0 {
		return nil, fmt.Errorf("POSITION_QUEUE_SIZE must be > 0")
	}
	cfg.PositionQueueSize = queueSize

	cfg.PushHTTPURL = os.Getenv("PUSH_HTTP_URL")
	if cfg.PushHTTPURL == "" {
		return nil, fmt.Errorf("PUSH_HTTP_URL is required")
	}

	pushTimeout, err := getEnvDuration("PUSH_REQUEST_TIMEOUT", 1*time.Second)
	if err != nil {
		return nil, err
	}
	cfg.PushRequestTimeout = pushTimeout

	return cfg, nil
}

func getEnv(key, defaultValue string) string {
	value := os.Getenv(key)
	if value != "" {
		return value
	}
	return defaultValue
}

func getEnvInt(key string, defaultValue int) (int, error) {
	raw := os.Getenv(key)
	if raw == "" {
		return defaultValue, nil
	}

	parsed, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("parse %s: %w", key, err)
	}
	return parsed, nil
}

func getEnvDuration(key string, defaultValue time.Duration) (time.Duration, error) {
	raw := os.Getenv(key)
	if raw == "" {
		return defaultValue, nil
	}

	parsed, err := time.ParseDuration(raw)
	if err != nil {
		return 0, fmt.Errorf("parse %s: %w", key, err)
	}
	return parsed, nil
}
