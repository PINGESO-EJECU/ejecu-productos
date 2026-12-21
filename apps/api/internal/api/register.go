package api

import (
	"net/http"
	"time"

	"github.com/PINGESO-EJECU/ejecu-productos/apps/api/internal/autenticacion"
	"github.com/danielgtaylor/huma/v2"
)

// Registrar registra las operaciones de productos en la API Huma.
func Registrar(api huma.API, manejadores *ManejadoresProductos, validador autenticacion.ValidadorToken) {
	// Deben registrarse antes que las operaciones: Huma toma los middlewares al
	// registrar. credenciales lee el token y autorizar decide el acceso según
	// x-permiso. Las operaciones sin x-permiso (GET públicos) pasan sin token.
	api.UseMiddleware(credenciales, autorizar(api, validador))
	huma.Register(api, huma.Operation{
		OperationID:   "crear-producto",
		Method:        http.MethodPost,
		Path:          "/api/productos",
		Summary:       "Crea un producto",
		Description:   "Crea un producto con SKU autogenerado a partir del departamento y al menos una categoría. El SKU es inmutable.",
		Tags:          []string{"productos"},
		DefaultStatus: http.StatusCreated,
		Errors:        []int{http.StatusUnauthorized, http.StatusForbidden},
		Extensions:    map[string]any{"x-permiso": permisoAdministrar},
	}, manejadores.crear)

	huma.Register(api, huma.Operation{
		OperationID: "listar-productos",
		Method:      http.MethodGet,
		Path:        "/api/productos",
		Summary:     "Lista productos",
		Description: "Lista los productos activos y permite filtrar por categoría, por departamento y por disponibilidad de venta.",
		Tags:        []string{"productos"},
	}, manejadores.listar)

	huma.Register(api, huma.Operation{
		OperationID: "listar-departamentos",
		Method:      http.MethodGet,
		Path:        "/api/departamentos",
		Summary:     "Lista los departamentos disponibles",
		Description: "Devuelve el catálogo de departamentos con el id que se envía al crear un producto y el código que forma su SKU.",
		Tags:        []string{"departamentos"},
	}, manejadores.listarDepartamentos)

	huma.Register(api, huma.Operation{
		OperationID: "listar-categorias",
		Method:      http.MethodGet,
		Path:        "/api/categorias",
		Summary:     "Lista las categorías disponibles",
		Description: "Devuelve el catálogo de categorías con el id que se envía en categoria_ids y su nombre visible.",
		Tags:        []string{"categorias"},
	}, manejadores.listarCategorias)

	huma.Register(api, huma.Operation{
		OperationID: "obtener-producto",
		Method:      http.MethodGet,
		Path:        "/api/productos/{id}",
		Summary:     "Obtiene un producto por su identificador",
		Description: "Devuelve un producto activo por su UUID.",
		Tags:        []string{"productos"},
	}, manejadores.obtener)

	huma.Register(api, huma.Operation{
		OperationID: "actualizar-producto",
		Method:      http.MethodPatch,
		Path:        "/api/productos/{id}",
		Summary:     "Actualiza parcialmente un producto",
		Description: "Actualiza solo los campos enviados. El SKU y el departamento son inmutables.",
		Tags:        []string{"productos"},
		Errors:      []int{http.StatusUnauthorized, http.StatusForbidden},
		Extensions:  map[string]any{"x-permiso": permisoAdministrar},
	}, manejadores.actualizar)

	huma.Register(api, huma.Operation{
		OperationID:   "eliminar-producto",
		Method:        http.MethodDelete,
		Path:          "/api/productos/{id}",
		Summary:       "Desactiva un producto",
		Description:   "Aplica una baja lógica: el producto deja de listarse y de ser accesible por ID.",
		Tags:          []string{"productos"},
		DefaultStatus: http.StatusNoContent,
		Errors:        []int{http.StatusUnauthorized, http.StatusForbidden},
		Extensions:    map[string]any{"x-permiso": permisoAdministrar},
	}, manejadores.eliminar)

	huma.Register(api, huma.Operation{
		OperationID:     "subir-imagen-producto",
		Method:          http.MethodPost,
		Path:            "/api/productos/{id}/imagen",
		Summary:         "Sube o reemplaza la imagen principal",
		Description:     "Sube la imagen principal del producto en multipart/form-data (JPG o PNG, hasta 5 MB). Reemplaza la imagen existente y devuelve el producto actualizado.",
		Tags:            []string{"productos"},
		MaxBodyBytes:    8 * 1024 * 1024,
		BodyReadTimeout: 30 * time.Second,
		Errors:          []int{http.StatusUnauthorized, http.StatusForbidden},
		Extensions:      map[string]any{"x-permiso": permisoAdministrar},
	}, manejadores.subirImagen)

	huma.Register(api, huma.Operation{
		OperationID:   "eliminar-imagen-producto",
		Method:        http.MethodDelete,
		Path:          "/api/productos/{id}/imagen",
		Summary:       "Elimina la imagen principal",
		Description:   "Elimina la imagen principal del producto. Es idempotente si el producto no tiene imagen; devuelve 404 si el producto no existe.",
		Tags:          []string{"productos"},
		DefaultStatus: http.StatusNoContent,
		Errors:        []int{http.StatusUnauthorized, http.StatusForbidden},
		Extensions:    map[string]any{"x-permiso": permisoAdministrar},
	}, manejadores.eliminarImagen)

	huma.Register(api, huma.Operation{
		OperationID: "obtener-imagen-producto",
		Method:      http.MethodGet,
		Path:        "/api/productos/{id}/imagen",
		Summary:     "Obtiene la imagen principal de un producto",
		Description: "Devuelve los bytes de la imagen principal. Acepta ?v=<hash> para cacheo inmutable y ETag/If-None-Match.",
		Tags:        []string{"productos"},
		Responses: map[string]*huma.Response{
			"200": {
				Description: "Imagen principal.",
				Content: map[string]*huma.MediaType{
					"image/jpeg": {Schema: &huma.Schema{Type: "string", Format: "binary"}},
					"image/png":  {Schema: &huma.Schema{Type: "string", Format: "binary"}},
				},
			},
			"304": {Description: "La imagen no cambió."},
		},
	}, manejadores.obtenerImagen)
}
