package api

import (
	"log/slog"
	"net/http"
	"slices"

	"github.com/PINGESO-EJECU/ejecu-productos/apps/api/internal/autenticacion"
	"github.com/PINGESO-EJECU/ejecu-productos/apps/api/internal/sesion"
	"github.com/danielgtaylor/huma/v2"
)

// Permisos de Productos. Los GET de productos, catálogos e imágenes son
// públicos para que un invitado pueda navegar la tienda; las escrituras exigen
// productos:administrar.
const permisoAdministrar = "productos:administrar"

// credenciales guarda el JWT y el X-Request-Id de la request en el contexto,
// para que el middleware de autorización y otros servicios los tengan a mano.
func credenciales(ctx huma.Context, next func(huma.Context)) {
	requestID := RequestIDDesdeContexto(ctx.Context())
	if requestID == "" {
		requestID = ctx.Header(EncabezadoRequestID)
	}
	if requestID == "" {
		requestID = sesion.NuevoRequestID()
	}
	c := sesion.Credenciales{
		Token:     sesion.TokenDe(ctx.Header("Authorization"), ctx.Header("Cookie")),
		RequestID: requestID,
	}
	ctx.SetHeader(EncabezadoRequestID, requestID)
	next(huma.WithContext(ctx, sesion.Con(ctx.Context(), c)))
}

// autorizar exige el permiso que declara cada operación en `x-permiso`.
// Una operación sin `x-permiso` (GET públicos, /healthz, /readyz, docs y spec)
// pasa sin token. Sin token o con un token inválido responde 401; con un token
// válido que no trae el permiso, 403. Falla cerrada: sin validador, toda
// operación con `x-permiso` responde 401.
//
// Va después de credenciales (que lee el token) y del middleware de registro
// externo (para que los 401 y 403 también queden en el log). No cambia el
// contrato: 401, 403 y x-permiso ya están declarados en cada operación.
func autorizar(servidor huma.API, validador autenticacion.ValidadorToken) func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		permiso, _ := ctx.Operation().Extensions["x-permiso"].(string)
		if permiso == "" {
			next(ctx)
			return
		}
		c := sesion.De(ctx.Context())
		if validador == nil || c.Token == "" {
			_ = huma.WriteErr(servidor, ctx, http.StatusUnauthorized, "Sesión ausente o inválida")
			return
		}
		identidad, err := validador.Validar(ctx.Context(), c.Token)
		if err != nil {
			// El error de la librería dice por qué (firma, exp, aud...) sin incluir el token.
			slog.WarnContext(ctx.Context(), "JWT rechazado", "request_id", c.RequestID, "error", err)
			_ = huma.WriteErr(servidor, ctx, http.StatusUnauthorized, "Sesión ausente o inválida")
			return
		}
		if !slices.Contains(identidad.Permisos, permiso) {
			_ = huma.WriteErr(servidor, ctx, http.StatusForbidden, "Sin permiso para esta operación")
			return
		}
		c.Sujeto = identidad.Sujeto
		c.Permisos = identidad.Permisos
		next(huma.WithContext(ctx, sesion.Con(ctx.Context(), c)))
	}
}
