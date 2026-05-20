CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TYPE account_status AS ENUM ('active', 'frozen', 'closed');

CREATE TABLE accounts (
    id          UUID            PRIMARY KEY DEFAULT gen_random_uuid(),
    name        TEXT            NOT NULL,
    currency    CHAR(3)         NOT NULL DEFAULT 'USD',
    balance     BIGINT          NOT NULL DEFAULT 0,
    floor       BIGINT          NOT NULL DEFAULT 0,
    status      account_status  NOT NULL DEFAULT 'active',
    created_at  TIMESTAMPTZ     NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ     NOT NULL DEFAULT now(),

    CONSTRAINT balance_not_below_floor CHECK (balance >= floor),
    CONSTRAINT positive_floor          CHECK (floor >= 0),
    CONSTRAINT valid_currency          CHECK (currency ~ '^[A-Z]{3}$')
);

CREATE INDEX idx_accounts_status ON accounts (status);
