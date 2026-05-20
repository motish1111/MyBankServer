package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"banking-ledger/account-service/models"
	"banking-ledger/account-service/repository"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"go.uber.org/zap"
)

var allowedCurrencies = []string{"USD", "EUR", "GBP", "INR", "SGD"}

type dbExecutor interface {
	Begin(ctx context.Context) (pgx.Tx, error)
	Exec(ctx context.Context, sql string, args ...interface{}) (pgconn.CommandTag, error)
}

type AccountService struct {
	repo   repository.AccountRepository
	db     dbExecutor
	logger *zap.Logger
}

func NewAccountService(r repository.AccountRepository, db dbExecutor, logger *zap.Logger) *AccountService {
	return &AccountService{repo: r, db: db, logger: logger}
}

func (s *AccountService) CreateAccount(ctx context.Context, req models.CreateAccountRequest) (*models.Account, error) {
	if !s.isValidCurrency(req.Currency) {
		return nil, fmt.Errorf("invalid currency")
	}

	if req.InitialBalance != nil && *req.InitialBalance > 0 {
		return s.createAccountWithDeposit(ctx, req)
	}

	acc, err := s.repo.Create(ctx, req)
	if err != nil {
		return nil, err
	}

	if s.db != nil {
		_, _ = s.db.Exec(ctx, `INSERT INTO outbox (event_type, aggregate_id, payload) VALUES ($1,$2,$3)`, "account_created", acc.ID, map[string]interface{}{"id": acc.ID})
	}
	return acc, nil
}

func (s *AccountService) isValidCurrency(currency string) bool {
	for _, c := range allowedCurrencies {
		if strings.ToUpper(currency) == c {
			return true
		}
	}
	return false
}

func (s *AccountService) createAccountWithDeposit(ctx context.Context, req models.CreateAccountRequest) (*models.Account, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	acc, err := s.repo.CreateWithTx(ctx, tx, req)
	if err != nil {
		return nil, err
	}

	if err := s.executeDeposit(ctx, tx, acc.ID, *req.InitialBalance, req.Currency); err != nil {
		return nil, err
	}

	accountPayload, _ := json.Marshal(map[string]interface{}{"id": acc.ID})
	if _, err := tx.Exec(ctx, `INSERT INTO outbox (event_type, aggregate_id, payload) VALUES ($1,$2,$3)`, "account_created", acc.ID, accountPayload); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return acc, nil
}

func (s *AccountService) executeDeposit(ctx context.Context, tx pgx.Tx, dstAccountID uuid.UUID, amount int64, currency string) error {
	idempotencyKey := uuid.NewString()
	requestHash := fmt.Sprintf("account_create:%s:%s:%d", dstAccountID.String(), strings.ToUpper(currency), amount)
	_, err := tx.Exec(ctx, `INSERT INTO idempotency_keys (key, request_hash, status) VALUES ($1,$2,'in_flight') ON CONFLICT (key) DO NOTHING`, idempotencyKey, requestHash)
	if err != nil {
		return err
	}

	_, err = tx.Exec(ctx, `CALL public.execute_deposit($1::text,$2::uuid,$3::bigint,$4::text,$5::text,NULL::uuid,NULL::bigint)`,
		idempotencyKey, dstAccountID, amount, strings.ToUpper(currency), "initial funding")
	return err
}

func (s *AccountService) GetAccount(ctx context.Context, id uuid.UUID) (*models.Account, error) {
	return s.repo.GetByID(ctx, id)
}

func (s *AccountService) ListAccounts(ctx context.Context, page, limit int) (*models.ListAccountsResponse, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 50
	}
	offset := (page - 1) * limit
	accounts, total, err := s.repo.List(ctx, limit, offset)
	if err != nil {
		return nil, err
	}
	return &models.ListAccountsResponse{
		Data:       accounts,
		Pagination: models.Pagination{Page: page, Limit: limit, Total: total},
	}, nil
}

func (s *AccountService) UpdateAccountStatus(ctx context.Context, id uuid.UUID, req models.UpdateAccountRequest) (*models.Account, error) {
	if req.Status != models.AccountStatusActive && req.Status != models.AccountStatusFrozen && req.Status != models.AccountStatusClosed {
		return nil, fmt.Errorf("invalid status")
	}
	return s.repo.UpdateStatus(ctx, id, req.Status)
}
