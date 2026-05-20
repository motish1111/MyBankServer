package handlers

import (
	"net/http"
	"strconv"

	"banking-ledger/ledger-service/models"
	"banking-ledger/ledger-service/repository"
	"banking-ledger/ledger-service/service"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

type TransferHandler struct {
	svc    *service.LedgerService
	logger *zap.Logger
}

func NewTransferHandler(svc *service.LedgerService, logger *zap.Logger) *TransferHandler {
	return &TransferHandler{svc: svc, logger: logger}
}

func (h *TransferHandler) CreateTransfer(c *gin.Context) {
	var req models.TransferRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "validation_error", "message": err.Error()})
		return
	}
	key := c.GetHeader("Idempotency-Key")
	if key == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "missing_idempotency_key"})
		return
	}
	res, err := h.svc.CreateTransfer(c.Request.Context(), req, key)
	if err != nil {
		switch err {
		case repository.ErrNotFound:
			c.JSON(http.StatusNotFound, gin.H{"error": "not_found", "message": err.Error()})
			return
		case repository.ErrInsufficientFunds:
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "insufficient_funds", "message": err.Error()})
			return
		case repository.ErrSelfTransfer:
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "self_transfer", "message": err.Error()})
			return
		case repository.ErrCurrencyMismatch:
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "currency_mismatch", "message": err.Error()})
			return
		case repository.ErrIdempotencyConflict:
			c.JSON(http.StatusConflict, gin.H{"error": "idempotency_conflict", "message": err.Error()})
			return
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": "internal_error", "message": "an unexpected error occurred"})
			return
		}
	}
	c.JSON(http.StatusCreated, res)
}

func (h *TransferHandler) ReverseTransfer(c *gin.Context) {
	idStr := c.Param("id")
	originalID, err := uuid.Parse(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_id", "message": "invalid transfer id"})
		return
	}

	var req models.ReverseRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "validation_error", "message": err.Error()})
		return
	}

	// prefer idempotency key set by middleware
	key, _ := c.Get("idempotency_key")
	idempotencyKey := ""
	if ks, ok := key.(string); ok {
		idempotencyKey = ks
	}
	if idempotencyKey == "" {
		// fallback to header
		idempotencyKey = c.GetHeader("Idempotency-Key")
	}
	if idempotencyKey == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "missing_idempotency_key"})
		return
	}

	res, err := h.svc.ReverseTransfer(c.Request.Context(), originalID, req.Reason, idempotencyKey)
	if err != nil {
		switch err {
		case repository.ErrNotFound:
			c.JSON(http.StatusNotFound, gin.H{"error": "not_found", "message": err.Error()})
			return
		case repository.ErrAlreadyReversed:
			c.JSON(http.StatusConflict, gin.H{"error": "already_reversed", "message": err.Error()})
			return
		case repository.ErrInsufficientFunds:
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "insufficient_funds", "message": err.Error()})
			return
		case repository.ErrIdempotencyConflict:
			c.JSON(http.StatusConflict, gin.H{"error": "idempotency_conflict", "message": err.Error()})
			return
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": "internal_error", "message": "an unexpected error occurred"})
			return
		}
	}
	c.JSON(http.StatusOK, res)
}

func (h *TransferHandler) GetTransfer(c *gin.Context) {
	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_id"})
		return
	}
	tr, err := h.svc.GetTransfer(c.Request.Context(), id)
	if err != nil {
		switch err {
		case repository.ErrNotFound:
			c.JSON(http.StatusNotFound, gin.H{"error": "not_found"})
			return
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": "internal_error"})
			return
		}
	}
	c.JSON(http.StatusOK, tr)
}

func (h *TransferHandler) ListTransfers(c *gin.Context) {
	page := 1
	limit := 50
	if p := c.Query("page"); p != "" {
		if v, err := strconv.Atoi(p); err == nil && v > 0 {
			page = v
		}
	}
	if l := c.Query("limit"); l != "" {
		if v, err := strconv.Atoi(l); err == nil && v > 0 {
			limit = v
		}
	}
	res, err := h.svc.ListTransfers(c.Request.Context(), page, limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal_error"})
		return
	}
	if res.Data == nil {
		res.Data = []models.TransferResponse{}
	}
	c.JSON(http.StatusOK, res)
}
