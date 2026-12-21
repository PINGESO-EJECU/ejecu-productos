package store

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"sort"
	"sync"
	"time"
)

// Memoria es una implementación en memoria de AlmacenProductos. Sirve para
// desarrollo, para cmd/codegen y para las pruebas; la producción usa Postgres.
type Memoria struct {
	mu            sync.RWMutex
	productos     map[string]*Producto
	departamentos []Departamento
	categorias    []Categoria
	secuencias    map[string]int64
}

var _ AlmacenProductos = (*Memoria)(nil)

// NuevaMemoria crea el catálogo y los productos de demo del Hito 1.
func NuevaMemoria() *Memoria {
	ahora := time.Date(2026, time.November, 11, 0, 0, 0, 0, time.UTC)

	departamentos := []Departamento{
		{ID: "1b4e28ba-2fa1-11d2-883f-0016d3cca427", Codigo: "BEB", Nombre: "Bebidas"},
		{ID: "2c4e28ba-2fa1-11d2-883f-0016d3cca428", Codigo: "HOG", Nombre: "Hogar"},
	}
	categorias := []Categoria{
		{ID: "7c9e6679-7425-40de-944b-e07fc1f90ae7", Nombre: "Cafetería"},
		{ID: "16fd2706-8baf-433b-82eb-8c7fada847da", Nombre: "Cocina"},
	}
	productos := []Producto{
		{
			ID:             "3fa85f64-5717-4562-b3fc-2c963f66afa6",
			SKU:            "BEB-000001",
			DepartamentoID: departamentos[0].ID,
			Nombre:         "Café molido 1 kg",
			Descripcion:    "Café tostado de origen.",
			CategoriaIDs:   []string{categorias[0].ID},
			CostoUnitario:  12990,
			PrecioVenta:    punteroInt64(15990),
			TipoImpuesto:   "IVA",
			PermiteVenta:   true,
			Activo:         true,
			CreadoEn:       ahora,
			ActualizadoEn:  ahora,
		},
		{
			ID:             "9b2b6c1e-4f3a-4c1d-9a7e-2f5b8c3d1e4f",
			SKU:            "HOG-000001",
			DepartamentoID: departamentos[1].ID,
			Nombre:         "Taza cerámica",
			Descripcion:    "Taza de 350 ml.",
			CategoriaIDs:   []string{categorias[1].ID},
			CostoUnitario:  4990,
			PrecioVenta:    punteroInt64(6990),
			TipoImpuesto:   "IVA",
			PermiteVenta:   false,
			Activo:         true,
			CreadoEn:       ahora,
			ActualizadoEn:  ahora,
		},
	}

	m := &Memoria{
		productos:     make(map[string]*Producto, len(productos)),
		departamentos: departamentos,
		categorias:    categorias,
		secuencias: map[string]int64{
			departamentos[0].ID: 1,
			departamentos[1].ID: 1,
		},
	}
	for i := range productos {
		producto := productos[i]
		m.productos[producto.ID] = &producto
	}
	return m
}

func (m *Memoria) Crear(_ context.Context, entrada NuevoProducto) (Producto, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	departamento, existe := m.departamentoPorID(entrada.DepartamentoID)
	if !existe {
		return Producto{}, ErrDepartamentoNoExiste
	}
	if err := m.validarCategorias(entrada.CategoriaIDs); err != nil {
		return Producto{}, err
	}

	ahora := time.Now().UTC()
	producto := Producto{
		ID:             nuevoUUID(),
		DepartamentoID: entrada.DepartamentoID,
		Nombre:         entrada.Nombre,
		Descripcion:    entrada.Descripcion,
		CategoriaIDs:   append([]string(nil), entrada.CategoriaIDs...),
		CostoUnitario:  entrada.CostoUnitario,
		PrecioVenta:    copiarPrecio(entrada.PrecioVenta),
		TipoImpuesto:   entrada.TipoImpuesto,
		PermiteVenta:   entrada.PermiteVenta,
		Activo:         true,
		CreadoEn:       ahora,
		ActualizadoEn:  ahora,
	}
	if !producto.PrecioValido() {
		return Producto{}, ErrPrecioRequerido
	}

	m.secuencias[departamento.ID]++
	producto.SKU = formatearSKU(departamento.Codigo, m.secuencias[departamento.ID])
	m.productos[producto.ID] = &producto
	return clonarProducto(producto), nil
}

func (m *Memoria) Listar(_ context.Context, filtros Filtros) ([]Producto, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	productos := make([]Producto, 0, len(m.productos))
	for _, producto := range m.productos {
		if !producto.Activo {
			continue
		}
		if filtros.CategoriaID != "" && !contiene(producto.CategoriaIDs, filtros.CategoriaID) {
			continue
		}
		if filtros.DepartamentoID != "" && producto.DepartamentoID != filtros.DepartamentoID {
			continue
		}
		if filtros.PermiteVenta != nil && producto.PermiteVenta != *filtros.PermiteVenta {
			continue
		}
		productos = append(productos, clonarProducto(*producto))
	}
	sort.Slice(productos, func(i, j int) bool {
		return productos[i].SKU < productos[j].SKU
	})
	return productos, nil
}

func (m *Memoria) Obtener(_ context.Context, id string) (Producto, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	producto, existe := m.productos[id]
	if !existe || !producto.Activo {
		return Producto{}, ErrProductoNoExiste
	}
	return clonarProducto(*producto), nil
}

func (m *Memoria) Actualizar(_ context.Context, id string, cambios CambiosProducto) (Producto, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	producto, existe := m.productos[id]
	if !existe || !producto.Activo {
		return Producto{}, ErrProductoNoExiste
	}
	if cambios.CategoriaIDs != nil {
		if err := m.validarCategorias(*cambios.CategoriaIDs); err != nil {
			return Producto{}, err
		}
	}

	actualizado := producto.ConCambios(cambios)
	if !actualizado.PrecioValido() {
		return Producto{}, ErrPrecioRequerido
	}
	actualizado.ActualizadoEn = time.Now().UTC()
	m.productos[id] = &actualizado
	return clonarProducto(actualizado), nil
}

func (m *Memoria) Desactivar(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	producto, existe := m.productos[id]
	if !existe {
		return ErrProductoNoExiste
	}
	if producto.Activo {
		producto.Activo = false
		producto.ActualizadoEn = time.Now().UTC()
	}
	return nil
}

func (m *Memoria) GuardarImagen(_ context.Context, productoID string, imagen ImagenProducto) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	producto, existe := m.productos[productoID]
	if !existe || !producto.Activo {
		return ErrProductoNoExiste
	}
	copia := imagen
	producto.Imagen = &copia
	return nil
}

func (m *Memoria) EliminarImagen(_ context.Context, productoID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	producto, existe := m.productos[productoID]
	if !existe || !producto.Activo {
		return ErrProductoNoExiste
	}
	producto.Imagen = nil
	return nil
}

func (m *Memoria) ListarDepartamentos(_ context.Context) ([]Departamento, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return append([]Departamento(nil), m.departamentos...), nil
}

func (m *Memoria) ListarCategorias(_ context.Context) ([]Categoria, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return append([]Categoria(nil), m.categorias...), nil
}

func (m *Memoria) departamentoPorID(id string) (Departamento, bool) {
	for _, departamento := range m.departamentos {
		if departamento.ID == id {
			return departamento, true
		}
	}
	return Departamento{}, false
}

func (m *Memoria) validarCategorias(ids []string) error {
	var faltantes []CategoriaInexistente
	for indice, id := range ids {
		if !m.existeCategoria(id) {
			faltantes = append(faltantes, CategoriaInexistente{Indice: indice, ID: id})
		}
	}
	if len(faltantes) > 0 {
		return &CategoriasInexistentesError{Faltantes: faltantes}
	}
	return nil
}

func (m *Memoria) existeCategoria(id string) bool {
	for _, categoria := range m.categorias {
		if categoria.ID == id {
			return true
		}
	}
	return false
}

func contiene(valores []string, buscado string) bool {
	for _, valor := range valores {
		if valor == buscado {
			return true
		}
	}
	return false
}

func punteroInt64(valor int64) *int64 {
	return &valor
}

// nuevoUUID genera un UUID v4 usando solo la biblioteca estándar.
func nuevoUUID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("no se pudo generar UUID: " + err.Error())
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	h := hex.EncodeToString(b[:])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
}
