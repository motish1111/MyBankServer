package service

import (
	"banking-ledger/ledger-service/models"
	"banking-ledger/ledger-service/repository"
	"context"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

type LedgerService struct {
	repo   repository.LedgerRepository
	logger *zap.Logger
}

func NewLedgerService(repo repository.LedgerRepository, logger *zap.Logger) *LedgerService {
	return &LedgerService{repo: repo, logger: logger}
}

func (s *LedgerService) CreateTransfer(ctx context.Context, req models.TransferRequest, idempotencyKey string) (*models.TransferResponse, error) {
	params := repository.ExecuteTransferParams{
		IdempotencyKey: idempotencyKey,
		SrcAccountID:   req.SrcAccountID,
		DstAccountID:   req.DstAccountID,
		Amount:         req.Amount,
		Currency:       req.Currency,
		Note:           &req.Note,
	}
	return s.repo.ExecuteTransfer(ctx, params)
}

func (s *LedgerService) GetTransfer(ctx context.Context, id uuid.UUID) (*models.TransferResponse, error) {
	return s.repo.GetTransferByID(ctx, id)
}

func (s *LedgerService) ListTransfers(ctx context.Context, page, limit int) (*models.TransferListResponse, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 50
	}
	offset := (page - 1) * limit
	transfers, total, err := s.repo.ListTransfers(ctx, limit, offset)
	if err != nil {
		return nil, err
	}
	return &models.TransferListResponse{Data: transfers, Pagination: models.Pagination{Page: page, Limit: limit, Total: total}}, nil
}

func (s *LedgerService) ReverseTransfer(ctx context.Context, originalEntryID uuid.UUID, reason string, idempotencyKey string) (*models.ReverseResponse, error) {
	params := repository.ExecuteReversalParams{
		IdempotencyKey:  idempotencyKey,
		OriginalEntryID: originalEntryID,
		Reason:          &reason,
	}
	return s.repo.ExecuteReversal(ctx, params)
}
