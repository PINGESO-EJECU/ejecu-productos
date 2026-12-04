package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type pingerFalso struct {
	fn func(context.Context) error
}

func (p pingerFalso) Ping(ctx context.Context) error {
	return p.fn(ctx)
}

func TestSalud(t *testing.T) {
	t.Run("healthz siempre responde 200", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
		rec := httptest.NewRecorder()

		NuevoHealthz().ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("estado = %d, esperaba 200", rec.Code)
		}
	})

	t.Run("readyz responde 200 cuando la base responde sin error", func(t *testing.T) {
		var teniaDeadline bool
		pinger := pingerFalso{
			fn: func(ctx context.Context) error {
				_, teniaDeadline = ctx.Deadline()
				return nil
			},
		}

		req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
		rec := httptest.NewRecorder()
		NuevoReadyz(pinger).ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("estado = %d, esperaba 200", rec.Code)
		}
		if !teniaDeadline {
			t.Error("esperaba que Ping recibiera un contexto con deadline")
		}
	})

	t.Run("readyz responde 503 cuando la base falla", func(t *testing.T) {
		pinger := pingerFalso{
			fn: func(context.Context) error {
				return errors.New("conexión rechazada")
			},
		}

		req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
		rec := httptest.NewRecorder()
		NuevoReadyz(pinger).ServeHTTP(rec, req)

		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("estado = %d, esperaba 503", rec.Code)
		}
	})

	t.Run("readyz responde 503 cuando Pinger es nil", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
		rec := httptest.NewRecorder()
		NuevoReadyz(nil).ServeHTTP(rec, req)

		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("estado = %d, esperaba 503", rec.Code)
		}
	})

	t.Run("readyz responde 503 al vencer el timeout", func(t *testing.T) {
		pinger := pingerFalso{
			fn: func(ctx context.Context) error {
				<-ctx.Done()
				return ctx.Err()
			},
		}

		req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
		rec := httptest.NewRecorder()
		nuevoReadyzConTimeout(pinger, 15*time.Millisecond).ServeHTTP(rec, req)

		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("estado = %d, esperaba 503 tras timeout", rec.Code)
		}
	})
}
