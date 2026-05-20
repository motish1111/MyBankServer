package models

import (
	"time"

	"github.com/google/uuid"
)

type TransferRequest struct {
	SrcAccountID uuid.UUID `json:"src_account_id" binding:"required"`
	DstAccountID uuid.UUID `json:"dst_account_id" binding:"required"`
	Amount       int64     `json:"amount"          binding:"required,gt=0"`
	Currency     string    `json:"currency"        binding:"required,len=3"`
	Note         string    `json:"note"`
}

type TransferResponse struct {
	TransferID      uuid.UUID `json:"transfer_id"`
	SrcAccountID    uuid.UUID `json:"src_account_id"`
	DstAccountID    uuid.UUID `json:"dst_account_id"`
	Amount          int64     `json:"amount"`
	Currency        string    `json:"currency"`
	Status          string    `json:"status"`
	SrcBalanceAfter int64     `json:"src_balance_after"`
	DstBalanceAfter int64     `json:"dst_balance_after"`
	CreatedAt       time.Time `json:"created_at"`
	IdempotencyKey  string    `json:"idempotency_key"`
}

type ReverseRequest struct {
	Reason string `json:"reason"`
}

type ReverseResponse struct {
	ReversalID       uuid.UUID `json:"reversal_id"`
	OriginalTransfer uuid.UUID `json:"original_transfer"`
	Amount           int64     `json:"amount"`
	Currency         string    `json:"currency"`
	SrcBalanceAfter  int64     `json:"src_balance_after"`
	DstBalanceAfter  int64     `json:"dst_balance_after"`
	ReversedAt       time.Time `json:"reversed_at"`
}

type TransferListResponse struct {
	Data       []TransferResponse `json:"data"`
	Pagination Pagination         `json:"pagination"`
}

type Pagination struct {
	Page  int   `json:"page"`
	Limit int   `json:"limit"`
	Total int64 `json:"total"`
}
