package api

import (
	"context"
	"errors"
	"fmt"

	"github.com/PINGESO-EJECU/ejecu-productos/apps/api/internal/service"
	"github.com/PINGESO-EJECU/ejecu-productos/apps/api/internal/store"
	"github.com/danielgtaylor/huma/v2"
)

// ManejadoresProductos traduce HTTP a llamadas del servicio. No guarda estado
// ni conoce SQL: la persistencia vive en store.
type ManejadoresProductos struct {
	servicio service.ServicioProductos
}

// NuevosManejadoresProductos mantiene el constructor histórico para
// cmd/codegen y mientras Eduardo no cablee el store de PostgreSQL. Usa el
// almacén en memoria.
func NuevosManejadoresProductos() *ManejadoresProductos {
	return NuevosManejadoresProductosConServicio(service.Nuevo(store.NuevaMemoria()))
}

// NuevosManejadoresProductosConServicio inyecta el servicio real.
func NuevosManejadoresProductosConServicio(servicio service.ServicioProductos) *ManejadoresProductos {
	return &ManejadoresProductos{servicio: servicio}
}

// crear implementa POST /api/productos. El SKU lo genera el store a partir del
// departamento; el cliente no lo envía.
func (m *ManejadoresProductos) crear(ctx context.Context, input *CrearProductoInput) (*CrearProductoOutput, error) {
	producto, err := m.servicio.Crear(ctx, store.NuevoProducto{
		DepartamentoID: input.Body.DepartamentoID,
		Nombre:         input.Body.Nombre,
		Descripcion:    input.Body.Descripcion,
		CategoriaIDs:   input.Body.CategoriaIDs,
		CostoUnitario:  input.Body.CostoUnitario,
		PrecioVenta:    input.Body.PrecioVenta,
		TipoImpuesto:   input.Body.TipoImpuesto,
		PermiteVenta:   input.Body.PermiteVenta,
	})
	if err != nil {
		return nil, errorDeDominio(err)
	}
	return &CrearProductoOutput{
		Location: "/api/productos/" + producto.ID,
		Body:     productoDesdeDominio(producto),
	}, nil
}

// listar implementa GET /api/productos.
func (m *ManejadoresProductos) listar(ctx context.Context, input *ListarProductosInput) (*ListarProductosOutput, error) {
	var permiteVenta *bool
	if input.PermiteVenta.Definido {
		valor := input.PermiteVenta.Valor
		permiteVenta = &valor
	}

	productos, err := m.servicio.Listar(ctx, store.Filtros{
		CategoriaID:    input.CategoriaID,
		DepartamentoID: input.DepartamentoID,
		PermiteVenta:   permiteVenta,
	})
	if err != nil {
		return nil, errorDeDominio(err)
	}

	dtos := make([]Producto, 0, len(productos))
	for _, producto := range productos {
		dtos = append(dtos, productoDesdeDominio(producto))
	}
	return &ListarProductosOutput{
		Body: ListarProductosBody{
			Productos: dtos,
			Total:     len(dtos),
		},
	}, nil
}

// obtener implementa GET /api/productos/{id}.
func (m *ManejadoresProductos) obtener(ctx context.Context, input *ObtenerProductoInput) (*ObtenerProductoOutput, error) {
	producto, err := m.servicio.Obtener(ctx, input.ID)
	if err != nil {
		return nil, errorDeDominio(err)
	}
	return &ObtenerProductoOutput{Body: productoDesdeDominio(producto)}, nil
}

// actualizar implementa PATCH /api/productos/{id}. El SKU y el departamento no
// se modifican: cambiarlos alteraría el identificador de negocio del producto.
func (m *ManejadoresProductos) actualizar(ctx context.Context, input *ActualizarProductoInput) (*ActualizarProductoOutput, error) {
	producto, err := m.servicio.Actualizar(ctx, input.ID, store.CambiosProducto{
		Nombre:        input.Body.Nombre,
		Descripcion:   input.Body.Descripcion,
		CategoriaIDs:  input.Body.CategoriaIDs,
		CostoUnitario: input.Body.CostoUnitario,
		PrecioVenta:   input.Body.PrecioVenta,
		TipoImpuesto:  input.Body.TipoImpuesto,
		PermiteVenta:  input.Body.PermiteVenta,
	})
	if err != nil {
		return nil, errorDeDominio(err)
	}
	return &ActualizarProductoOutput{Body: productoDesdeDominio(producto)}, nil
}

// eliminar implementa DELETE /api/productos/{id} como baja lógica.
func (m *ManejadoresProductos) eliminar(ctx context.Context, input *EliminarProductoInput) (*struct{}, error) {
	if err := m.servicio.Desactivar(ctx, input.ID); err != nil {
		return nil, errorDeDominio(err)
	}
	return nil, nil
}

func productoDesdeDominio(producto store.Producto) Producto {
	dto := Producto{
		ID:             producto.ID,
		SKU:            producto.SKU,
		DepartamentoID: producto.DepartamentoID,
		Nombre:         producto.Nombre,
		Descripcion:    producto.Descripcion,
		CategoriaIDs:   append([]string(nil), producto.CategoriaIDs...),
		CostoUnitario:  producto.CostoUnitario,
		TipoImpuesto:   producto.TipoImpuesto,
		PermiteVenta:   producto.PermiteVenta,
		Activo:         producto.Activo,
		CreadoEn:       producto.CreadoEn,
		ActualizadoEn:  producto.ActualizadoEn,
	}
	if producto.PrecioVenta != nil {
		precio := *producto.PrecioVenta
		dto.PrecioVenta = &precio
	}
	return dto
}

// errorDeDominio traduce los errores del store a RFC 9457. Ningún endpoint
// devuelve 409: el SKU lo genera el servicio.
func errorDeDominio(err error) error {
	switch {
	case errors.Is(err, store.ErrDepartamentoNoExiste):
		return huma.Error422UnprocessableEntity("El departamento indicado no existe.")
	case errors.Is(err, store.ErrProductoNoExiste):
		return huma.Error404NotFound("Producto no encontrado.")
	case errors.Is(err, store.ErrPrecioRequerido):
		return huma.Error422UnprocessableEntity(
			"Un producto a la venta necesita precio de venta.",
			&huma.ErrorDetail{
				Location: "body.precio_venta",
				Message:  "Falta un precio de venta mayor que cero.",
			},
		)
	case errors.Is(err, store.ErrSKUConflicto):
		return huma.Error500InternalServerError("No se pudo generar el SKU.")
	}

	var categoriasInexistentes *store.CategoriasInexistentesError
	if errors.As(err, &categoriasInexistentes) {
		detalles := make([]error, 0, len(categoriasInexistentes.Faltantes))
		for _, faltante := range categoriasInexistentes.Faltantes {
			detalles = append(detalles, &huma.ErrorDetail{
				Location: fmt.Sprintf("body.categoria_ids[%d]", faltante.Indice),
				Message:  "La categoría no existe.",
				Value:    faltante.ID,
			})
		}
		return huma.Error422UnprocessableEntity(
			"Una o más categorías indicadas no existen.",
			detalles...,
		)
	}

	return huma.Error500InternalServerError("No se pudo completar la operación.")
}
