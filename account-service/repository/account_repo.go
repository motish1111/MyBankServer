package repository

import (
	"context"
	"errors"
	"fmt"

	"banking-ledger/account-service/models"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrNotFound = errors.New("not_found")

type AccountRepository interface {
	Create(ctx context.Context, req models.CreateAccountRequest) (*models.Account, error)
	CreateWithTx(ctx context.Context, tx pgx.Tx, req models.CreateAccountRequest) (*models.Account, error)
	GetByID(ctx context.Context, id uuid.UUID) (*models.Account, error)
	List(ctx context.Context, limit, offset int) ([]models.Account, int64, error)
	UpdateStatus(ctx context.Context, id uuid.UUID, status models.AccountStatus) (*models.Account, error)
}

type accountRepo struct {
	pool *pgxpool.Pool
}

func NewAccountRepo(pool *pgxpool.Pool) AccountRepository {
	return &accountRepo{pool: pool}
}

func (r *accountRepo) Create(ctx context.Context, req models.CreateAccountRequest) (*models.Account, error) {
	id := uuid.New()
	floor := int64(0)
	if req.Floor != nil {
		floor = *req.Floor
	}
	// Always create accounts with balance = 0.
	// Any initial_balance should be handled as a separate deposit ledger entry.
	query := `INSERT INTO accounts (id,name,currency,floor,balance) VALUES ($1,$2,$3,$4,0)`
	if _, err := r.pool.Exec(ctx, query, id, req.Name, req.Currency, floor); err != nil {
		return nil, err
	}
	return r.GetByID(ctx, id)
}

func (r *accountRepo) CreateWithTx(ctx context.Context, tx pgx.Tx, req models.CreateAccountRequest) (*models.Account, error) {
	id := uuid.New()
	floor := int64(0)
	if req.Floor != nil {
		floor = *req.Floor
	}
	query := `INSERT INTO accounts (id,name,currency,floor,balance) VALUES ($1,$2,$3,$4,0)`
	if _, err := tx.Exec(ctx, query, id, req.Name, req.Currency, floor); err != nil {
		return nil, err
	}

	var a models.Account
	var status string
	row := tx.QueryRow(ctx, `SELECT id, name, currency, balance, floor, status, created_at, updated_at FROM accounts WHERE id=$1`, id)
	if err := row.Scan(&a.ID, &a.Name, &a.Currency, &a.Balance, &a.Floor, &status, &a.CreatedAt, &a.UpdatedAt); err != nil {
		return nil, err
	}
	a.Status = models.AccountStatus(status)
	a.BalanceFmt = fmt.Sprintf("%d.00", a.Balance/100)
	return &a, nil
}

func (r *accountRepo) GetByID(ctx context.Context, id uuid.UUID) (*models.Account, error) {
	q := `SELECT id, name, currency, balance, floor, status, created_at, updated_at FROM accounts WHERE id=$1`
	row := r.pool.QueryRow(ctx, q, id)
	var a models.Account
	var status string
	if err := row.Scan(&a.ID, &a.Name, &a.Currency, &a.Balance, &a.Floor, &status, &a.CreatedAt, &a.UpdatedAt); err != nil {
		if err == pgx.ErrNoRows {
			return nil, ErrNotFound
		}
		return nil, err
	}
	a.Status = models.AccountStatus(status)
	a.BalanceFmt = fmt.Sprintf("%d.00", a.Balance/100)
	return &a, nil
}

func (r *accountRepo) List(ctx context.Context, limit, offset int) ([]models.Account, int64, error) {
	var total int64
	if err := r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM accounts`).Scan(&total); err != nil {
		return nil, 0, err
	}

	rows, err := r.pool.Query(ctx, `SELECT id, name, currency, balance, floor, status, created_at, updated_at FROM accounts ORDER BY created_at DESC LIMIT $1 OFFSET $2`, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	accounts := make([]models.Account, 0)
	for rows.Next() {
		var a models.Account
		var status string
		if err := rows.Scan(&a.ID, &a.Name, &a.Currency, &a.Balance, &a.Floor, &status, &a.CreatedAt, &a.UpdatedAt); err != nil {
			return nil, 0, err
		}
		a.Status = models.AccountStatus(status)
		a.BalanceFmt = fmt.Sprintf("%d.00", a.Balance/100)
		accounts = append(accounts, a)
	}
	return accounts, total, nil
}

func (r *accountRepo) UpdateStatus(ctx context.Context, id uuid.UUID, status models.AccountStatus) (*models.Account, error) {
	query := `UPDATE accounts SET status=$1, updated_at=now() WHERE id=$2 RETURNING id, name, currency, balance, floor, status, created_at, updated_at`
	row := r.pool.QueryRow(ctx, query, status, id)
	var a models.Account
	var dbStatus string
	if err := row.Scan(&a.ID, &a.Name, &a.Currency, &a.Balance, &a.Floor, &dbStatus, &a.CreatedAt, &a.UpdatedAt); err != nil {
		if err == pgx.ErrNoRows {
			return nil, ErrNotFound
		}
		return nil, err
	}
	a.Status = models.AccountStatus(dbStatus)
	a.BalanceFmt = fmt.Sprintf("%d.00", a.Balance/100)
	return &a, nil
}
