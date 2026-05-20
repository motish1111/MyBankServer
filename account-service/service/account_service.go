package service

import (
	"context"
	"fmt"
	"strings"

	"banking-ledger/account-service/models"
	"banking-ledger/account-service/repository"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"
)

var allowedCurrencies = []string{"USD", "EUR", "GBP", "INR", "SGD"}

type AccountService struct {
	repo   repository.AccountRepository
	pool   *pgxpool.Pool
	logger *zap.Logger
}

func NewAccountService(r repository.AccountRepository, pool *pgxpool.Pool, logger *zap.Logger) *AccountService {
	return &AccountService{repo: r, pool: pool, logger: logger}
}

func (s *AccountService) CreateAccount(ctx context.Context, req models.CreateAccountRequest) (*models.Account, error) {
	ok := false
	for _, c := range allowedCurrencies {
		if strings.ToUpper(req.Currency) == c {
			ok = true
		}
	}
	if !ok {
		return nil, fmt.Errorf("invalid currency")
	}
	acc, err := s.repo.Create(ctx, req)
	if err != nil {
		return nil, err
	}
	// write outbox event for account_created
	_, _ = s.pool.Exec(ctx, `INSERT INTO outbox (event_type, aggregate_id, payload) VALUES ($1,$2,$3)`, "account_created", acc.ID, map[string]interface{}{"id": acc.ID})
	return acc, nil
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
		Data: accounts,
		Pagination: models.Pagination{Page: page, Limit: limit, Total: total},
	}, nil
}

func (s *AccountService) UpdateAccountStatus(ctx context.Context, id uuid.UUID, req models.UpdateAccountRequest) (*models.Account, error) {
	if req.Status != models.AccountStatusActive && req.Status != models.AccountStatusFrozen && req.Status != models.AccountStatusClosed {
		return nil, fmt.Errorf("invalid status")
	}
	return s.repo.UpdateStatus(ctx, id, req.Status)
}
