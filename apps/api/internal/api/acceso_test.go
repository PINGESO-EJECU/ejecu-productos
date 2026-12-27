package api

import (
	"bytes"
	"context"

	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/PINGESO-EJECU/ejecu-productos/apps/api/internal/autenticacion"
	"github.com/PINGESO-EJECU/ejecu-productos/apps/api/internal/autenticacion/emisorprueba"
)

const (
	emisorPrueba    = "http://identidad.test"
	audienciaPrueba = "productos"
	productoDemoID  = "3fa85f64-5717-4562-b3fc-2c963f66afa6"
	tokenAdmin      = "token-admin-prueba"
)

// validadorPermisivo permite que los tests funcionales de productos/imágenes
// se concentren en el CRUD. La matriz de acceso real usa identidadDePrueba.
type validadorPermisivo struct{}

func (validadorPermisivo) Validar(context.Context, string) (autenticacion.Identidad, error) {
	return autenticacion.Identidad{
		Sujeto:   "00000000-0000-4000-8000-000000000001",
		Permisos: []string{permisoAdministrar},
	}, nil
}

// identidadDePrueba sirve un JWKS con httptest, como el servicio de Identidad, y
// devuelve el emisor de tokens y un validador real que lo consulta.
func identidadDePrueba(t *testing.T) (*emisorprueba.Emisor, *autenticacion.Validador) {
	t.Helper()
	emisor, err := emisorprueba.Nuevo(emisorPrueba)
	if err != nil {
		t.Fatal(err)
	}
	jwks := httptest.NewServer(emisor)
	t.Cleanup(jwks.Close)
	ctx, cancelar := context.WithCancel(context.Background())
	t.Cleanup(cancelar)
	validador, err := autenticacion.Nuevo(ctx, jwks.URL, emisorPrueba, audienciaPrueba)
	if err != nil {
		t.Fatal(err)
	}
	return emisor, validador
}

func nuevoMuxConValidador(t *testing.T, validador autenticacion.ValidadorToken) *http.ServeMux {
	t.Helper()
	mux := http.NewServeMux()
	api := NuevaAPI(mux, "test", "test")
	Registrar(api, NuevosManejadoresProductos(), validador)
	return mux
}

func pedirCon(t *testing.T, mux *http.ServeMux, metodo, ruta, token, cuerpo string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(metodo, ruta, strings.NewReader(cuerpo))
	if cuerpo != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func pedirConCookie(t *testing.T, mux *http.ServeMux, metodo, ruta, token, cuerpo string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(metodo, ruta, strings.NewReader(cuerpo))
	if cuerpo != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	req.AddCookie(&http.Cookie{Name: "sesion", Value: token})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func subirImagenConToken(t *testing.T, mux *http.ServeMux, productoID, token string) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	parte, err := writer.CreateFormFile("archivo", "imagen.bin")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parte.Write(imagenDePruebaAPI(t, "png")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/productos/"+productoID+"/imagen", &buf)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func TestAccesoPublicoInvitado(t *testing.T) {
	emisor, validador := identidadDePrueba(t)
	mux := nuevoMuxConValidador(t, validador)

	for _, ruta := range []string{
		"/api/productos",
		"/api/departamentos",
		"/api/departamentos/" + departamentoBebidas,
		"/api/categorias",
		"/api/categorias/" + categoriaBebidas,
		"/api/productos/" + productoDemoID,
	} {
		rec := pedirCon(t, mux, http.MethodGet, ruta, "", "")
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s sin token: esperaba 200, obtuve %d: %s", ruta, rec.Code, rec.Body.String())
		}
	}

	// La imagen también es pública: primero se sube con admin y luego se lee sin token.
	admin := firmar(t, emisor, "admin")
	muxImagen := nuevoMuxConValidador(t, validador)
	if rec := subirImagenConToken(t, muxImagen, productoDemoID, admin); rec.Code != http.StatusOK {
		t.Fatalf("subir imagen como admin: esperaba 200, obtuve %d: %s", rec.Code, rec.Body.String())
	}
	rec := pedirCon(t, muxImagen, http.MethodGet, "/api/productos/"+productoDemoID+"/imagen", "", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET imagen sin token: esperaba 200, obtuve %d: %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("content-type inesperado: %q", rec.Header().Get("Content-Type"))
	}
}

func TestAccesoEscrituras(t *testing.T) {
	emisor, validador := identidadDePrueba(t)
	otraLlave, err := emisorprueba.Nuevo(emisorPrueba)
	if err != nil {
		t.Fatal(err)
	}

	firmarCon := func(token string, err error) string {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	tokens := map[string]string{
		"admin":               firmar(t, emisor, "admin"),
		"otro permiso":        firmarCon(emisor.Token(emisorprueba.Sujetos["sin-permisos"], audienciaPrueba, []string{"catalogo:operar"}, time.Hour)),
		"sin-permisos":        firmar(t, emisor, "sin-permisos"),
		"sin token":           "",
		"token expirado":      firmarCon(emisor.Token(emisorprueba.Sujetos["admin"], audienciaPrueba, emisorprueba.Perfiles["admin"], -time.Minute)),
		"firma de otra llave": firmarCon(otraLlave.TokenDePerfil("admin", audienciaPrueba)),
		"otra audiencia":      firmarCon(emisor.Token(emisorprueba.Sujetos["admin"], "otro-servicio", emisorprueba.Perfiles["admin"], time.Hour)),
		"no es un JWT":        "abc.def.ghi",
	}

	casos := []struct {
		nombre         string
		peticion       func(mux *http.ServeMux, token string) *httptest.ResponseRecorder
		estadoAdmin    int
		estadoDenegado int
	}{
		{
			nombre: "POST /api/productos",
			peticion: func(mux *http.ServeMux, token string) *httptest.ResponseRecorder {
				return pedirCon(t, mux, http.MethodPost, "/api/productos", token, cuerpoCreacion(departamentoBebidas, ""))
			},
			estadoAdmin: http.StatusCreated, estadoDenegado: http.StatusForbidden,
		},
		{
			nombre: "PATCH /api/productos/{id}",
			peticion: func(mux *http.ServeMux, token string) *httptest.ResponseRecorder {
				return pedirCon(t, mux, http.MethodPatch, "/api/productos/"+productoDemoID, token, `{"nombre":"Café nuevo"}`)
			},
			estadoAdmin: http.StatusOK, estadoDenegado: http.StatusForbidden,
		},
		{
			nombre: "DELETE /api/productos/{id}",
			peticion: func(mux *http.ServeMux, token string) *httptest.ResponseRecorder {
				return pedirCon(t, mux, http.MethodDelete, "/api/productos/"+productoDemoID, token, "")
			},
			estadoAdmin: http.StatusNoContent, estadoDenegado: http.StatusForbidden,
		},
		{
			nombre: "POST /api/productos/{id}/imagen",
			peticion: func(mux *http.ServeMux, token string) *httptest.ResponseRecorder {
				return subirImagenConToken(t, mux, productoDemoID, token)
			},
			estadoAdmin: http.StatusOK, estadoDenegado: http.StatusForbidden,
		},
		{
			nombre: "DELETE /api/productos/{id}/imagen",
			peticion: func(mux *http.ServeMux, token string) *httptest.ResponseRecorder {
				return pedirCon(t, mux, http.MethodDelete, "/api/productos/"+productoDemoID+"/imagen", token, "")
			},
			estadoAdmin: http.StatusNoContent, estadoDenegado: http.StatusForbidden,
		},
		{
			nombre: "POST /api/departamentos",
			peticion: func(mux *http.ServeMux, token string) *httptest.ResponseRecorder {
				return pedirCon(t, mux, http.MethodPost, "/api/departamentos", token, `{"codigo":"LIM","nombre":"Limpieza"}`)
			},
			estadoAdmin: http.StatusCreated, estadoDenegado: http.StatusForbidden,
		},
		{
			nombre: "PATCH /api/departamentos/{id}",
			peticion: func(mux *http.ServeMux, token string) *httptest.ResponseRecorder {
				return pedirCon(t, mux, http.MethodPatch, "/api/departamentos/"+departamentoBebidas, token, `{"nombre":"Bebidas"}`)
			},
			estadoAdmin: http.StatusOK, estadoDenegado: http.StatusForbidden,
		},
		{
			nombre: "POST /api/categorias",
			peticion: func(mux *http.ServeMux, token string) *httptest.ResponseRecorder {
				return pedirCon(t, mux, http.MethodPost, "/api/categorias", token, `{"nombre":"Labiales"}`)
			},
			estadoAdmin: http.StatusCreated, estadoDenegado: http.StatusForbidden,
		},
		{
			nombre: "PATCH /api/categorias/{id}",
			peticion: func(mux *http.ServeMux, token string) *httptest.ResponseRecorder {
				return pedirCon(t, mux, http.MethodPatch, "/api/categorias/"+categoriaBebidas, token, `{"nombre":"Cafetería"}`)
			},
			estadoAdmin: http.StatusOK, estadoDenegado: http.StatusForbidden,
		},
	}

	for perfil, token := range tokens {
		for _, caso := range casos {
			t.Run(perfil+" "+caso.nombre, func(t *testing.T) {
				mux := nuevoMuxConValidador(t, validador)
				rec := caso.peticion(mux, token)
				esperado := caso.estadoDenegado
				switch perfil {
				case "admin":
					esperado = caso.estadoAdmin
				case "sin token", "token expirado", "firma de otra llave", "otra audiencia", "no es un JWT":
					esperado = http.StatusUnauthorized
				}
				if rec.Code != esperado {
					t.Fatalf("esperaba %d, obtuve %d: %s", esperado, rec.Code, rec.Body.String())
				}
				if rec.Code >= 400 && !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/problem+json") {
					t.Fatalf("el %d debe ser problem+json, Content-Type %q", rec.Code, rec.Header().Get("Content-Type"))
				}
			})
		}
	}
}

func TestAccesoPorCookie(t *testing.T) {
	emisor, validador := identidadDePrueba(t)
	mux := nuevoMuxConValidador(t, validador)
	admin := firmar(t, emisor, "admin")
	rec := pedirConCookie(t, mux, http.MethodPost, "/api/productos", admin, cuerpoCreacion(departamentoBebidas, ""))
	if rec.Code != http.StatusCreated {
		t.Fatalf("cookie sesion: esperaba 201, obtuve %d: %s", rec.Code, rec.Body.String())
	}
}

func TestAccesoFallaCerradaSinValidador(t *testing.T) {
	mux := nuevoMuxConValidador(t, nil)
	rec := pedirCon(t, mux, http.MethodPost, "/api/productos", "lo-que-sea", cuerpoCreacion(departamentoBebidas, ""))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("esperaba 401 sin validador, obtuve %d: %s", rec.Code, rec.Body.String())
	}
	// Los GET públicos siguen funcionando aunque no haya validador de auth.
	rec = pedirCon(t, mux, http.MethodGet, "/api/productos", "", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET público sin validador: esperaba 200, obtuve %d", rec.Code)
	}
}

func TestAccesoConJWKSCaidoResponde401(t *testing.T) {
	emisor, err := emisorprueba.Nuevo(emisorPrueba)
	if err != nil {
		t.Fatal(err)
	}
	validador, err := autenticacion.Nuevo(context.Background(), "http://127.0.0.1:1/jwks.json", emisorPrueba, audienciaPrueba)
	if err != nil {
		t.Fatalf("un JWKS caído no debe impedir arrancar: %v", err)
	}
	mux := nuevoMuxConValidador(t, validador)
	admin := firmar(t, emisor, "admin")
	rec := pedirCon(t, mux, http.MethodPost, "/api/productos", admin, cuerpoCreacion(departamentoBebidas, ""))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("esperaba 401 con JWKS caído, obtuve %d: %s", rec.Code, rec.Body.String())
	}
}

func TestContratoDeclaraSeguridadYPermisos(t *testing.T) {
	mux := http.NewServeMux()
	api := NuevaAPI(mux, "test", "test")
	Registrar(api, NuevosManejadoresProductos(), nil)
	doc := api.OpenAPI()
	if doc.Components.SecuritySchemes["cookieAuth"] == nil || doc.Components.SecuritySchemes["bearerAuth"] == nil {
		t.Fatal("faltan los securitySchemes cookieAuth/bearerAuth")
	}

	operacionesPorRuta := map[string]map[string]bool{
		"/api/productos":             {http.MethodGet: false, http.MethodPost: true},
		"/api/productos/{id}":        {http.MethodGet: false, http.MethodPatch: true, http.MethodDelete: true},
		"/api/productos/{id}/imagen": {http.MethodGet: false, http.MethodPost: true, http.MethodDelete: true},
		"/api/departamentos":         {http.MethodGet: false, http.MethodPost: true},
		"/api/departamentos/{id}":    {http.MethodGet: false, http.MethodPatch: true, http.MethodDelete: true},
		"/api/categorias":            {http.MethodGet: false, http.MethodPost: true},
		"/api/categorias/{id}":       {http.MethodGet: false, http.MethodPatch: true, http.MethodDelete: true},
	}

	for ruta, metodos := range operacionesPorRuta {
		item := doc.Paths[ruta]
		if item == nil {
			t.Fatalf("falta ruta %s en OpenAPI", ruta)
		}
		for metodo, debeProteger := range metodos {
			op := item.Get
			switch metodo {
			case http.MethodPost:
				op = item.Post
			case http.MethodPatch:
				op = item.Patch
			case http.MethodDelete:
				op = item.Delete
			}
			if op == nil {
				t.Fatalf("falta operación %s %s en OpenAPI", metodo, ruta)
			}
			permiso := op.Extensions["x-permiso"]
			if debeProteger {
				if permiso != permisoAdministrar {
					t.Errorf("%s %s: x-permiso = %v, esperaba %q", metodo, ruta, permiso, permisoAdministrar)
				}
				if op.Responses["401"] == nil || op.Responses["403"] == nil {
					t.Errorf("%s %s: debe declarar respuestas 401 y 403", metodo, ruta)
				}
			} else if permiso != nil {
				t.Errorf("%s %s debe ser público, x-permiso = %v", metodo, ruta, permiso)
			}
		}
	}
}

func firmar(t *testing.T, emisor *emisorprueba.Emisor, perfil string) string {
	t.Helper()
	token, err := emisor.TokenDePerfil(perfil, audienciaPrueba)
	if err != nil {
		t.Fatal(err)
	}
	return token
}
