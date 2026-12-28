//go:build e2e

package e2e

import (
	"net/http"
	"testing"
	"time"

	"github.com/PINGESO-EJECU/ejecu-productos/apps/api/internal/autenticacion/emisorprueba"
)

// 6. Las escrituras exigen un token válido con productos:administrar, y los GET
// son públicos. Además del código de respuesta, se verifica que un intento
// rechazado no deja efectos: ni datos cambiados ni correlativos consumidos.
func accesoPorToken(t *testing.T, r *reporte) {
	r.seccion("6. Acceso según el token")

	// El producto que los tokens rechazados intentan cambiar y borrar.
	alta := map[string]any{
		"departamento_id": deptoBEB,
		"nombre":          "Protegido",
		"categoria_ids":   []string{catCafeteria},
		"costo_unitario":  1000,
		"tipo_impuesto":   "IVA",
		"permite_venta":   false,
	}
	var protegido producto
	estado := pedirJSON(t, http.MethodPost, "/api/productos", alta, &protegido)
	r.linea("- alta como admin → %d · %s", estado, protegido.SKU)

	rutaProducto := "/api/productos/" + protegido.ID
	escrituras := []struct {
		metodo string
		ruta   string
		cuerpo any
	}{
		{http.MethodPost, "/api/productos", alta},
		{http.MethodPatch, rutaProducto, map[string]any{"nombre": "Alterado"}},
		{http.MethodDelete, rutaProducto, nil},
		{http.MethodPost, rutaProducto + "/imagen", nil},
		{http.MethodDelete, rutaProducto + "/imagen", nil},
		{http.MethodPost, "/api/departamentos", map[string]any{"codigo": "INT", "nombre": "Intruso"}},
		{http.MethodPatch, "/api/departamentos/" + deptoHOG, map[string]any{"nombre": "Alterado"}},
		{http.MethodDelete, "/api/departamentos/" + deptoHOG, nil},
		{http.MethodPost, "/api/categorias", map[string]any{"nombre": "Intrusa"}},
		{http.MethodPatch, "/api/categorias/" + catCocina, map[string]any{"nombre": "Alterada"}},
		{http.MethodDelete, "/api/categorias/" + catCocina, nil},
	}

	// 401: no se sabe quién es. 403: se sabe quién es, pero no tiene permiso.
	for _, c := range tokensRechazados(t) {
		estados := map[int]int{}
		for _, e := range escrituras {
			estado := pedirComo(t, c.token, e.metodo, e.ruta, e.cuerpo, nil)
			estados[estado]++
			if estado != c.esperado {
				t.Errorf("%s: %s %s: se esperaba %d y llegó %d", c.nombre, e.metodo, e.ruta, c.esperado, estado)
			}
		}
		r.linea("- %s: escrituras → %s", c.nombre, contarEstados(estados))
	}

	lecturas := []string{
		"/api/productos",
		rutaProducto,
		"/api/departamentos",
		"/api/departamentos/" + deptoHOG,
		"/api/categorias",
		"/api/categorias/" + catCocina,
	}
	estados := map[int]int{}
	for _, ruta := range lecturas {
		estadoLectura := pedirComo(t, "", http.MethodGet, ruta, nil, nil)
		estados[estadoLectura]++
		if estadoLectura != http.StatusOK {
			t.Errorf("GET %s sin token: se esperaba 200 y llegó %d", ruta, estadoLectura)
		}
	}
	r.linea("- lecturas sin token → %s", contarEstados(estados))

	// Después de todos los rechazos, nada cambió.
	var final producto
	estado = pedirJSON(t, http.MethodGet, rutaProducto, nil, &final)
	r.linea("- el producto sigue igual → %d · %s", estado, final.resumen())

	estadoImagen := leerImagen(t, urlAPI+rutaProducto+"/imagen", "").estado
	r.linea("- imagen del producto → %d", estadoImagen)
	if estadoImagen != http.StatusNotFound {
		t.Errorf("los rechazos de acceso no deben crear imagen: se esperaba 404 y llegó %d", estadoImagen)
	}

	var totales struct {
		Total int `json:"total"`
	}
	pedirJSON(t, http.MethodGet, "/api/departamentos", nil, &totales)
	r.linea("- departamentos: %d", totales.Total)
	pedirJSON(t, http.MethodGet, "/api/categorias", nil, &totales)
	r.linea("- categorías: %d", totales.Total)

	var siguiente producto
	estado = pedirJSON(t, http.MethodPost, "/api/productos", alta, &siguiente)
	r.linea("- siguiente alta como admin → %d · %s", estado, siguiente.SKU)
}

// tokenRechazado es un token que no permite escribir y el código que le toca.
type tokenRechazado struct {
	nombre   string
	token    string
	esperado int
}

// tokensRechazados firma un token por cada motivo de rechazo.
func tokensRechazados(t *testing.T) []tokenRechazado {
	t.Helper()

	// Mismo emisor (iss), pero con una llave que la API no conoce: es lo que
	// tendría alguien que intenta falsificar un token de administrador.
	impostor, err := emisorprueba.Nuevo(emisorE2E)
	if err != nil {
		t.Fatalf("no se pudo crear el emisor impostor: %v", err)
	}

	admin := emisorprueba.Sujetos["admin"]
	permisosAdmin := emisorprueba.Perfiles["admin"]
	firmar := func(e *emisorprueba.Emisor, audiencia string, permisos []string, vence time.Duration) string {
		t.Helper()
		token, err := e.Token(admin, audiencia, permisos, vence)
		if err != nil {
			t.Fatalf("no se pudo firmar el token: %v", err)
		}
		return token
	}

	return []tokenRechazado{
		{"sin token", "", http.StatusUnauthorized},
		{"token expirado", firmar(emisor, audienciaE2E, permisosAdmin, -time.Minute), http.StatusUnauthorized},
		{"firma de otra llave", firmar(impostor, audienciaE2E, permisosAdmin, time.Hour), http.StatusUnauthorized},
		{"token de otra audiencia", firmar(emisor, "otro-servicio", permisosAdmin, time.Hour), http.StatusUnauthorized},
		{"token sin permisos", tokenDe(t, "sin-permisos"), http.StatusForbidden},
		{"token con otro permiso", firmar(emisor, audienciaE2E, []string{"catalogo:operar"}, time.Hour), http.StatusForbidden},
	}
}
