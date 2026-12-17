package store

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// MemoriaImagenes es el almacén de bytes en memoria para pruebas y desarrollo.
type MemoriaImagenes struct {
	mu       sync.RWMutex
	archivos map[string][]byte
}

var _ AlmacenImagenes = (*MemoriaImagenes)(nil)

// NuevaMemoriaImagenes crea un almacén de imágenes vacío en memoria.
func NuevaMemoriaImagenes() *MemoriaImagenes {
	return &MemoriaImagenes{archivos: make(map[string][]byte)}
}

func (m *MemoriaImagenes) Guardar(_ context.Context, clave string, datos []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.archivos[clave] = append([]byte(nil), datos...)
	return nil
}

func (m *MemoriaImagenes) Leer(_ context.Context, clave string) ([]byte, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	datos, existe := m.archivos[clave]
	if !existe {
		return nil, ErrImagenNoExiste
	}
	return append([]byte(nil), datos...), nil
}

func (m *MemoriaImagenes) Eliminar(_ context.Context, clave string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.archivos, clave)
	return nil
}

// AlmacenImagenesLocal guarda las imágenes como archivos bajo un directorio
// base. La clave se valida para que nunca pueda escapar del directorio.
type AlmacenImagenesLocal struct {
	base string
}

var _ AlmacenImagenes = (*AlmacenImagenesLocal)(nil)

// NuevoAlmacenImagenesLocal crea el directorio base si no existe y devuelve
// el almacén listo para usarse.
func NuevoAlmacenImagenesLocal(base string) (*AlmacenImagenesLocal, error) {
	base = strings.TrimSpace(base)
	if base == "" {
		return nil, errors.New("el directorio de imágenes no puede estar vacío")
	}
	absoluto, err := filepath.Abs(base)
	if err != nil {
		return nil, fmt.Errorf("no se pudo resolver el directorio de imágenes: %w", err)
	}
	if err := os.MkdirAll(absoluto, 0o755); err != nil {
		return nil, fmt.Errorf("no se pudo crear el directorio de imágenes: %w", err)
	}
	return &AlmacenImagenesLocal{base: absoluto}, nil
}

func (a *AlmacenImagenesLocal) Guardar(_ context.Context, clave string, datos []byte) error {
	ruta, err := a.ruta(clave)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(ruta), 0o755); err != nil {
		return err
	}

	archivoTemporal, err := os.CreateTemp(filepath.Dir(ruta), ".imagen-*")
	if err != nil {
		return err
	}
	nombreTemporal := archivoTemporal.Name()
	exito := false
	defer func() {
		if !exito {
			_ = os.Remove(nombreTemporal)
		}
	}()

	if _, err := archivoTemporal.Write(datos); err != nil {
		_ = archivoTemporal.Close()
		return err
	}
	if err := archivoTemporal.Chmod(0o600); err != nil {
		_ = archivoTemporal.Close()
		return err
	}
	if err := archivoTemporal.Close(); err != nil {
		return err
	}
	if err := os.Rename(nombreTemporal, ruta); err != nil {
		return err
	}
	exito = true
	return nil
}

func (a *AlmacenImagenesLocal) Leer(_ context.Context, clave string) ([]byte, error) {
	ruta, err := a.ruta(clave)
	if err != nil {
		return nil, err
	}
	datos, err := os.ReadFile(ruta)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrImagenNoExiste
		}
		return nil, err
	}
	return datos, nil
}

func (a *AlmacenImagenesLocal) Eliminar(_ context.Context, clave string) error {
	ruta, err := a.ruta(clave)
	if err != nil {
		return err
	}
	if err := os.Remove(ruta); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func (a *AlmacenImagenesLocal) ruta(clave string) (string, error) {
	if clave == "" || filepath.IsAbs(clave) || strings.Contains(clave, "\\") {
		return "", ErrImagenInvalida
	}
	limpia := filepath.Clean(filepath.FromSlash(clave))
	if limpia == "." || limpia == ".." || strings.HasPrefix(limpia, ".."+string(os.PathSeparator)) {
		return "", ErrImagenInvalida
	}
	ruta := filepath.Join(a.base, limpia)
	relativa, err := filepath.Rel(a.base, ruta)
	if err != nil || relativa == ".." || strings.HasPrefix(relativa, ".."+string(os.PathSeparator)) {
		return "", ErrImagenInvalida
	}
	return ruta, nil
}
