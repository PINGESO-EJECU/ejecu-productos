//go:build e2e

package e2e

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

// actualizar reescribe el golden con el reporte de esta corrida:
//
//	go test -tags e2e -count=1 ./e2e -actualizar
//
// Después se revisa el diff del golden antes de commitearlo.
var actualizar = flag.Bool("actualizar", false, "reescribe testdata/escenario.golden.md")

// Datos de la migración 00002_catalogo_inicial.sql.
const (
	deptoBEB     = "1b4e28ba-2fa1-11d2-883f-0016d3cca427"
	deptoHOG     = "2c4e28ba-2fa1-11d2-883f-0016d3cca428"
	catCafeteria = "7c9e6679-7425-40de-944b-e07fc1f90ae7"
	catCocina    = "16fd2706-8baf-433b-82eb-8c7fada847da"
)

const (
	// idInexistente tiene formato UUID válido pero no existe en la base.
	idInexistente = "00000000-0000-4000-8000-000000000000"
	// altasSimultaneas es cuántos POST salen al mismo tiempo al mismo departamento.
	altasSimultaneas = 20
)

// TestEscenarioProductos recorre el ciclo de vida de los productos con
// concurrencia, rechazos y estados intermedios, y compara un reporte
// determinista (sin ids ni fechas) con testdata/escenario.golden.md.
//
// Para confirmar que la prueba detecta fallas, se rompe a propósito una
// protección y se verifica que falla (ver docs/modos-de-falla.md).
func TestEscenarioProductos(t *testing.T) {
	reiniciarDatos(t)
	tokenAdmin = tokenDe(t, "admin")

	r := &reporte{}
	r.linea("# Escenario e2e: productos contra PostgreSQL real")

	catalogoInicial(t, r)
	idsPorSKU := altasConcurrentes(t, r)
	rechazosSinEfectos(t, r)
	actualizacionConEstadoFinal(t, r, idsPorSKU["BEB-000001"])
	bajaLogica(t, r, idsPorSKU["BEB-000001"])
	accesoPorToken(t, r)
	imagenDeProducto(t, r)
	catalogoDepartamentos(t, r)
	catalogoCategorias(t, r)

	compararConGolden(t, r.String())
}

// 1. Lo que dejó la migración: sin esto no se puede crear ningún producto.
func catalogoInicial(t *testing.T, r *reporte) {
	r.seccion("1. Catálogo inicial (migración 00002)")

	var cuerpo struct {
		Departamentos []struct {
			Codigo string `json:"codigo"`
			Nombre string `json:"nombre"`
		} `json:"departamentos"`
	}
	estado := pedirJSON(t, http.MethodGet, "/api/departamentos", nil, &cuerpo)
	r.linea("- GET /api/departamentos → %d", estado)

	sort.Slice(cuerpo.Departamentos, func(i, j int) bool {
		return cuerpo.Departamentos[i].Codigo < cuerpo.Departamentos[j].Codigo
	})
	for _, d := range cuerpo.Departamentos {
		r.linea("- %s · %s", d.Codigo, d.Nombre)
	}
}

// 2. Muchas altas al mismo tiempo en un departamento: el contador del SKU se
// bloquea dentro de la transacción, así que no hay repetidos ni huecos.
func altasConcurrentes(t *testing.T, r *reporte) map[string]string {
	r.seccion(fmt.Sprintf("2. %d altas simultáneas en BEB", altasSimultaneas))

	type resultado struct {
		estado int
		sku    string
		id     string
	}
	resultados := make([]resultado, altasSimultaneas)

	largada := make(chan struct{})
	var wg sync.WaitGroup
	for i := range altasSimultaneas {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-largada
			var p producto
			estado := pedirJSON(t, http.MethodPost, "/api/productos", map[string]any{
				"departamento_id": deptoBEB,
				"nombre":          fmt.Sprintf("Bebida %02d", i+1),
				"categoria_ids":   []string{catCafeteria},
				"costo_unitario":  1000,
				"tipo_impuesto":   "IVA",
				"permite_venta":   false,
			}, &p)
			resultados[i] = resultado{estado: estado, sku: p.SKU, id: p.ID}
		}()
	}
	close(largada) // salen todas juntas
	wg.Wait()

	estados := map[int]int{}
	idsPorSKU := map[string]string{}
	skus := make([]string, 0, altasSimultaneas)
	for _, res := range resultados {
		estados[res.estado]++
		if res.estado == http.StatusCreated {
			skus = append(skus, res.sku)
			idsPorSKU[res.sku] = res.id
		}
	}
	sort.Strings(skus)

	r.linea("- respuestas: %s", contarEstados(estados))
	r.linea("- SKU distintos: %d de %d", len(idsPorSKU), altasSimultaneas)
	if len(skus) > 0 {
		r.linea("- rango: %s … %s", skus[0], skus[len(skus)-1])
	}

	var problemas []string
	for i := range altasSimultaneas {
		esperado := fmt.Sprintf("BEB-%06d", i+1)
		if _, ok := idsPorSKU[esperado]; !ok {
			problemas = append(problemas, "falta "+esperado)
		}
	}
	if len(idsPorSKU) != len(skus) {
		problemas = append(problemas, "hay SKU repetidos")
	}
	if len(problemas) == 0 {
		r.linea("- repetidos o huecos: ninguno")
	} else {
		r.linea("- repetidos o huecos: %s", strings.Join(problemas, ", "))
		t.Errorf("las altas simultáneas rompieron el correlativo: %v", problemas)
	}

	// Otro departamento parte su propio correlativo.
	var hog producto
	estado := pedirJSON(t, http.MethodPost, "/api/productos", map[string]any{
		"departamento_id": deptoHOG,
		"nombre":          "Hervidor",
		"categoria_ids":   []string{catCocina},
		"costo_unitario":  15000,
		"precio_venta":    24990,
		"tipo_impuesto":   "IVA",
		"permite_venta":   true,
	}, &hog)
	r.linea("- alta en HOG → %d · %s", estado, hog.SKU)

	return idsPorSKU
}

// 3. Rechazos esperados. Ninguno debe consumir un correlativo: se verifica con
// la siguiente alta válida en BEB.
func rechazosSinEfectos(t *testing.T, r *reporte) {
	r.seccion("3. Rechazos esperados (RFC 9457)")

	base := func(cambios map[string]any) map[string]any {
		cuerpo := map[string]any{
			"departamento_id": deptoBEB,
			"nombre":          "Rechazado",
			"categoria_ids":   []string{catCafeteria},
			"costo_unitario":  1000,
			"tipo_impuesto":   "IVA",
			"permite_venta":   false,
		}
		for k, v := range cambios {
			cuerpo[k] = v
		}
		return cuerpo
	}

	casos := []struct {
		nombre string
		cuerpo map[string]any
	}{
		{"departamento inexistente", base(map[string]any{"departamento_id": idInexistente})},
		{"segunda categoría inexistente", base(map[string]any{"categoria_ids": []string{catCafeteria, idInexistente}})},
		{"a la venta sin precio", base(map[string]any{"permite_venta": true})},
		{"SKU enviado por el cliente", base(map[string]any{"sku": "BEB-999999"})},
		{"costo negativo", base(map[string]any{"costo_unitario": -1})},
	}
	for _, c := range casos {
		var p problema
		estado := pedirJSON(t, http.MethodPost, "/api/productos", c.cuerpo, &p)
		r.linea("- %s → %d%s", c.nombre, estado, p.ubicaciones())
		if estado != http.StatusUnprocessableEntity {
			t.Errorf("%s: se esperaba 422 y llegó %d", c.nombre, estado)
		}
	}

	var siguiente producto
	estado := pedirJSON(t, http.MethodPost, "/api/productos", base(map[string]any{"nombre": "Después de los rechazos"}), &siguiente)
	r.linea("- siguiente alta válida en BEB → %d · %s", estado, siguiente.SKU)
	esperado := fmt.Sprintf("BEB-%06d", altasSimultaneas+1)
	if siguiente.SKU != esperado {
		t.Errorf("un rechazo consumió correlativo: se esperaba %s y llegó %s", esperado, siguiente.SKU)
	}
}

// 4. PATCH valida el estado final, no solo los campos enviados, y dos PATCH
// simultáneos sobre el mismo producto no se pisan (SELECT ... FOR UPDATE).
func actualizacionConEstadoFinal(t *testing.T, r *reporte, id string) {
	r.seccion("4. Actualización sobre BEB-000001")
	ruta := "/api/productos/" + id

	var p problema
	estado := pedirJSON(t, http.MethodPatch, ruta, map[string]any{"permite_venta": true}, &p)
	r.linea("- poner a la venta sin precio → %d%s", estado, p.ubicaciones())

	// El nombre se fija aquí: cuál de las 20 altas quedó con BEB-000001 depende
	// del orden de llegada, y el reporte no puede depender de eso.
	var actualizado producto
	estado = pedirJSON(t, http.MethodPatch, ruta, map[string]any{"nombre": "Bebida inicial", "permite_venta": true, "precio_venta": 1500}, &actualizado)
	r.linea("- renombrar y poner a la venta con precio 1500 → %d · %s", estado, actualizado.resumen())

	// Dos cambios distintos al mismo tiempo: ninguno debe perderse.
	cambios := []map[string]any{
		{"nombre": "Bebida renombrada"},
		{"precio_venta": 2500},
	}
	estados := make([]int, len(cambios))
	largada := make(chan struct{})
	var wg sync.WaitGroup
	for i, cambio := range cambios {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-largada
			estados[i] = pedirJSON(t, http.MethodPatch, ruta, cambio, nil)
		}()
	}
	close(largada)
	wg.Wait()

	var final producto
	pedirJSON(t, http.MethodGet, ruta, nil, &final)
	r.linea("- dos PATCH simultáneos (nombre y precio) → %d y %d · %s", estados[0], estados[1], final.resumen())
	if final.Nombre != "Bebida renombrada" || final.PrecioVenta == nil || *final.PrecioVenta != 2500 {
		t.Errorf("un PATCH simultáneo se perdió: %s", final.resumen())
	}

	// precio_venta: null se ignora: no borra el precio.
	var conNull producto
	estado = pedirJSON(t, http.MethodPatch, ruta, map[string]any{"precio_venta": nil}, &conNull)
	r.linea("- precio_venta null → %d · %s", estado, conNull.resumen())
}

// 5. DELETE es una baja lógica e idempotente: el producto deja de verse, pero
// la fila queda porque otros servicios pueden referenciarlo.
func bajaLogica(t *testing.T, r *reporte, id string) {
	r.seccion("5. Baja lógica de BEB-000001")
	ruta := "/api/productos/" + id

	r.linea("- DELETE → %d", pedirJSON(t, http.MethodDelete, ruta, nil, nil))
	r.linea("- GET después del DELETE → %d", pedirJSON(t, http.MethodGet, ruta, nil, nil))
	r.linea("- segundo DELETE → %d", pedirJSON(t, http.MethodDelete, ruta, nil, nil))

	var lista struct {
		Total int `json:"total"`
	}
	pedirJSON(t, http.MethodGet, "/api/productos", nil, &lista)
	r.linea("- productos activos listados: %d", lista.Total)
}

// compararConGolden falla si el reporte cambió respecto del golden commiteado.
func compararConGolden(t *testing.T, obtenido string) {
	t.Helper()
	ruta := filepath.Join("testdata", "escenario.golden.md")

	if *actualizar {
		if err := os.MkdirAll(filepath.Dir(ruta), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(ruta, []byte(obtenido), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("golden actualizado: %s", ruta)
		return
	}

	esperado, err := os.ReadFile(ruta)
	if err != nil {
		t.Fatalf("no se pudo leer %s (genéralo con -actualizar): %v", ruta, err)
	}
	if string(esperado) != obtenido {
		t.Errorf("el reporte no coincide con %s\n--- esperado\n%s\n--- obtenido\n%s", ruta, esperado, obtenido)
	}
}

// --- Tipos y ayudantes ---

type producto struct {
	ID           string `json:"id"`
	SKU          string `json:"sku"`
	Nombre       string `json:"nombre"`
	PrecioVenta  *int64 `json:"precio_venta"`
	PermiteVenta bool   `json:"permite_venta"`
}

// resumen describe el producto sin ids ni fechas.
func (p producto) resumen() string {
	precio := "sin precio"
	if p.PrecioVenta != nil {
		precio = fmt.Sprintf("precio %d", *p.PrecioVenta)
	}
	return fmt.Sprintf("%s · %q · %s · a la venta: %t", p.SKU, p.Nombre, precio, p.PermiteVenta)
}

// problema es la parte del cuerpo RFC 9457 que interesa al reporte.
type problema struct {
	Errors []struct {
		Location string `json:"location"`
	} `json:"errors"`
}

func (p problema) ubicaciones() string {
	if len(p.Errors) == 0 {
		return ""
	}
	lugares := make([]string, 0, len(p.Errors))
	for _, e := range p.Errors {
		lugares = append(lugares, e.Location)
	}
	sort.Strings(lugares)
	return " en " + strings.Join(lugares, ", ")
}

var cliente = &http.Client{Timeout: 10 * time.Second}

// tokenAdmin es el token con productos:administrar que usan las escrituras del
// escenario. Se firma al inicio de TestEscenarioProductos.
var tokenAdmin string

// pedirJSON hace una petición como administrador: las escrituras llevan
// tokenAdmin y los GET van sin token, porque son públicos.
func pedirJSON(t *testing.T, metodo, ruta string, cuerpo any, destino any) int {
	t.Helper()
	token := ""
	if metodo != http.MethodGet {
		token = tokenAdmin
	}
	return pedirComo(t, token, metodo, ruta, cuerpo, destino)
}

// pedirComo hace una petición con el token indicado ("" = sin token),
// decodifica la respuesta en destino (si no es nil y hay cuerpo) y devuelve el
// código de estado.
func pedirComo(t *testing.T, token, metodo, ruta string, cuerpo any, destino any) int {
	t.Helper()

	var lector io.Reader
	if cuerpo != nil {
		datos, err := json.Marshal(cuerpo)
		if err != nil {
			t.Errorf("no se pudo serializar el cuerpo: %v", err)
			return 0
		}
		lector = bytes.NewReader(datos)
	}

	req, err := http.NewRequest(metodo, urlAPI+ruta, lector)
	if err != nil {
		t.Errorf("petición inválida: %v", err)
		return 0
	}
	if cuerpo != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := cliente.Do(req)
	if err != nil {
		t.Errorf("%s %s: %v", metodo, ruta, err)
		return 0
	}
	defer func() { _ = resp.Body.Close() }()

	datos, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Errorf("%s %s: no se pudo leer la respuesta: %v", metodo, ruta, err)
		return resp.StatusCode
	}
	if destino != nil && len(datos) > 0 {
		if err := json.Unmarshal(datos, destino); err != nil {
			t.Errorf("%s %s: respuesta no es JSON válido: %v\n%s", metodo, ruta, err, datos)
		}
	}
	return resp.StatusCode
}

// contarEstados resume un conteo de códigos como "201 × 20".
func contarEstados(estados map[int]int) string {
	codigos := make([]int, 0, len(estados))
	for codigo := range estados {
		codigos = append(codigos, codigo)
	}
	sort.Ints(codigos)

	partes := make([]string, 0, len(codigos))
	for _, codigo := range codigos {
		partes = append(partes, fmt.Sprintf("%d × %d", codigo, estados[codigo]))
	}
	return strings.Join(partes, ", ")
}

// reporte acumula las líneas del resultado en Markdown.
type reporte struct {
	b strings.Builder
}

func (r *reporte) linea(formato string, args ...any) {
	fmt.Fprintf(&r.b, formato+"\n", args...)
}

func (r *reporte) seccion(titulo string) {
	r.b.WriteString("\n## " + titulo + "\n\n")
}

func (r *reporte) String() string {
	return r.b.String()
}
