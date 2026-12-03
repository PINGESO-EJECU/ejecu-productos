package api

import (
	"context"
	"sort"
)

// Categoria representa una categoría del catálogo.
//
// Productos es el dueño de las categorías (DAS: dueño único por dato): los
// productos guardan categoria_ids y este catálogo publica a qué corresponde
// cada id. En el Hito 2 vive en la tabla categorias.
type Categoria struct {
	ID     string `json:"id" format:"uuid" readOnly:"true" doc:"Identificador UUID de la categoría." example:"7c9e6679-7425-40de-944b-e07fc1f90ae7"`
	Nombre string `json:"nombre" minLength:"1" maxLength:"120" doc:"Nombre visible de la categoría." example:"Cafetería"`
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
func (m *ManejadoresProductos) listarCategorias(ctx context.Context, _ *ListarCategoriasInput) (*ListarCategoriasOutput, error) {
	categorias, err := m.servicio.ListarCategorias(ctx)
	if err != nil {
		return nil, errorDeDominio(err)
	}

	dtos := make([]Categoria, 0, len(categorias))
	for _, categoria := range categorias {
		dtos = append(dtos, Categoria{
			ID:     categoria.ID,
			Nombre: categoria.Nombre,
		})
	}
	sort.Slice(dtos, func(i, j int) bool {
		return dtos[i].Nombre < dtos[j].Nombre
	})

	return &ListarCategoriasOutput{
		Body: ListarCategoriasBody{
			Categorias: dtos,
			Total:      len(dtos),
		},
	}, nil
}
