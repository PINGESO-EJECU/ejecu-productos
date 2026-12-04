// Package store contiene el acceso a PostgreSQL y los tipos de dominio.
package store

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// Producto es el modelo de dominio que comparten service y store.
type Producto struct {
	ID             string
	SKU            string
	DepartamentoID string
	Nombre         string
	Descripcion    string
	CategoriaIDs   []string
	CostoUnitario  int64
	PrecioVenta    *int64
	TipoImpuesto   string
	PermiteVenta   bool
	Activo         bool
	CreadoEn       time.Time
	ActualizadoEn  time.Time
}

// Departamento es el catálogo que usa el SKU como prefijo.
type Departamento struct {
	ID     string
	Codigo string
	Nombre string
}

// Categoria es el catálogo de categorías del servicio.
type Categoria struct {
	ID     string
	Nombre string
}

// Filtros son los filtros opcionales del listado.
type Filtros struct {
	CategoriaID    string
	DepartamentoID string
	PermiteVenta   *bool
}

// NuevoProducto es la entrada de una creación. No incluye SKU: lo genera el
// store dentro de la misma transacción a partir del departamento.
type NuevoProducto struct {
	DepartamentoID string
	Nombre         string
	Descripcion    string
	CategoriaIDs   []string
	CostoUnitario  int64
	PrecioVenta    *int64
	TipoImpuesto   string
	PermiteVenta   bool
}

// CambiosProducto es la entrada de un PATCH. Los punteros distinguen "no
// enviado" de "enviado con valor cero". No incluye SKU ni departamento_id:
// ambos son inmutables.
type CambiosProducto struct {
	Nombre        *string
	Descripcion   *string
	CategoriaIDs  *[]string
	CostoUnitario *int64
	PrecioVenta   *int64
	TipoImpuesto  *string
	PermiteVenta  *bool
}

// Errores de dominio que el handler traduce a códigos HTTP.
var (
	ErrDepartamentoNoExiste = errors.New("el departamento no existe")
	ErrProductoNoExiste     = errors.New("el producto no existe")
	ErrPrecioRequerido      = errors.New("un producto a la venta necesita precio")
	ErrSKUConflicto         = errors.New("el SKU ya existe")
)

// CategoriaInexistente indica qué posición de categoria_ids no existe.
type CategoriaInexistente struct {
	Indice int
	ID     string
}

// CategoriasInexistentesError agrupa todas las posiciones inválidas para que
// el handler pueda responder un detalle por índice.
type CategoriasInexistentesError struct {
	Faltantes []CategoriaInexistente
}

func (e *CategoriasInexistentesError) Error() string {
	return fmt.Sprintf("%d categoría(s) inexistente(s)", len(e.Faltantes))
}

// PrecioValido aplica la invariante del dominio: un producto a la venta
// necesita un precio mayor que cero. El store la usa como red de seguridad
// además de la validación del service y del CHECK de PostgreSQL.
func (p Producto) PrecioValido() bool {
	return !p.PermiteVenta || (p.PrecioVenta != nil && *p.PrecioVenta > 0)
}

// ConCambios devuelve una copia del producto con los cambios aplicados. No
// modifica sku ni departamento_id.
func (p Producto) ConCambios(c CambiosProducto) Producto {
	copia := clonarProducto(p)
	if c.Nombre != nil {
		copia.Nombre = *c.Nombre
	}
	if c.Descripcion != nil {
		copia.Descripcion = *c.Descripcion
	}
	if c.CategoriaIDs != nil {
		copia.CategoriaIDs = append([]string(nil), (*c.CategoriaIDs)...)
	}
	if c.CostoUnitario != nil {
		copia.CostoUnitario = *c.CostoUnitario
	}
	if c.PrecioVenta != nil {
		copia.PrecioVenta = copiarPrecio(c.PrecioVenta)
	}
	if c.TipoImpuesto != nil {
		copia.TipoImpuesto = *c.TipoImpuesto
	}
	if c.PermiteVenta != nil {
		copia.PermiteVenta = *c.PermiteVenta
	}
	return copia
}

// AlmacenProductos define la persistencia. La implementación Postgres la
// escribe Eduardo cuando existan el esquema y pgx; Memoria es el fake para
// desarrollo y pruebas.
type AlmacenProductos interface {
	Crear(ctx context.Context, entrada NuevoProducto) (Producto, error)
	Listar(ctx context.Context, filtros Filtros) ([]Producto, error)
	Obtener(ctx context.Context, id string) (Producto, error)
	Actualizar(ctx context.Context, id string, cambios CambiosProducto) (Producto, error)
	Desactivar(ctx context.Context, id string) error
	ListarDepartamentos(ctx context.Context) ([]Departamento, error)
	ListarCategorias(ctx context.Context) ([]Categoria, error)
}

// formatearSKU arma el identificador de negocio. El formato configurable por
// instancia queda como deuda del Hito 2.
func formatearSKU(codigo string, secuencial int64) string {
	return fmt.Sprintf("%s-%06d", codigo, secuencial)
}

func clonarProducto(p Producto) Producto {
	copia := p
	copia.CategoriaIDs = append([]string(nil), p.CategoriaIDs...)
	copia.PrecioVenta = copiarPrecio(p.PrecioVenta)
	return copia
}

func copiarPrecio(p *int64) *int64 {
	if p == nil {
		return nil
	}
	valor := *p
	return &valor
}
