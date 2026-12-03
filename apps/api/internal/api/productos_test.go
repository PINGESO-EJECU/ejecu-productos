package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func nuevoMuxDePrueba(t *testing.T) *http.ServeMux {
	t.Helper()
	mux := http.NewServeMux()
	api := NuevaAPI(mux, "test", "test")
	Registrar(api, NuevosManejadoresProductos())
	return mux
}

func ejecutar(t *testing.T, mux *http.ServeMux, metodo, ruta, cuerpo string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(metodo, ruta, strings.NewReader(cuerpo))
	if cuerpo != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

const (
	departamentoBebidas = "1b4e28ba-2fa1-11d2-883f-0016d3cca427"
	departamentoHogar   = "2c4e28ba-2fa1-11d2-883f-0016d3cca428"
	categoriaBebidas    = "7c9e6679-7425-40de-944b-e07fc1f90ae7"
)

// cuerpoCreacion arma un cuerpo válido de creación a la venta (con precio).
func cuerpoCreacion(departamento, extra string) string {
	base := `{"departamento_id":"` + departamento + `","nombre":"Producto de prueba",` +
		`"categoria_ids":["` + categoriaBebidas + `"],"costo_unitario":1500,"precio_venta":1600,` +
		`"tipo_impuesto":"IVA","permite_venta":true`
	if extra != "" {
		base += "," + extra
	}
	return base + "}"
}

// cuerpoBorrador arma un cuerpo sin precio y sin venta: un producto que todavía
// no se puede vender.
func cuerpoBorrador(departamento string) string {
	return `{"departamento_id":"` + departamento + `","nombre":"Borrador",` +
		`"categoria_ids":["` + categoriaBebidas + `"],"costo_unitario":1000,` +
		`"tipo_impuesto":"IVA","permite_venta":false}`
}

func TestProductos(t *testing.T) {
	mux := nuevoMuxDePrueba(t)

	t.Run("listado inicial", func(t *testing.T) {
		rec := ejecutar(t, mux, http.MethodGet, "/api/productos", "")
		if rec.Code != http.StatusOK {
			t.Fatalf("esperaba 200, obtuve %d: %s", rec.Code, rec.Body.String())
		}
		var body ListarProductosBody
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("respuesta inválida: %v", err)
		}
		if body.Total != 2 {
			t.Fatalf("esperaba 2 productos, obtuve %d", body.Total)
		}
	})

	var creado Producto

	t.Run("catalogo de departamentos", func(t *testing.T) {
		rec := ejecutar(t, mux, http.MethodGet, "/api/departamentos", "")
		if rec.Code != http.StatusOK {
			t.Fatalf("esperaba 200, obtuve %d: %s", rec.Code, rec.Body.String())
		}
		var body ListarDepartamentosBody
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("respuesta inválida: %v", err)
		}
		if body.Total != 2 || len(body.Departamentos) != 2 {
			t.Fatalf("esperaba 2 departamentos, obtuve %d", body.Total)
		}
		primero := body.Departamentos[0]
		if primero.Codigo != "BEB" || primero.ID != departamentoBebidas || primero.Nombre == "" {
			t.Fatalf("departamento inesperado: %+v", primero)
		}
	})

	t.Run("crear genera el sku desde el departamento", func(t *testing.T) {
		rec := ejecutar(t, mux, http.MethodPost, "/api/productos", cuerpoCreacion(departamentoBebidas, ""))
		if rec.Code != http.StatusCreated {
			t.Fatalf("esperaba 201, obtuve %d: %s", rec.Code, rec.Body.String())
		}
		if rec.Header().Get("Location") == "" {
			t.Fatal("falta el header Location")
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &creado); err != nil {
			t.Fatalf("respuesta inválida: %v", err)
		}
		if creado.ID == "" {
			t.Fatalf("falta el id: %+v", creado)
		}
		// El demo ya consumió el secuencial 1 de BEB.
		if creado.SKU != "BEB-000002" {
			t.Fatalf("esperaba BEB-000002, obtuve %q", creado.SKU)
		}
		if creado.DepartamentoID != departamentoBebidas {
			t.Fatalf("departamento inesperado: %q", creado.DepartamentoID)
		}
		if creado.CostoUnitario != 1500 || creado.TipoImpuesto != "IVA" {
			t.Fatalf("campos tributarios inesperados: %+v", creado)
		}
		if creado.PrecioVenta == nil || *creado.PrecioVenta != 1600 {
			t.Fatalf("esperaba precio 1600, obtuve %v", creado.PrecioVenta)
		}
	})

	t.Run("el secuencial es independiente por departamento", func(t *testing.T) {
		rec := ejecutar(t, mux, http.MethodPost, "/api/productos", cuerpoCreacion(departamentoHogar, ""))
		if rec.Code != http.StatusCreated {
			t.Fatalf("esperaba 201, obtuve %d: %s", rec.Code, rec.Body.String())
		}
		var otro Producto
		if err := json.Unmarshal(rec.Body.Bytes(), &otro); err != nil {
			t.Fatalf("respuesta inválida: %v", err)
		}
		if otro.SKU != "HOG-000002" {
			t.Fatalf("esperaba HOG-000002, obtuve %q", otro.SKU)
		}
	})

	t.Run("departamento inexistente al crear", func(t *testing.T) {
		cuerpo := `{"departamento_id":"00000000-0000-4000-8000-000000000000","nombre":"Fantasma","categoria_ids":["` + categoriaBebidas + `"],"costo_unitario":1000,"tipo_impuesto":"IVA","permite_venta":true}`
		rec := ejecutar(t, mux, http.MethodPost, "/api/productos", cuerpo)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("esperaba 422, obtuve %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("catalogo de categorias", func(t *testing.T) {
		rec := ejecutar(t, mux, http.MethodGet, "/api/categorias", "")
		if rec.Code != http.StatusOK {
			t.Fatalf("esperaba 200, obtuve %d: %s", rec.Code, rec.Body.String())
		}
		var body ListarCategoriasBody
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("respuesta inválida: %v", err)
		}
		if body.Total != 2 || len(body.Categorias) != 2 {
			t.Fatalf("esperaba 2 categorías, obtuve %d", body.Total)
		}
		primera := body.Categorias[0]
		if primera.ID != categoriaBebidas || primera.Nombre != "Cafetería" {
			t.Fatalf("categoría inesperada: %+v", primera)
		}
	})

	t.Run("categoria inexistente al crear", func(t *testing.T) {
		cuerpo := `{"departamento_id":"` + departamentoBebidas + `","nombre":"Sin categoria","categoria_ids":["00000000-0000-4000-8000-000000000000"],"costo_unitario":1000,"tipo_impuesto":"IVA","permite_venta":true}`
		rec := ejecutar(t, mux, http.MethodPost, "/api/productos", cuerpo)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("esperaba 422, obtuve %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("categoria inexistente al actualizar", func(t *testing.T) {
		cuerpo := `{"categoria_ids":["00000000-0000-4000-8000-000000000000"]}`
		rec := ejecutar(t, mux, http.MethodPatch, "/api/productos/"+creado.ID, cuerpo)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("esperaba 422, obtuve %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("crear borrador sin precio", func(t *testing.T) {
		rec := ejecutar(t, mux, http.MethodPost, "/api/productos", cuerpoBorrador(departamentoBebidas))
		if rec.Code != http.StatusCreated {
			t.Fatalf("esperaba 201, obtuve %d: %s", rec.Code, rec.Body.String())
		}
		var borrador Producto
		if err := json.Unmarshal(rec.Body.Bytes(), &borrador); err != nil {
			t.Fatalf("respuesta inválida: %v", err)
		}
		if borrador.PrecioVenta != nil {
			t.Fatalf("esperaba precio null, obtuve %d", *borrador.PrecioVenta)
		}
		if borrador.PermiteVenta {
			t.Fatal("un producto sin precio no puede quedar a la venta")
		}
	})

	t.Run("crear a la venta sin precio", func(t *testing.T) {
		cuerpo := `{"departamento_id":"` + departamentoBebidas + `","nombre":"Sin precio","categoria_ids":["` + categoriaBebidas + `"],"costo_unitario":1000,"tipo_impuesto":"IVA","permite_venta":true}`
		rec := ejecutar(t, mux, http.MethodPost, "/api/productos", cuerpo)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("esperaba 422, obtuve %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("habilitar venta sin precio por PATCH", func(t *testing.T) {
		alta := ejecutar(t, mux, http.MethodPost, "/api/productos", cuerpoBorrador(departamentoBebidas))
		var borrador Producto
		if err := json.Unmarshal(alta.Body.Bytes(), &borrador); err != nil {
			t.Fatalf("respuesta inválida: %v", err)
		}

		rec := ejecutar(t, mux, http.MethodPatch, "/api/productos/"+borrador.ID, `{"permite_venta":true}`)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("esperaba 422, obtuve %d: %s", rec.Code, rec.Body.String())
		}

		rec = ejecutar(t, mux, http.MethodPatch, "/api/productos/"+borrador.ID, `{"precio_venta":1500,"permite_venta":true}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("esperaba 200, obtuve %d: %s", rec.Code, rec.Body.String())
		}
		var publicado Producto
		if err := json.Unmarshal(rec.Body.Bytes(), &publicado); err != nil {
			t.Fatalf("respuesta inválida: %v", err)
		}
		if !publicado.PermiteVenta || publicado.PrecioVenta == nil || *publicado.PrecioVenta != 1500 {
			t.Fatalf("producto inesperado: %+v", publicado)
		}
	})

	t.Run("obtener", func(t *testing.T) {
		rec := ejecutar(t, mux, http.MethodGet, "/api/productos/"+creado.ID, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("esperaba 200, obtuve %d", rec.Code)
		}
	})

	t.Run("listar por categoria", func(t *testing.T) {
		rec := ejecutar(t, mux, http.MethodGet, "/api/productos?categoria_id="+categoriaBebidas, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("esperaba 200, obtuve %d", rec.Code)
		}
		var body ListarProductosBody
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("respuesta inválida: %v", err)
		}
		if body.Total < 2 {
			t.Fatalf("esperaba al menos 2 productos, obtuve %d", body.Total)
		}
	})

	t.Run("listar por departamento", func(t *testing.T) {
		rec := ejecutar(t, mux, http.MethodGet, "/api/productos?departamento_id="+departamentoHogar, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("esperaba 200, obtuve %d", rec.Code)
		}
		var body ListarProductosBody
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("respuesta inválida: %v", err)
		}
		if body.Total != 2 {
			t.Fatalf("esperaba 2 productos de HOG, obtuve %d", body.Total)
		}
		for _, p := range body.Productos {
			if p.DepartamentoID != departamentoHogar {
				t.Fatalf("producto %s no es del departamento filtrado", p.ID)
			}
		}
	})

	t.Run("listar por permite_venta", func(t *testing.T) {
		rec := ejecutar(t, mux, http.MethodGet, "/api/productos?permite_venta=false", "")
		if rec.Code != http.StatusOK {
			t.Fatalf("esperaba 200, obtuve %d", rec.Code)
		}
		var body ListarProductosBody
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("respuesta inválida: %v", err)
		}
		for _, p := range body.Productos {
			if p.PermiteVenta {
				t.Fatalf("producto %s no debería permitir venta", p.ID)
			}
		}
	})

	t.Run("actualizar no cambia el sku", func(t *testing.T) {
		cuerpo := `{"nombre":"Producto actualizado","costo_unitario":2000,"precio_venta":2500,"tipo_impuesto":"EXENTO","permite_venta":false}`
		rec := ejecutar(t, mux, http.MethodPatch, "/api/productos/"+creado.ID, cuerpo)
		if rec.Code != http.StatusOK {
			t.Fatalf("esperaba 200, obtuve %d: %s", rec.Code, rec.Body.String())
		}
		var actualizado Producto
		if err := json.Unmarshal(rec.Body.Bytes(), &actualizado); err != nil {
			t.Fatalf("respuesta inválida: %v", err)
		}
		if actualizado.Nombre != "Producto actualizado" || actualizado.CostoUnitario != 2000 ||
			actualizado.TipoImpuesto != "EXENTO" || actualizado.PermiteVenta {
			t.Fatalf("producto inesperado: %+v", actualizado)
		}
		if actualizado.PrecioVenta == nil || *actualizado.PrecioVenta != 2500 {
			t.Fatalf("esperaba precio 2500, obtuve %v", actualizado.PrecioVenta)
		}
		if actualizado.SKU != creado.SKU {
			t.Fatalf("el sku cambió: %q -> %q", creado.SKU, actualizado.SKU)
		}
	})

	t.Run("el sku no se puede cambiar", func(t *testing.T) {
		rec := ejecutar(t, mux, http.MethodPatch, "/api/productos/"+creado.ID, `{"sku":"OTRO-1"}`)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("esperaba 422 por campo desconocido, obtuve %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("el departamento no se puede cambiar", func(t *testing.T) {
		rec := ejecutar(t, mux, http.MethodPatch, "/api/productos/"+creado.ID, `{"departamento_id":"`+departamentoHogar+`"}`)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("esperaba 422 por campo desconocido, obtuve %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("PATCH con precio null no borra el precio", func(t *testing.T) {
		alta := ejecutar(t, mux, http.MethodPost, "/api/productos", cuerpoCreacion(departamentoBebidas, ""))
		var nuevo Producto
		if err := json.Unmarshal(alta.Body.Bytes(), &nuevo); err != nil {
			t.Fatalf("respuesta inválida: %v", err)
		}

		rec := ejecutar(t, mux, http.MethodPatch, "/api/productos/"+nuevo.ID, `{"precio_venta":null}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("esperaba 200, obtuve %d: %s", rec.Code, rec.Body.String())
		}
		var actualizado Producto
		if err := json.Unmarshal(rec.Body.Bytes(), &actualizado); err != nil {
			t.Fatalf("respuesta inválida: %v", err)
		}
		if actualizado.PrecioVenta == nil || *actualizado.PrecioVenta != 1600 {
			t.Fatalf("el precio cambió: %v", actualizado.PrecioVenta)
		}
	})

	validaciones := []struct {
		nombre string
		cuerpo string
	}{
		{"categorias vacias", `{"departamento_id":"` + departamentoBebidas + `","nombre":"V1","categoria_ids":[],"costo_unitario":1000,"tipo_impuesto":"IVA","permite_venta":true}`},
		{"categorias duplicadas", `{"departamento_id":"` + departamentoBebidas + `","nombre":"V2","categoria_ids":["` + categoriaBebidas + `","` + categoriaBebidas + `"],"costo_unitario":1000,"tipo_impuesto":"IVA","permite_venta":true}`},
		{"categoria uuid invalido", `{"departamento_id":"` + departamentoBebidas + `","nombre":"V3","categoria_ids":["no-es-uuid"],"costo_unitario":1000,"tipo_impuesto":"IVA","permite_venta":true}`},
		{"categoria faltante", `{"departamento_id":"` + departamentoBebidas + `","nombre":"V4","costo_unitario":1000,"tipo_impuesto":"IVA","permite_venta":true}`},
		{"departamento faltante", `{"nombre":"V5","categoria_ids":["` + categoriaBebidas + `"],"costo_unitario":1000,"tipo_impuesto":"IVA","permite_venta":true}`},
		{"departamento uuid invalido", `{"departamento_id":"no-es-uuid","nombre":"V6","categoria_ids":["` + categoriaBebidas + `"],"costo_unitario":1000,"tipo_impuesto":"IVA","permite_venta":true}`},
		{"costo unitario negativo", `{"departamento_id":"` + departamentoBebidas + `","nombre":"V7","categoria_ids":["` + categoriaBebidas + `"],"costo_unitario":-1,"tipo_impuesto":"IVA","permite_venta":true}`},
		{"costo unitario decimal", `{"departamento_id":"` + departamentoBebidas + `","nombre":"V8","categoria_ids":["` + categoriaBebidas + `"],"costo_unitario":1.5,"tipo_impuesto":"IVA","permite_venta":true}`},
		{"tipo de impuesto invalido", `{"departamento_id":"` + departamentoBebidas + `","nombre":"V9","categoria_ids":["` + categoriaBebidas + `"],"costo_unitario":1000,"tipo_impuesto":"OTRO","permite_venta":true}`},
		{"tipo de impuesto faltante", `{"departamento_id":"` + departamentoBebidas + `","nombre":"V10","categoria_ids":["` + categoriaBebidas + `"],"costo_unitario":1000,"permite_venta":true}`},
		{"sku enviado al crear", `{"sku":"HACK-1","departamento_id":"` + departamentoBebidas + `","nombre":"V11","categoria_ids":["` + categoriaBebidas + `"],"costo_unitario":1000,"tipo_impuesto":"IVA","permite_venta":true}`},
		{"precio de venta negativo", `{"departamento_id":"` + departamentoBebidas + `","nombre":"V12","categoria_ids":["` + categoriaBebidas + `"],"costo_unitario":1000,"precio_venta":-1,"tipo_impuesto":"IVA","permite_venta":true}`},
		{"precio cero a la venta", `{"departamento_id":"` + departamentoBebidas + `","nombre":"V13","categoria_ids":["` + categoriaBebidas + `"],"costo_unitario":1000,"precio_venta":0,"tipo_impuesto":"IVA","permite_venta":true}`},
	}
	for _, caso := range validaciones {
		t.Run("validacion "+caso.nombre, func(t *testing.T) {
			rec := ejecutar(t, mux, http.MethodPost, "/api/productos", caso.cuerpo)
			if rec.Code != http.StatusUnprocessableEntity {
				t.Fatalf("esperaba 422, obtuve %d: %s", rec.Code, rec.Body.String())
			}
		})
	}

	t.Run("uuid invalido en path", func(t *testing.T) {
		rec := ejecutar(t, mux, http.MethodGet, "/api/productos/no-es-uuid", "")
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("esperaba 422, obtuve %d", rec.Code)
		}
	})

	t.Run("eliminar", func(t *testing.T) {
		rec := ejecutar(t, mux, http.MethodDelete, "/api/productos/"+creado.ID, "")
		if rec.Code != http.StatusNoContent {
			t.Fatalf("esperaba 204, obtuve %d", rec.Code)
		}
		rec = ejecutar(t, mux, http.MethodGet, "/api/productos/"+creado.ID, "")
		if rec.Code != http.StatusNotFound {
			t.Fatalf("esperaba 404, obtuve %d", rec.Code)
		}
		rec = ejecutar(t, mux, http.MethodDelete, "/api/productos/"+creado.ID, "")
		if rec.Code != http.StatusNoContent {
			t.Fatalf("esperaba 204 idempotente, obtuve %d", rec.Code)
		}
	})

	t.Run("obtener inexistente", func(t *testing.T) {
		rec := ejecutar(t, mux, http.MethodGet, "/api/productos/00000000-0000-4000-8000-000000000000", "")
		if rec.Code != http.StatusNotFound {
			t.Fatalf("esperaba 404, obtuve %d", rec.Code)
		}
	})

	t.Run("eliminar inexistente", func(t *testing.T) {
		rec := ejecutar(t, mux, http.MethodDelete, "/api/productos/00000000-0000-4000-8000-000000000000", "")
		if rec.Code != http.StatusNotFound {
			t.Fatalf("esperaba 404, obtuve %d", rec.Code)
		}
	})
}
