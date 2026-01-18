package main

import (
	"context"
	"fmt"

	"github.com/neo4j/neo4j-go-driver/v5/neo4j"
)

// Neo4jMetricsClient defines the interface for collecting Neo4j metrics
type Neo4jMetricsClient interface {
	// Ping checks if the Neo4j instance is reachable
	Ping(ctx context.Context) error

	// GetDatabaseStatuses returns status of all databases
	GetDatabaseStatuses(ctx context.Context) ([]DatabaseStatus, error)

	// GetSlowTransactions returns transactions exceeding threshold
	GetSlowTransactions(ctx context.Context, thresholdMs int64) ([]Transaction, error)

	// GetTransactionCounts returns active transaction count per database
	GetTransactionCounts(ctx context.Context) ([]TransactionCount, error)

	// Close releases the driver connection
	Close(ctx context.Context) error
}

// BoltNeo4jMetricsClient implements Neo4jMetricsClient using the Bolt protocol
type BoltNeo4jMetricsClient struct {
	driver       neo4j.DriverWithContext
	instanceName string
}

// NewBoltNeo4jMetricsClient creates a new client for the given Neo4j instance
func NewBoltNeo4jMetricsClient(config Neo4jInstanceConfig) (*BoltNeo4jMetricsClient, error) {
	driver, err := neo4j.NewDriverWithContext(
		config.URI,
		neo4j.BasicAuth(config.Username, config.Password, ""),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create Neo4j driver for %s: %w", config.Name, err)
	}

	return &BoltNeo4jMetricsClient{
		driver:       driver,
		instanceName: config.Name,
	}, nil
}

// Ping checks if the Neo4j instance is reachable
func (c *BoltNeo4jMetricsClient) Ping(ctx context.Context) error {
	return c.driver.VerifyConnectivity(ctx)
}

// GetDatabaseStatuses returns status of all databases
func (c *BoltNeo4jMetricsClient) GetDatabaseStatuses(ctx context.Context) ([]DatabaseStatus, error) {
	session := c.driver.NewSession(ctx, neo4j.SessionConfig{
		DatabaseName: "system",
	})
	defer session.Close(ctx)

	result, err := session.Run(ctx,
		"SHOW DATABASES YIELD name, address, currentStatus",
		nil,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to query database statuses: %w", err)
	}

	var statuses []DatabaseStatus
	for result.Next(ctx) {
		record := result.Record()
		name, _ := record.Get("name")
		address, _ := record.Get("address")
		currentStatus, _ := record.Get("currentStatus")

		statuses = append(statuses, DatabaseStatus{
			Name:          toString(name),
			Address:       toString(address),
			CurrentStatus: toString(currentStatus),
		})
	}

	if err := result.Err(); err != nil {
		return nil, fmt.Errorf("error iterating database statuses: %w", err)
	}

	return statuses, nil
}

// GetSlowTransactions returns transactions exceeding the threshold
func (c *BoltNeo4jMetricsClient) GetSlowTransactions(ctx context.Context, thresholdMs int64) ([]Transaction, error) {
	session := c.driver.NewSession(ctx, neo4j.SessionConfig{
		DatabaseName: "system",
	})
	defer session.Close(ctx)

	query := `
		SHOW TRANSACTIONS
		YIELD database, transactionId, currentQueryId, status,
		      activeLockCount, pageHits, elapsedTime, cpuTime, waitTime, idleTime
		WHERE elapsedTime.milliseconds > $threshold
		RETURN database, transactionId, currentQueryId, status,
		       activeLockCount, pageHits,
		       elapsedTime.milliseconds AS elapsedTimeMs,
		       cpuTime.milliseconds AS cpuTimeMs,
		       waitTime.milliseconds AS waitTimeMs,
		       idleTime.milliseconds AS idleTimeMs
	`

	result, err := session.Run(ctx, query, map[string]any{
		"threshold": thresholdMs,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to query slow transactions: %w", err)
	}

	var transactions []Transaction
	for result.Next(ctx) {
		record := result.Record()

		transactions = append(transactions, Transaction{
			Database:        toString(record.Values[0]),
			TransactionID:   toString(record.Values[1]),
			CurrentQueryID:  toString(record.Values[2]),
			Status:          toString(record.Values[3]),
			ActiveLockCount: toInt64(record.Values[4]),
			PageHits:        toInt64(record.Values[5]),
			ElapsedTimeMs:   toInt64(record.Values[6]),
			CPUTimeMs:       toInt64(record.Values[7]),
			WaitTimeMs:      toInt64(record.Values[8]),
			IdleTimeMs:      toInt64(record.Values[9]),
		})
	}

	if err := result.Err(); err != nil {
		return nil, fmt.Errorf("error iterating slow transactions: %w", err)
	}

	return transactions, nil
}

// GetTransactionCounts returns active transaction count per database
func (c *BoltNeo4jMetricsClient) GetTransactionCounts(ctx context.Context) ([]TransactionCount, error) {
	session := c.driver.NewSession(ctx, neo4j.SessionConfig{
		DatabaseName: "system",
	})
	defer session.Close(ctx)

	query := `
		SHOW TRANSACTIONS YIELD database
		RETURN database, count(*) as count
	`

	result, err := session.Run(ctx, query, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to query transaction counts: %w", err)
	}

	var counts []TransactionCount
	for result.Next(ctx) {
		record := result.Record()
		database, _ := record.Get("database")
		count, _ := record.Get("count")

		counts = append(counts, TransactionCount{
			Database: toString(database),
			Count:    toInt64(count),
		})
	}

	if err := result.Err(); err != nil {
		return nil, fmt.Errorf("error iterating transaction counts: %w", err)
	}

	return counts, nil
}

// Close releases the driver connection
func (c *BoltNeo4jMetricsClient) Close(ctx context.Context) error {
	return c.driver.Close(ctx)
}

// Helper functions for type conversion
func toString(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprintf("%v", v)
}

func toInt64(v any) int64 {
	if v == nil {
		return 0
	}
	switch n := v.(type) {
	case int64:
		return n
	case int:
		return int64(n)
	case float64:
		return int64(n)
	default:
		return 0
	}
}
