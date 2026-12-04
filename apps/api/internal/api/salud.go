package api

import (
	"context"
	"net/http"
	"time"
)

const timeoutReadyz = 2 * time.Second

// Pinger representa una dependencia verificable mediante Ping con contexto,
// como *pgxpool.Pool.
type Pinger interface {
	Ping(context.Context) error
}

// NuevoHealthz devuelve el handler de liveness para GET /healthz.
func NuevoHealthz() http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		escribirEstadoSalud(w, http.StatusOK, `{"estado":"ok"}`+"\n")
	}
}

// NuevoReadyz devuelve el handler de readiness para GET /readyz. Responde 200
// si la base contesta dentro del timeout y 503 en caso contrario.
func NuevoReadyz(db Pinger) http.HandlerFunc {
	return nuevoReadyzConTimeout(db, timeoutReadyz)
}

func nuevoReadyzConTimeout(db Pinger, timeout time.Duration) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if db == nil {
			escribirEstadoSalud(w, http.StatusServiceUnavailable, `{"estado":"no_disponible"}`+"\n")
			return
		}

		ctx, cancelar := context.WithTimeout(r.Context(), timeout)
		defer cancelar()

		if err := db.Ping(ctx); err != nil {
			escribirEstadoSalud(w, http.StatusServiceUnavailable, `{"estado":"no_disponible"}`+"\n")
			return
		}

		escribirEstadoSalud(w, http.StatusOK, `{"estado":"ok"}`+"\n")
	}
}

func escribirEstadoSalud(w http.ResponseWriter, codigo int, cuerpo string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(codigo)
	_, _ = w.Write([]byte(cuerpo))
}
