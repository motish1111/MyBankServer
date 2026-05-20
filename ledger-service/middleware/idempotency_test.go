package middleware

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
)

type fakeRow struct {
    scanFunc func(dest ...any) error
}

func (r *fakeRow) Scan(dest ...any) error { return r.scanFunc(dest...) }

type fakeStore struct {
    queryFunc func(ctx context.Context, sql string, args ...interface{}) pgx.Row
    execFunc  func(ctx context.Context, sql string, args ...interface{}) (pgconn.CommandTag, error)
}

func (f *fakeStore) QueryRow(ctx context.Context, sql string, args ...interface{}) pgx.Row {
    if f.queryFunc != nil {
        return f.queryFunc(ctx, sql, args...)
    }
    return &fakeRow{scanFunc: func(dest ...any) error { return pgx.ErrNoRows }}
}

func (f *fakeStore) Exec(ctx context.Context, sql string, args ...interface{}) (pgconn.CommandTag, error) {
    if f.execFunc != nil {
        return f.execFunc(ctx, sql, args...)
    }
    return pgconn.CommandTag{}, nil
}

func TestIdempotency_MissingKey(t *testing.T) {
    gin.SetMode(gin.TestMode)
    r := gin.New()
    r.Use(Idempotency(&fakeStore{}, 60))
    r.POST("/test", func(c *gin.Context) { c.JSON(200, gin.H{"ok": true}) })

    req := httptest.NewRequest(http.MethodPost, "/test", strings.NewReader(`{"a":1}`))
    w := httptest.NewRecorder()
    r.ServeHTTP(w, req)
    assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestIdempotency_NotFound_InsertsInFlight(t *testing.T) {
    gin.SetMode(gin.TestMode)
    execCalls := 0
    f := &fakeStore{
        queryFunc: func(ctx context.Context, sql string, args ...interface{}) pgx.Row {
            return &fakeRow{scanFunc: func(dest ...any) error { return pgx.ErrNoRows }}
        },
        execFunc: func(ctx context.Context, sql string, args ...interface{}) (pgconn.CommandTag, error) {
            execCalls++
            return pgconn.CommandTag{}, nil
        },
    }

    r := gin.New()
    r.Use(Idempotency(f, 60))
    called := false
    r.POST("/ok", func(c *gin.Context) { called = true; c.JSON(201, gin.H{"ok": true}) })

    req := httptest.NewRequest(http.MethodPost, "/ok", strings.NewReader(`{"a":1}`))
    req.Header.Set("Idempotency-Key", "k1")
    w := httptest.NewRecorder()
    r.ServeHTTP(w, req)

    assert.True(t, called, "handler should have been called")
    // insert + update => at least 2 exec calls
    assert.GreaterOrEqual(t, execCalls, 2)
    assert.Equal(t, 201, w.Code)
}

func TestIdempotency_ReplayDone_ReturnsStoredResponse(t *testing.T) {
    gin.SetMode(gin.TestMode)
    f := &fakeStore{
        queryFunc: func(ctx context.Context, sql string, args ...interface{}) pgx.Row {
            return &fakeRow{scanFunc: func(dest ...any) error {
                // request_hash, status, response_body, created_at
                if len(dest) != 4 {
                    return errors.New("unexpected dest")
                }
                if ph, ok := dest[0].(*string); ok {
                    *ph = "abc"
                }
                if ps, ok := dest[1].(*string); ok {
                    *ps = "done"
                }
                if pb, ok := dest[2].(*[]byte); ok {
                    *pb = []byte(`{"replayed":true}`)
                }
                if pt, ok := dest[3].(*time.Time); ok {
                    *pt = time.Now()
                }
                return nil
            }}
        },
    }

    r := gin.New()
    r.Use(Idempotency(f, 60))
    called := false
    r.POST("/ok", func(c *gin.Context) { called = true; c.JSON(201, gin.H{"ok": true}) })

    req := httptest.NewRequest(http.MethodPost, "/ok", strings.NewReader(`{"a":1}`))
    req.Header.Set("Idempotency-Key", "k2")
    w := httptest.NewRecorder()
    r.ServeHTTP(w, req)

    assert.False(t, called, "handler should NOT have been called on replay")
    assert.Equal(t, http.StatusOK, w.Code)
    assert.Equal(t, "true", w.Header().Get("X-Idempotent-Replay"))
    assert.JSONEq(t, `{"replayed":true}`, w.Body.String())
}

