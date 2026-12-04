package api

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNuevoMiddlewareRegistro(t *testing.T) {
	t.Run("genera X-Request-Id cuando no viene y registra campos esperados", func(t *testing.T) {
		var buf bytes.Buffer
		logger := slog.New(slog.NewJSONHandler(&buf, nil)).
			With("servicio", "productos", "version", "1.0.0")

		var idEnContexto string
		handler := NuevoMiddlewareRegistro(logger)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			idEnContexto = RequestIDDesdeContexto(r.Context())
			w.WriteHeader(http.StatusCreated)
		}))

		req := httptest.NewRequest(http.MethodPost, "/api/productos?token=secreto", strings.NewReader(`{"nombre":"cafe"}`))
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusCreated {
			t.Fatalf("estado = %d, esperaba 201", rec.Code)
		}

		headerID := rec.Header().Get(EncabezadoRequestID)
		if headerID == "" {
			t.Fatal("esperaba header X-Request-Id generado")
		}
		if idEnContexto != headerID {
			t.Errorf("request_id en contexto = %q, header = %q", idEnContexto, headerID)
		}

		var entrada map[string]any
		if err := json.Unmarshal(buf.Bytes(), &entrada); err != nil {
			t.Fatalf("log no es JSON válido: %v (%s)", err, buf.String())
		}

		comprobaciones := map[string]any{
			"servicio":   "productos",
			"version":    "1.0.0",
			"request_id": headerID,
			"metodo":     http.MethodPost,
			"ruta":       "/api/productos",
			"estado":     float64(http.StatusCreated),
		}
		for clave, esperado := range comprobaciones {
			if entrada[clave] != esperado {
				t.Errorf("log[%q] = %v, esperaba %v", clave, entrada[clave], esperado)
			}
		}
		if _, ok := entrada["duracion_ms"]; !ok {
			t.Error("falta el campo duracion_ms en el log")
		}
		if strings.Contains(buf.String(), "secreto") {
			t.Error("el log no debe incluir query params ni cuerpos")
		}
	})

	t.Run("propaga X-Request-Id entrante y registra 200 por defecto al escribir cuerpo", func(t *testing.T) {
		var buf bytes.Buffer
		logger := slog.New(slog.NewJSONHandler(&buf, nil))

		handler := NuevoMiddlewareRegistro(logger)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte("ok"))
		}))

		req := httptest.NewRequest(http.MethodGet, "/api/productos", nil)
		req.Header.Set(EncabezadoRequestID, "req-gateway-123")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Header().Get(EncabezadoRequestID) != "req-gateway-123" {
			t.Fatalf("header = %q, esperaba req-gateway-123", rec.Header().Get(EncabezadoRequestID))
		}

		var entrada map[string]any
		if err := json.Unmarshal(buf.Bytes(), &entrada); err != nil {
			t.Fatalf("log inválido: %v", err)
		}
		if entrada["request_id"] != "req-gateway-123" {
			t.Errorf("request_id = %v, esperaba req-gateway-123", entrada["request_id"])
		}
		if entrada["estado"] != float64(http.StatusOK) {
			t.Errorf("estado = %v, esperaba 200", entrada["estado"])
		}
	})

	t.Run("descarta X-Request-Id con saltos de línea y soporta logger nil", func(t *testing.T) {
		handler := NuevoMiddlewareRegistro(nil)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNoContent)
			w.WriteHeader(http.StatusInternalServerError)
		}))

		req := httptest.NewRequest(http.MethodDelete, "/api/productos/1", nil)
		req.Header.Set(EncabezadoRequestID, "malicioso\ninject")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		id := rec.Header().Get(EncabezadoRequestID)
		if id == "" || strings.ContainsAny(id, "\r\n") {
			t.Fatalf("X-Request-Id inválido: %q", id)
		}
		if rec.Code != http.StatusNoContent {
			t.Errorf("estado = %d, esperaba 204", rec.Code)
		}
	})

	t.Run("RequestIDDesdeContexto con contexto vacío", func(t *testing.T) {
		if id := RequestIDDesdeContexto(context.Background()); id != "" {
			t.Errorf("esperaba cadena vacía con contexto vacío, obtuve %q", id)
		}
	})
}
