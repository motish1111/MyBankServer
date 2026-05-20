CREATE TYPE idempotency_status AS ENUM ('in_flight', 'done');

CREATE TABLE idempotency_keys (
    key           TEXT                PRIMARY KEY,
    request_hash  TEXT                NOT NULL,
    status        idempotency_status  NOT NULL DEFAULT 'in_flight',
    response_body JSONB,
    created_at    TIMESTAMPTZ         NOT NULL DEFAULT now(),
    resolved_at   TIMESTAMPTZ,

    CONSTRAINT response_present_when_done
        CHECK (status != 'done' OR response_body IS NOT NULL)
);

CREATE INDEX idx_idempotency_inflight
    ON idempotency_keys (status, created_at)
    WHERE status = 'in_flight';
