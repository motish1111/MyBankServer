CREATE TYPE outbox_event_type AS ENUM (
    'transfer_completed',
    'transfer_failed',
    'reversal_completed',
    'account_created',
    'account_frozen',
    'deposit_completed'
);

CREATE TABLE outbox (
    id              UUID                PRIMARY KEY DEFAULT gen_random_uuid(),
    event_type      outbox_event_type   NOT NULL,
    aggregate_id    UUID                NOT NULL,
    payload         JSONB               NOT NULL,
    created_at      TIMESTAMPTZ         NOT NULL DEFAULT now(),
    processed_at    TIMESTAMPTZ,
    attempts        INT                 NOT NULL DEFAULT 0,
    last_error      TEXT
);

CREATE INDEX idx_outbox_unprocessed
    ON outbox (created_at ASC)
    WHERE processed_at IS NULL;
