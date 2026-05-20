-- execute_transfer: full atomic transfer in one round-trip
CREATE OR REPLACE PROCEDURE execute_transfer(
    p_idempotency_key   TEXT,
    p_src_account_id    UUID,
    p_dst_account_id    UUID,
    p_amount            BIGINT,
    p_currency          TEXT,
    p_note              TEXT,
    OUT p_entry_id      UUID,
    OUT p_src_balance   BIGINT,
    OUT p_dst_balance   BIGINT
)
LANGUAGE plpgsql AS $$
DECLARE
    v_src    accounts%ROWTYPE;
    v_dst    accounts%ROWTYPE;
    v_lock_a UUID;
    v_lock_b UUID;
BEGIN
    IF p_amount <= 0 THEN
        RAISE EXCEPTION 'invalid_amount' USING HINT = 'amount must be positive';
    END IF;
    IF p_src_account_id = p_dst_account_id THEN
        RAISE EXCEPTION 'self_transfer' USING HINT = 'source and destination must differ';
    END IF;

    -- lock in id order, deadlock-safe
    IF p_src_account_id < p_dst_account_id THEN
        v_lock_a := p_src_account_id; v_lock_b := p_dst_account_id;
    ELSE
        v_lock_a := p_dst_account_id; v_lock_b := p_src_account_id;
    END IF;

    SELECT * INTO v_src FROM accounts WHERE id = v_lock_a FOR UPDATE;
    SELECT * INTO v_dst FROM accounts WHERE id = v_lock_b FOR UPDATE;
    IF NOT FOUND THEN RAISE EXCEPTION 'account_not_found'; END IF;

    IF v_src.id != p_src_account_id THEN
        DECLARE v_tmp accounts%ROWTYPE;
        BEGIN v_tmp := v_src; v_src := v_dst; v_dst := v_tmp; END;
    END IF;

    IF v_src.status != 'active' THEN
        RAISE EXCEPTION 'account_not_active' USING HINT = 'source: ' || v_src.status::text;
    END IF;
    IF v_dst.status != 'active' THEN
        RAISE EXCEPTION 'account_not_active' USING HINT = 'destination: ' || v_dst.status::text;
    END IF;
    IF v_src.currency != p_currency OR v_dst.currency != p_currency THEN
        RAISE EXCEPTION 'currency_mismatch';
    END IF;
    IF (v_src.balance - p_amount) < v_src.floor THEN
        RAISE EXCEPTION 'insufficient_funds'
            USING HINT = format('balance %s, amount %s, floor %s',
                                v_src.balance, p_amount, v_src.floor);
    END IF;

    p_entry_id := gen_random_uuid();

    INSERT INTO ledger_entries
        (id, idempotency_key, entry_type, src_account_id, dst_account_id,
         amount, currency, status, completed_at)
    VALUES
        (p_entry_id, p_idempotency_key, 'transfer', p_src_account_id,
         p_dst_account_id, p_amount, p_currency, 'completed', now());

    UPDATE accounts SET balance = balance - p_amount WHERE id = p_src_account_id
    RETURNING balance INTO p_src_balance;

    UPDATE accounts SET balance = balance + p_amount WHERE id = p_dst_account_id
    RETURNING balance INTO p_dst_balance;

    INSERT INTO outbox (event_type, aggregate_id, payload)
    VALUES ('transfer_completed', p_entry_id, jsonb_build_object(
        'entry_id', p_entry_id, 'idempotency_key', p_idempotency_key,
        'src_account_id', p_src_account_id, 'dst_account_id', p_dst_account_id,
        'amount', p_amount, 'currency', p_currency,
        'src_balance', p_src_balance, 'dst_balance', p_dst_balance,
        'note', p_note, 'occurred_at', now()
    ));
END;
$$;

-- execute_reversal: reverse a completed transfer atomically
CREATE OR REPLACE PROCEDURE execute_reversal(
    p_idempotency_key       TEXT,
    p_original_entry_id     UUID,
    p_reason                TEXT,
    p_reversed_by           UUID,
    OUT p_reversal_entry_id UUID,
    OUT p_src_balance       BIGINT,
    OUT p_dst_balance       BIGINT
)
LANGUAGE plpgsql AS $$
DECLARE
    v_original  ledger_entries%ROWTYPE;
    v_src       accounts%ROWTYPE;
    v_dst       accounts%ROWTYPE;
    v_lock_a    UUID;
    v_lock_b    UUID;
BEGIN
    SELECT * INTO v_original FROM ledger_entries WHERE id = p_original_entry_id;
    IF NOT FOUND THEN RAISE EXCEPTION 'transfer_not_found'; END IF;
    IF v_original.status != 'completed' THEN
        RAISE EXCEPTION 'transfer_not_reversible'
            USING HINT = 'status: ' || v_original.status::text;
    END IF;
    IF v_original.entry_type != 'transfer' THEN
        RAISE EXCEPTION 'transfer_not_reversible' USING HINT = 'not a transfer entry';
    END IF;

    IF v_original.src_account_id < v_original.dst_account_id THEN
        v_lock_a := v_original.src_account_id; v_lock_b := v_original.dst_account_id;
    ELSE
        v_lock_a := v_original.dst_account_id; v_lock_b := v_original.src_account_id;
    END IF;

    SELECT * INTO v_src FROM accounts WHERE id = v_lock_a FOR UPDATE;
    SELECT * INTO v_dst FROM accounts WHERE id = v_lock_b FOR UPDATE;

    IF v_src.id != v_original.src_account_id THEN
        DECLARE v_tmp accounts%ROWTYPE;
        BEGIN v_tmp := v_src; v_src := v_dst; v_dst := v_tmp; END;
    END IF;

    IF (v_dst.balance - v_original.amount) < v_dst.floor THEN
        RAISE EXCEPTION 'insufficient_funds_for_reversal'
            USING HINT = format('dst balance %s, amount %s, floor %s',
                                v_dst.balance, v_original.amount, v_dst.floor);
    END IF;

    p_reversal_entry_id := gen_random_uuid();

    INSERT INTO ledger_entries
        (id, idempotency_key, entry_type, reverses_entry_id,
         src_account_id, dst_account_id, amount, currency,
         status, reversal_reason, reversed_by, completed_at)
    VALUES
        (p_reversal_entry_id, p_idempotency_key, 'reversal', p_original_entry_id,
         v_original.dst_account_id, v_original.src_account_id,
         v_original.amount, v_original.currency, 'completed',
         p_reason, p_reversed_by, now());

    UPDATE ledger_entries SET status = 'reversed' WHERE id = p_original_entry_id;

    UPDATE accounts SET balance = balance - v_original.amount
        WHERE id = v_original.dst_account_id RETURNING balance INTO p_dst_balance;

    UPDATE accounts SET balance = balance + v_original.amount
        WHERE id = v_original.src_account_id RETURNING balance INTO p_src_balance;

    INSERT INTO outbox (event_type, aggregate_id, payload)
    VALUES ('reversal_completed', p_reversal_entry_id, jsonb_build_object(
        'reversal_entry_id', p_reversal_entry_id,
        'original_entry_id', p_original_entry_id,
        'idempotency_key', p_idempotency_key,
        'src_account_id', v_original.src_account_id,
        'dst_account_id', v_original.dst_account_id,
        'amount', v_original.amount, 'currency', v_original.currency,
        'reason', p_reason, 'reversed_by', p_reversed_by, 'occurred_at', now()
    ));
END;
$$;

-- execute_deposit: atomically deposit funds into an account (for initial funding / top-ups)
-- Unlike transfer, deposit has no source account (represents external funding).
-- This ensures all balance mutations are traceable through ledger entries.
CREATE OR REPLACE PROCEDURE execute_deposit(
    p_idempotency_key       TEXT,
    p_dst_account_id        UUID,
    p_amount                BIGINT,
    p_currency              TEXT,
    p_note                  TEXT,
    OUT p_entry_id          UUID,
    OUT p_dst_balance       BIGINT
)
LANGUAGE plpgsql AS $$
DECLARE
    v_dst    accounts%ROWTYPE;
BEGIN
    IF p_amount <= 0 THEN
        RAISE EXCEPTION 'invalid_amount' USING HINT = 'amount must be positive';
    END IF;

    SELECT * INTO v_dst FROM accounts WHERE id = p_dst_account_id FOR UPDATE;
    IF NOT FOUND THEN RAISE EXCEPTION 'account_not_found'; END IF;

    IF v_dst.status != 'active' THEN
        RAISE EXCEPTION 'account_not_active' USING HINT = 'account status: ' || v_dst.status::text;
    END IF;
    IF v_dst.currency != p_currency THEN
        RAISE EXCEPTION 'currency_mismatch';
    END IF;

    p_entry_id := gen_random_uuid();

    -- Create ledger entry with NULL src_account_id (no source).
    -- This represents external funding / deposit.
    INSERT INTO ledger_entries
        (id, idempotency_key, entry_type, src_account_id, dst_account_id,
         amount, currency, status, completed_at)
    VALUES
        (p_entry_id, p_idempotency_key, 'deposit', NULL, p_dst_account_id,
         p_amount, p_currency, 'completed', now());

    UPDATE accounts SET balance = balance + p_amount WHERE id = p_dst_account_id
    RETURNING balance INTO p_dst_balance;

    -- Write outbox event for deposit
    INSERT INTO outbox (event_type, aggregate_id, payload)
    VALUES ('deposit_completed', p_entry_id, jsonb_build_object(
        'entry_id', p_entry_id, 'idempotency_key', p_idempotency_key,
        'dst_account_id', p_dst_account_id, 'amount', p_amount, 'currency', p_currency,
        'dst_balance', p_dst_balance, 'note', p_note, 'occurred_at', now()
    ));
END;
$$;
