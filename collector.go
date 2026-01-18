package main

import (
	"context"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/rs/zerolog"
)

const (
	namespace = "neo4j"
)

// Neo4jCollector implements prometheus.Collector for Neo4j metrics
type Neo4jCollector struct {
	clients              map[string]Neo4jMetricsClient
	logger               zerolog.Logger
	slowQueryThresholdMs int64
	collectionTimeout    time.Duration

	// Metric descriptors
	upDesc               *prometheus.Desc
	databaseStatusDesc   *prometheus.Desc
	slowQueryCountDesc   *prometheus.Desc
	slowQueryElapsedDesc *prometheus.Desc
	transactionCountDesc *prometheus.Desc
	scrapeDurationDesc   *prometheus.Desc
	scrapeErrorDesc      *prometheus.Desc
}

// NewNeo4jCollector creates a new Neo4jCollector
func NewNeo4jCollector(
	clients map[string]Neo4jMetricsClient,
	logger zerolog.Logger,
	slowQueryThresholdMs int64,
	collectionTimeout time.Duration,
) *Neo4jCollector {
	return &Neo4jCollector{
		clients:              clients,
		logger:               logger,
		slowQueryThresholdMs: slowQueryThresholdMs,
		collectionTimeout:    collectionTimeout,

		upDesc: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "", "up"),
			"Whether the Neo4j instance is reachable (1 = up, 0 = down)",
			[]string{"instance"},
			nil,
		),
		databaseStatusDesc: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "database", "status"),
			"Database status (1 = online, 0 = other)",
			[]string{"instance", "database", "address", "status"},
			nil,
		),
		slowQueryCountDesc: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "slow_query", "count"),
			"Number of slow queries exceeding threshold",
			[]string{"instance", "database"},
			nil,
		),
		slowQueryElapsedDesc: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "slow_query", "elapsed_milliseconds"),
			"Elapsed time of slow queries in milliseconds",
			[]string{"instance", "database", "transaction_id", "query_id"},
			nil,
		),
		transactionCountDesc: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "transaction", "count"),
			"Number of active transactions per database",
			[]string{"instance", "database"},
			nil,
		),
		scrapeDurationDesc: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "scrape", "duration_seconds"),
			"Time taken to scrape metrics from instance",
			[]string{"instance"},
			nil,
		),
		scrapeErrorDesc: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "scrape", "error"),
			"Whether an error occurred during scrape (1 = error, 0 = success)",
			[]string{"instance"},
			nil,
		),
	}
}

// Describe implements prometheus.Collector
func (c *Neo4jCollector) Describe(ch chan<- *prometheus.Desc) {
	ch <- c.upDesc
	ch <- c.databaseStatusDesc
	ch <- c.slowQueryCountDesc
	ch <- c.slowQueryElapsedDesc
	ch <- c.transactionCountDesc
	ch <- c.scrapeDurationDesc
	ch <- c.scrapeErrorDesc
}

// Collect implements prometheus.Collector
func (c *Neo4jCollector) Collect(ch chan<- prometheus.Metric) {
	var wg sync.WaitGroup

	for instanceName, client := range c.clients {
		wg.Add(1)
		go func(name string, cli Neo4jMetricsClient) {
			defer wg.Done()
			c.collectInstance(ch, name, cli)
		}(instanceName, client)
	}

	wg.Wait()
}

// collectInstance collects metrics from a single Neo4j instance
func (c *Neo4jCollector) collectInstance(ch chan<- prometheus.Metric, instanceName string, client Neo4jMetricsClient) {
	startTime := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), c.collectionTimeout)
	defer cancel()

	var scrapeError float64

	// Check connectivity
	if err := client.Ping(ctx); err != nil {
		c.logger.Warn().
			Str("instance", instanceName).
			Err(err).
			Msg("Failed to ping Neo4j instance")

		ch <- prometheus.MustNewConstMetric(c.upDesc, prometheus.GaugeValue, 0, instanceName)
		ch <- prometheus.MustNewConstMetric(c.scrapeErrorDesc, prometheus.GaugeValue, 1, instanceName)
		ch <- prometheus.MustNewConstMetric(c.scrapeDurationDesc, prometheus.GaugeValue, time.Since(startTime).Seconds(), instanceName)
		return
	}

	ch <- prometheus.MustNewConstMetric(c.upDesc, prometheus.GaugeValue, 1, instanceName)

	// Collect database statuses
	if err := c.collectDatabaseStatuses(ctx, ch, instanceName, client); err != nil {
		c.logger.Warn().
			Str("instance", instanceName).
			Err(err).
			Msg("Failed to collect database statuses")
		scrapeError = 1
	}

	// Collect slow transactions
	if err := c.collectSlowTransactions(ctx, ch, instanceName, client); err != nil {
		c.logger.Warn().
			Str("instance", instanceName).
			Err(err).
			Msg("Failed to collect slow transactions")
		scrapeError = 1
	}

	// Collect transaction counts
	if err := c.collectTransactionCounts(ctx, ch, instanceName, client); err != nil {
		c.logger.Warn().
			Str("instance", instanceName).
			Err(err).
			Msg("Failed to collect transaction counts")
		scrapeError = 1
	}

	ch <- prometheus.MustNewConstMetric(c.scrapeErrorDesc, prometheus.GaugeValue, scrapeError, instanceName)
	ch <- prometheus.MustNewConstMetric(c.scrapeDurationDesc, prometheus.GaugeValue, time.Since(startTime).Seconds(), instanceName)
}

// collectDatabaseStatuses collects database status metrics
func (c *Neo4jCollector) collectDatabaseStatuses(
	ctx context.Context,
	ch chan<- prometheus.Metric,
	instanceName string,
	client Neo4jMetricsClient,
) error {
	statuses, err := client.GetDatabaseStatuses(ctx)
	if err != nil {
		return err
	}

	for _, status := range statuses {
		var value float64
		if status.IsOnline() {
			value = 1
		}
		ch <- prometheus.MustNewConstMetric(
			c.databaseStatusDesc,
			prometheus.GaugeValue,
			value,
			instanceName,
			status.Name,
			status.Address,
			status.CurrentStatus,
		)
	}

	return nil
}

// collectSlowTransactions collects slow transaction metrics
func (c *Neo4jCollector) collectSlowTransactions(
	ctx context.Context,
	ch chan<- prometheus.Metric,
	instanceName string,
	client Neo4jMetricsClient,
) error {
	transactions, err := client.GetSlowTransactions(ctx, c.slowQueryThresholdMs)
	if err != nil {
		return err
	}

	// Count slow queries per database
	countsByDB := make(map[string]int)
	for _, tx := range transactions {
		countsByDB[tx.Database]++

		// Report individual slow query elapsed time
		ch <- prometheus.MustNewConstMetric(
			c.slowQueryElapsedDesc,
			prometheus.GaugeValue,
			float64(tx.ElapsedTimeMs),
			instanceName,
			tx.Database,
			tx.TransactionID,
			tx.CurrentQueryID,
		)
	}

	// Report slow query counts per database
	for db, count := range countsByDB {
		ch <- prometheus.MustNewConstMetric(
			c.slowQueryCountDesc,
			prometheus.GaugeValue,
			float64(count),
			instanceName,
			db,
		)
	}

	return nil
}

// collectTransactionCounts collects active transaction count metrics
func (c *Neo4jCollector) collectTransactionCounts(
	ctx context.Context,
	ch chan<- prometheus.Metric,
	instanceName string,
	client Neo4jMetricsClient,
) error {
	counts, err := client.GetTransactionCounts(ctx)
	if err != nil {
		return err
	}

	for _, count := range counts {
		ch <- prometheus.MustNewConstMetric(
			c.transactionCountDesc,
			prometheus.GaugeValue,
			float64(count.Count),
			instanceName,
			count.Database,
		)
	}

	return nil
}
