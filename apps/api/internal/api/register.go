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
		OperationID: "obtener-departamento",
		Method:      http.MethodGet,
		Path:        "/api/departamentos/{id}",
		Summary:     "Obtiene un departamento por su identificador",
		Description: "Devuelve un departamento del catálogo por su UUID.",
		Tags:        []string{"departamentos"},
	}, manejadores.obtenerDepartamento)

	huma.Register(api, huma.Operation{
		OperationID:   "crear-departamento",
		Method:        http.MethodPost,
		Path:          "/api/departamentos",
		Summary:       "Crea un departamento",
		Description:   "Crea un departamento con su código (prefijo del SKU) y nombre visible. El código es inmutable.",
		Tags:          []string{"departamentos"},
		DefaultStatus: http.StatusCreated,
		Errors:        []int{http.StatusUnauthorized, http.StatusForbidden},
		Extensions:    map[string]any{"x-permiso": permisoAdministrar},
	}, manejadores.crearDepartamento)

	huma.Register(api, huma.Operation{
		OperationID: "actualizar-departamento",
		Method:      http.MethodPatch,
		Path:        "/api/departamentos/{id}",
		Summary:     "Actualiza el nombre de un departamento",
		Description: "Actualiza solo el nombre visible. El código forma el prefijo del SKU y es inmutable.",
		Tags:        []string{"departamentos"},
		Errors:      []int{http.StatusUnauthorized, http.StatusForbidden},
		Extensions:  map[string]any{"x-permiso": permisoAdministrar},
	}, manejadores.actualizarDepartamento)

	huma.Register(api, huma.Operation{
		OperationID:   "eliminar-departamento",
		Method:        http.MethodDelete,
		Path:          "/api/departamentos/{id}",
		Summary:       "Elimina un departamento sin productos",
		Description:   "Elimina un departamento si ningún producto lo usa. Si tiene productos asociados responde 422.",
		Tags:          []string{"departamentos"},
		DefaultStatus: http.StatusNoContent,
		Errors:        []int{http.StatusUnauthorized, http.StatusForbidden},
		Extensions:    map[string]any{"x-permiso": permisoAdministrar},
	}, manejadores.eliminarDepartamento)

	huma.Register(api, huma.Operation{
		OperationID: "listar-categorias",
		Method:      http.MethodGet,
		Path:        "/api/categorias",
		Summary:     "Lista las categorías disponibles",
		Description: "Devuelve el catálogo de categorías con el id que se envía en categoria_ids y su nombre visible.",
		Tags:        []string{"categorias"},
	}, manejadores.listarCategorias)

	huma.Register(api, huma.Operation{
		OperationID: "obtener-categoria",
		Method:      http.MethodGet,
		Path:        "/api/categorias/{id}",
		Summary:     "Obtiene una categoría por su identificador",
		Description: "Devuelve una categoría del catálogo por su UUID.",
		Tags:        []string{"categorias"},
	}, manejadores.obtenerCategoria)

	huma.Register(api, huma.Operation{
		OperationID:   "crear-categoria",
		Method:        http.MethodPost,
		Path:          "/api/categorias",
		Summary:       "Crea una categoría",
		Description:   "Crea una categoría con su nombre visible. El nombre es único.",
		Tags:          []string{"categorias"},
		DefaultStatus: http.StatusCreated,
		Errors:        []int{http.StatusUnauthorized, http.StatusForbidden},
		Extensions:    map[string]any{"x-permiso": permisoAdministrar},
	}, manejadores.crearCategoria)

	huma.Register(api, huma.Operation{
		OperationID: "actualizar-categoria",
		Method:      http.MethodPatch,
		Path:        "/api/categorias/{id}",
		Summary:     "Actualiza el nombre de una categoría",
		Description: "Actualiza el nombre visible de una categoría.",
		Tags:        []string{"categorias"},
		Errors:      []int{http.StatusUnauthorized, http.StatusForbidden},
		Extensions:  map[string]any{"x-permiso": permisoAdministrar},
	}, manejadores.actualizarCategoria)

	huma.Register(api, huma.Operation{
		OperationID:   "eliminar-categoria",
		Method:        http.MethodDelete,
		Path:          "/api/categorias/{id}",
		Summary:       "Elimina una categoría sin productos",
		Description:   "Elimina una categoría si ningún producto la usa. Si tiene productos asociados responde 422.",
		Tags:          []string{"categorias"},
		DefaultStatus: http.StatusNoContent,
		Errors:        []int{http.StatusUnauthorized, http.StatusForbidden},
		Extensions:    map[string]any{"x-permiso": permisoAdministrar},
	}, manejadores.eliminarCategoria)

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
