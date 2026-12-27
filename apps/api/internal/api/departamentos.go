package api

import (
	"context"
	"sort"

	"github.com/PINGESO-EJECU/ejecu-productos/apps/api/internal/store"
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
		dtos = append(dtos, departamentoDesdeDominio(departamento))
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

// ObtenerDepartamentoInput es la entrada de GET /api/departamentos/{id}.
type ObtenerDepartamentoInput struct {
	ID string `path:"id" format:"uuid" doc:"Identificador UUID del departamento."`
}

// ObtenerDepartamentoOutput es la salida de GET /api/departamentos/{id}.
type ObtenerDepartamentoOutput struct {
	Body Departamento
}

// CrearDepartamentoBody es el cuerpo de POST /api/departamentos.
type CrearDepartamentoBody struct {
	Codigo string `json:"codigo" required:"true" minLength:"2" maxLength:"8" pattern:"^[A-Z0-9]{2,8}$" doc:"Código que se usa como prefijo del SKU de sus productos. Es inmutable." example:"LIM"`
	Nombre string `json:"nombre" required:"true" minLength:"1" maxLength:"120" doc:"Nombre visible del departamento." example:"Limpieza"`
}

// CrearDepartamentoInput es la entrada de POST /api/departamentos.
type CrearDepartamentoInput struct {
	Body CrearDepartamentoBody
}

// CrearDepartamentoOutput es la salida de POST /api/departamentos.
type CrearDepartamentoOutput struct {
	Location string `header:"Location" doc:"URL del departamento creado."`
	Body     Departamento
}

// ActualizarDepartamentoBody es el cuerpo de PATCH /api/departamentos/{id}.
// No incluye codigo: forma el prefijo del SKU y es inmutable.
type ActualizarDepartamentoBody struct {
	Nombre *string `json:"nombre,omitempty" minLength:"1" maxLength:"120" doc:"Nuevo nombre visible del departamento." example:"Aseo"`
}

// ActualizarDepartamentoInput es la entrada de PATCH /api/departamentos/{id}.
type ActualizarDepartamentoInput struct {
	ID   string `path:"id" format:"uuid" doc:"Identificador UUID del departamento."`
	Body ActualizarDepartamentoBody
}

// ActualizarDepartamentoOutput es la salida de PATCH /api/departamentos/{id}.
type ActualizarDepartamentoOutput struct {
	Body Departamento
}

// EliminarDepartamentoInput es la entrada de DELETE /api/departamentos/{id}.
type EliminarDepartamentoInput struct {
	ID string `path:"id" format:"uuid" doc:"Identificador UUID del departamento."`
}

// obtenerDepartamento implementa GET /api/departamentos/{id}.
func (m *ManejadoresProductos) obtenerDepartamento(ctx context.Context, input *ObtenerDepartamentoInput) (*ObtenerDepartamentoOutput, error) {
	departamento, err := m.servicio.ObtenerDepartamento(ctx, input.ID)
	if err != nil {
		return nil, errorDeDominio(err)
	}
	return &ObtenerDepartamentoOutput{Body: departamentoDesdeDominio(departamento)}, nil
}

// crearDepartamento implementa POST /api/departamentos.
func (m *ManejadoresProductos) crearDepartamento(ctx context.Context, input *CrearDepartamentoInput) (*CrearDepartamentoOutput, error) {
	departamento, err := m.servicio.CrearDepartamento(ctx, store.NuevoDepartamento{
		Codigo: input.Body.Codigo,
		Nombre: input.Body.Nombre,
	})
	if err != nil {
		return nil, errorDeDominio(err)
	}
	return &CrearDepartamentoOutput{
		Location: "/api/departamentos/" + departamento.ID,
		Body:     departamentoDesdeDominio(departamento),
	}, nil
}

// actualizarDepartamento implementa PATCH /api/departamentos/{id}.
func (m *ManejadoresProductos) actualizarDepartamento(ctx context.Context, input *ActualizarDepartamentoInput) (*ActualizarDepartamentoOutput, error) {
	departamento, err := m.servicio.ActualizarDepartamento(ctx, input.ID, store.CambiosDepartamento{
		Nombre: input.Body.Nombre,
	})
	if err != nil {
		return nil, errorDeDominio(err)
	}
	return &ActualizarDepartamentoOutput{Body: departamentoDesdeDominio(departamento)}, nil
}

// eliminarDepartamento implementa DELETE /api/departamentos/{id}.
func (m *ManejadoresProductos) eliminarDepartamento(ctx context.Context, input *EliminarDepartamentoInput) (*struct{}, error) {
	if err := m.servicio.EliminarDepartamento(ctx, input.ID); err != nil {
		return nil, errorDeDominio(err)
	}
	return nil, nil
}

func departamentoDesdeDominio(departamento store.Departamento) Departamento {
	return Departamento{
		ID:     departamento.ID,
		Codigo: departamento.Codigo,
		Nombre: departamento.Nombre,
	}
}
