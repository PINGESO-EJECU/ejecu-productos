package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/PINGESO-EJECU/ejecu-productos/apps/api/internal/service"
	"github.com/PINGESO-EJECU/ejecu-productos/apps/api/internal/store"
	"github.com/danielgtaylor/huma/v2"
)

const baseURLPorDefecto = "http://localhost:5131"

// ManejadoresProductos traduce HTTP a llamadas del servicio. No guarda estado
// ni conoce SQL: la persistencia vive en store.
type ManejadoresProductos struct {
	servicio service.ServicioProductos
	baseURL  string
}

// NuevosManejadoresProductos mantiene el constructor histórico para
// cmd/codegen y mientras Eduardo no cablee el store de PostgreSQL. Usa los
// almacenes en memoria.
func NuevosManejadoresProductos() *ManejadoresProductos {
	return NuevosManejadoresProductosConServicio(
		service.Nuevo(store.NuevaMemoria(), store.NuevaMemoriaImagenes()),
		baseURLPorDefecto,
	)
}

// NuevosManejadoresProductosConServicio inyecta el servicio real y la URL
// pública con la que se construyen las URLs de las imágenes.
func NuevosManejadoresProductosConServicio(servicio service.ServicioProductos, baseURL string) *ManejadoresProductos {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		baseURL = baseURLPorDefecto
	}
	return &ManejadoresProductos{servicio: servicio, baseURL: baseURL}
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
		Body:     m.productoDesdeDominio(producto),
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
		dtos = append(dtos, m.productoDesdeDominio(producto))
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
	return &ObtenerProductoOutput{Body: m.productoDesdeDominio(producto)}, nil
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
	return &ActualizarProductoOutput{Body: m.productoDesdeDominio(producto)}, nil
}

// eliminar implementa DELETE /api/productos/{id} como baja lógica.
func (m *ManejadoresProductos) eliminar(ctx context.Context, input *EliminarProductoInput) (*struct{}, error) {
	if err := m.servicio.Desactivar(ctx, input.ID); err != nil {
		return nil, errorDeDominio(err)
	}
	return nil, nil
}

func (m *ManejadoresProductos) subirImagen(ctx context.Context, input *SubirImagenProductoInput) (*SubirImagenProductoOutput, error) {
	formulario := input.RawBody.Data()
	if formulario == nil {
		return nil, huma.Error400BadRequest("No se pudo leer el formulario de la imagen.")
	}
	archivo := formulario.Archivo
	if !archivo.IsSet {
		return nil, huma.Error422UnprocessableEntity(
			"Falta el archivo de la imagen.",
			&huma.ErrorDetail{Location: "body.archivo", Message: "El archivo es obligatorio."},
		)
	}
	if archivo.File != nil {
		defer func() { _ = archivo.Close() }()
	}

	if archivo.Size > service.MaxImagenBytes {
		return nil, errorDeDominio(store.ErrImagenMuyGrande)
	}
	contenido, err := io.ReadAll(io.LimitReader(archivo, service.MaxImagenBytes+1))
	if err != nil {
		return nil, huma.Error500InternalServerError("No se pudo leer la imagen.")
	}

	producto, err := m.servicio.SubirImagen(ctx, input.ID, contenido, formulario.Alt)
	if err != nil {
		return nil, errorDeDominio(err)
	}
	return &SubirImagenProductoOutput{Body: m.productoDesdeDominio(producto)}, nil
}

func (m *ManejadoresProductos) eliminarImagen(ctx context.Context, input *EliminarImagenProductoInput) (*struct{}, error) {
	if err := m.servicio.EliminarImagen(ctx, input.ID); err != nil {
		return nil, errorDeDominio(err)
	}
	return nil, nil
}

func (m *ManejadoresProductos) obtenerImagen(ctx context.Context, input *ObtenerImagenProductoInput) (*ObtenerImagenProductoOutput, error) {
	imagen, datos, err := m.servicio.ObtenerImagen(ctx, input.ID)
	if err != nil {
		return nil, errorDeDominio(err)
	}

	etag := `"` + imagen.Hash + `"`
	cacheControl := "public, max-age=60"
	if input.Version == imagen.Hash {
		cacheControl = "public, max-age=31536000, immutable"
	}
	if coincideETag(input.IfNoneMatch, etag) {
		return nil, huma.ErrorWithHeaders(huma.Status304NotModified(), http.Header{
			"ETag":                   {etag},
			"Cache-Control":          {cacheControl},
			"X-Content-Type-Options": {"nosniff"},
		})
	}

	return &ObtenerImagenProductoOutput{
		CacheControl:        cacheControl,
		ETag:                etag,
		ContentType:         imagen.ContentType,
		XContentTypeOptions: "nosniff",
		Body:                datos,
	}, nil
}

func coincideETag(cabecera, etag string) bool {
	for _, parte := range strings.Split(cabecera, ",") {
		valor := strings.TrimSpace(parte)
		if valor == "*" || valor == etag {
			return true
		}
	}
	return false
}

func (m *ManejadoresProductos) productoDesdeDominio(producto store.Producto) Producto {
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
	if producto.Imagen != nil {
		url := m.baseURL + "/api/productos/" + producto.ID + "/imagen?v=" + producto.Imagen.Hash
		dto.ImagenURL = &url
		if producto.Imagen.Alt != "" {
			alt := producto.Imagen.Alt
			dto.ImagenAlt = &alt
		}
	}
	return dto
}

// errorDeDominio traduce los errores del store a RFC 9457. Ningún endpoint
// devuelve 409: el SKU lo genera el servicio.
func errorDeDominio(err error) error {
	switch {
	case errors.Is(err, store.ErrDepartamentoNoExiste):
		return huma.Error422UnprocessableEntity("El departamento indicado no existe.")
	case errors.Is(err, store.ErrDepartamentoNoEncontrado):
		return huma.Error404NotFound("Departamento no encontrado.")
	case errors.Is(err, store.ErrCategoriaNoEncontrada):
		return huma.Error404NotFound("Categoría no encontrada.")
	case errors.Is(err, store.ErrDepartamentoCodigoDuplicado):
		return huma.Error422UnprocessableEntity(
			"Ya existe un departamento con ese código.",
			&huma.ErrorDetail{
				Location: "body.codigo",
				Message:  "El código de departamento debe ser único.",
			},
		)
	case errors.Is(err, store.ErrCategoriaNombreDuplicado):
		return huma.Error422UnprocessableEntity(
			"Ya existe una categoría con ese nombre.",
			&huma.ErrorDetail{
				Location: "body.nombre",
				Message:  "El nombre de categoría debe ser único.",
			},
		)
	case errors.Is(err, store.ErrDepartamentoEnUso):
		return huma.Error422UnprocessableEntity("El departamento tiene productos asociados y no se puede eliminar.")
	case errors.Is(err, store.ErrCategoriaEnUso):
		return huma.Error422UnprocessableEntity("La categoría tiene productos asociados y no se puede eliminar.")
	case errors.Is(err, store.ErrNombreRequerido):
		return huma.Error422UnprocessableEntity(
			"El nombre es obligatorio.",
			&huma.ErrorDetail{
				Location: "body.nombre",
				Message:  "El nombre no puede estar vacío.",
			},
		)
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
	case errors.Is(err, store.ErrImagenNoExiste):
		return huma.Error404NotFound("Imagen no encontrada.")
	case errors.Is(err, store.ErrImagenMuyGrande):
		return huma.NewError(http.StatusRequestEntityTooLarge, "La imagen supera el tamaño máximo de 5 MB.")
	case errors.Is(err, store.ErrImagenTipoNoSoportado):
		return huma.Error415UnsupportedMediaType("Formato de imagen no soportado. Usa JPG o PNG.")
	case errors.Is(err, store.ErrImagenInvalida):
		return huma.Error422UnprocessableEntity("La imagen no es válida.")
	case errors.Is(err, store.ErrImagenAltMuyLarga):
		return huma.Error422UnprocessableEntity(
			"El texto alternativo es demasiado largo.",
			&huma.ErrorDetail{
				Location: "body.alt",
				Message:  "El texto alternativo admite como máximo 200 caracteres.",
			},
		)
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
