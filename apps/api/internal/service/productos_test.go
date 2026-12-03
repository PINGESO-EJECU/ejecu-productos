package service

import (
	"context"
	"errors"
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
	return Nuevo(store.NuevaMemoria())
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
