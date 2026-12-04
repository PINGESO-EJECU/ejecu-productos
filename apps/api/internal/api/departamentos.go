package api

import (
	"context"
	"sort"
)

// Departamento representa un departamento del catálogo. En el Hito 2 vive en
// su propia tabla; el catálogo se publica para que el front y los servicios
// consumidores sepan qué departamento_id enviar al crear un producto.
type Departamento struct {
	ID     string `json:"id" format:"uuid" readOnly:"true" doc:"Identificador UUID del departamento." example:"1b4e28ba-2fa1-11d2-883f-0016d3cca427"`
	Codigo string `json:"codigo" minLength:"2" maxLength:"8" pattern:"^[A-Z0-9]{2,8}$" doc:"Código que se usa como prefijo del SKU de sus productos." example:"BEB"`
	Nombre string `json:"nombre" minLength:"1" maxLength:"120" doc:"Nombre visible del departamento." example:"Bebidas"`
}

// ListarDepartamentosInput es la entrada de GET /api/departamentos.
type ListarDepartamentosInput struct{}

// ListarDepartamentosBody es el cuerpo de la respuesta del catálogo.
type ListarDepartamentosBody struct {
	Departamentos []Departamento `json:"departamentos" nullable:"false" doc:"Departamentos disponibles."`
	Total         int            `json:"total" doc:"Cantidad de departamentos." example:"2"`
}

// ListarDepartamentosOutput es la salida de GET /api/departamentos.
type ListarDepartamentosOutput struct {
	Body ListarDepartamentosBody
}

// listarDepartamentos implementa GET /api/departamentos.
func (m *ManejadoresProductos) listarDepartamentos(ctx context.Context, _ *ListarDepartamentosInput) (*ListarDepartamentosOutput, error) {
	departamentos, err := m.servicio.ListarDepartamentos(ctx)
	if err != nil {
		return nil, errorDeDominio(err)
	}

	dtos := make([]Departamento, 0, len(departamentos))
	for _, departamento := range departamentos {
		dtos = append(dtos, Departamento{
			ID:     departamento.ID,
			Codigo: departamento.Codigo,
			Nombre: departamento.Nombre,
		})
	}
	sort.Slice(dtos, func(i, j int) bool {
		return dtos[i].Codigo < dtos[j].Codigo
	})

	return &ListarDepartamentosOutput{
		Body: ListarDepartamentosBody{
			Departamentos: dtos,
			Total:         len(dtos),
		},
	}, nil
}
