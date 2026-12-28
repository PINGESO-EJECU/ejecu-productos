package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

const idCatalogoInexistente = "00000000-0000-4000-8000-000000000000"

func TestCatalogoDepartamentos(t *testing.T) {
	mux := nuevoMuxDePrueba(t)
	var creado Departamento

	t.Run("obtener departamento existente", func(t *testing.T) {
		rec := ejecutar(t, mux, http.MethodGet, "/api/departamentos/"+departamentoBebidas, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("esperaba 200, obtuve %d: %s", rec.Code, rec.Body.String())
		}
		var departamento Departamento
		if err := json.Unmarshal(rec.Body.Bytes(), &departamento); err != nil {
			t.Fatalf("respuesta inválida: %v", err)
		}
		if departamento.ID != departamentoBebidas || departamento.Codigo != "BEB" {
			t.Fatalf("departamento inesperado: %+v", departamento)
		}
	})

	t.Run("obtener departamento inexistente", func(t *testing.T) {
		rec := ejecutar(t, mux, http.MethodGet, "/api/departamentos/"+idCatalogoInexistente, "")
		if rec.Code != http.StatusNotFound {
			t.Fatalf("esperaba 404, obtuve %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("crear departamento", func(t *testing.T) {
		rec := ejecutar(t, mux, http.MethodPost, "/api/departamentos", `{"codigo":"LIM","nombre":"Limpieza"}`)
		if rec.Code != http.StatusCreated {
			t.Fatalf("esperaba 201, obtuve %d: %s", rec.Code, rec.Body.String())
		}
		if rec.Header().Get("Location") == "" {
			t.Fatal("falta el encabezado Location")
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &creado); err != nil {
			t.Fatalf("respuesta inválida: %v", err)
		}
		if creado.ID == "" || creado.Codigo != "LIM" || creado.Nombre != "Limpieza" {
			t.Fatalf("departamento inesperado: %+v", creado)
		}

		listado := ejecutar(t, mux, http.MethodGet, "/api/departamentos", "")
		var body ListarDepartamentosBody
		if err := json.Unmarshal(listado.Body.Bytes(), &body); err != nil {
			t.Fatalf("respuesta inválida: %v", err)
		}
		if body.Total != 3 {
			t.Fatalf("esperaba 3 departamentos, obtuve %d", body.Total)
		}
	})

	t.Run("codigo duplicado", func(t *testing.T) {
		rec := ejecutar(t, mux, http.MethodPost, "/api/departamentos", `{"codigo":"LIM","nombre":"Otro"}`)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("esperaba 422, obtuve %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("codigo invalido", func(t *testing.T) {
		rec := ejecutar(t, mux, http.MethodPost, "/api/departamentos", `{"codigo":"lim","nombre":"Minúsculas"}`)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("esperaba 422, obtuve %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("actualizar nombre", func(t *testing.T) {
		rec := ejecutar(t, mux, http.MethodPatch, "/api/departamentos/"+creado.ID, `{"nombre":"Aseo"}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("esperaba 200, obtuve %d: %s", rec.Code, rec.Body.String())
		}
		var actualizado Departamento
		if err := json.Unmarshal(rec.Body.Bytes(), &actualizado); err != nil {
			t.Fatalf("respuesta inválida: %v", err)
		}
		if actualizado.Codigo != "LIM" || actualizado.Nombre != "Aseo" {
			t.Fatalf("departamento inesperado: %+v", actualizado)
		}
	})

	t.Run("el codigo no se puede cambiar", func(t *testing.T) {
		rec := ejecutar(t, mux, http.MethodPatch, "/api/departamentos/"+creado.ID, `{"codigo":"OTRO","nombre":"Aseo"}`)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("esperaba 422 por campo desconocido, obtuve %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("actualizar inexistente", func(t *testing.T) {
		rec := ejecutar(t, mux, http.MethodPatch, "/api/departamentos/"+idCatalogoInexistente, `{"nombre":"Nada"}`)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("esperaba 404, obtuve %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("crear producto usa el departamento nuevo", func(t *testing.T) {
		rec := ejecutar(t, mux, http.MethodPost, "/api/productos", cuerpoCreacion(creado.ID, ""))
		if rec.Code != http.StatusCreated {
			t.Fatalf("esperaba 201, obtuve %d: %s", rec.Code, rec.Body.String())
		}
		var producto Producto
		if err := json.Unmarshal(rec.Body.Bytes(), &producto); err != nil {
			t.Fatalf("respuesta inválida: %v", err)
		}
		if producto.SKU != "LIM-000001" {
			t.Fatalf("esperaba LIM-000001, obtuve %q", producto.SKU)
		}
	})

	t.Run("no se puede eliminar un departamento en uso", func(t *testing.T) {
		rec := ejecutar(t, mux, http.MethodDelete, "/api/departamentos/"+creado.ID, "")
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("esperaba 422, obtuve %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("eliminar departamento sin productos", func(t *testing.T) {
		alta := ejecutar(t, mux, http.MethodPost, "/api/departamentos", `{"codigo":"TMP","nombre":"Temporal"}`)
		if alta.Code != http.StatusCreated {
			t.Fatalf("esperaba 201, obtuve %d: %s", alta.Code, alta.Body.String())
		}
		var temporal Departamento
		if err := json.Unmarshal(alta.Body.Bytes(), &temporal); err != nil {
			t.Fatalf("respuesta inválida: %v", err)
		}

		rec := ejecutar(t, mux, http.MethodDelete, "/api/departamentos/"+temporal.ID, "")
		if rec.Code != http.StatusNoContent {
			t.Fatalf("esperaba 204, obtuve %d: %s", rec.Code, rec.Body.String())
		}
		if rec := ejecutar(t, mux, http.MethodGet, "/api/departamentos/"+temporal.ID, ""); rec.Code != http.StatusNotFound {
			t.Fatalf("esperaba 404 tras eliminar, obtuve %d", rec.Code)
		}
	})

	t.Run("eliminar departamento inexistente", func(t *testing.T) {
		rec := ejecutar(t, mux, http.MethodDelete, "/api/departamentos/"+idCatalogoInexistente, "")
		if rec.Code != http.StatusNotFound {
			t.Fatalf("esperaba 404, obtuve %d: %s", rec.Code, rec.Body.String())
		}
	})
}

func TestCatalogoCategorias(t *testing.T) {
	mux := nuevoMuxDePrueba(t)
	var creada Categoria

	t.Run("obtener categoria existente", func(t *testing.T) {
		rec := ejecutar(t, mux, http.MethodGet, "/api/categorias/"+categoriaBebidas, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("esperaba 200, obtuve %d: %s", rec.Code, rec.Body.String())
		}
		var categoria Categoria
		if err := json.Unmarshal(rec.Body.Bytes(), &categoria); err != nil {
			t.Fatalf("respuesta inválida: %v", err)
		}
		if categoria.ID != categoriaBebidas || categoria.Nombre != "Cafetería" {
			t.Fatalf("categoría inesperada: %+v", categoria)
		}
	})

	t.Run("obtener categoria inexistente", func(t *testing.T) {
		rec := ejecutar(t, mux, http.MethodGet, "/api/categorias/"+idCatalogoInexistente, "")
		if rec.Code != http.StatusNotFound {
			t.Fatalf("esperaba 404, obtuve %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("crear categoria", func(t *testing.T) {
		rec := ejecutar(t, mux, http.MethodPost, "/api/categorias", `{"nombre":"Labiales"}`)
		if rec.Code != http.StatusCreated {
			t.Fatalf("esperaba 201, obtuve %d: %s", rec.Code, rec.Body.String())
		}
		if rec.Header().Get("Location") == "" {
			t.Fatal("falta el encabezado Location")
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &creada); err != nil {
			t.Fatalf("respuesta inválida: %v", err)
		}
		if creada.ID == "" || creada.Nombre != "Labiales" {
			t.Fatalf("categoría inesperada: %+v", creada)
		}

		listado := ejecutar(t, mux, http.MethodGet, "/api/categorias", "")
		var body ListarCategoriasBody
		if err := json.Unmarshal(listado.Body.Bytes(), &body); err != nil {
			t.Fatalf("respuesta inválida: %v", err)
		}
		if body.Total != 3 {
			t.Fatalf("esperaba 3 categorías, obtuve %d", body.Total)
		}
	})

	t.Run("nombre duplicado", func(t *testing.T) {
		rec := ejecutar(t, mux, http.MethodPost, "/api/categorias", `{"nombre":"Cafetería"}`)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("esperaba 422, obtuve %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("actualizar nombre", func(t *testing.T) {
		rec := ejecutar(t, mux, http.MethodPatch, "/api/categorias/"+creada.ID, `{"nombre":"Labiales mate"}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("esperaba 200, obtuve %d: %s", rec.Code, rec.Body.String())
		}
		var actualizada Categoria
		if err := json.Unmarshal(rec.Body.Bytes(), &actualizada); err != nil {
			t.Fatalf("respuesta inválida: %v", err)
		}
		if actualizada.ID != creada.ID || actualizada.Nombre != "Labiales mate" {
			t.Fatalf("categoría inesperada: %+v", actualizada)
		}
	})

	t.Run("actualizar a nombre duplicado", func(t *testing.T) {
		rec := ejecutar(t, mux, http.MethodPatch, "/api/categorias/"+creada.ID, `{"nombre":"Cocina"}`)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("esperaba 422, obtuve %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("actualizar inexistente", func(t *testing.T) {
		rec := ejecutar(t, mux, http.MethodPatch, "/api/categorias/"+idCatalogoInexistente, `{"nombre":"Nada"}`)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("esperaba 404, obtuve %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("no se puede eliminar una categoria en uso", func(t *testing.T) {
		rec := ejecutar(t, mux, http.MethodDelete, "/api/categorias/"+categoriaBebidas, "")
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("esperaba 422, obtuve %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("eliminar categoria sin productos", func(t *testing.T) {
		rec := ejecutar(t, mux, http.MethodDelete, "/api/categorias/"+creada.ID, "")
		if rec.Code != http.StatusNoContent {
			t.Fatalf("esperaba 204, obtuve %d: %s", rec.Code, rec.Body.String())
		}
		if rec := ejecutar(t, mux, http.MethodGet, "/api/categorias/"+creada.ID, ""); rec.Code != http.StatusNotFound {
			t.Fatalf("esperaba 404 tras eliminar, obtuve %d", rec.Code)
		}
	})

	t.Run("eliminar categoria inexistente", func(t *testing.T) {
		rec := ejecutar(t, mux, http.MethodDelete, "/api/categorias/"+idCatalogoInexistente, "")
		if rec.Code != http.StatusNotFound {
			t.Fatalf("esperaba 404, obtuve %d: %s", rec.Code, rec.Body.String())
		}
	})
}

func TestCatalogoNombres(t *testing.T) {
	mux := nuevoMuxDePrueba(t)
	var departamento Departamento
	var categoria Categoria

	t.Run("crear departamento con nombre vacio", func(t *testing.T) {
		rec := ejecutar(t, mux, http.MethodPost, "/api/departamentos", `{"codigo":"LIM","nombre":"   "}`)
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "body.nombre") {
			t.Fatalf("esperaba 422 en body.nombre, obtuve %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("crear departamento recorta espacios", func(t *testing.T) {
		rec := ejecutar(t, mux, http.MethodPost, "/api/departamentos", `{"codigo":"LIM","nombre":"  Limpieza  "}`)
		if rec.Code != http.StatusCreated {
			t.Fatalf("esperaba 201, obtuve %d: %s", rec.Code, rec.Body.String())
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &departamento); err != nil {
			t.Fatalf("respuesta inválida: %v", err)
		}
		if departamento.Nombre != "Limpieza" {
			t.Fatalf("nombre inesperado: %q", departamento.Nombre)
		}
	})

	t.Run("actualizar departamento con nombre vacio", func(t *testing.T) {
		rec := ejecutar(t, mux, http.MethodPatch, "/api/departamentos/"+departamento.ID, `{"nombre":"   "}`)
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "body.nombre") {
			t.Fatalf("esperaba 422 en body.nombre, obtuve %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("actualizar departamento recorta espacios", func(t *testing.T) {
		rec := ejecutar(t, mux, http.MethodPatch, "/api/departamentos/"+departamento.ID, `{"nombre":"  Aseo  "}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("esperaba 200, obtuve %d: %s", rec.Code, rec.Body.String())
		}
		var actualizado Departamento
		if err := json.Unmarshal(rec.Body.Bytes(), &actualizado); err != nil {
			t.Fatalf("respuesta inválida: %v", err)
		}
		if actualizado.Nombre != "Aseo" {
			t.Fatalf("nombre inesperado: %q", actualizado.Nombre)
		}
	})

	t.Run("crear categoria con nombre vacio", func(t *testing.T) {
		rec := ejecutar(t, mux, http.MethodPost, "/api/categorias", `{"nombre":"   "}`)
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "body.nombre") {
			t.Fatalf("esperaba 422 en body.nombre, obtuve %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("crear categoria recorta espacios", func(t *testing.T) {
		rec := ejecutar(t, mux, http.MethodPost, "/api/categorias", `{"nombre":"  Labiales  "}`)
		if rec.Code != http.StatusCreated {
			t.Fatalf("esperaba 201, obtuve %d: %s", rec.Code, rec.Body.String())
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &categoria); err != nil {
			t.Fatalf("respuesta inválida: %v", err)
		}
		if categoria.Nombre != "Labiales" {
			t.Fatalf("nombre inesperado: %q", categoria.Nombre)
		}
	})

	t.Run("actualizar categoria con nombre vacio", func(t *testing.T) {
		rec := ejecutar(t, mux, http.MethodPatch, "/api/categorias/"+categoria.ID, `{"nombre":"   "}`)
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "body.nombre") {
			t.Fatalf("esperaba 422 en body.nombre, obtuve %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("actualizar categoria recorta espacios", func(t *testing.T) {
		rec := ejecutar(t, mux, http.MethodPatch, "/api/categorias/"+categoria.ID, `{"nombre":"  Labiales mate  "}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("esperaba 200, obtuve %d: %s", rec.Code, rec.Body.String())
		}
		var actualizada Categoria
		if err := json.Unmarshal(rec.Body.Bytes(), &actualizada); err != nil {
			t.Fatalf("respuesta inválida: %v", err)
		}
		if actualizada.Nombre != "Labiales mate" {
			t.Fatalf("nombre inesperado: %q", actualizada.Nombre)
		}
	})
}

func TestCategoriaNombreSinMayusculas(t *testing.T) {
	mux := nuevoMuxDePrueba(t)

	t.Run("crear duplicada cambiando mayusculas", func(t *testing.T) {
		rec := ejecutar(t, mux, http.MethodPost, "/api/categorias", `{"nombre":"cocina"}`)
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "body.nombre") {
			t.Fatalf("esperaba 422 en body.nombre, obtuve %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("actualizar duplicada cambiando mayusculas", func(t *testing.T) {
		rec := ejecutar(t, mux, http.MethodPatch, "/api/categorias/"+categoriaBebidas, `{"nombre":"COCINA"}`)
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "body.nombre") {
			t.Fatalf("esperaba 422 en body.nombre, obtuve %d: %s", rec.Code, rec.Body.String())
		}
	})
}
