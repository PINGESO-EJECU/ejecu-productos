// Package service contiene las reglas de negocio del dominio de productos.
package service

import (
	"context"

	"github.com/PINGESO-EJECU/ejecu-productos/apps/api/internal/store"
)

// ServicioProductos define las reglas de negocio. No conoce HTTP.
type ServicioProductos interface {
	Crear(ctx context.Context, entrada store.NuevoProducto) (store.Producto, error)
	Listar(ctx context.Context, filtros store.Filtros) ([]store.Producto, error)
	Obtener(ctx context.Context, id string) (store.Producto, error)
	Actualizar(ctx context.Context, id string, cambios store.CambiosProducto) (store.Producto, error)
	Desactivar(ctx context.Context, id string) error
	ListarDepartamentos(ctx context.Context) ([]store.Departamento, error)
	ListarCategorias(ctx context.Context) ([]store.Categoria, error)
}

// Servicio implementa las reglas sobre un almacén. No conoce SQL ni HTTP.
type Servicio struct {
	almacen store.AlmacenProductos
}

var _ ServicioProductos = (*Servicio)(nil)

// Nuevo crea el servicio con el almacén inyectado.
func Nuevo(almacen store.AlmacenProductos) *Servicio {
	return &Servicio{almacen: almacen}
}

// Crear valida la invariante de precio antes de tocar la persistencia. La
// generación del SKU y la verificación de departamento y categorías viven en
// el store porque ocurren dentro de la misma transacción del insert.
func (s *Servicio) Crear(ctx context.Context, entrada store.NuevoProducto) (store.Producto, error) {
	if err := validarPrecioDeVenta(entrada.PermiteVenta, entrada.PrecioVenta); err != nil {
		return store.Producto{}, err
	}
	return s.almacen.Crear(ctx, entrada)
}

// Listar devuelve los productos activos que cumplen los filtros.
func (s *Servicio) Listar(ctx context.Context, filtros store.Filtros) ([]store.Producto, error) {
	return s.almacen.Listar(ctx, filtros)
}

// Obtener devuelve un producto activo por su identificador.
func (s *Servicio) Obtener(ctx context.Context, id string) (store.Producto, error) {
	return s.almacen.Obtener(ctx, id)
}

// Actualizar aplica un PATCH parcial. La invariante de precio se valida sobre
// el estado final, no solo sobre el cuerpo: habilitar la venta sin precio
// falla aunque el campo precio_venta no venga en la petición.
func (s *Servicio) Actualizar(ctx context.Context, id string, cambios store.CambiosProducto) (store.Producto, error) {
	actual, err := s.almacen.Obtener(ctx, id)
	if err != nil {
		return store.Producto{}, err
	}
	final := actual.ConCambios(cambios)
	if err := validarPrecioDeVenta(final.PermiteVenta, final.PrecioVenta); err != nil {
		return store.Producto{}, err
	}
	return s.almacen.Actualizar(ctx, id, cambios)
}

// Desactivar aplica la baja lógica. Es idempotente.
func (s *Servicio) Desactivar(ctx context.Context, id string) error {
	return s.almacen.Desactivar(ctx, id)
}

// ListarDepartamentos devuelve el catálogo de departamentos.
func (s *Servicio) ListarDepartamentos(ctx context.Context) ([]store.Departamento, error) {
	return s.almacen.ListarDepartamentos(ctx)
}

// ListarCategorias devuelve el catálogo de categorías.
func (s *Servicio) ListarCategorias(ctx context.Context) ([]store.Categoria, error) {
	return s.almacen.ListarCategorias(ctx)
}

func validarPrecioDeVenta(permiteVenta bool, precio *int64) error {
	if !permiteVenta {
		return nil
	}
	if precio == nil || *precio <= 0 {
		return store.ErrPrecioRequerido
	}
	return nil
}
