# Neo4j Prometheus Exporter

A Prometheus exporter for Neo4j databases written in Go. Monitors database status, active transactions, and slow queries across one or multiple Neo4j instances.

## Features

- Monitor multiple Neo4j instances simultaneously
- Track database availability and status
- Detect and report slow queries
- Count active transactions per database
- Lightweight Docker image based on Alpine Linux

## Installation

### Using Docker

```bash
docker build -t neo4j-exporter .
docker run -d \
  -p 9102:9102 \
  -e NEO4J_URI="bolt://neo4j-host:7687" \
  -e NEO4J_USERNAME="neo4j" \
  -e NEO4J_PASSWORD="password" \
  neo4j-exporter
```

### Building from Source

```bash
go build -o neo4j-exporter .
./neo4j-exporter
```

## Configuration

All configuration is done via environment variables.

### Single Instance Configuration

| Variable | Description | Default |
|----------|-------------|---------|
| `NEO4J_URI` | Neo4j Bolt URI (e.g., `bolt://localhost:7687`) | - |
| `NEO4J_SERVICE` | Alternative: hostname (auto-prefixes `bolt://` and appends `:7687`) | - |
| `NEO4J_USERNAME` | Neo4j username | - |
| `NEO4J_USER` | Alternative: Neo4j username | - |
| `NEO4J_PASSWORD` | Neo4j password | - |
| `NEO4J_INSTANCE_NAME` | Instance name for metric labels | `default` |

### Multiple Instances Configuration

| Variable | Description | Default |
|----------|-------------|---------|
| `NEO4J_EXPORTER_INSTANCES` | JSON array of instance configurations | - |

Example for multiple instances:

```bash
export NEO4J_EXPORTER_INSTANCES='[
  {"name": "prod-primary", "uri": "bolt://neo4j-prod-1:7687", "username": "neo4j", "password": "pass1"},
  {"name": "prod-secondary", "uri": "bolt://neo4j-prod-2:7687", "username": "neo4j", "password": "pass2"}
]'
```

### Exporter Settings

| Variable | Description | Default |
|----------|-------------|---------|
| `NEO4J_EXPORTER_PORT` | Listen address for HTTP server | `:9102` |
| `NEO4J_EXPORTER_SLOW_QUERY_THRESHOLD_MS` | Threshold in milliseconds for slow query detection | `10000` |
| `NEO4J_EXPORTER_COLLECTION_TIMEOUT` | Timeout for metric collection (Go duration format) | `30s` |

## Prometheus Configuration

Add the following to your `prometheus.yml`:

```yaml
scrape_configs:
  - job_name: 'neo4j'
    static_configs:
      - targets: ['neo4j-exporter:9102']
    scrape_interval: 15s
    scrape_timeout: 10s
```

For multiple exporters or service discovery:

```yaml
scrape_configs:
  - job_name: 'neo4j'
    static_configs:
      - targets:
          - 'neo4j-exporter-prod:9102'
          - 'neo4j-exporter-staging:9102'
```

## Metrics Reference

### Instance Health

| Metric | Type | Labels | Description |
|--------|------|--------|-------------|
| `neo4j_up` | Gauge | `instance` | Whether the Neo4j instance is reachable. `1` = up, `0` = down |

### Database Status

| Metric | Type | Labels | Description |
|--------|------|--------|-------------|
| `neo4j_database_status` | Gauge | `instance`, `database`, `address`, `status` | Database status. `1` = online, `0` = other status |

### Transactions

| Metric | Type | Labels | Description |
|--------|------|--------|-------------|
| `neo4j_transaction_count` | Gauge | `instance`, `database` | Number of active transactions per database |

### Slow Queries

| Metric | Type | Labels | Description |
|--------|------|--------|-------------|
| `neo4j_slow_query_count` | Gauge | `instance`, `database` | Number of queries exceeding the slow query threshold |
| `neo4j_slow_query_elapsed_milliseconds` | Gauge | `instance`, `database`, `transaction_id`, `query_id` | Elapsed time of each slow query in milliseconds |

### Scrape Metrics

| Metric | Type | Labels | Description |
|--------|------|--------|-------------|
| `neo4j_scrape_duration_seconds` | Gauge | `instance` | Time taken to collect metrics from the instance |
| `neo4j_scrape_error` | Gauge | `instance` | Whether an error occurred during collection. `1` = error, `0` = success |

## HTTP Endpoints

| Endpoint | Description |
|----------|-------------|
| `/` | HTML index page with links |
| `/metrics` | Prometheus metrics endpoint |
| `/health` | Health check endpoint (returns `OK`) |

## Example Queries

### Alert on instance down

```promql
neo4j_up == 0
```

### Alert on database offline

```promql
neo4j_database_status == 0
```

### Count slow queries across all instances

```promql
sum(neo4j_slow_query_count)
```

### Average scrape duration

```promql
avg(neo4j_scrape_duration_seconds)
```

### High transaction count alert

```promql
neo4j_transaction_count > 100
```

## Example Alerting Rules

```yaml
groups:
  - name: neo4j
    rules:
      - alert: Neo4jInstanceDown
        expr: neo4j_up == 0
        for: 1m
        labels:
          severity: critical
        annotations:
          summary: "Neo4j instance {{ $labels.instance }} is down"

      - alert: Neo4jDatabaseOffline
        expr: neo4j_database_status == 0
        for: 1m
        labels:
          severity: critical
        annotations:
          summary: "Neo4j database {{ $labels.database }} is offline"

      - alert: Neo4jSlowQueries
        expr: neo4j_slow_query_count > 5
        for: 5m
        labels:
          severity: warning
        annotations:
          summary: "Neo4j instance {{ $labels.instance }} has {{ $value }} slow queries"

      - alert: Neo4jHighTransactionCount
        expr: neo4j_transaction_count > 100
        for: 5m
        labels:
          severity: warning
        annotations:
          summary: "Neo4j database {{ $labels.database }} has {{ $value }} active transactions"
```

## Requirements

- Neo4j 4.x or 5.x with Bolt protocol enabled
- User must have permissions to run:
  - `SHOW DATABASES`
  - `SHOW TRANSACTIONS`

## License

MIT
