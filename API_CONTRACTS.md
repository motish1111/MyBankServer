# API Contracts

This document describes the public HTTP API contract for the `account-service`, `ledger-service`, and `audit-service` in the banking ledger system.

## Common rules

- All service APIs use JSON request and response bodies.
- Error responses are JSON objects containing at least `error` and optionally `message`.
- UUID values are expected in standard string format.
- Pagination query parameters are supported on list endpoints.

---

## Account Service

Base path: `/v1`

### POST /v1/accounts

Create a new account.

Request body:
```json
{
  "name": "string",
  "currency": "string",       // 3-letter ISO currency code
  "floor": 0,                   // optional minimum balance floor
  "initial_balance": 0          // optional initial funding; if > 0, a deposit ledger entry is created
}
```

Response (201 Created):
```json
{
  "id": "uuid",
  "name": "string",
  "currency": "string",
  "balance": 0,
  "balance_display": "string",
  "floor": 0,
  "status": "active|frozen|closed",
  "created_at": "timestamp",
  "updated_at": "timestamp"
}
```

Possible errors:
- `422 Unprocessable Entity` for request validation failure
- `500 Internal Server Error` for unexpected server errors

### GET /v1/accounts

List accounts with optional paging.

Query parameters:
- `page` (integer, default `1`)
- `limit` (integer, default `50`)

Response (200 OK):
```json
{
  "data": [
    {
      "id": "uuid",
      "name": "string",
      "currency": "string",
      "balance": 0,
      "balance_display": "string",
      "floor": 0,
      "status": "active|frozen|closed",
      "created_at": "timestamp",
      "updated_at": "timestamp"
    }
  ],
  "pagination": {
    "page": 1,
    "limit": 50,
    "total": 0
  }
}
```

Possible errors:
- `500 Internal Server Error`

### GET /v1/accounts/:id

Get account details by account ID.

Path parameters:
- `id` (UUID)

Response (200 OK):
```json
{
  "id": "uuid",
  "name": "string",
  "currency": "string",
  "balance": 0,
  "balance_display": "string",
  "floor": 0,
  "status": "active|frozen|closed",
  "created_at": "timestamp",
  "updated_at": "timestamp"
}
```

Possible errors:
- `400 Bad Request` when `id` is invalid
- `404 Not Found` when account does not exist
- `500 Internal Server Error`

### PATCH /v1/accounts/:id/status

Update account status.

Path parameters:
- `id` (UUID)

Request body:
```json
{
  "status": "active|frozen|closed"
}
```

Response (200 OK):
```json
{
  "id": "uuid",
  "name": "string",
  "currency": "string",
  "balance": 0,
  "balance_display": "string",
  "floor": 0,
  "status": "active|frozen|closed",
  "created_at": "timestamp",
  "updated_at": "timestamp"
}
```

Possible errors:
- `400 Bad Request` when `id` is invalid
- `422 Unprocessable Entity` for invalid request body
- `404 Not Found` when account does not exist
- `500 Internal Server Error`

### Health endpoints

- `GET /health/live` -> returns `200 OK` and `{ "status": "ok" }`
- `GET /health/ready` -> returns `200 OK` and `{ "status": "ok", "db": "ok" }`

---

## Ledger Service

Base path: `/v1`

### POST /v1/transfers

Create a new transfer.

Headers:
- `Idempotency-Key: string` (required)

Request body:
```json
{
  "src_account_id": "uuid",
  "dst_account_id": "uuid",
  "amount": 100,
  "currency": "string",     // 3-letter ISO code
  "note": "string"
}
```

Response (201 Created):
```json
{
  "transfer_id": "uuid",
  "src_account_id": "uuid",
  "dst_account_id": "uuid",
  "amount": 100,
  "currency": "string",
  "status": "string",
  "src_balance_after": 0,
  "dst_balance_after": 0,
  "created_at": "timestamp",
  "idempotency_key": "string"
}
```

Possible errors:
- `400 Bad Request` when header is missing or invalid UUIDs are supplied
- `422 Unprocessable Entity` for validation failures, insufficient funds, self-transfer, or currency mismatch
- `409 Conflict` for idempotency conflict
- `404 Not Found` when referenced account does not exist
- `500 Internal Server Error`

### POST /v1/transfers/:id/reversal

Reverse an existing transfer.

Path parameters:
- `id` (UUID) original transfer ID

Headers:
- `Idempotency-Key: string` (required)

Request body:
```json
{
  "reason": "string"
}
```

Response (200 OK):
```json
{
  "reversal_id": "uuid",
  "original_transfer": "uuid",
  "amount": 100,
  "currency": "string",
  "src_balance_after": 0,
  "dst_balance_after": 0,
  "reversed_at": "timestamp"
}
```

Possible errors:
- `400 Bad Request` when transfer ID is invalid or header missing
- `422 Unprocessable Entity` for insufficient funds
- `404 Not Found` when transfer does not exist
- `409 Conflict` when the transfer is already reversed or idempotency conflict occurs
- `500 Internal Server Error`

### GET /v1/transfers/:id

Get transfer details by transfer ID.

Path parameters:
- `id` (UUID)

Response (200 OK):
```json
{
  "transfer_id": "uuid",
  "src_account_id": "uuid",
  "dst_account_id": "uuid",
  "amount": 100,
  "currency": "string",
  "status": "string",
  "src_balance_after": 0,
  "dst_balance_after": 0,
  "created_at": "timestamp",
  "idempotency_key": "string"
}
```

Possible errors:
- `400 Bad Request` for invalid transfer ID
- `404 Not Found` when transfer does not exist
- `500 Internal Server Error`

### GET /v1/transfers

List transfers with paging.

Query parameters:
- `page` (integer, default `1`)
- `limit` (integer, default `50`)

Response (200 OK):
```json
{
  "data": [
    {
      "transfer_id": "uuid",
      "src_account_id": "uuid",
      "dst_account_id": "uuid",
      "amount": 100,
      "currency": "string",
      "status": "string",
      "src_balance_after": 0,
      "dst_balance_after": 0,
      "created_at": "timestamp",
      "idempotency_key": "string"
    }
  ],
  "pagination": {
    "page": 1,
    "limit": 50,
    "total": 0
  }
}
```

Possible errors:
- `500 Internal Server Error`

### Health endpoints

- `GET /health/live` -> returns `200 OK` and `{ "status": "ok" }`
- `GET /health/ready` -> returns `200 OK` and `{ "status": "ok", "db": "ok" }`

---

## Audit Service

Base path: `/v1`

### GET /v1/audit

List audit entries.

Query parameters:
- `limit` (integer, default `50`)

Response (200 OK):
```json
{
  "data": [
    {
      "operation": "string",
      "src_account_id": "uuid|null",
      "dst_account_id": "uuid|null",
      "amount": 100,
      "currency": "string|null",
      "outcome": "success|failure",
      "failure_reason": "string|null",
      "ledger_entry_id": "uuid|null",
      "idempotency_key": "string|null",
      "metadata": {},
      "outbox_event_id": "uuid"
    }
  ]
}
```

Possible errors:
- `500 Internal Server Error`

### GET /v1/audit/:id

Get an audit entry by ID.

Path parameters:
- `id` (UUID)

Response (200 OK):
```json
{
  "operation": "string",
  "src_account_id": "uuid|null",
  "dst_account_id": "uuid|null",
  "amount": 100,
  "currency": "string|null",
  "outcome": "success|failure",
  "failure_reason": "string|null",
  "ledger_entry_id": "uuid|null",
  "idempotency_key": "string|null",
  "metadata": {},
  "outbox_event_id": "uuid"
}
```

Possible errors:
- `400 Bad Request` when `id` is invalid
- `404 Not Found` when audit entry does not exist
- `500 Internal Server Error`

### Health endpoints

- `GET /health/live` -> returns `200 OK` and `{ "status": "ok" }`
- `GET /health/ready` -> returns `200 OK` and `{ "status": "ok", "db": "ok" }`
