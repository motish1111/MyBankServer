package middleware

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"

	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

var ErrRequestInProgress = errors.New("request_in_progress")

type bodyWriter struct {
	gin.ResponseWriter
	body []byte
}

func (w *bodyWriter) Write(b []byte) (int, error) {
	w.body = append(w.body, b...)
	return w.ResponseWriter.Write(b)
}

type idempotencyStore interface {
	QueryRow(ctx context.Context, sql string, args ...interface{}) pgx.Row
	Exec(ctx context.Context, sql string, args ...interface{}) (pgconn.CommandTag, error)
}

// Idempotency accepts any store implementing QueryRow/Exec so tests can inject fakes.
func Idempotency(store idempotencyStore, expirySeconds int) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Method != http.MethodPost {
			c.Next()
			return
		}
		key := c.GetHeader("Idempotency-Key")
		if key == "" {
			c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "missing_idempotency_key"})
			return
		}
		// read body and reset
		body, _ := io.ReadAll(c.Request.Body)
		c.Request.Body = io.NopCloser(bytes.NewReader(body))
		h := sha256.Sum256(body)
		hash := hex.EncodeToString(h[:])
		if store == nil {
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "internal_error", "message": "db not configured"})
			return
		}

		ctxDB, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()

		var requestHash string
		var status string
		var responseBody []byte
		var createdAt time.Time
		err := store.QueryRow(ctxDB, `SELECT request_hash, status, response_body, created_at FROM idempotency_keys WHERE key=$1`, key).Scan(&requestHash, &status, &responseBody, &createdAt)
		if err != nil {
			// not found -> insert in_flight
			if err == pgx.ErrNoRows {
				if _, ierr := store.Exec(ctxDB, `INSERT INTO idempotency_keys (key, request_hash, status) VALUES ($1,$2,'in_flight')`, key, hash); ierr != nil {
					c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "internal_error"})
					return
				}
			} else {
				c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "internal_error"})
				return
			}
		} else {
			// found
			switch status {
			case "done":
				if requestHash != hash {
					c.AbortWithStatusJSON(http.StatusConflict, gin.H{"error": "idempotency_conflict"})
					return
				}
				c.Writer.Header().Set("X-Idempotent-Replay", "true")
				c.Data(http.StatusOK, "application/json", responseBody)
				c.Abort()
				return
			case "in_flight":
				if time.Since(createdAt) > time.Duration(expirySeconds)*time.Second {
					// reset key to in_flight with new hash
					if _, ierr := store.Exec(ctxDB, `UPDATE idempotency_keys SET request_hash=$1, created_at=now() WHERE key=$2`, hash, key); ierr != nil {
						c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "internal_error"})
						return
					}
				} else {
					c.AbortWithStatusJSON(http.StatusConflict, gin.H{"error": "request_in_progress", "message": "identical request is being processed"})
					return
				}
			}
		}

		// store key/hash in context for handler
		c.Set("idempotency_key", key)
		c.Set("request_hash", hash)

		// wrap response writer
		bw := &bodyWriter{ResponseWriter: c.Writer}
		c.Writer = bw
		c.Next()

		// after handler, update idempotency_keys
		ctxUpd, cancelUpd := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancelUpd()
		_, uerr := store.Exec(ctxUpd, `UPDATE idempotency_keys SET status='done', response_body=$1, resolved_at=now() WHERE key=$2`, bw.body, key)
		if uerr != nil {
			// log + ignore in middleware
			return
		}
	}
}
