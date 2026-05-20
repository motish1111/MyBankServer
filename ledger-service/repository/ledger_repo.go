package repository

import (
	"context"
	"errors"
	"strings"
	"time"

	"banking-ledger/ledger-service/models"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrNotFound            = errors.New("not_found")
	ErrValidation          = errors.New("validation_error")
	ErrInsufficientFunds   = errors.New("insufficient_funds")
	ErrAccountFrozen       = errors.New("account_frozen")
	ErrAlreadyReversed     = errors.New("already_reversed")
	ErrSelfTransfer        = errors.New("self_transfer")
	ErrCurrencyMismatch    = errors.New("currency_mismatch")
	ErrIdempotencyConflict = errors.New("idempotency_conflict")
)

type ExecuteTransferParams struct {
	IdempotencyKey string
	SrcAccountID   uuid.UUID
	DstAccountID   uuid.UUID
	Amount         int64
	Currency       string
	Note           *string
}

type ExecuteReversalParams struct {
	IdempotencyKey  string
	OriginalEntryID uuid.UUID
	Reason          *string
	ReversedBy      *uuid.UUID
}

type ExecuteDepositParams struct {
	IdempotencyKey string
	DstAccountID   uuid.UUID
	Amount         int64
	Currency       string
	Note           *string
}

type LedgerRepository interface {
	ExecuteTransfer(ctx context.Context, params ExecuteTransferParams) (*models.TransferResponse, error)
	ExecuteReversal(ctx context.Context, params ExecuteReversalParams) (*models.ReverseResponse, error)
	ExecuteDeposit(ctx context.Context, params ExecuteDepositParams) (*models.DepositResponse, error)
	GetTransferByID(ctx context.Context, id uuid.UUID) (*models.TransferResponse, error)
	ListTransfers(ctx context.Context, limit, offset int) ([]models.TransferResponse, int64, error)
}

type ledgerRepo struct {
	pool *pgxpool.Pool
}

func NewLedgerRepo(pool *pgxpool.Pool) LedgerRepository { return &ledgerRepo{pool: pool} }

func mapPgError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Message {
		case "insufficient_funds":
			return ErrInsufficientFunds
		case "account_not_found":
			return ErrNotFound
		case "account_not_active":
			return ErrAccountFrozen
		case "self_transfer":
			return ErrSelfTransfer
		case "currency_mismatch":
			return ErrCurrencyMismatch
		case "transfer_not_found":
			return ErrNotFound
		case "transfer_not_reversible":
			return ErrValidation
		case "insufficient_funds_for_reversal":
			return ErrInsufficientFunds
		case "invalid_amount":
			return ErrValidation
		}
		if pgErr.Code == "23505" {
			if pgErr.ConstraintName != "" && strings.Contains(pgErr.ConstraintName, "reverses_entry_id") {
				return ErrAlreadyReversed
			}
			return ErrIdempotencyConflict
		}
	}
	return err
}

func (r *ledgerRepo) ExecuteTransfer(ctx context.Context, p ExecuteTransferParams) (*models.TransferResponse, error) {
	callCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	_, err := r.pool.Exec(callCtx, `CALL public.execute_transfer($1::text,$2::uuid,$3::uuid,$4::bigint,$5::text,$6::text,NULL::uuid,NULL::bigint,NULL::bigint)`, p.IdempotencyKey, p.SrcAccountID, p.DstAccountID, p.Amount, p.Currency, p.Note)
	if err != nil {
		return nil, mapPgError(err)
	}

	var tr models.TransferResponse
	row := r.pool.QueryRow(ctx, `SELECT id, src_account_id, dst_account_id, amount, currency, status, completed_at, idempotency_key FROM ledger_entries WHERE idempotency_key=$1`, p.IdempotencyKey)
	if err := row.Scan(&tr.TransferID, &tr.SrcAccountID, &tr.DstAccountID, &tr.Amount, &tr.Currency, &tr.Status, &tr.CreatedAt, &tr.IdempotencyKey); err != nil {
		if err == pgx.ErrNoRows {
			return nil, ErrNotFound
		}
		return nil, err
	}

	return &tr, nil
}

func (r *ledgerRepo) ExecuteReversal(ctx context.Context, p ExecuteReversalParams) (*models.ReverseResponse, error) {
	callCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	_, err := r.pool.Exec(callCtx, `CALL public.execute_reversal($1::text,$2::uuid,$3::text,$4::uuid,NULL::uuid,NULL::bigint,NULL::bigint)`, p.IdempotencyKey, p.OriginalEntryID, p.Reason, p.ReversedBy)
	if err != nil {
		return nil, mapPgError(err)
	}

	var rr models.ReverseResponse
	row := r.pool.QueryRow(ctx, `SELECT id, reverses_entry_id, amount, currency, completed_at FROM ledger_entries WHERE idempotency_key=$1`, p.IdempotencyKey)
	if err := row.Scan(&rr.ReversalID, &rr.OriginalTransfer, &rr.Amount, &rr.Currency, &rr.ReversedAt); err != nil {
		if err == pgx.ErrNoRows {
			return nil, ErrNotFound
		}
		return nil, err
	}

	return &rr, nil
}

func (r *ledgerRepo) ExecuteDeposit(ctx context.Context, p ExecuteDepositParams) (*models.DepositResponse, error) {
	callCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	_, err := r.pool.Exec(callCtx, `CALL public.execute_deposit($1::text,$2::uuid,$3::bigint,$4::text,$5::text,NULL::uuid,NULL::bigint)`, p.IdempotencyKey, p.DstAccountID, p.Amount, p.Currency, p.Note)
	if err != nil {
		return nil, mapPgError(err)
	}

	var dr models.DepositResponse
	row := r.pool.QueryRow(ctx, `SELECT id, dst_account_id, amount, currency, status, completed_at, idempotency_key FROM ledger_entries WHERE idempotency_key=$1`, p.IdempotencyKey)
	if err := row.Scan(&dr.DepositID, &dr.DstAccountID, &dr.Amount, &dr.Currency, &dr.Status, &dr.CreatedAt, &dr.IdempotencyKey); err != nil {
		if err == pgx.ErrNoRows {
			return nil, ErrNotFound
		}
		return nil, err
	}

	// // Get updated balance
	// _ = r.pool.QueryRow(ctx, `SELECT balance FROM accounts WHERE id=$1`, dr.DstAccountID).Scan(&dr.DstBalanceAfter)

	return &dr, nil
}

func (r *ledgerRepo) GetTransferByID(ctx context.Context, id uuid.UUID) (*models.TransferResponse, error) {
	var tr models.TransferResponse
	row := r.pool.QueryRow(ctx, `SELECT id, src_account_id, dst_account_id, amount, currency, status, completed_at, idempotency_key FROM ledger_entries WHERE id=$1 AND reverses_entry_id IS NULL`, id)
	if err := row.Scan(&tr.TransferID, &tr.SrcAccountID, &tr.DstAccountID, &tr.Amount, &tr.Currency, &tr.Status, &tr.CreatedAt, &tr.IdempotencyKey); err != nil {
		if err == pgx.ErrNoRows {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &tr, nil
}

func (r *ledgerRepo) ListTransfers(ctx context.Context, limit, offset int) ([]models.TransferResponse, int64, error) {
	var total int64
	if err := r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM ledger_entries WHERE reverses_entry_id IS NULL`).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.pool.Query(ctx, `SELECT id, src_account_id, dst_account_id, amount, currency, status, completed_at, idempotency_key FROM ledger_entries WHERE reverses_entry_id IS NULL ORDER BY completed_at DESC LIMIT $1 OFFSET $2`, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var transfers []models.TransferResponse
	for rows.Next() {
		var tr models.TransferResponse
		if err := rows.Scan(&tr.TransferID, &tr.SrcAccountID, &tr.DstAccountID, &tr.Amount, &tr.Currency, &tr.Status, &tr.CreatedAt, &tr.IdempotencyKey); err != nil {
			return nil, 0, err
		}
		transfers = append(transfers, tr)
	}
	return transfers, total, nil
}
