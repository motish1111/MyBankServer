CREATE TYPE entry_status AS ENUM ('pending', 'completed', 'failed', 'reversed');
CREATE TYPE entry_type   AS ENUM ('transfer', 'reversal', 'deposit', 'withdrawal');

CREATE TABLE ledger_entries (
    id                  UUID         PRIMARY KEY DEFAULT gen_random_uuid(),
    idempotency_key     TEXT         NOT NULL UNIQUE REFERENCES idempotency_keys(key),
    entry_type          entry_type   NOT NULL DEFAULT 'transfer',
    reverses_entry_id   UUID         REFERENCES ledger_entries(id),
    src_account_id      UUID         REFERENCES accounts(id),
    dst_account_id      UUID         REFERENCES accounts(id),
    amount              BIGINT       NOT NULL,
    currency            CHAR(3)      NOT NULL,
    status              entry_status NOT NULL DEFAULT 'pending',
    failure_reason      TEXT,
    reversal_reason     TEXT,
    reversed_by         UUID,
    created_at          TIMESTAMPTZ  NOT NULL DEFAULT now(),
    completed_at        TIMESTAMPTZ,

    CONSTRAINT positive_amount        CHECK (amount > 0),
    CONSTRAINT valid_currency         CHECK (currency ~ '^[A-Z]{3}$'),
    CONSTRAINT src_or_dst_present     CHECK (src_account_id IS NOT NULL OR dst_account_id IS NOT NULL),
    CONSTRAINT no_self_transfer       CHECK (src_account_id IS DISTINCT FROM dst_account_id),
    CONSTRAINT failure_reason_when_failed
        CHECK (status != 'failed' OR failure_reason IS NOT NULL),
    CONSTRAINT reversal_has_ref
        CHECK (entry_type != 'reversal' OR reverses_entry_id IS NOT NULL),
    CONSTRAINT non_reversal_no_ref
        CHECK (entry_type = 'reversal' OR reverses_entry_id IS NULL)
);

CREATE UNIQUE INDEX idx_one_reversal_per_entry
    ON ledger_entries (reverses_entry_id)
    WHERE reverses_entry_id IS NOT NULL;

CREATE INDEX idx_ledger_src ON ledger_entries (src_account_id, created_at DESC);
CREATE INDEX idx_ledger_dst ON ledger_entries (dst_account_id, created_at DESC);
CREATE INDEX idx_ledger_status ON ledger_entries (status);
