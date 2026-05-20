# Banking Ledger System

A Go microservice banking ledger platform with a transactional ledger, outbox-based audit ingestion, and a reverse proxy layer.

## Overview

This repository implements a minimal but realistic banking ledger architecture with the following services:

- `account-service` — manages accounts, account creation, account status, and initial funding semantics.
- `ledger-service` — executes ledger operations: deposits, transfers, and reversals using Postgres stored procedures.
- `audit-service` — consumes ledger outbox events and writes audit records to a separate audit database.
- `nginx-router` — reverse proxy for API routing, CORS support, and simple service discovery.

The system uses two Postgres databases:

- `ledger_db` for account and ledger state.
- `audit_db` for audit history.

## Current architecture

### What works today

- `account-service` creates accounts with `balance = 0` and supports an optional `initial_balance`. When `initial_balance > 0`, the service creates a ledger deposit entry instead of mutating balance directly.
- `ledger-service` executes financial operations using Postgres stored procedures:
  - `execute_deposit`
  - `execute_transfer`
  - `execute_reversal`
- Stored procedures write ledger rows, update account balances atomically, and emit outbox events for downstream consumers.
- `audit-service` polls the ledger outbox and persists audit entries into a separate audit database using a durable ingest stream.
- The system uses idempotency keys for transfer/reversal operations to avoid duplicate executions.
- `nginx-router` exposes frontend-friendly HTTP routes and forwards API requests to the correct backend service.

### Service responsibilities

- `account-service`
  - create accounts and perform initial deposit funding via ledger deposit.
  - list accounts, fetch account details, update account status.
  - expose health endpoints.

- `ledger-service`
  - handle transfer creation with idempotency.
  - handle transfer reversal requests.
  - execute deposit operations for account funding.
  - query transfer history and transfer details.
  - expose health endpoints.

- `audit-service`
  - read ledger outbox messages from `ledger_db`.
  - convert outbox payloads into audit records.
  - store audit history in `audit_db`.
  - expose audit listing and health endpoints.

### Networking and proxy

The compose setup provides the following HTTP ingress:

- `http://localhost:8080/api/v1/accounts` -> `account-service`
- `http://localhost:8080/api/v1/transfers` -> `ledger-service`
- `http://localhost:8080/api/v1/audit` -> `audit-service`

Direct service ports are also available in compose:

- `account-service` on `8081`
- `ledger-service` on `8082`
- `audit-service` on `8083`

CORS is configured in `nginx.conf` to allow browser-based API access for the supported API paths.

## Current functionality

### Account service

- Create accounts with a name, currency, optional floor, and optional `initial_balance`.
- When `initial_balance > 0`, the service creates a ledger deposit instead of directly setting the account balance.
- Account details include computed balance, currency, floor, status, and timestamps.
- Account status can be changed between active, frozen, and closed.
- Supports account listing and fetching by ID.
- Health endpoints:
  - `GET /health/live`
  - `GET /health/ready`

### Ledger service

- Create a transfer transaction with `POST /v1/transfers`.
- Reverse a transfer with `POST /v1/transfers/:id/reversal`.
- Execute deposits as ledger entries.
- Enforces idempotency by requiring `Idempotency-Key` headers for write operations.
- Uses Postgres stored procedures for transactional consistency and FMOD-safe balance updates.
- Supports transfer listing and transfer detail retrieval.
- Health endpoints:
  - `GET /health/live`
  - `GET /health/ready`

### Audit service

- Polls the ledger outbox and persists audit events to a separate database.
- Supports listing audit records and fetching by ID.
- Stores audit metadata including event type, ledger entry references, and idempotency keys.
- Health endpoints:
  - `GET /health/live`
  - `GET /health/ready`

## Repository layout

- `account-service/` — main application code for account lifecycle logic.
- `ledger-service/` — main application code for ledger operations and idempotency handling.
- `audit-service/` — outbox consumer and audit persistence logic.
- `migrations/ledger_db/` — Flyway migrations for the ledger database.
- `migrations/audit_db/` — Flyway migrations for the audit database.
- `docker-compose.yml` — local container orchestration for all services and databases.
- `nginx.conf` — reverse proxy routing configuration.
- `.env.example` — example environment variables for local development.
- `API_CONTRACTS.md` — API contract definitions for the public endpoints.
- `scripts/concurrency_test.sh` — placeholder for concurrency testing.

## Local setup

### Prerequisites

- Docker 20+ and Docker Compose.
- Go 1.XX installed for local builds and development.
- A shell that can run `docker compose`.

### Start locally

From the repository root:

```bash
docker compose up --build
```

This will launch:

- `postgres-ledger`
- `postgres-audit`
- `flyway-ledger`
- `flyway-audit`
- `account-service` replicas
- `ledger-service` replicas
- `audit-service`
- `nginx-router`

### Example requests

Create an account with initial funding:

```bash
curl -X POST http://localhost:8080/api/v1/accounts \
  -H 'Content-Type: application/json' \
  -d '{"name":"Alice","currency":"USD","initial_balance":1000}'
```

Create a transfer with idempotency:

```bash
curl -X POST http://localhost:8080/api/v1/transfers \
  -H 'Content-Type: application/json' \
  -H 'Idempotency-Key: transfer-123' \
  -d '{"src_account_id":"<uuid>","dst_account_id":"<uuid>","amount":100,"currency":"USD","note":"payment"}'
```

Read audit entries:

```bash
curl http://localhost:8080/api/v1/audit?limit=50
```

## Environment configuration

The repo includes `.env.example`. Important values include:

- `LEDGER_DB_DSN` — ledger Postgres connection string.
- `AUDIT_DB_DSN` — audit Postgres connection string.
- `ACCOUNT_SERVICE_PORT`, `LEDGER_SERVICE_PORT`, `AUDIT_SERVICE_PORT`
- `IDEMPOTENCY_KEY_TTL_SECONDS` — idempotency persistence TTL.
- `INFLIGHT_EXPIRY_SECONDS` — in-flight idempotency reset window.
- `OUTBOX_POLL_INTERVAL_SECONDS` — audit worker polling cadence.

## How it works

### Account creation and initial funding

A new account is created with base balance `0`. If the client supplies `initial_balance > 0`, the account-service creates a ledger deposit entry through `ledger-service` and the ledger stored procedure updates the account balance atomically.

### Ledger operations

Financial mutation flows are executed through Postgres stored procedures:

- Deposit: `execute_deposit`
- Transfer: `execute_transfer`
- Reversal: `execute_reversal`

These procedures update `accounts`, insert into `ledger_entries`, and write an event to the `outbox` table.

### Outbox and audit ingestion

The audit-service polls the ledger outbox, deserializes events, and writes them to the audit database. This separates transactional ledger state from audit history and supports eventual consistency between systems.

### Idempotency

Transfer and reversal operations require `Idempotency-Key`. The ledger layer uses unique keys to prevent duplicate execution and to detect conflicting requests.

## Production readiness roadmap

This repository is a strong prototype, but it is not production-ready yet. The following improvements are the next essential steps.

### 1. Production-grade infrastructure

- Adopt a real API gateway / ingress controller instead of raw NGINX.
- Deploy in Kubernetes with proper manifests, services, deployments, and ingress.
- Use TLS on all ingress and internal service traffic.
- Use secrets management for DB credentials, API keys, and TLS certificates.
- Remove hard-coded local hostnames and replace with environment-driven service discovery.

### 2. Event-driven durability and decoupling

- Replace polling outbox ingestion with Kafka or a durable log-based pipeline.
- Implement an outbox publisher that writes events to Kafka after transaction commit.
- Use Kafka consumers for audit ingestion, analytics, fraud detection, and downstream services.
- Add a dead-letter queue and retry policy for failed event processing.
- Consider using Confluent CDC or Debezium if change-data-capture is needed.

### 3. Observability and monitoring

- Instrument Prometheus metrics in every service:
  - request counts, latencies, HTTP status codes.
  - DB call durations and outbox processing metrics.
  - idempotency hits/misses and audit lag.
- Add OpenTelemetry tracing across services and DB calls.
- Collect structured logs and centralized logging (ELK, Loki, Datadog).
- Add dashboards and alerts for:
  - service availability
  - unhealthy ready checks
  - outbox backlog and audit lag
  - failed idempotent operations

### 4. Security and access control

- Add authentication and authorization.
- Implement user login, user accounts, roles and permissions.
- Enforce authorization rules per account owner and operation.
- Harden APIs with rate limiting, request validation, and input sanitization.
- Secure all endpoints with HTTPS and strong headers.
- Add audit trails for admin actions and sensitive operations.

### 5. Performance and scaling

- Add caching for read-heavy endpoints with Redis or local caches.
- Cache account metadata and balance snapshots carefully, with safe invalidation.
- Add DB indexes for `ledger_entries`, `idempotency_keys`, `outbox`, and audit tables.
- Add read replicas for reporting or audit queries.
- Use connection pooling and set DB limits properly.
- Introduce bulk handling and batching for outbox processing.
- Apply partitioning or sharding if ledger volume grows.

### 6. Reliability and resilience

- Add retries, timeouts, and circuit breakers for external calls.
- Ensure the audit worker can resume safely after failures.
- Add backpressure handling for bursts of transfer traffic.
- Add database backups, PITR, and failover for Postgres.
- Add a rolling upgrade strategy for Kubernetes deployments.

### 7. Testing and release quality

- Add unit tests for every service boundary and repository layer.
- Add integration tests for database stored procedures, idempotency, and outbox flows.
- Add contract tests that verify `API_CONTRACTS.md` against implementations.
- Add load and chaos tests for high concurrency and failure scenarios.
- Add CI/CD pipelines for build, lint, test, security scanning, and deployment.

### 8. Operational maturity

- Add health, readiness, and liveliness endpoints to all containers.
- Add metrics for queue lengths, consumer lag, and ingestion throughput.
- Add alerting for database errors, audit ingestion failures, and rate-limit breaches.
- Add a runbook for outages and recovery steps.

### 9. Domain and product improvements

- Add richer account ownership, multi-user support, and customer-facing login.
- Add role-based access controls for operations.
- Add support for multiple currencies, FX conversions, and settlement flows.
- Add fraud detection and anomaly monitoring.
- Add audit-grade event provenance across the full ledger lifecycle.

## Notes

- The canonical API contract lives in `API_CONTRACTS.md`.
- Migration scripts live under `migrations/ledger_db` and `migrations/audit_db`.
- This repository is currently designed for development and functional proof-of-concept use.
- For production, the next key lift is decoupling outbox writes into Kafka and migrating to Kubernetes with robust observability.
