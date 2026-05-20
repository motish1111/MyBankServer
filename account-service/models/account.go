package models

import (
	"time"

	"github.com/google/uuid"
)

type AccountStatus string

const (
	AccountStatusActive AccountStatus = "active"
	AccountStatusFrozen AccountStatus = "frozen"
	AccountStatusClosed AccountStatus = "closed"
)

type Account struct {
	ID         uuid.UUID     `json:"id"`
	Name       string        `json:"name"`
	Currency   string        `json:"currency"`
	Balance    int64         `json:"balance"`
	BalanceFmt string        `json:"balance_display"`
	Floor      int64         `json:"floor"`
	Status     AccountStatus `json:"status"`
	CreatedAt  time.Time     `json:"created_at"`
	UpdatedAt  time.Time     `json:"updated_at"`
}

type CreateAccountRequest struct {
	Name           string `json:"name"             binding:"required,min=1,max=255"`
	Currency       string `json:"currency"         binding:"required,len=3"`
	Floor          *int64 `json:"floor"`
	InitialBalance *int64 `json:"initial_balance" binding:"omitempty,gte=0"`
}

type UpdateAccountRequest struct {
	Status AccountStatus `json:"status" binding:"required,oneof=active frozen closed"`
}

type Pagination struct {
	Page  int   `json:"page"`
	Limit int   `json:"limit"`
	Total int64 `json:"total"`
}

type ListAccountsResponse struct {
	Data       []Account  `json:"data"`
	Pagination Pagination `json:"pagination"`
}
