package api

import (
	"context"
	"sort"

	"github.com/PINGESO-EJECU/ejecu-productos/apps/api/internal/store"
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
		dtos = append(dtos, categoriaDesdeDominio(categoria))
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

// ObtenerCategoriaInput es la entrada de GET /api/categorias/{id}.
type ObtenerCategoriaInput struct {
	ID string `path:"id" format:"uuid" doc:"Identificador UUID de la categoría."`
}

// ObtenerCategoriaOutput es la salida de GET /api/categorias/{id}.
type ObtenerCategoriaOutput struct {
	Body Categoria
}

// CrearCategoriaBody es el cuerpo de POST /api/categorias.
type CrearCategoriaBody struct {
	Nombre string `json:"nombre" required:"true" minLength:"1" maxLength:"120" doc:"Nombre visible de la categoría." example:"Labiales"`
}

// CrearCategoriaInput es la entrada de POST /api/categorias.
type CrearCategoriaInput struct {
	Body CrearCategoriaBody
}

// CrearCategoriaOutput es la salida de POST /api/categorias.
type CrearCategoriaOutput struct {
	Location string `header:"Location" doc:"URL de la categoría creada."`
	Body     Categoria
}

// ActualizarCategoriaBody es el cuerpo de PATCH /api/categorias/{id}.
type ActualizarCategoriaBody struct {
	Nombre *string `json:"nombre,omitempty" minLength:"1" maxLength:"120" doc:"Nuevo nombre visible de la categoría." example:"Labiales mate"`
}

// ActualizarCategoriaInput es la entrada de PATCH /api/categorias/{id}.
type ActualizarCategoriaInput struct {
	ID   string `path:"id" format:"uuid" doc:"Identificador UUID de la categoría."`
	Body ActualizarCategoriaBody
}

// ActualizarCategoriaOutput es la salida de PATCH /api/categorias/{id}.
type ActualizarCategoriaOutput struct {
	Body Categoria
}

// EliminarCategoriaInput es la entrada de DELETE /api/categorias/{id}.
type EliminarCategoriaInput struct {
	ID string `path:"id" format:"uuid" doc:"Identificador UUID de la categoría."`
}

// obtenerCategoria implementa GET /api/categorias/{id}.
func (m *ManejadoresProductos) obtenerCategoria(ctx context.Context, input *ObtenerCategoriaInput) (*ObtenerCategoriaOutput, error) {
	categoria, err := m.servicio.ObtenerCategoria(ctx, input.ID)
	if err != nil {
		return nil, errorDeDominio(err)
	}
	return &ObtenerCategoriaOutput{Body: categoriaDesdeDominio(categoria)}, nil
}

// crearCategoria implementa POST /api/categorias.
func (m *ManejadoresProductos) crearCategoria(ctx context.Context, input *CrearCategoriaInput) (*CrearCategoriaOutput, error) {
	categoria, err := m.servicio.CrearCategoria(ctx, store.NuevoCategoria{
		Nombre: input.Body.Nombre,
	})
	if err != nil {
		return nil, errorDeDominio(err)
	}
	return &CrearCategoriaOutput{
		Location: "/api/categorias/" + categoria.ID,
		Body:     categoriaDesdeDominio(categoria),
	}, nil
}

// actualizarCategoria implementa PATCH /api/categorias/{id}.
func (m *ManejadoresProductos) actualizarCategoria(ctx context.Context, input *ActualizarCategoriaInput) (*ActualizarCategoriaOutput, error) {
	categoria, err := m.servicio.ActualizarCategoria(ctx, input.ID, store.CambiosCategoria{
		Nombre: input.Body.Nombre,
	})
	if err != nil {
		return nil, errorDeDominio(err)
	}
	return &ActualizarCategoriaOutput{Body: categoriaDesdeDominio(categoria)}, nil
}

// eliminarCategoria implementa DELETE /api/categorias/{id}.
func (m *ManejadoresProductos) eliminarCategoria(ctx context.Context, input *EliminarCategoriaInput) (*struct{}, error) {
	if err := m.servicio.EliminarCategoria(ctx, input.ID); err != nil {
		return nil, errorDeDominio(err)
	}
	return nil, nil
}

func categoriaDesdeDominio(categoria store.Categoria) Categoria {
	return Categoria{
		ID:     categoria.ID,
		Nombre: categoria.Nombre,
	}
}
