package service

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"

	"github.com/PINGESO-EJECU/ejecu-productos/apps/api/internal/store"
)

const (
	departamentoBebidas = "1b4e28ba-2fa1-11d2-883f-0016d3cca427"
	departamentoHogar   = "2c4e28ba-2fa1-11d2-883f-0016d3cca428"
	categoriaCafeteria  = "7c9e6679-7425-40de-944b-e07fc1f90ae7"
	uuidInexistente     = "00000000-0000-4000-8000-000000000000"
)

func puntero[T any](valor T) *T {
	return &valor
}

func nuevoServicio() *Servicio {
	return Nuevo(store.NuevaMemoria(), store.NuevaMemoriaImagenes())
}

func nuevoServicioConImagenes() (*Servicio, *store.MemoriaImagenes) {
	imagenes := store.NuevaMemoriaImagenes()
	return Nuevo(store.NuevaMemoria(), imagenes), imagenes
}

func imagenDePrueba(t *testing.T, formato string) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 255, G: 0, B: 0, A: 255})
	var buf bytes.Buffer
	var err error
	switch formato {
	case "png":
		err = png.Encode(&buf, img)
	case "jpeg":
		err = jpeg.Encode(&buf, img, nil)
	default:
		t.Fatalf("formato de prueba desconocido: %s", formato)
	}
	if err != nil {
		t.Fatalf("no se pudo generar la imagen de prueba: %v", err)
	}
	return buf.Bytes()
}

func productoDePrueba(departamento string) store.NuevoProducto {
	return store.NuevoProducto{
		DepartamentoID: departamento,
		Nombre:         "Producto de prueba",
		CategoriaIDs:   []string{categoriaCafeteria},
		CostoUnitario:  1500,
		PrecioVenta:    puntero(int64(1600)),
		TipoImpuesto:   "IVA",
		PermiteVenta:   true,
	}
}

func TestCrear(t *testing.T) {
	ctx := context.Background()

	t.Run("genera el SKU desde el departamento", func(t *testing.T) {
		servicio := nuevoServicio()
		producto, err := servicio.Crear(ctx, productoDePrueba(departamentoBebidas))
		if err != nil {
			t.Fatalf("error inesperado: %v", err)
		}
		if producto.SKU != "BEB-000002" {
			t.Fatalf("esperaba BEB-000002, obtuve %q", producto.SKU)
		}
		if producto.DepartamentoID != departamentoBebidas {
			t.Fatalf("departamento inesperado: %q", producto.DepartamentoID)
		}
		if producto.PrecioVenta == nil || *producto.PrecioVenta != 1600 {
			t.Fatalf("precio inesperado: %v", producto.PrecioVenta)
		}
		if !producto.Activo {
			t.Fatal("el producto debería quedar activo")
		}
	})

	t.Run("el secuencial es independiente por departamento", func(t *testing.T) {
		servicio := nuevoServicio()
		primero, err := servicio.Crear(ctx, productoDePrueba(departamentoBebidas))
		if err != nil {
			t.Fatalf("error inesperado: %v", err)
		}
		segundo, err := servicio.Crear(ctx, productoDePrueba(departamentoHogar))
		if err != nil {
			t.Fatalf("error inesperado: %v", err)
		}
		if primero.SKU != "BEB-000002" || segundo.SKU != "HOG-000002" {
			t.Fatalf("SKUs inesperados: %q, %q", primero.SKU, segundo.SKU)
		}
	})

	t.Run("departamento inexistente", func(t *testing.T) {
		servicio := nuevoServicio()
		_, err := servicio.Crear(ctx, productoDePrueba(uuidInexistente))
		if !errors.Is(err, store.ErrDepartamentoNoExiste) {
			t.Fatalf("esperaba ErrDepartamentoNoExiste, obtuve %v", err)
		}
	})

	t.Run("categoría inexistente con índice", func(t *testing.T) {
		servicio := nuevoServicio()
		entrada := productoDePrueba(departamentoBebidas)
		entrada.CategoriaIDs = []string{categoriaCafeteria, uuidInexistente}
		_, err := servicio.Crear(ctx, entrada)
		var faltantes *store.CategoriasInexistentesError
		if !errors.As(err, &faltantes) {
			t.Fatalf("esperaba CategoriasInexistentesError, obtuve %v", err)
		}
		if len(faltantes.Faltantes) != 1 || faltantes.Faltantes[0].Indice != 1 {
			t.Fatalf("faltantes inesperados: %+v", faltantes.Faltantes)
		}
	})

	t.Run("producto a la venta sin precio", func(t *testing.T) {
		servicio := nuevoServicio()
		entrada := productoDePrueba(departamentoBebidas)
		entrada.PrecioVenta = nil
		_, err := servicio.Crear(ctx, entrada)
		if !errors.Is(err, store.ErrPrecioRequerido) {
			t.Fatalf("esperaba ErrPrecioRequerido, obtuve %v", err)
		}
	})

	t.Run("borrador sin precio", func(t *testing.T) {
		servicio := nuevoServicio()
		entrada := productoDePrueba(departamentoBebidas)
		entrada.PrecioVenta = nil
		entrada.PermiteVenta = false
		producto, err := servicio.Crear(ctx, entrada)
		if err != nil {
			t.Fatalf("error inesperado: %v", err)
		}
		if producto.PrecioVenta != nil {
			t.Fatalf("esperaba precio nil, obtuve %v", producto.PrecioVenta)
		}
	})
}

func TestActualizar(t *testing.T) {
	ctx := context.Background()

	t.Run("la invariante se valida sobre el estado final", func(t *testing.T) {
		servicio := nuevoServicio()
		entrada := productoDePrueba(departamentoBebidas)
		entrada.PrecioVenta = nil
		entrada.PermiteVenta = false
		borrador, err := servicio.Crear(ctx, entrada)
		if err != nil {
			t.Fatalf("error inesperado: %v", err)
		}

		_, err = servicio.Actualizar(ctx, borrador.ID, store.CambiosProducto{
			PermiteVenta: puntero(true),
		})
		if !errors.Is(err, store.ErrPrecioRequerido) {
			t.Fatalf("esperaba ErrPrecioRequerido, obtuve %v", err)
		}

		publicado, err := servicio.Actualizar(ctx, borrador.ID, store.CambiosProducto{
			PrecioVenta:  puntero(int64(1500)),
			PermiteVenta: puntero(true),
		})
		if err != nil {
			t.Fatalf("error inesperado: %v", err)
		}
		if !publicado.PermiteVenta || publicado.PrecioVenta == nil || *publicado.PrecioVenta != 1500 {
			t.Fatalf("producto inesperado: %+v", publicado)
		}
	})

	t.Run("no cambia el SKU ni el departamento", func(t *testing.T) {
		servicio := nuevoServicio()
		creado, err := servicio.Crear(ctx, productoDePrueba(departamentoBebidas))
		if err != nil {
			t.Fatalf("error inesperado: %v", err)
		}

		actualizado, err := servicio.Actualizar(ctx, creado.ID, store.CambiosProducto{
			Nombre: puntero("Nombre nuevo"),
		})
		if err != nil {
			t.Fatalf("error inesperado: %v", err)
		}
		if actualizado.SKU != creado.SKU {
			t.Fatalf("el SKU cambió: %q -> %q", creado.SKU, actualizado.SKU)
		}
		if actualizado.DepartamentoID != creado.DepartamentoID {
			t.Fatalf("el departamento cambió: %q -> %q", creado.DepartamentoID, actualizado.DepartamentoID)
		}
		if actualizado.Nombre != "Nombre nuevo" {
			t.Fatalf("nombre inesperado: %q", actualizado.Nombre)
		}
	})

	t.Run("precio nil no borra el precio", func(t *testing.T) {
		servicio := nuevoServicio()
		creado, err := servicio.Crear(ctx, productoDePrueba(departamentoBebidas))
		if err != nil {
			t.Fatalf("error inesperado: %v", err)
		}

		actualizado, err := servicio.Actualizar(ctx, creado.ID, store.CambiosProducto{
			Nombre: puntero("Otro nombre"),
		})
		if err != nil {
			t.Fatalf("error inesperado: %v", err)
		}
		if actualizado.PrecioVenta == nil || *actualizado.PrecioVenta != 1600 {
			t.Fatalf("el precio cambió: %v", actualizado.PrecioVenta)
		}
	})

	t.Run("categoría inexistente", func(t *testing.T) {
		servicio := nuevoServicio()
		creado, err := servicio.Crear(ctx, productoDePrueba(departamentoBebidas))
		if err != nil {
			t.Fatalf("error inesperado: %v", err)
		}

		_, err = servicio.Actualizar(ctx, creado.ID, store.CambiosProducto{
			CategoriaIDs: &[]string{uuidInexistente},
		})
		var faltantes *store.CategoriasInexistentesError
		if !errors.As(err, &faltantes) {
			t.Fatalf("esperaba CategoriasInexistentesError, obtuve %v", err)
		}
	})

	t.Run("producto inexistente", func(t *testing.T) {
		servicio := nuevoServicio()
		_, err := servicio.Actualizar(ctx, uuidInexistente, store.CambiosProducto{
			Nombre: puntero("No existe"),
		})
		if !errors.Is(err, store.ErrProductoNoExiste) {
			t.Fatalf("esperaba ErrProductoNoExiste, obtuve %v", err)
		}
	})
}

func TestListar(t *testing.T) {
	ctx := context.Background()
	servicio := nuevoServicio()

	casos := []struct {
		nombre   string
		filtros  store.Filtros
		esperado int
	}{
		{"sin filtros", store.Filtros{}, 2},
		{"por departamento", store.Filtros{DepartamentoID: departamentoHogar}, 1},
		{"por categoría", store.Filtros{CategoriaID: categoriaCafeteria}, 1},
		{"por permite venta", store.Filtros{PermiteVenta: puntero(false)}, 1},
	}
	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			productos, err := servicio.Listar(ctx, caso.filtros)
			if err != nil {
				t.Fatalf("error inesperado: %v", err)
			}
			if len(productos) != caso.esperado {
				t.Fatalf("esperaba %d productos, obtuve %d", caso.esperado, len(productos))
			}
		})
	}
}

func TestObtenerYDesactivar(t *testing.T) {
	ctx := context.Background()

	t.Run("obtener inexistente", func(t *testing.T) {
		servicio := nuevoServicio()
		_, err := servicio.Obtener(ctx, uuidInexistente)
		if !errors.Is(err, store.ErrProductoNoExiste) {
			t.Fatalf("esperaba ErrProductoNoExiste, obtuve %v", err)
		}
	})

	t.Run("baja lógica idempotente", func(t *testing.T) {
		servicio := nuevoServicio()
		creado, err := servicio.Crear(ctx, productoDePrueba(departamentoBebidas))
		if err != nil {
			t.Fatalf("error inesperado: %v", err)
		}

		if err := servicio.Desactivar(ctx, creado.ID); err != nil {
			t.Fatalf("error inesperado: %v", err)
		}
		if _, err := servicio.Obtener(ctx, creado.ID); !errors.Is(err, store.ErrProductoNoExiste) {
			t.Fatalf("esperaba ErrProductoNoExiste, obtuve %v", err)
		}
		if err := servicio.Desactivar(ctx, creado.ID); err != nil {
			t.Fatalf("el segundo DELETE debería ser idempotente: %v", err)
		}
	})

	t.Run("desactivar inexistente", func(t *testing.T) {
		servicio := nuevoServicio()
		if err := servicio.Desactivar(ctx, uuidInexistente); !errors.Is(err, store.ErrProductoNoExiste) {
			t.Fatalf("esperaba ErrProductoNoExiste, obtuve %v", err)
		}
	})
}

func TestImagenes(t *testing.T) {
	ctx := context.Background()

	t.Run("subir, reemplazar y eliminar imagen", func(t *testing.T) {
		servicio, imagenes := nuevoServicioConImagenes()
		creado, err := servicio.Crear(ctx, productoDePrueba(departamentoBebidas))
		if err != nil {
			t.Fatalf("error inesperado: %v", err)
		}
		if creado.Imagen != nil {
			t.Fatalf("un producto nuevo no debería tener imagen: %+v", creado.Imagen)
		}

		png := imagenDePrueba(t, "png")
		conPNG, err := servicio.SubirImagen(ctx, creado.ID, png, "  Café molido  ")
		if err != nil {
			t.Fatalf("error inesperado: %v", err)
		}
		if conPNG.Imagen == nil {
			t.Fatal("esperaba imagen principal")
		}
		if conPNG.Imagen.ContentType != "image/png" || conPNG.Imagen.Tamano != int64(len(png)) {
			t.Fatalf("metadata inesperada: %+v", conPNG.Imagen)
		}
		if conPNG.Imagen.Alt != "Café molido" || len(conPNG.Imagen.Hash) != 64 {
			t.Fatalf("alt o hash inesperados: %+v", conPNG.Imagen)
		}
		if !strings.HasPrefix(conPNG.Imagen.Clave, "productos/"+creado.ID+"/") || !strings.HasSuffix(conPNG.Imagen.Clave, ".png") {
			t.Fatalf("clave inesperada: %q", conPNG.Imagen.Clave)
		}
		claveVieja := conPNG.Imagen.Clave

		imagen, datos, err := servicio.ObtenerImagen(ctx, creado.ID)
		if err != nil || imagen.Clave != claveVieja || !bytes.Equal(datos, png) {
			t.Fatalf("obtener imagen inesperado: imagen=%+v err=%v", imagen, err)
		}

		jpg := imagenDePrueba(t, "jpeg")
		conJPEG, err := servicio.SubirImagen(ctx, creado.ID, jpg, "")
		if err != nil {
			t.Fatalf("error inesperado al reemplazar: %v", err)
		}
		if conJPEG.Imagen == nil || conJPEG.Imagen.ContentType != "image/jpeg" || !strings.HasSuffix(conJPEG.Imagen.Clave, ".jpg") {
			t.Fatalf("imagen reemplazada inesperada: %+v", conJPEG.Imagen)
		}
		if _, err := imagenes.Leer(ctx, claveVieja); !errors.Is(err, store.ErrImagenNoExiste) {
			t.Fatalf("la imagen anterior debería haberse borrado, obtuve %v", err)
		}
		_, datos, err = servicio.ObtenerImagen(ctx, creado.ID)
		if err != nil || !bytes.Equal(datos, jpg) {
			t.Fatalf("la imagen nueva no coincide, err=%v", err)
		}

		if err := servicio.EliminarImagen(ctx, creado.ID); err != nil {
			t.Fatalf("error inesperado al eliminar: %v", err)
		}
		actualizado, err := servicio.Obtener(ctx, creado.ID)
		if err != nil || actualizado.Imagen != nil {
			t.Fatalf("el producto debería quedar sin imagen: %+v err=%v", actualizado.Imagen, err)
		}
		if _, _, err := servicio.ObtenerImagen(ctx, creado.ID); !errors.Is(err, store.ErrImagenNoExiste) {
			t.Fatalf("esperaba ErrImagenNoExiste, obtuve %v", err)
		}
		if err := servicio.EliminarImagen(ctx, creado.ID); err != nil {
			t.Fatalf("eliminar sin imagen debería ser idempotente: %v", err)
		}
	})

	t.Run("producto inexistente", func(t *testing.T) {
		servicio := nuevoServicio()
		if _, err := servicio.SubirImagen(ctx, uuidInexistente, imagenDePrueba(t, "png"), ""); !errors.Is(err, store.ErrProductoNoExiste) {
			t.Fatalf("esperaba ErrProductoNoExiste, obtuve %v", err)
		}
		if _, _, err := servicio.ObtenerImagen(ctx, uuidInexistente); !errors.Is(err, store.ErrProductoNoExiste) {
			t.Fatalf("esperaba ErrProductoNoExiste, obtuve %v", err)
		}
		if err := servicio.EliminarImagen(ctx, uuidInexistente); !errors.Is(err, store.ErrProductoNoExiste) {
			t.Fatalf("esperaba ErrProductoNoExiste, obtuve %v", err)
		}
	})

	t.Run("validaciones de archivo", func(t *testing.T) {
		servicio := nuevoServicio()
		creado, err := servicio.Crear(ctx, productoDePrueba(departamentoBebidas))
		if err != nil {
			t.Fatalf("error inesperado: %v", err)
		}

		casos := []struct {
			nombre    string
			contenido []byte
			alt       string
			esperado  error
		}{
			{"vacía", nil, "", store.ErrImagenInvalida},
			{"texto", []byte("no es una imagen"), "", store.ErrImagenTipoNoSoportado},
			{"png truncado", []byte("\x89PNG\r\n\x1a\n"), "", store.ErrImagenInvalida},
			{"demasiado grande", make([]byte, MaxImagenBytes+1), "", store.ErrImagenMuyGrande},
			{"alt demasiado largo", imagenDePrueba(t, "png"), strings.Repeat("a", 201), store.ErrImagenAltMuyLarga},
		}
		for _, caso := range casos {
			t.Run(caso.nombre, func(t *testing.T) {
				if _, err := servicio.SubirImagen(ctx, creado.ID, caso.contenido, caso.alt); !errors.Is(err, caso.esperado) {
					t.Fatalf("esperaba %v, obtuve %v", caso.esperado, err)
				}
			})
		}
	})
}

func TestCatalogoNombres(t *testing.T) {
	ctx := context.Background()

	t.Run("departamento vacio o solo espacios", func(t *testing.T) {
		servicio := nuevoServicio()
		_, err := servicio.CrearDepartamento(ctx, store.NuevoDepartamento{Codigo: "LIM", Nombre: "   "})
		if !errors.Is(err, store.ErrNombreRequerido) {
			t.Fatalf("esperaba ErrNombreRequerido, obtuve %v", err)
		}
	})

	t.Run("departamento recorta y actualiza", func(t *testing.T) {
		servicio := nuevoServicio()
		creado, err := servicio.CrearDepartamento(ctx, store.NuevoDepartamento{Codigo: "LIM", Nombre: "  Limpieza  "})
		if err != nil || creado.Nombre != "Limpieza" {
			t.Fatalf("crear inesperado: %+v, err=%v", creado, err)
		}
		vacio := "   "
		if _, err := servicio.ActualizarDepartamento(ctx, creado.ID, store.CambiosDepartamento{Nombre: &vacio}); !errors.Is(err, store.ErrNombreRequerido) {
			t.Fatalf("esperaba ErrNombreRequerido, obtuve %v", err)
		}
		nombre := "  Aseo  "
		actualizado, err := servicio.ActualizarDepartamento(ctx, creado.ID, store.CambiosDepartamento{Nombre: &nombre})
		if err != nil || actualizado.Nombre != "Aseo" {
			t.Fatalf("actualizar inesperado: %+v, err=%v", actualizado, err)
		}
	})

	t.Run("categoria vacia o solo espacios", func(t *testing.T) {
		servicio := nuevoServicio()
		_, err := servicio.CrearCategoria(ctx, store.NuevoCategoria{Nombre: "   "})
		if !errors.Is(err, store.ErrNombreRequerido) {
			t.Fatalf("esperaba ErrNombreRequerido, obtuve %v", err)
		}
	})

	t.Run("categoria recorta y actualiza", func(t *testing.T) {
		servicio := nuevoServicio()
		creada, err := servicio.CrearCategoria(ctx, store.NuevoCategoria{Nombre: "  Labiales  "})
		if err != nil || creada.Nombre != "Labiales" {
			t.Fatalf("crear inesperado: %+v, err=%v", creada, err)
		}
		vacio := "   "
		if _, err := servicio.ActualizarCategoria(ctx, creada.ID, store.CambiosCategoria{Nombre: &vacio}); !errors.Is(err, store.ErrNombreRequerido) {
			t.Fatalf("esperaba ErrNombreRequerido, obtuve %v", err)
		}
		nombre := "  Labiales mate  "
		actualizada, err := servicio.ActualizarCategoria(ctx, creada.ID, store.CambiosCategoria{Nombre: &nombre})
		if err != nil || actualizada.Nombre != "Labiales mate" {
			t.Fatalf("actualizar inesperado: %+v, err=%v", actualizada, err)
		}
	})

	t.Run("categoria duplicada sin distinguir mayusculas", func(t *testing.T) {
		servicio := nuevoServicio()
		if _, err := servicio.CrearCategoria(ctx, store.NuevoCategoria{Nombre: "cocina"}); !errors.Is(err, store.ErrCategoriaNombreDuplicado) {
			t.Fatalf("esperaba ErrCategoriaNombreDuplicado, obtuve %v", err)
		}
		creada, err := servicio.CrearCategoria(ctx, store.NuevoCategoria{Nombre: "Labiales"})
		if err != nil {
			t.Fatalf("crear inesperado: %v", err)
		}
		nombre := "COCINA"
		if _, err := servicio.ActualizarCategoria(ctx, creada.ID, store.CambiosCategoria{Nombre: &nombre}); !errors.Is(err, store.ErrCategoriaNombreDuplicado) {
			t.Fatalf("esperaba ErrCategoriaNombreDuplicado, obtuve %v", err)
		}
	})
}
