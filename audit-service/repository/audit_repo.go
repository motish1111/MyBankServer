package repository

import (
	"context"
	"encoding/json"
	"errors"

	"banking-ledger/audit-service/worker"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type AuditRepository interface {
	InsertAuditEntry(ctx context.Context, entry *worker.AuditEntry) error
	GetByID(ctx context.Context, id uuid.UUID) (map[string]any, error)
	List(ctx context.Context, limit int) ([]map[string]any, error)
}

type auditRepo struct {
	pool *pgxpool.Pool
}

func NewAuditRepo(pool *pgxpool.Pool) AuditRepository { return &auditRepo{pool: pool} }

func (r *auditRepo) InsertAuditEntry(ctx context.Context, entry *worker.AuditEntry) error {
	if entry == nil {
		return errors.New("nil entry")
	}
	// metadata as jsonb
	var meta json.RawMessage
	if entry.Metadata != nil {
		b, _ := json.Marshal(entry.Metadata)
		meta = b
	}
	_, err := r.pool.Exec(ctx, `INSERT INTO audit_log (operation, src_account_id, dst_account_id, amount, currency, outcome, failure_reason, ledger_entry_id, idempotency_key, metadata, outbox_event_id) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) ON CONFLICT (outbox_event_id) DO NOTHING`,
		entry.Operation, entry.SrcAccountID, entry.DstAccountID, entry.Amount, entry.Currency, entry.Outcome, entry.FailureReason, entry.LedgerEntryID, entry.IdempotencyKey, meta, entry.OutboxEventID)
	return err
}

func (r *auditRepo) GetByID(ctx context.Context, id uuid.UUID) (map[string]any, error) {
	row := r.pool.QueryRow(ctx, `SELECT id, operation, amount, currency, outcome, failure_reason, ledger_entry_id, idempotency_key, metadata, created_at FROM audit_log WHERE id=$1`, id)
	var (
		cid            uuid.UUID
		operation      string
		amount         *int64
		currency       *string
		outcome        string
		failureReason  *string
		ledgerEntryID  *uuid.UUID
		idempotencyKey *string
		metadata       []byte
		createdAt      any
	)
	if err := row.Scan(&cid, &operation, &amount, &currency, &outcome, &failureReason, &ledgerEntryID, &idempotencyKey, &metadata, &createdAt); err != nil {
		return nil, err
	}
	var meta any
	if len(metadata) > 0 {
		_ = json.Unmarshal(metadata, &meta)
	}
	res := map[string]any{
		"id":             cid,
		"operation":      operation,
		"amount":         amount,
		"currency":       currency,
		"outcome":        outcome,
		"failure_reason": failureReason,
		"ledger_entry_id": ledgerEntryID,
		"idempotency_key": idempotencyKey,
		"metadata":       meta,
		"created_at":     createdAt,
	}
	return res, nil
}

func (r *auditRepo) List(ctx context.Context, limit int) ([]map[string]any, error) {
	rows, err := r.pool.Query(ctx, `SELECT id, operation, amount, currency, outcome, created_at FROM audit_log ORDER BY created_at DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var id uuid.UUID
		var operation string
		var amount *int64
		var currency *string
		var outcome string
		var createdAt any
		if err := rows.Scan(&id, &operation, &amount, &currency, &outcome, &createdAt); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{"id": id, "operation": operation, "amount": amount, "currency": currency, "outcome": outcome, "created_at": createdAt})
	}
	return out, nil
}
