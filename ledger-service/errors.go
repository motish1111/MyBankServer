package main

import "errors"

var (
	ErrNotFound            = errors.New("not_found")
	ErrValidation          = errors.New("validation_error")
	ErrInsufficientFunds   = errors.New("insufficient_funds")
	ErrAccountFrozen       = errors.New("account_frozen")
	ErrAccountClosed       = errors.New("account_closed")
	ErrAlreadyReversed     = errors.New("already_reversed")
	ErrIdempotencyConflict = errors.New("idempotency_conflict")
	ErrSelfTransfer        = errors.New("self_transfer")
	ErrCurrencyMismatch    = errors.New("currency_mismatch")
	ErrRequestInProgress   = errors.New("request_in_progress")
)

type AppError struct {
	Err     error
	Status  int
	Message string
}

func MapToHTTP(err error) *AppError { // simplified mapping
	switch err {
	case ErrNotFound:
		return &AppError{Err: err, Status: 404, Message: err.Error()}
	case ErrValidation:
		return &AppError{Err: err, Status: 422, Message: err.Error()}
	default:
		return &AppError{Err: err, Status: 500, Message: "an unexpected error occurred"}
	}
}
