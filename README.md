# Banking Ledger System

This repository contains three Go microservices implementing a banking ledger:

- `account-service` (8081)
- `ledger-service` (8082)
- `audit-service` (8083)

Run migrations via Docker Compose (Flyway containers included), then build and run services via Docker Compose.

See `.env.example` for environment variables.

Concurrency test script: `scripts/concurrency_test.sh`
