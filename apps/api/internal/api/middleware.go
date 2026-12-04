package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

// EncabezadoRequestID es el nombre del encabezado HTTP usado para correlación.
const EncabezadoRequestID = "X-Request-Id"

type claveContexto string

const claveRequestID claveContexto = "request_id"

// RequestIDDesdeContexto devuelve el identificador de correlación guardado en
// el contexto por el middleware de registro, o cadena vacía si no existe.
func RequestIDDesdeContexto(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	id, _ := ctx.Value(claveRequestID).(string)
	return id
}

// NuevoMiddlewareRegistro envuelve un handler HTTP para propagar X-Request-Id
// en el encabezado de respuesta y registrar cada petición en JSON mediante slog.
// Se espera que logger incluya los atributos servicio y version desde main.
func NuevoMiddlewareRegistro(logger *slog.Logger) func(http.Handler) http.Handler {
	if logger == nil {
		logger = slog.Default()
	}

	return func(siguiente http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			inicio := time.Now()
			requestID := resolverRequestID(r.Header.Get(EncabezadoRequestID))

			w.Header().Set(EncabezadoRequestID, requestID)
			ctx := context.WithValue(r.Context(), claveRequestID, requestID)
			registrador := &registradorRespuesta{
				ResponseWriter: w,
				estado:         http.StatusOK,
			}

			siguiente.ServeHTTP(registrador, r.WithContext(ctx))

			logger.InfoContext(ctx, "peticion HTTP",
				slog.String("request_id", requestID),
				slog.String("metodo", r.Method),
				slog.String("ruta", r.URL.Path),
				slog.Int("estado", registrador.estado),
				slog.Int64("duracion_ms", time.Since(inicio).Milliseconds()),
			)
		})
	}
}

func resolverRequestID(entrante string) string {
	limpio := strings.TrimSpace(entrante)
	if limpio == "" || strings.ContainsAny(limpio, "\r\n") {
		return generarRequestID()
	}
	return limpio
}

func generarRequestID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "req-fallback"
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	h := hex.EncodeToString(b[:])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
}

type registradorRespuesta struct {
	http.ResponseWriter
	estado  int
	escrito bool
}

func (r *registradorRespuesta) WriteHeader(codigo int) {
	if r.escrito {
		return
	}
	r.estado = codigo
	r.escrito = true
	r.ResponseWriter.WriteHeader(codigo)
}

func (r *registradorRespuesta) Write(datos []byte) (int, error) {
	if !r.escrito {
		r.WriteHeader(http.StatusOK)
	}
	return r.ResponseWriter.Write(datos)
}

// Unwrap permite que http.ResponseController acceda al ResponseWriter original.
func (r *registradorRespuesta) Unwrap() http.ResponseWriter {
	return r.ResponseWriter
}
