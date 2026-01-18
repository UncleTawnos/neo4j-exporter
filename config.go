package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"time"
)

// Neo4jInstanceConfig represents configuration for a single Neo4j instance
type Neo4jInstanceConfig struct {
	Name     string `json:"name"`
	URI      string `json:"uri"` // bolt://host:7687
	Username string `json:"username"`
	Password string `json:"password"`
}

// ExporterConfig holds the complete exporter configuration
type ExporterConfig struct {
	Instances            []Neo4jInstanceConfig
	SlowQueryThresholdMs int64
	CollectionTimeout    time.Duration
	ListenAddress        string
}

// DefaultConfig returns configuration with sensible defaults
func DefaultConfig() *ExporterConfig {
	return &ExporterConfig{
		Instances:            []Neo4jInstanceConfig{},
		SlowQueryThresholdMs: 10000, // 10 seconds
		CollectionTimeout:    30 * time.Second,
		ListenAddress:        ":9102",
	}
}

// LoadConfig loads configuration from environment variables
func LoadConfig() (*ExporterConfig, error) {
	config := DefaultConfig()

	// Parse NEO4J_EXPORTER_INSTANCES JSON array
	if instancesJSON := os.Getenv("NEO4J_EXPORTER_INSTANCES"); instancesJSON != "" {
		var instances []Neo4jInstanceConfig
		if err := json.Unmarshal([]byte(instancesJSON), &instances); err != nil {
			return nil, fmt.Errorf("failed to parse NEO4J_EXPORTER_INSTANCES: %w", err)
		}
		config.Instances = instances
	}

	// Fallback to single instance config for backward compatibility
	if len(config.Instances) == 0 {
		uri := os.Getenv("NEO4J_URI")
		if uri == "" {
			uri = os.Getenv("NEO4J_SERVICE")
			if uri != "" {
				uri = "bolt://" + uri + ":7687"
			}
		}
		username := os.Getenv("NEO4J_USERNAME")
		if username == "" {
			username = os.Getenv("NEO4J_USER")
		}
		password := os.Getenv("NEO4J_PASSWORD")
		name := os.Getenv("NEO4J_INSTANCE_NAME")
		if name == "" {
			name = "default"
		}

		if uri != "" && username != "" && password != "" {
			config.Instances = append(config.Instances, Neo4jInstanceConfig{
				Name:     name,
				URI:      uri,
				Username: username,
				Password: password,
			})
		}
	}

	// Parse slow query threshold
	if thresholdStr := os.Getenv("NEO4J_EXPORTER_SLOW_QUERY_THRESHOLD_MS"); thresholdStr != "" {
		threshold, err := strconv.ParseInt(thresholdStr, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("failed to parse NEO4J_EXPORTER_SLOW_QUERY_THRESHOLD_MS: %w", err)
		}
		config.SlowQueryThresholdMs = threshold
	}

	// Parse collection timeout
	if timeoutStr := os.Getenv("NEO4J_EXPORTER_COLLECTION_TIMEOUT"); timeoutStr != "" {
		timeout, err := time.ParseDuration(timeoutStr)
		if err != nil {
			return nil, fmt.Errorf("failed to parse NEO4J_EXPORTER_COLLECTION_TIMEOUT: %w", err)
		}
		config.CollectionTimeout = timeout
	}

	// Parse listen address
	if addr := os.Getenv("NEO4J_EXPORTER_PORT"); addr != "" {
		config.ListenAddress = addr
	}

	return config, nil
}

// Validate checks if the configuration is valid
func (c *ExporterConfig) Validate() error {
	if len(c.Instances) == 0 {
		return fmt.Errorf("no Neo4j instances configured")
	}

	for i, inst := range c.Instances {
		if inst.URI == "" {
			return fmt.Errorf("instance %d (%s): URI is required", i, inst.Name)
		}
		if inst.Username == "" {
			return fmt.Errorf("instance %d (%s): username is required", i, inst.Name)
		}
		if inst.Password == "" {
			return fmt.Errorf("instance %d (%s): password is required", i, inst.Name)
		}
	}

	return nil
}
