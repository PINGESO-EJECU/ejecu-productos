package store

import (
	"bytes"
	"context"
	"errors"
	"testing"
)

func TestAlmacenImagenesLocal(t *testing.T) {
	ctx := context.Background()

	t.Run("guardar, leer, reemplazar y eliminar", func(t *testing.T) {
		almacen, err := NuevoAlmacenImagenesLocal(t.TempDir())
		if err != nil {
			t.Fatalf("error inesperado: %v", err)
		}
		clave := "productos/prod-1/abc.png"
		datos := []byte("contenido")
		if err := almacen.Guardar(ctx, clave, datos); err != nil {
			t.Fatalf("error inesperado: %v", err)
		}
		leidos, err := almacen.Leer(ctx, clave)
		if err != nil || !bytes.Equal(leidos, datos) {
			t.Fatalf("lectura inesperada: %q err=%v", leidos, err)
		}

		nuevos := []byte("contenido nuevo")
		if err := almacen.Guardar(ctx, clave, nuevos); err != nil {
			t.Fatalf("error inesperado al reemplazar: %v", err)
		}
		leidos, err = almacen.Leer(ctx, clave)
		if err != nil || !bytes.Equal(leidos, nuevos) {
			t.Fatalf("reemplazo inesperado: %q err=%v", leidos, err)
		}

		if err := almacen.Eliminar(ctx, clave); err != nil {
			t.Fatalf("error inesperado al eliminar: %v", err)
		}
		if _, err := almacen.Leer(ctx, clave); !errors.Is(err, ErrImagenNoExiste) {
			t.Fatalf("esperaba ErrImagenNoExiste, obtuve %v", err)
		}
		if err := almacen.Eliminar(ctx, clave); err != nil {
			t.Fatalf("eliminar dos veces debería ser idempotente: %v", err)
		}
	})

	t.Run("rechaza claves que escapan del directorio", func(t *testing.T) {
		almacen, err := NuevoAlmacenImagenesLocal(t.TempDir())
		if err != nil {
			t.Fatalf("error inesperado: %v", err)
		}
		for _, clave := range []string{"", "../fuera.png", "/etc/passwd", "productos/../../fuera.png", `productos\fuera.png`} {
			if err := almacen.Guardar(ctx, clave, []byte("x")); !errors.Is(err, ErrImagenInvalida) {
				t.Errorf("clave %q: esperaba ErrImagenInvalida, obtuve %v", clave, err)
			}
		}
	})

	t.Run("directorio vacío falla", func(t *testing.T) {
		if _, err := NuevoAlmacenImagenesLocal("  "); err == nil {
			t.Fatal("esperaba error con directorio vacío")
		}
	})
}

func TestMemoriaImagenes(t *testing.T) {
	ctx := context.Background()
	almacen := NuevaMemoriaImagenes()

	if _, err := almacen.Leer(ctx, "no-existe"); !errors.Is(err, ErrImagenNoExiste) {
		t.Fatalf("esperaba ErrImagenNoExiste, obtuve %v", err)
	}
	datos := []byte("hola")
	if err := almacen.Guardar(ctx, "clave", datos); err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	datos[0] = 'X'
	leidos, err := almacen.Leer(ctx, "clave")
	if err != nil || string(leidos) != "hola" {
		t.Fatalf("esperaba copia independiente, obtuve %q err=%v", leidos, err)
	}
	if err := almacen.Eliminar(ctx, "clave"); err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
}
