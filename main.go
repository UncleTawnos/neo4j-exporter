package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/rs/zerolog"
)

func main() {
	logger := zerolog.New(os.Stderr).With().Timestamp().Logger()

	// Load configuration
	config, err := LoadConfig()
	if err != nil {
		logger.Fatal().Err(err).Msg("Failed to load configuration")
	}

	if err := config.Validate(); err != nil {
		logger.Fatal().Err(err).Msg("Invalid configuration")
	}

	logger.Info().
		Int("instances", len(config.Instances)).
		Str("listen_address", config.ListenAddress).
		Int64("slow_query_threshold_ms", config.SlowQueryThresholdMs).
		Msg("Starting Neo4j Prometheus Exporter")

	// Create clients for each Neo4j instance
	clients := make(map[string]Neo4jMetricsClient)
	for _, inst := range config.Instances {
		client, err := NewBoltNeo4jMetricsClient(inst)
		if err != nil {
			logger.Fatal().
				Str("instance", inst.Name).
				Str("uri", inst.URI).
				Err(err).
				Msg("Failed to create Neo4j client")
		}
		clients[inst.Name] = client
		logger.Info().
			Str("instance", inst.Name).
			Str("uri", inst.URI).
			Msg("Created Neo4j client")
	}

	// Create and register collector
	collector := NewNeo4jCollector(
		clients,
		logger,
		config.SlowQueryThresholdMs,
		config.CollectionTimeout,
	)

	registry := prometheus.NewRegistry()
	registry.MustRegister(collector)

	// Set up HTTP server
	mux := http.NewServeMux()

	// Metrics endpoint
	mux.Handle("/metrics", promhttp.HandlerFor(registry, promhttp.HandlerOpts{
		EnableOpenMetrics: true,
	}))

	// Health check endpoint
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		fmt.Fprintln(w, "OK")
	})

	// Root endpoint
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprintln(w, `<html>
<head><title>Neo4j Prometheus Exporter</title></head>
<body>
<h1>Neo4j Prometheus Exporter</h1>
<p><a href="/metrics">Metrics</a></p>
<p><a href="/health">Health</a></p>
</body>
</html>`)
	})

	server := &http.Server{
		Addr:         config.ListenAddress,
		Handler:      mux,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 60 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	// Start server in goroutine
	go func() {
		logger.Info().Str("address", config.ListenAddress).Msg("HTTP server listening")
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Fatal().Err(err).Msg("HTTP server error")
		}
	}()

	// Wait for interrupt signal
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	logger.Info().Msg("Shutting down...")

	// Graceful shutdown
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		logger.Error().Err(err).Msg("Server shutdown error")
	}

	// Close Neo4j clients
	for name, client := range clients {
		if err := client.Close(ctx); err != nil {
			logger.Error().
				Str("instance", name).
				Err(err).
				Msg("Failed to close Neo4j client")
		}
	}

	logger.Info().Msg("Exporter stopped")
}
