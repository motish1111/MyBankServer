package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"banking-ledger/ledger-service/models"
	"banking-ledger/ledger-service/repository"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

type mockRepo struct {
	resp              *models.TransferResponse
	err               error
	lastParams        repository.ExecuteTransferParams
	reverseResp       *models.ReverseResponse
	reverseErr        error
	lastReverseParams repository.ExecuteReversalParams
}

func (m *mockRepo) ExecuteTransfer(ctx context.Context, params repository.ExecuteTransferParams) (*models.TransferResponse, error) {
	m.lastParams = params
	if m.err != nil {
		return nil, m.err
	}
	return m.resp, nil
}

func (m *mockRepo) ExecuteReversal(ctx context.Context, params repository.ExecuteReversalParams) (*models.ReverseResponse, error) {
	m.lastReverseParams = params
	if m.reverseErr != nil {
		return nil, m.reverseErr
	}
	return m.reverseResp, nil
}
func (m *mockRepo) ExecuteDeposit(ctx context.Context, params repository.ExecuteDepositParams) (*models.DepositResponse, error) {
	return nil, nil
}

func (m *mockRepo) GetTransferByID(ctx context.Context, id uuid.UUID) (*models.TransferResponse, error) {
	return nil, nil
}
func (m *mockRepo) ListTransfers(ctx context.Context, limit, offset int) ([]models.TransferResponse, int64, error) {
	return nil, 0, nil
}

func TestExecuteTransfer_Success(t *testing.T) {
	mock := &mockRepo{}
	svc := NewLedgerService(mock, nil)

	idA := uuid.New()
	idB := uuid.New()
	req := models.TransferRequest{SrcAccountID: idA, DstAccountID: idB, Amount: 100, Currency: "USD"}
	expected := &models.TransferResponse{TransferID: uuid.New(), SrcAccountID: idA, DstAccountID: idB, Amount: 100, Currency: "USD", Status: "completed", CreatedAt: time.Now(), IdempotencyKey: "k1"}
	mock.resp = expected

	res, err := svc.CreateTransfer(context.Background(), req, "k1")
	assert.NoError(t, err)
	assert.Equal(t, expected, res)
	assert.Equal(t, "k1", mock.lastParams.IdempotencyKey)
}

func TestExecuteTransfer_InsufficientFunds(t *testing.T) {
	mock := &mockRepo{err: repository.ErrInsufficientFunds}
	svc := NewLedgerService(mock, nil)
	idA := uuid.New()
	idB := uuid.New()
	req := models.TransferRequest{SrcAccountID: idA, DstAccountID: idB, Amount: 1000, Currency: "USD"}
	res, err := svc.CreateTransfer(context.Background(), req, "k2")
	assert.Nil(t, res)
	assert.True(t, errors.Is(err, repository.ErrInsufficientFunds))
}

func TestReverseTransfer_Success(t *testing.T) {
	mock := &mockRepo{}
	svc := NewLedgerService(mock, nil)
	original := uuid.New()
	mock.reverseResp = &models.ReverseResponse{ReversalID: uuid.New(), OriginalTransfer: original, Amount: 100, Currency: "USD", ReversedAt: time.Now()}

	res, err := svc.ReverseTransfer(context.Background(), original, "duplicate payment", "rev-key")
	assert.NoError(t, err)
	assert.Equal(t, mock.reverseResp, res)
	assert.Equal(t, "rev-key", mock.lastReverseParams.IdempotencyKey)
	assert.Equal(t, original, mock.lastReverseParams.OriginalEntryID)
}

func TestReverseTransfer_AlreadyReversed(t *testing.T) {
	mock := &mockRepo{reverseErr: repository.ErrAlreadyReversed}
	svc := NewLedgerService(mock, nil)
	original := uuid.New()
	res, err := svc.ReverseTransfer(context.Background(), original, "duplicate payment", "rev-key-2")
	assert.Nil(t, res)
	assert.True(t, errors.Is(err, repository.ErrAlreadyReversed))
}
