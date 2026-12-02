package api

import (
	"context"
	"fmt"
	"sort"

	"github.com/danielgtaylor/huma/v2"
)

// Categoria representa una categoría del catálogo.
//
// Productos es el dueño de las categorías (DAS: dueño único por dato): los
// productos guardan categoria_ids y este catálogo publica a qué corresponde
// cada id. En el Hito 2 vive en la tabla categorias; en el Hito 1 es simulado.
type Categoria struct {
	ID     string `json:"id" format:"uuid" readOnly:"true" doc:"Identificador UUID de la categoría." example:"7c9e6679-7425-40de-944b-e07fc1f90ae7"`
	Nombre string `json:"nombre" minLength:"1" maxLength:"120" doc:"Nombre visible de la categoría." example:"Cafetería"`
}

// categoriasDemo simula la tabla de categorías del Hito 2. Los UUID son los
// mismos que ya usan los productos de demo.
var categoriasDemo = []Categoria{
	{ID: "7c9e6679-7425-40de-944b-e07fc1f90ae7", Nombre: "Cafetería"},
	{ID: "16fd2706-8baf-433b-82eb-8c7fada847da", Nombre: "Cocina"},
}

// existeCategoria informa si el UUID corresponde a una categoría del catálogo.
func existeCategoria(id string) bool {
	for _, c := range categoriasDemo {
		if c.ID == id {
			return true
		}
	}
	return false
}

// validarCategorias devuelve un 422 si alguna categoría no existe, con un
// detalle por cada posición inválida. Se llama antes de modificar nada, igual
// que la validación del departamento.
//
// TODO Hito 2: la existencia la verifica el service y la garantiza la FK de
// producto_categorias.
func validarCategorias(ids []string) error {
	var errores []error
	for i, id := range ids {
		if !existeCategoria(id) {
			errores = append(errores, &huma.ErrorDetail{
				Location: fmt.Sprintf("body.categoria_ids[%d]", i),
				Message:  "La categoría no existe.",
				Value:    id,
			})
		}
	}
	if len(errores) > 0 {
		return huma.Error422UnprocessableEntity("Una o más categorías indicadas no existen.", errores...)
	}
	return nil
}

// ListarCategoriasInput es la entrada de GET /api/categorias.
type ListarCategoriasInput struct{}

// ListarCategoriasBody es el cuerpo de la respuesta del catálogo.
type ListarCategoriasBody struct {
	Categorias []Categoria `json:"categorias" nullable:"false" doc:"Categorías disponibles."`
	Total      int         `json:"total" doc:"Cantidad de categorías." example:"2"`
}

// ListarCategoriasOutput es la salida de GET /api/categorias.
type ListarCategoriasOutput struct {
	Body ListarCategoriasBody
}

// listarCategorias implementa GET /api/categorias.
//
// TODO Hito 2: leer el catálogo desde la tabla categorias.
func (*ManejadoresProductos) listarCategorias(_ context.Context, _ *ListarCategoriasInput) (*ListarCategoriasOutput, error) {
	categorias := append([]Categoria(nil), categoriasDemo...)
	sort.Slice(categorias, func(i, j int) bool {
		return categorias[i].Nombre < categorias[j].Nombre
	})
	return &ListarCategoriasOutput{
		Body: ListarCategoriasBody{
			Categorias: categorias,
			Total:      len(categorias),
		},
	}, nil
}
