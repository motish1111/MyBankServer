CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TYPE audit_outcome   AS ENUM ('success', 'failure');
CREATE TYPE audit_operation AS ENUM (
    'transfer', 'reversal', 'deposit', 'withdrawal',
    'account_create', 'account_freeze'
);

CREATE TABLE audit_log (
    id               UUID            PRIMARY KEY DEFAULT gen_random_uuid(),
    operation        audit_operation NOT NULL,
    src_account_id   UUID,
    dst_account_id   UUID,
    amount           BIGINT,
    currency         CHAR(3),
    outcome          audit_outcome   NOT NULL,
    failure_reason   TEXT,
    ledger_entry_id  UUID,
    idempotency_key  TEXT,
    metadata         JSONB,
    outbox_event_id  UUID            UNIQUE,
    created_at       TIMESTAMPTZ     NOT NULL DEFAULT now(),

    CONSTRAINT failure_has_reason
        CHECK (outcome != 'failure' OR failure_reason IS NOT NULL)
);

CREATE INDEX idx_audit_created_at   ON audit_log (created_at DESC);
CREATE INDEX idx_audit_src_account  ON audit_log (src_account_id, created_at DESC);
CREATE INDEX idx_audit_dst_account  ON audit_log (dst_account_id, created_at DESC);
CREATE INDEX idx_audit_ledger_entry ON audit_log (ledger_entry_id);
