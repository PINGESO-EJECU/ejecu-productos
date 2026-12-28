// Package service contiene las reglas de negocio del dominio de productos.
package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/PINGESO-EJECU/ejecu-productos/apps/api/internal/store"
)

const (
	// MaxImagenBytes es el tamaño máximo aceptado para la imagen principal.
	MaxImagenBytes int64 = 5 * 1024 * 1024
	maxImagenAlt         = 200
)

// ServicioProductos define las reglas de negocio. No conoce HTTP.
type ServicioProductos interface {
	Crear(ctx context.Context, entrada store.NuevoProducto) (store.Producto, error)
	Listar(ctx context.Context, filtros store.Filtros) ([]store.Producto, error)
	Obtener(ctx context.Context, id string) (store.Producto, error)
	Actualizar(ctx context.Context, id string, cambios store.CambiosProducto) (store.Producto, error)
	Desactivar(ctx context.Context, id string) error
	SubirImagen(ctx context.Context, productoID string, contenido []byte, alt string) (store.Producto, error)
	EliminarImagen(ctx context.Context, productoID string) error
	ObtenerImagen(ctx context.Context, productoID string) (store.ImagenProducto, []byte, error)
	ListarDepartamentos(ctx context.Context) ([]store.Departamento, error)
	ObtenerDepartamento(ctx context.Context, id string) (store.Departamento, error)
	CrearDepartamento(ctx context.Context, entrada store.NuevoDepartamento) (store.Departamento, error)
	ActualizarDepartamento(ctx context.Context, id string, cambios store.CambiosDepartamento) (store.Departamento, error)
	EliminarDepartamento(ctx context.Context, id string) error
	ListarCategorias(ctx context.Context) ([]store.Categoria, error)
	ObtenerCategoria(ctx context.Context, id string) (store.Categoria, error)
	CrearCategoria(ctx context.Context, entrada store.NuevoCategoria) (store.Categoria, error)
	ActualizarCategoria(ctx context.Context, id string, cambios store.CambiosCategoria) (store.Categoria, error)
	EliminarCategoria(ctx context.Context, id string) error
}

// Servicio implementa las reglas sobre un almacén. No conoce SQL ni HTTP.
type Servicio struct {
	almacen  store.AlmacenProductos
	imagenes store.AlmacenImagenes
}

var _ ServicioProductos = (*Servicio)(nil)

// Nuevo crea el servicio con los almacenes inyectados.
func Nuevo(almacen store.AlmacenProductos, imagenes store.AlmacenImagenes) *Servicio {
	return &Servicio{almacen: almacen, imagenes: imagenes}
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

// SubirImagen valida el archivo, lo guarda en el almacén y reemplaza la
// metadata de la imagen principal. Si la validación o el guardado fallan, el
// producto queda intacto.
func (s *Servicio) SubirImagen(ctx context.Context, productoID string, contenido []byte, alt string) (store.Producto, error) {
	alt = strings.TrimSpace(alt)
	if utf8.RuneCountInString(alt) > maxImagenAlt {
		return store.Producto{}, store.ErrImagenAltMuyLarga
	}

	imagen, err := validarImagen(contenido)
	if err != nil {
		return store.Producto{}, err
	}

	actual, err := s.almacen.Obtener(ctx, productoID)
	if err != nil {
		return store.Producto{}, err
	}

	imagen.Clave = claveImagen(productoID, imagen.Hash, imagen.ContentType)
	imagen.Alt = alt

	if err := s.imagenes.Guardar(ctx, imagen.Clave, contenido); err != nil {
		return store.Producto{}, err
	}
	if err := s.almacen.GuardarImagen(ctx, productoID, imagen); err != nil {
		_ = s.imagenes.Eliminar(ctx, imagen.Clave)
		return store.Producto{}, err
	}

	if actual.Imagen != nil && actual.Imagen.Clave != imagen.Clave {
		_ = s.imagenes.Eliminar(ctx, actual.Imagen.Clave)
	}

	return s.almacen.Obtener(ctx, productoID)
}

// EliminarImagen borra la metadata y el archivo de la imagen principal. Si el
// producto no tiene imagen devuelve nil (idempotente).
func (s *Servicio) EliminarImagen(ctx context.Context, productoID string) error {
	actual, err := s.almacen.Obtener(ctx, productoID)
	if err != nil {
		return err
	}
	if actual.Imagen == nil {
		return nil
	}
	if err := s.almacen.EliminarImagen(ctx, productoID); err != nil {
		return err
	}
	_ = s.imagenes.Eliminar(ctx, actual.Imagen.Clave)
	return nil
}

// ObtenerImagen devuelve la metadata y los bytes de la imagen principal.
func (s *Servicio) ObtenerImagen(ctx context.Context, productoID string) (store.ImagenProducto, []byte, error) {
	producto, err := s.almacen.Obtener(ctx, productoID)
	if err != nil {
		return store.ImagenProducto{}, nil, err
	}
	if producto.Imagen == nil {
		return store.ImagenProducto{}, nil, store.ErrImagenNoExiste
	}
	datos, err := s.imagenes.Leer(ctx, producto.Imagen.Clave)
	if err != nil {
		if errors.Is(err, store.ErrImagenNoExiste) {
			return store.ImagenProducto{}, nil, store.ErrImagenNoExiste
		}
		return store.ImagenProducto{}, nil, err
	}
	return *producto.Imagen, datos, nil
}

func validarImagen(contenido []byte) (store.ImagenProducto, error) {
	if len(contenido) == 0 {
		return store.ImagenProducto{}, store.ErrImagenInvalida
	}
	if int64(len(contenido)) > MaxImagenBytes {
		return store.ImagenProducto{}, store.ErrImagenMuyGrande
	}

	contentType := http.DetectContentType(contenido)
	if contentType != "image/jpeg" && contentType != "image/png" {
		return store.ImagenProducto{}, store.ErrImagenTipoNoSoportado
	}

	config, formato, err := image.DecodeConfig(bytes.NewReader(contenido))
	if err != nil || config.Width <= 0 || config.Height <= 0 {
		return store.ImagenProducto{}, store.ErrImagenInvalida
	}
	if (contentType == "image/jpeg" && formato != "jpeg") || (contentType == "image/png" && formato != "png") {
		return store.ImagenProducto{}, store.ErrImagenInvalida
	}

	sum := sha256.Sum256(contenido)
	return store.ImagenProducto{
		ContentType: contentType,
		Tamano:      int64(len(contenido)),
		Hash:        hex.EncodeToString(sum[:]),
	}, nil
}

func claveImagen(productoID, hash, contentType string) string {
	extension := ".jpg"
	if contentType == "image/png" {
		extension = ".png"
	}
	return "productos/" + productoID + "/" + hash + extension
}

// ListarDepartamentos devuelve el catálogo de departamentos.
func (s *Servicio) ListarDepartamentos(ctx context.Context) ([]store.Departamento, error) {
	return s.almacen.ListarDepartamentos(ctx)
}

// ObtenerDepartamento devuelve un departamento por su identificador.
func (s *Servicio) ObtenerDepartamento(ctx context.Context, id string) (store.Departamento, error) {
	return s.almacen.ObtenerDepartamento(ctx, id)
}

// CrearDepartamento incorpora un departamento al catálogo.
func (s *Servicio) CrearDepartamento(ctx context.Context, entrada store.NuevoDepartamento) (store.Departamento, error) {
	nombre, err := normalizarNombreCatalogo(entrada.Nombre)
	if err != nil {
		return store.Departamento{}, err
	}
	entrada.Nombre = nombre
	return s.almacen.CrearDepartamento(ctx, entrada)
}

// ActualizarDepartamento cambia el nombre visible del departamento. El código
// es inmutable porque forma el prefijo del SKU de sus productos.
func (s *Servicio) ActualizarDepartamento(ctx context.Context, id string, cambios store.CambiosDepartamento) (store.Departamento, error) {
	if cambios.Nombre != nil {
		nombre, err := normalizarNombreCatalogo(*cambios.Nombre)
		if err != nil {
			return store.Departamento{}, err
		}
		cambios.Nombre = &nombre
	}
	return s.almacen.ActualizarDepartamento(ctx, id, cambios)
}

// EliminarDepartamento borra un departamento solo si no tiene productos.
func (s *Servicio) EliminarDepartamento(ctx context.Context, id string) error {
	return s.almacen.EliminarDepartamento(ctx, id)
}

// ListarCategorias devuelve el catálogo de categorías.
func (s *Servicio) ListarCategorias(ctx context.Context) ([]store.Categoria, error) {
	return s.almacen.ListarCategorias(ctx)
}

// ObtenerCategoria devuelve una categoría por su identificador.
func (s *Servicio) ObtenerCategoria(ctx context.Context, id string) (store.Categoria, error) {
	return s.almacen.ObtenerCategoria(ctx, id)
}

// CrearCategoria incorpora una categoría al catálogo.
func (s *Servicio) CrearCategoria(ctx context.Context, entrada store.NuevoCategoria) (store.Categoria, error) {
	nombre, err := normalizarNombreCatalogo(entrada.Nombre)
	if err != nil {
		return store.Categoria{}, err
	}
	entrada.Nombre = nombre
	return s.almacen.CrearCategoria(ctx, entrada)
}

// ActualizarCategoria cambia el nombre visible de la categoría.
func (s *Servicio) ActualizarCategoria(ctx context.Context, id string, cambios store.CambiosCategoria) (store.Categoria, error) {
	if cambios.Nombre != nil {
		nombre, err := normalizarNombreCatalogo(*cambios.Nombre)
		if err != nil {
			return store.Categoria{}, err
		}
		cambios.Nombre = &nombre
	}
	return s.almacen.ActualizarCategoria(ctx, id, cambios)
}

// EliminarCategoria borra una categoría solo si ningún producto la usa.
func (s *Servicio) EliminarCategoria(ctx context.Context, id string) error {
	return s.almacen.EliminarCategoria(ctx, id)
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

// normalizarNombreCatalogo recorta espacios y rechaza nombres vacíos tanto al
// crear como al actualizar departamentos y categorías.
func normalizarNombreCatalogo(nombre string) (string, error) {
	nombre = strings.TrimSpace(nombre)
	if nombre == "" {
		return "", store.ErrNombreRequerido
	}
	return nombre, nil
}
