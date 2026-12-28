//go:build e2e

package e2e

import (
	"net/http"
	"sync"
	"testing"
)

// categoriasSimultaneas es cuántos POST salen al mismo tiempo con el mismo
// nombre de categoría.
const categoriasSimultaneas = 10

// 8. El código del departamento es el prefijo del SKU: es único y no cambia. Un
// departamento con productos no se puede borrar, aunque estén dados de baja,
// porque sus SKU siguen existiendo.
func catalogoDepartamentos(t *testing.T, r *reporte) {
	r.seccion("8. Departamentos")
	const ruta = "/api/departamentos"

	var lim departamento
	estado := pedirJSON(t, http.MethodPost, ruta, map[string]any{"codigo": "LIM", "nombre": "  Limpieza  "}, &lim)
	r.linea("- crear LIM con espacios alrededor del nombre → %d · %s · %q", estado, lim.Codigo, lim.Nombre)
	rutaLIM := ruta + "/" + lim.ID

	rechazos := []struct {
		nombre string
		metodo string
		ruta   string
		cuerpo map[string]any
	}{
		{"código repetido", http.MethodPost, ruta, map[string]any{"codigo": "LIM", "nombre": "Otro"}},
		{"código en minúsculas", http.MethodPost, ruta, map[string]any{"codigo": "lim", "nombre": "Otro"}},
		{"nombre con solo espacios", http.MethodPost, ruta, map[string]any{"codigo": "ESP", "nombre": "   "}},
		{"cambiar el código", http.MethodPatch, rutaLIM, map[string]any{"codigo": "ASE"}},
	}
	for _, c := range rechazos {
		var p problema
		estado := pedirJSON(t, c.metodo, c.ruta, c.cuerpo, &p)
		r.linea("- %s → %d%s", c.nombre, estado, p.ubicaciones())
		if estado != http.StatusUnprocessableEntity {
			t.Errorf("%s: se esperaba 422 y llegó %d", c.nombre, estado)
		}
	}

	// Un departamento nuevo parte su propio correlativo.
	var primero producto
	estado = pedirJSON(t, http.MethodPost, "/api/productos", map[string]any{
		"departamento_id": lim.ID,
		"nombre":          "Cloro",
		"categoria_ids":   []string{catCocina},
		"costo_unitario":  1000,
		"tipo_impuesto":   "IVA",
		"permite_venta":   false,
	}, &primero)
	r.linea("- primer producto → %d · %s", estado, primero.SKU)

	estado = pedirJSON(t, http.MethodPatch, rutaLIM, map[string]any{"nombre": "Aseo"}, &lim)
	r.linea("- renombrar → %d · %s · %q", estado, lim.Codigo, lim.Nombre)

	r.linea("- borrar con un producto activo → %d", pedirJSON(t, http.MethodDelete, rutaLIM, nil, nil))
	r.linea("- dar de baja el producto → %d", pedirJSON(t, http.MethodDelete, "/api/productos/"+primero.ID, nil, nil))
	r.linea("- borrar con el producto dado de baja → %d", pedirJSON(t, http.MethodDelete, rutaLIM, nil, nil))

	var vacio departamento
	pedirJSON(t, http.MethodPost, ruta, map[string]any{"codigo": "TMP", "nombre": "Temporal"}, &vacio)
	rutaVacio := ruta + "/" + vacio.ID
	r.linea("- borrar uno sin productos → %d", pedirJSON(t, http.MethodDelete, rutaVacio, nil, nil))
	r.linea("- GET después de borrarlo → %d", pedirJSON(t, http.MethodGet, rutaVacio, nil, nil))
	r.linea("- borrarlo otra vez → %d", pedirJSON(t, http.MethodDelete, rutaVacio, nil, nil))
}

// 9. El nombre de una categoría es único sin distinguir mayúsculas. Lo asegura
// un índice de PostgreSQL (migración 00004), así que se cumple también cuando
// varias peticiones llegan al mismo tiempo.
func catalogoCategorias(t *testing.T, r *reporte) {
	r.seccion("9. Categorías")
	const ruta = "/api/categorias"

	var labiales categoria
	estado := pedirJSON(t, http.MethodPost, ruta, map[string]any{"nombre": "Labiales"}, &labiales)
	r.linea("- crear → %d · %q", estado, labiales.Nombre)
	rutaLabiales := ruta + "/" + labiales.ID

	rechazos := []struct {
		nombre string
		metodo string
		ruta   string
		valor  string
	}{
		{"repetida en mayúsculas", http.MethodPost, ruta, "LABIALES"},
		{"repetida con tilde en mayúsculas", http.MethodPost, ruta, "CAFETERÍA"},
		{"nombre con solo espacios", http.MethodPost, ruta, "   "},
		{"renombrar a una que ya existe", http.MethodPatch, rutaLabiales, "cocina"},
	}
	for _, c := range rechazos {
		var p problema
		estado := pedirJSON(t, c.metodo, c.ruta, map[string]any{"nombre": c.valor}, &p)
		r.linea("- %s → %d%s", c.nombre, estado, p.ubicaciones())
		if estado != http.StatusUnprocessableEntity {
			t.Errorf("%s: se esperaba 422 y llegó %d", c.nombre, estado)
		}
	}

	// El mismo nombre muchas veces a la vez, la mitad en mayúsculas: gana una.
	estados := make([]int, categoriasSimultaneas)
	largada := make(chan struct{})
	var wg sync.WaitGroup
	for i := range categoriasSimultaneas {
		nombre := "Perfumes"
		if i%2 == 1 {
			nombre = "PERFUMES"
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-largada
			estados[i] = pedirJSON(t, http.MethodPost, ruta, map[string]any{"nombre": nombre}, nil)
		}()
	}
	close(largada)
	wg.Wait()

	conteo := map[int]int{}
	for _, estado := range estados {
		conteo[estado]++
	}
	r.linea("- %d altas simultáneas del mismo nombre → %s", categoriasSimultaneas, contarEstados(conteo))
	if conteo[http.StatusCreated] != 1 || conteo[http.StatusUnprocessableEntity] != categoriasSimultaneas-1 {
		t.Errorf(
			"debía crearse una sola categoría y rechazarse %d con 422; obtenido: %s",
			categoriasSimultaneas-1,
			contarEstados(conteo),
		)
	}

	// Corregir las mayúsculas de la propia categoría no choca consigo misma.
	estado = pedirJSON(t, http.MethodPatch, rutaLabiales, map[string]any{"nombre": "LABIALES"}, &labiales)
	r.linea("- cambiar solo sus mayúsculas → %d · %q", estado, labiales.Nombre)

	r.linea("- borrar una con productos → %d", pedirJSON(t, http.MethodDelete, ruta+"/"+catCocina, nil, nil))
	r.linea("- borrar una sin productos → %d", pedirJSON(t, http.MethodDelete, rutaLabiales, nil, nil))
	r.linea("- borrarla otra vez → %d", pedirJSON(t, http.MethodDelete, rutaLabiales, nil, nil))
}

type departamento struct {
	ID     string `json:"id"`
	Codigo string `json:"codigo"`
	Nombre string `json:"nombre"`
}

type categoria struct {
	ID     string `json:"id"`
	Nombre string `json:"nombre"`
}
