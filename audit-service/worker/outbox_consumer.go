package worker

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"banking-ledger/audit-service/config"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"
)

type OutboxRow struct {
	ID          uuid.UUID
	EventType   string
	AggregateID uuid.UUID
	Payload     json.RawMessage
	CreatedAt   time.Time
}

type AuditEntry struct {
	Operation      string
	SrcAccountID   *uuid.UUID
	DstAccountID   *uuid.UUID
	Amount         *int64
	Currency       *string
	Outcome        string
	FailureReason  *string
	LedgerEntryID  *uuid.UUID
	IdempotencyKey *string
	Metadata       map[string]interface{}
	OutboxEventID  uuid.UUID
}

type OutboxConsumer struct {
	cfg          *config.Config
	ledgerPool   *pgxpool.Pool
	auditPool    *pgxpool.Pool
	listenConn   interface{}
	logger       *zap.Logger
	batchSize    int
	pollInterval time.Duration
	wg           sync.WaitGroup
	cancel       context.CancelFunc
}

func NewOutboxConsumer(cfg *config.Config, ledgerPool, auditPool *pgxpool.Pool, logger *zap.Logger) *OutboxConsumer {
	return &OutboxConsumer{cfg: cfg, ledgerPool: ledgerPool, auditPool: auditPool, logger: logger, batchSize: cfg.BatchSize, pollInterval: time.Duration(cfg.PollIntervalSeconds) * time.Second}
}

func (c *OutboxConsumer) Start(ctx context.Context) {
	ctx, cancel := context.WithCancel(ctx)
	c.cancel = cancel
	c.wg.Add(1)
	go func() { defer c.wg.Done(); c.fallbackPollLoop(ctx) }()
}

func (c *OutboxConsumer) Stop() {
	if c.cancel != nil {
		c.cancel()
	}
	c.wg.Wait()
}

func (c *OutboxConsumer) fallbackPollLoop(ctx context.Context) {
	ticker := time.NewTicker(c.pollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := c.processBatch(ctx); err != nil {
				c.logger.Error("processBatch failed", zap.Error(err))
			}
		}
	}
}

func (c *OutboxConsumer) processBatch(ctx context.Context) error {
	tx, err := c.ledgerPool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	rows, err := tx.Query(ctx, `SELECT id, event_type, aggregate_id, payload, created_at FROM outbox WHERE processed_at IS NULL ORDER BY created_at ASC LIMIT $1 FOR UPDATE SKIP LOCKED`, c.batchSize)
	if err != nil {
		return err
	}
	var processed []interface{}
	for rows.Next() {
		var id uuid.UUID
		var et string
		var agg uuid.UUID
		var payload json.RawMessage
		var created time.Time
		if err := rows.Scan(&id, &et, &agg, &payload, &created); err != nil {
			return err
		}
		// map payload
		entry, err := c.mapPayloadToAuditEntry(et, id, payload)
		if err != nil {
			c.logger.Error("mapPayload failed", zap.Error(err))
			continue
		}
		// insert into audit_db
		_, err = c.auditPool.Exec(ctx, `INSERT INTO audit_log (operation, src_account_id, dst_account_id, amount, currency, outcome, failure_reason, ledger_entry_id, idempotency_key, metadata, outbox_event_id) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) ON CONFLICT (outbox_event_id) DO NOTHING`,
			entry.Operation, entry.SrcAccountID, entry.DstAccountID, entry.Amount, entry.Currency, entry.Outcome, entry.FailureReason, entry.LedgerEntryID, entry.IdempotencyKey, entry.Metadata, entry.OutboxEventID)
		if err != nil {
			c.logger.Error("audit insert failed", zap.Error(err))
			continue
		}
		processed = append(processed, id)
	}
	if len(processed) > 0 {
		_, err = tx.Exec(ctx, `UPDATE outbox SET processed_at=now(), attempts=attempts+1 WHERE id = ANY($1)`, processed)
		if err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (c *OutboxConsumer) mapPayloadToAuditEntry(eventType string, outboxID uuid.UUID, payload json.RawMessage) (*AuditEntry, error) {
	var m map[string]interface{}
	if err := json.Unmarshal(payload, &m); err != nil {
		return nil, err
	}
	entry := &AuditEntry{Metadata: m, OutboxEventID: outboxID}
	switch eventType {
	case "transfer_completed":
		entry.Operation = "transfer"
		entry.Outcome = "success"
		if v, ok := m["entry_id"].(string); ok {
			if u, err := uuid.Parse(v); err == nil {
				entry.LedgerEntryID = &u
			}
		}
		// Extract account IDs
		if v, ok := m["src_account_id"].(string); ok {
			if u, err := uuid.Parse(v); err == nil {
				entry.SrcAccountID = &u
			}
		}
		if v, ok := m["dst_account_id"].(string); ok {
			if u, err := uuid.Parse(v); err == nil {
				entry.DstAccountID = &u
			}
		}
		// Extract amount and currency
		if v, ok := m["amount"].(float64); ok {
			amt := int64(v)
			entry.Amount = &amt
		}
		if v, ok := m["currency"].(string); ok {
			entry.Currency = &v
		}
		// Extract idempotency key
		if v, ok := m["idempotency_key"].(string); ok {
			entry.IdempotencyKey = &v
		}
	case "transfer_failed":
		entry.Operation = "transfer"
		entry.Outcome = "failure"
		if fr, ok := m["failure_reason"].(string); ok {
			entry.FailureReason = &fr
		}
		// Extract account IDs even for failures
		if v, ok := m["src_account_id"].(string); ok {
			if u, err := uuid.Parse(v); err == nil {
				entry.SrcAccountID = &u
			}
		}
		if v, ok := m["dst_account_id"].(string); ok {
			if u, err := uuid.Parse(v); err == nil {
				entry.DstAccountID = &u
			}
		}
	case "reversal_completed":
		entry.Operation = "reversal"
		entry.Outcome = "success"
		if v, ok := m["reversal_entry_id"].(string); ok {
			if u, err := uuid.Parse(v); err == nil {
				entry.LedgerEntryID = &u
			}
		}
		// Extract account IDs for reversals
		if v, ok := m["src_account_id"].(string); ok {
			if u, err := uuid.Parse(v); err == nil {
				entry.SrcAccountID = &u
			}
		}
		if v, ok := m["dst_account_id"].(string); ok {
			if u, err := uuid.Parse(v); err == nil {
				entry.DstAccountID = &u
			}
		}
		// Extract amount and currency
		if v, ok := m["amount"].(float64); ok {
			amt := int64(v)
			entry.Amount = &amt
		}
		if v, ok := m["currency"].(string); ok {
			entry.Currency = &v
		}
		// Extract idempotency key
		if v, ok := m["idempotency_key"].(string); ok {
			entry.IdempotencyKey = &v
		}
	case "account_created":
		entry.Operation = "account_create"
		entry.Outcome = "success"
	case "deposit_completed":
		entry.Operation = "deposit"
		entry.Outcome = "success"
		if v, ok := m["entry_id"].(string); ok {
			if u, err := uuid.Parse(v); err == nil {
				entry.LedgerEntryID = &u
			}
		}
		if v, ok := m["dst_account_id"].(string); ok {
			if u, err := uuid.Parse(v); err == nil {
				entry.DstAccountID = &u
			}
		}
		if v, ok := m["amount"].(float64); ok {
			amt := int64(v)
			entry.Amount = &amt
		}
		if v, ok := m["currency"].(string); ok {
			entry.Currency = &v
		}
		if v, ok := m["idempotency_key"].(string); ok {
			entry.IdempotencyKey = &v
		}
	case "account_frozen":
		entry.Operation = "account_freeze"
		entry.Outcome = "success"
	default:
		return nil, errors.New("unknown event")
	}
	return entry, nil
}
