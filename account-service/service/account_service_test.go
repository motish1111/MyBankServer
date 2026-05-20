package service_test

import (
	"context"
	"testing"
	"time"

	"banking-ledger/account-service/models"
	svc "banking-ledger/account-service/service"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
)

type mockRepo struct{}

func (m *mockRepo) Create(ctx context.Context, req models.CreateAccountRequest) (*models.Account, error) {
	return &models.Account{ID: uuid.New(), Name: req.Name, Currency: req.Currency, Balance: 0, Floor: 0, Status: models.AccountStatusActive, CreatedAt: time.Now(), UpdatedAt: time.Now()}, nil
}
func (m *mockRepo) CreateWithTx(ctx context.Context, tx pgx.Tx, req models.CreateAccountRequest) (*models.Account, error) {
	// For unit tests that don't exercise DB TX behavior, delegate to Create
	return m.Create(ctx, req)
}
func (m *mockRepo) GetByID(ctx context.Context, id uuid.UUID) (*models.Account, error) {
	return nil, nil
}
func (m *mockRepo) List(ctx context.Context, limit, offset int) ([]models.Account, int64, error) {
	return nil, 0, nil
}
func (m *mockRepo) UpdateStatus(ctx context.Context, id uuid.UUID, status models.AccountStatus) (*models.Account, error) {
	return nil, nil
}

func TestCreateAccount_Success(t *testing.T) {
	mock := &mockRepo{}
	// pass nil DB to avoid exercising transactional deposit path in this unit test
	out := svc.NewAccountService(mock, nil, nil)
	req := models.CreateAccountRequest{Name: "Alice", Currency: "USD"}
	a, err := out.CreateAccount(context.Background(), req)
	assert.NoError(t, err)
	assert.Equal(t, "Alice", a.Name)
}

func TestCreateAccount_InvalidCurrency(t *testing.T) {
	mock := &mockRepo{}
	out := svc.NewAccountService(mock, nil, nil)
	req := models.CreateAccountRequest{Name: "Bob", Currency: "XXX"}
	a, err := out.CreateAccount(context.Background(), req)
	assert.Error(t, err)
	assert.Nil(t, a)
}
