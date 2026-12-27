package store

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

type filaFalsa struct {
	scan func(dest ...any) error
}

func (f filaFalsa) Scan(dest ...any) error {
	return f.scan(dest...)
}

type filasFalsas struct {
	datos [][]any
	pos   int
	err   error
}

func (f *filasFalsas) Close()                                       {}
func (f *filasFalsas) Err() error                                   { return f.err }
func (f *filasFalsas) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (f *filasFalsas) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (f *filasFalsas) RawValues() [][]byte                          { return nil }
func (f *filasFalsas) Conn() *pgx.Conn                              { return nil }
func (f *filasFalsas) Values() ([]any, error)                       { return nil, nil }

func (f *filasFalsas) Next() bool {
	if f.pos >= len(f.datos) {
		return false
	}
	f.pos++
	return true
}

func (f *filasFalsas) Scan(dest ...any) error {
	fila := f.datos[f.pos-1]
	for i := range dest {
		reflect.ValueOf(dest[i]).Elem().Set(reflect.ValueOf(fila[i]))
	}
	return nil
}

type pasoSQL struct {
	contiene string
	row      pgx.Row
	rows     pgx.Rows
	tag      pgconn.CommandTag
	err      error
}

type baseFalsa struct {
	pasos    []pasoSQL
	indice   int
	commit   error
	beginErr error
	commited bool
	rolled   bool
}

func (b *baseFalsa) siguiente(sql string) pasoSQL {
	if b.indice >= len(b.pasos) {
		return pasoSQL{err: errors.New("llamada SQL inesperada: " + sql)}
	}
	paso := b.pasos[b.indice]
	b.indice++
	if paso.contiene != "" && !strings.Contains(sql, paso.contiene) {
		return pasoSQL{err: errors.New("SQL inesperado: " + sql)}
	}
	return paso
}

func (b *baseFalsa) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	paso := b.siguiente(sql)
	return paso.tag, paso.err
}

func (b *baseFalsa) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
	paso := b.siguiente(sql)
	if paso.err != nil {
		return nil, paso.err
	}
	return paso.rows, nil
}

func (b *baseFalsa) QueryRow(_ context.Context, sql string, _ ...any) pgx.Row {
	paso := b.siguiente(sql)
	if paso.err != nil {
		return filaFalsa{scan: func(...any) error { return paso.err }}
	}
	return paso.row
}

func (b *baseFalsa) Begin(context.Context) (transaccion, error) {
	if b.beginErr != nil {
		return nil, b.beginErr
	}
	return b, nil
}

func (b *baseFalsa) Commit(context.Context) error {
	b.commited = true
	return b.commit
}

func (b *baseFalsa) Rollback(context.Context) error {
	b.rolled = true
	return nil
}

func filaProductoSinCategorias(p Producto) pgx.Row {
	return filaFalsa{scan: func(dest ...any) error {
		*dest[0].(*string) = p.ID
		*dest[1].(*string) = p.SKU
		*dest[2].(*string) = p.DepartamentoID
		*dest[3].(*string) = p.Nombre
		*dest[4].(*string) = p.Descripcion
		*dest[5].(*int64) = p.CostoUnitario
		*dest[6].(*pgtype.Int8) = int64APgInt8(p.PrecioVenta)
		*dest[7].(*string) = p.TipoImpuesto
		*dest[8].(*bool) = p.PermiteVenta
		*dest[9].(*bool) = p.Activo
		*dest[10].(*time.Time) = p.CreadoEn
		*dest[11].(*time.Time) = p.ActualizadoEn
		return nil
	}}
}

func TestPostgresCrear(t *testing.T) {
	ctx := context.Background()
	ahora := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)

	t.Run("crea producto y categorías en una transacción", func(t *testing.T) {
		precio := int64(2500)
		db := &baseFalsa{
			pasos: []pasoSQL{
				{
					contiene: "UPDATE departamentos",
					row: filaFalsa{scan: func(dest ...any) error {
						*dest[0].(*string) = "BEB"
						*dest[1].(*int64) = int64(2)
						return nil
					}},
				},
				{
					contiene: "FROM categorias",
					rows:     &filasFalsas{datos: [][]any{{"cat-1"}}},
				},
				{
					contiene: "INSERT INTO productos",
					row: filaProductoSinCategorias(Producto{
						ID:             "prod-1",
						SKU:            "BEB-000002",
						DepartamentoID: "dep-1",
						Nombre:         "Té verde",
						Descripcion:    "Caja 20 bolsitas",
						CostoUnitario:  1500,
						PrecioVenta:    &precio,
						TipoImpuesto:   "IVA",
						PermiteVenta:   true,
						Activo:         true,
						CreadoEn:       ahora,
						ActualizadoEn:  ahora,
					}),
				},
				{
					contiene: "INSERT INTO producto_categorias",
					tag:      pgconn.NewCommandTag("INSERT 0 1"),
				},
			},
		}

		almacen := nuevoConBase(db)
		creado, err := almacen.Crear(ctx, NuevoProducto{
			DepartamentoID: "dep-1",
			Nombre:         "Té verde",
			Descripcion:    "Caja 20 bolsitas",
			CategoriaIDs:   []string{"cat-1"},
			CostoUnitario:  1500,
			PrecioVenta:    &precio,
			TipoImpuesto:   "IVA",
			PermiteVenta:   true,
		})
		if err != nil {
			t.Fatalf("error inesperado: %v", err)
		}
		if !db.commited || creado.SKU != "BEB-000002" {
			t.Fatalf("resultado inesperado: %+v (commited=%v)", creado, db.commited)
		}
		if creado.PrecioVenta == nil || *creado.PrecioVenta != 2500 {
			t.Fatalf("precio_venta inesperado: %v", creado.PrecioVenta)
		}
	})

	t.Run("departamento inexistente cuando UPDATE devuelve 0 filas", func(t *testing.T) {
		db := &baseFalsa{
			pasos: []pasoSQL{
				{contiene: "UPDATE departamentos", err: pgx.ErrNoRows},
			},
		}
		_, err := nuevoConBase(db).Crear(ctx, NuevoProducto{
			DepartamentoID: "no-existe",
			CategoriaIDs:   []string{"cat-1"},
			PermiteVenta:   false,
		})
		if !errors.Is(err, ErrDepartamentoNoExiste) {
			t.Fatalf("esperaba ErrDepartamentoNoExiste, obtuve %v", err)
		}
	})

	t.Run("categoría inexistente devuelve índices", func(t *testing.T) {
		db := &baseFalsa{
			pasos: []pasoSQL{
				{
					contiene: "UPDATE departamentos",
					row: filaFalsa{scan: func(dest ...any) error {
						*dest[0].(*string) = "BEB"
						*dest[1].(*int64) = int64(2)
						return nil
					}},
				},
				{
					contiene: "FROM categorias",
					rows:     &filasFalsas{datos: [][]any{{"cat-1"}}},
				},
			},
		}
		_, err := nuevoConBase(db).Crear(ctx, NuevoProducto{
			DepartamentoID: "dep-1",
			CategoriaIDs:   []string{"cat-1", "cat-faltante"},
			PermiteVenta:   false,
		})
		var catErr *CategoriasInexistentesError
		if !errors.As(err, &catErr) || len(catErr.Faltantes) != 1 || catErr.Faltantes[0].Indice != 1 {
			t.Fatalf("esperaba CategoriasInexistentesError en índice 1, obtuve %v", err)
		}
	})

	t.Run("traduce 23505, 23503 y 23514 al insertar y en categorías", func(t *testing.T) {
		for _, tc := range []struct {
			nombre     string
			errProd    error
			errCat     error
			esperado   error
			esCatError bool
		}{
			{nombre: "23505 SKU", errProd: &pgconn.PgError{Code: pgCodigoUnique}, esperado: ErrSKUConflicto},
			{nombre: "23503 departamento", errProd: &pgconn.PgError{Code: pgCodigoFK}, esperado: ErrDepartamentoNoExiste},
			{nombre: "23514 check precio", errProd: &pgconn.PgError{Code: pgCodigoCheck, ConstraintName: "chk_productos_precio_venta_requerido"}, esperado: ErrPrecioRequerido},
			{nombre: "23503 categoria puente", errCat: &pgconn.PgError{Code: pgCodigoFK}, esCatError: true},
		} {
			t.Run(tc.nombre, func(t *testing.T) {
				pasos := []pasoSQL{
					{
						contiene: "UPDATE departamentos",
						row: filaFalsa{scan: func(dest ...any) error {
							*dest[0].(*string) = "BEB"
							*dest[1].(*int64) = int64(2)
							return nil
						}},
					},
					{
						contiene: "FROM categorias",
						rows:     &filasFalsas{datos: [][]any{{"cat-1"}}},
					},
				}
				if tc.errProd != nil {
					pasos = append(pasos, pasoSQL{contiene: "INSERT INTO productos", err: tc.errProd})
				} else {
					pasos = append(pasos,
						pasoSQL{
							contiene: "INSERT INTO productos",
							row: filaProductoSinCategorias(Producto{
								ID: "prod-1", SKU: "BEB-000002", DepartamentoID: "dep-1",
								Nombre: "Té", TipoImpuesto: "IVA", Activo: true,
								CreadoEn: ahora, ActualizadoEn: ahora,
							}),
						},
						pasoSQL{contiene: "INSERT INTO producto_categorias", err: tc.errCat},
					)
				}

				_, err := nuevoConBase(&baseFalsa{pasos: pasos}).Crear(ctx, NuevoProducto{
					DepartamentoID: "dep-1",
					CategoriaIDs:   []string{"cat-1"},
				})
				if tc.esCatError {
					var catErr *CategoriasInexistentesError
					if !errors.As(err, &catErr) {
						t.Fatalf("esperaba CategoriasInexistentesError, obtuve %v", err)
					}
					return
				}
				if !errors.Is(err, tc.esperado) {
					t.Errorf("%s: esperaba %v, obtuve %v", tc.nombre, tc.esperado, err)
				}
			})
		}
	})

	t.Run("rechaza producto a la venta sin precio", func(t *testing.T) {
		_, err := nuevoConBase(&baseFalsa{}).Crear(ctx, NuevoProducto{
			DepartamentoID: "dep-1",
			CategoriaIDs:   []string{"cat-1"},
			PermiteVenta:   true,
			PrecioVenta:    nil,
		})
		if !errors.Is(err, ErrPrecioRequerido) {
			t.Fatalf("esperaba ErrPrecioRequerido, obtuve %v", err)
		}
	})
}

func TestPostgresImagenes(t *testing.T) {
	ctx := context.Background()

	t.Run("guardar imagen inserta metadatos y valida producto", func(t *testing.T) {
		db := &baseFalsa{
			pasos: []pasoSQL{
				{contiene: "INSERT INTO producto_imagenes", tag: pgconn.NewCommandTag("INSERT 0 1")},
				{contiene: "INSERT INTO producto_imagenes", tag: pgconn.NewCommandTag("INSERT 0 0")},
			},
		}
		almacen := nuevoConBase(db)
		imagen := ImagenProducto{
			Clave:       "productos/prod-1/hash.png",
			ContentType: "image/png",
			Tamano:      123,
			Hash:        "hash",
			Alt:         "Café",
		}
		if err := almacen.GuardarImagen(ctx, "prod-1", imagen); err != nil {
			t.Fatalf("error inesperado: %v", err)
		}
		if err := almacen.GuardarImagen(ctx, "prod-404", imagen); !errors.Is(err, ErrProductoNoExiste) {
			t.Fatalf("esperaba ErrProductoNoExiste, obtuve %v", err)
		}
	})

	t.Run("eliminar imagen distingue producto inexistente", func(t *testing.T) {
		db := &baseFalsa{
			pasos: []pasoSQL{
				{contiene: "WITH producto AS", row: filaFalsa{scan: func(dest ...any) error {
					*dest[0].(*bool) = true
					return nil
				}}},
				{contiene: "WITH producto AS", row: filaFalsa{scan: func(dest ...any) error {
					*dest[0].(*bool) = false
					return nil
				}}},
			},
		}
		almacen := nuevoConBase(db)
		if err := almacen.EliminarImagen(ctx, "prod-1"); err != nil {
			t.Fatalf("error inesperado: %v", err)
		}
		if err := almacen.EliminarImagen(ctx, "prod-404"); !errors.Is(err, ErrProductoNoExiste) {
			t.Fatalf("esperaba ErrProductoNoExiste, obtuve %v", err)
		}
	})

	t.Run("obtener producto escanea imagen principal", func(t *testing.T) {
		ahora := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
		fila := filaFalsa{scan: func(dest ...any) error {
			*dest[0].(*string) = "prod-1"
			*dest[1].(*string) = "BEB-000001"
			*dest[2].(*string) = "dep-1"
			*dest[3].(*string) = "Café"
			*dest[4].(*string) = "Desc"
			*dest[5].(*[]string) = []string{"cat-1"}
			*dest[6].(*int64) = int64(1000)
			*dest[7].(*pgtype.Int8) = pgtype.Int8{Int64: 1500, Valid: true}
			*dest[8].(*string) = "IVA"
			*dest[9].(*bool) = true
			*dest[10].(*bool) = true
			*dest[11].(*time.Time) = ahora
			*dest[12].(*time.Time) = ahora
			*dest[13].(*pgtype.Text) = pgtype.Text{String: "productos/prod-1/abc.png", Valid: true}
			*dest[14].(*pgtype.Text) = pgtype.Text{String: "image/png", Valid: true}
			*dest[15].(*pgtype.Int8) = pgtype.Int8{Int64: 123, Valid: true}
			*dest[16].(*pgtype.Text) = pgtype.Text{String: "abc", Valid: true}
			*dest[17].(*pgtype.Text) = pgtype.Text{String: "Café", Valid: true}
			return nil
		}}
		db := &baseFalsa{pasos: []pasoSQL{{contiene: "WHERE p.id = $1", row: fila}}}
		prod, err := nuevoConBase(db).Obtener(ctx, "prod-1")
		if err != nil || prod.Imagen == nil {
			t.Fatalf("imagen inesperada: %+v err=%v", prod.Imagen, err)
		}
		if prod.Imagen.Clave != "productos/prod-1/abc.png" || prod.Imagen.Alt != "Café" || prod.Imagen.Tamano != 123 {
			t.Fatalf("metadata inesperada: %+v", prod.Imagen)
		}
	})

	t.Run("propaga errores de base de datos en imágenes", func(t *testing.T) {
		errDB := errors.New("fallo de conexión")
		if err := nuevoConBase(&baseFalsa{pasos: []pasoSQL{{err: errDB}}}).GuardarImagen(ctx, "prod-1", ImagenProducto{}); !errors.Is(err, errDB) {
			t.Errorf("GuardarImagen: esperaba %v, obtuve %v", errDB, err)
		}
		if err := nuevoConBase(&baseFalsa{pasos: []pasoSQL{{err: errDB}}}).EliminarImagen(ctx, "prod-1"); !errors.Is(err, errDB) {
			t.Errorf("EliminarImagen: esperaba %v, obtuve %v", errDB, err)
		}
	})
}

func TestPostgresConsultasYMutaciones(t *testing.T) {
	ctx := context.Background()
	ahora := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)

	t.Run("listar construye filtros y ordena por sku", func(t *testing.T) {
		permite := true
		query, args := construirConsultaListar(Filtros{
			DepartamentoID: "dep-1",
			PermiteVenta:   &permite,
			CategoriaID:    "cat-1",
		})
		if len(args) != 3 || !strings.Contains(query, "EXISTS") || !strings.Contains(query, "ORDER BY p.sku ASC") {
			t.Fatalf("consulta inesperada: %s (%v)", query, args)
		}

		db := &baseFalsa{
			pasos: []pasoSQL{
				{
					contiene: "FROM productos p",
					rows: &filasFalsas{
						datos: [][]any{{
							"prod-1", "BEB-000001", "dep-1", "Café", "Desc",
							[]string{"cat-1", "cat-2"}, int64(1000), pgtype.Int8{},
							"IVA", false, true, ahora, ahora,
							pgtype.Text{}, pgtype.Text{}, pgtype.Int8{}, pgtype.Text{}, pgtype.Text{},
						}},
					},
				},
			},
		}
		lista, err := nuevoConBase(db).Listar(ctx, Filtros{})
		if err != nil || len(lista) != 1 || len(lista[0].CategoriaIDs) != 2 || lista[0].PrecioVenta != nil {
			t.Fatalf("resultado inesperado: %+v, err=%v", lista, err)
		}
	})

	t.Run("obtener y no encontrado", func(t *testing.T) {
		db := &baseFalsa{
			pasos: []pasoSQL{
				{
					contiene: "WHERE p.id = $1",
					row: filaFalsa{scan: func(dest ...any) error {
						*dest[0].(*string) = "prod-1"
						*dest[1].(*string) = "BEB-000001"
						*dest[2].(*string) = "dep-1"
						*dest[3].(*string) = "Café"
						*dest[4].(*string) = "Desc"
						*dest[5].(*[]string) = []string{"cat-1"}
						*dest[6].(*int64) = int64(1000)
						*dest[7].(*pgtype.Int8) = pgtype.Int8{Int64: 1500, Valid: true}
						*dest[8].(*string) = "IVA"
						*dest[9].(*bool) = true
						*dest[10].(*bool) = true
						*dest[11].(*time.Time) = ahora
						*dest[12].(*time.Time) = ahora
						*dest[13].(*pgtype.Text) = pgtype.Text{}
						*dest[14].(*pgtype.Text) = pgtype.Text{}
						*dest[15].(*pgtype.Int8) = pgtype.Int8{}
						*dest[16].(*pgtype.Text) = pgtype.Text{}
						*dest[17].(*pgtype.Text) = pgtype.Text{}
						return nil
					}},
				},
				{contiene: "WHERE p.id = $1", err: pgx.ErrNoRows},
			},
		}
		almacen := nuevoConBase(db)
		prod, err := almacen.Obtener(ctx, "prod-1")
		if err != nil || prod.PrecioVenta == nil || *prod.PrecioVenta != 1500 {
			t.Fatalf("obtener inesperado: %+v, err=%v", prod, err)
		}
		if _, err := almacen.Obtener(ctx, "inexistente"); !errors.Is(err, ErrProductoNoExiste) {
			t.Fatalf("esperaba ErrProductoNoExiste, obtuve %v", err)
		}
	})

	t.Run("actualizar con FOR UPDATE aplica ConCambios y valida PrecioValido", func(t *testing.T) {
		habilitar := true
		db := &baseFalsa{
			pasos: []pasoSQL{
				{
					contiene: "FOR UPDATE",
					row: filaProductoSinCategorias(Producto{
						ID:             "prod-1",
						SKU:            "BEB-000001",
						DepartamentoID: "dep-1",
						Nombre:         "Borrador",
						CostoUnitario:  1000,
						PrecioVenta:    nil,
						TipoImpuesto:   "IVA",
						PermiteVenta:   false,
						Activo:         true,
						CreadoEn:       ahora,
						ActualizadoEn:  ahora,
					}),
				},
				{
					contiene: "FROM producto_categorias",
					rows:     &filasFalsas{datos: [][]any{{"cat-1"}}},
				},
			},
		}
		_, err := nuevoConBase(db).Actualizar(ctx, "prod-1", CambiosProducto{PermiteVenta: &habilitar})
		if !errors.Is(err, ErrPrecioRequerido) {
			t.Fatalf("esperaba ErrPrecioRequerido, obtuve %v", err)
		}

		nuevoNombre := "Café especial"
		nuevasCats := []string{"cat-2"}
		dbOK := &baseFalsa{
			pasos: []pasoSQL{
				{
					contiene: "FOR UPDATE",
					row: filaProductoSinCategorias(Producto{
						ID:             "prod-1",
						SKU:            "BEB-000001",
						DepartamentoID: "dep-1",
						Nombre:         "Borrador",
						CostoUnitario:  1000,
						PrecioVenta:    nil,
						TipoImpuesto:   "IVA",
						PermiteVenta:   false,
						Activo:         true,
						CreadoEn:       ahora,
						ActualizadoEn:  ahora,
					}),
				},
				{
					contiene: "FROM producto_categorias",
					rows:     &filasFalsas{datos: [][]any{{"cat-1"}}},
				},
				{
					contiene: "FROM categorias",
					rows:     &filasFalsas{datos: [][]any{{"cat-2"}}},
				},
				{
					contiene: "UPDATE productos",
					row: filaFalsa{scan: func(dest ...any) error {
						*dest[0].(*time.Time) = ahora.Add(time.Minute)
						return nil
					}},
				},
				{
					contiene: "DELETE FROM producto_categorias",
					tag:      pgconn.NewCommandTag("DELETE 1"),
				},
				{
					contiene: "INSERT INTO producto_categorias",
					tag:      pgconn.NewCommandTag("INSERT 0 1"),
				},
				{
					contiene: "FROM producto_imagenes",
					err:      pgx.ErrNoRows,
				},
			},
		}
		actualizado, err := nuevoConBase(dbOK).Actualizar(ctx, "prod-1", CambiosProducto{
			Nombre:       &nuevoNombre,
			CategoriaIDs: &nuevasCats,
		})
		if err != nil || !dbOK.commited || actualizado.Nombre != "Café especial" || len(actualizado.CategoriaIDs) != 1 {
			t.Fatalf("actualización inesperada: %+v, err=%v", actualizado, err)
		}
	})

	t.Run("desactivar con 0 filas devuelve ErrProductoNoExiste", func(t *testing.T) {
		db := &baseFalsa{
			pasos: []pasoSQL{
				{contiene: "SET", tag: pgconn.NewCommandTag("UPDATE 1")},
				{contiene: "SET", tag: pgconn.NewCommandTag("UPDATE 0")},
			},
		}
		almacen := nuevoConBase(db)
		if err := almacen.Desactivar(ctx, "prod-1"); err != nil {
			t.Fatalf("esperaba nil, obtuve %v", err)
		}
		if err := almacen.Desactivar(ctx, "prod-404"); !errors.Is(err, ErrProductoNoExiste) {
			t.Fatalf("esperaba ErrProductoNoExiste, obtuve %v", err)
		}
	})

	t.Run("actualizar producto inexistente y categoría inexistente", func(t *testing.T) {
		dbNoExiste := &baseFalsa{
			pasos: []pasoSQL{{contiene: "FOR UPDATE", err: pgx.ErrNoRows}},
		}
		if _, err := nuevoConBase(dbNoExiste).Actualizar(ctx, "prod-404", CambiosProducto{}); !errors.Is(err, ErrProductoNoExiste) {
			t.Fatalf("esperaba ErrProductoNoExiste, obtuve %v", err)
		}

		cats := []string{"cat-inexistente"}
		dbCat := &baseFalsa{
			pasos: []pasoSQL{
				{
					contiene: "FOR UPDATE",
					row: filaProductoSinCategorias(Producto{
						ID: "prod-1", SKU: "BEB-000001", DepartamentoID: "dep-1",
						Nombre: "Café", TipoImpuesto: "IVA", Activo: true,
						CreadoEn: ahora, ActualizadoEn: ahora,
					}),
				},
				{contiene: "FROM producto_categorias", rows: &filasFalsas{datos: [][]any{{"cat-1"}}}},
				{contiene: "FROM categorias", rows: &filasFalsas{datos: [][]any{}}},
			},
		}
		var catErr *CategoriasInexistentesError
		if _, err := nuevoConBase(dbCat).Actualizar(ctx, "prod-1", CambiosProducto{CategoriaIDs: &cats}); !errors.As(err, &catErr) {
			t.Fatalf("esperaba CategoriasInexistentesError, obtuve %v", err)
		}
	})

	t.Run("catálogos de departamentos y categorías", func(t *testing.T) {
		db := &baseFalsa{
			pasos: []pasoSQL{
				{
					contiene: "FROM departamentos",
					rows:     &filasFalsas{datos: [][]any{{"dep-1", "BEB", "Bebidas"}}},
				},
				{
					contiene: "FROM categorias",
					rows:     &filasFalsas{datos: [][]any{{"cat-1", "Cafetería"}}},
				},
			},
		}
		almacen := nuevoConBase(db)
		deps, err := almacen.ListarDepartamentos(ctx)
		if err != nil || len(deps) != 1 || deps[0].Codigo != "BEB" {
			t.Fatalf("departamentos inesperados: %+v, err=%v", deps, err)
		}
		cats, err := almacen.ListarCategorias(ctx)
		if err != nil || len(cats) != 1 || cats[0].Nombre != "Cafetería" {
			t.Fatalf("categorías inesperadas: %+v, err=%v", cats, err)
		}

		if Nuevo(nil) == nil {
			t.Fatal("Nuevo no debe devolver nil")
		}
	})

	t.Run("propaga errores de base de datos en consultas y transacciones", func(t *testing.T) {
		errDB := errors.New("fallo de conexión")
		if _, err := nuevoConBase(&baseFalsa{beginErr: errDB}).Crear(ctx, NuevoProducto{}); !errors.Is(err, errDB) {
			t.Errorf("Crear begin: esperaba %v, obtuve %v", errDB, err)
		}
		if _, err := nuevoConBase(&baseFalsa{beginErr: errDB}).Actualizar(ctx, "id", CambiosProducto{}); !errors.Is(err, errDB) {
			t.Errorf("Actualizar begin: esperaba %v, obtuve %v", errDB, err)
		}
		if _, err := nuevoConBase(&baseFalsa{pasos: []pasoSQL{{err: errDB}}}).Listar(ctx, Filtros{}); !errors.Is(err, errDB) {
			t.Errorf("Listar: esperaba %v, obtuve %v", errDB, err)
		}
		if _, err := nuevoConBase(&baseFalsa{pasos: []pasoSQL{{err: errDB}}}).Obtener(ctx, "id"); !errors.Is(err, errDB) {
			t.Errorf("Obtener: esperaba %v, obtuve %v", errDB, err)
		}
		if err := nuevoConBase(&baseFalsa{pasos: []pasoSQL{{err: errDB}}}).Desactivar(ctx, "id"); !errors.Is(err, errDB) {
			t.Errorf("Desactivar: esperaba %v, obtuve %v", errDB, err)
		}
		if _, err := nuevoConBase(&baseFalsa{pasos: []pasoSQL{{err: errDB}}}).ListarDepartamentos(ctx); !errors.Is(err, errDB) {
			t.Errorf("ListarDepartamentos: esperaba %v, obtuve %v", errDB, err)
		}
		if _, err := nuevoConBase(&baseFalsa{pasos: []pasoSQL{{err: errDB}}}).ListarCategorias(ctx); !errors.Is(err, errDB) {
			t.Errorf("ListarCategorias: esperaba %v, obtuve %v", errDB, err)
		}
	})
}

func TestPostgresCatalogoCrud(t *testing.T) {
	ctx := context.Background()

	t.Run("departamento: crear, obtener, actualizar y eliminar", func(t *testing.T) {
		db := &baseFalsa{pasos: []pasoSQL{
			{
				contiene: "INSERT INTO departamentos",
				row: filaFalsa{scan: func(dest ...any) error {
					*dest[0].(*string) = "dep-1"
					*dest[1].(*string) = "LIM"
					*dest[2].(*string) = "Limpieza"
					return nil
				}},
			},
			{contiene: "INSERT INTO departamentos", err: &pgconn.PgError{Code: pgCodigoUnique}},
			{
				contiene: "FROM departamentos",
				row: filaFalsa{scan: func(dest ...any) error {
					*dest[0].(*string) = "dep-1"
					*dest[1].(*string) = "LIM"
					*dest[2].(*string) = "Limpieza"
					return nil
				}},
			},
			{contiene: "FROM departamentos", err: pgx.ErrNoRows},
			{
				contiene: "UPDATE departamentos",
				row: filaFalsa{scan: func(dest ...any) error {
					*dest[0].(*string) = "dep-1"
					*dest[1].(*string) = "LIM"
					*dest[2].(*string) = "Aseo"
					return nil
				}},
			},
			{contiene: "UPDATE departamentos", err: pgx.ErrNoRows},
			{contiene: "DELETE FROM departamentos", tag: pgconn.NewCommandTag("DELETE 1")},
			{contiene: "DELETE FROM departamentos", tag: pgconn.NewCommandTag("DELETE 0")},
			{contiene: "DELETE FROM departamentos", err: &pgconn.PgError{Code: pgCodigoFK}},
		}}
		almacen := nuevoConBase(db)

		creado, err := almacen.CrearDepartamento(ctx, NuevoDepartamento{Codigo: "LIM", Nombre: "Limpieza"})
		if err != nil || creado.ID != "dep-1" || creado.Codigo != "LIM" {
			t.Fatalf("crear inesperado: %+v, err=%v", creado, err)
		}
		if _, err := almacen.CrearDepartamento(ctx, NuevoDepartamento{Codigo: "LIM", Nombre: "Otro"}); !errors.Is(err, ErrDepartamentoCodigoDuplicado) {
			t.Fatalf("esperaba ErrDepartamentoCodigoDuplicado, obtuve %v", err)
		}

		obtenido, err := almacen.ObtenerDepartamento(ctx, "dep-1")
		if err != nil || obtenido.Nombre != "Limpieza" {
			t.Fatalf("obtener inesperado: %+v, err=%v", obtenido, err)
		}
		if _, err := almacen.ObtenerDepartamento(ctx, "dep-404"); !errors.Is(err, ErrDepartamentoNoEncontrado) {
			t.Fatalf("esperaba ErrDepartamentoNoEncontrado, obtuve %v", err)
		}

		nombre := "Aseo"
		actualizado, err := almacen.ActualizarDepartamento(ctx, "dep-1", CambiosDepartamento{Nombre: &nombre})
		if err != nil || actualizado.Nombre != "Aseo" || actualizado.Codigo != "LIM" {
			t.Fatalf("actualizar inesperado: %+v, err=%v", actualizado, err)
		}
		if _, err := almacen.ActualizarDepartamento(ctx, "dep-404", CambiosDepartamento{Nombre: &nombre}); !errors.Is(err, ErrDepartamentoNoEncontrado) {
			t.Fatalf("esperaba ErrDepartamentoNoEncontrado, obtuve %v", err)
		}

		if err := almacen.EliminarDepartamento(ctx, "dep-1"); err != nil {
			t.Fatalf("eliminar: %v", err)
		}
		if err := almacen.EliminarDepartamento(ctx, "dep-404"); !errors.Is(err, ErrDepartamentoNoEncontrado) {
			t.Fatalf("esperaba ErrDepartamentoNoEncontrado, obtuve %v", err)
		}
		if err := almacen.EliminarDepartamento(ctx, "dep-1"); !errors.Is(err, ErrDepartamentoEnUso) {
			t.Fatalf("esperaba ErrDepartamentoEnUso, obtuve %v", err)
		}
	})

	t.Run("categoria: crear, obtener, actualizar y eliminar", func(t *testing.T) {
		db := &baseFalsa{pasos: []pasoSQL{
			{
				contiene: "INSERT INTO categorias",
				row: filaFalsa{scan: func(dest ...any) error {
					*dest[0].(*string) = "cat-1"
					*dest[1].(*string) = "Labiales"
					return nil
				}},
			},
			{contiene: "INSERT INTO categorias", err: &pgconn.PgError{Code: pgCodigoUnique}},
			{
				contiene: "FROM categorias",
				row: filaFalsa{scan: func(dest ...any) error {
					*dest[0].(*string) = "cat-1"
					*dest[1].(*string) = "Labiales"
					return nil
				}},
			},
			{contiene: "FROM categorias", err: pgx.ErrNoRows},
			{
				contiene: "UPDATE categorias",
				row: filaFalsa{scan: func(dest ...any) error {
					*dest[0].(*string) = "cat-1"
					*dest[1].(*string) = "Labiales mate"
					return nil
				}},
			},
			{contiene: "UPDATE categorias", err: pgx.ErrNoRows},
			{contiene: "UPDATE categorias", err: &pgconn.PgError{Code: pgCodigoUnique}},
			{contiene: "DELETE FROM categorias", tag: pgconn.NewCommandTag("DELETE 1")},
			{contiene: "DELETE FROM categorias", tag: pgconn.NewCommandTag("DELETE 0")},
			{contiene: "DELETE FROM categorias", err: &pgconn.PgError{Code: pgCodigoFK}},
		}}
		almacen := nuevoConBase(db)

		creada, err := almacen.CrearCategoria(ctx, NuevoCategoria{Nombre: "Labiales"})
		if err != nil || creada.ID != "cat-1" || creada.Nombre != "Labiales" {
			t.Fatalf("crear inesperado: %+v, err=%v", creada, err)
		}
		if _, err := almacen.CrearCategoria(ctx, NuevoCategoria{Nombre: "Labiales"}); !errors.Is(err, ErrCategoriaNombreDuplicado) {
			t.Fatalf("esperaba ErrCategoriaNombreDuplicado, obtuve %v", err)
		}

		obtenida, err := almacen.ObtenerCategoria(ctx, "cat-1")
		if err != nil || obtenida.Nombre != "Labiales" {
			t.Fatalf("obtener inesperado: %+v, err=%v", obtenida, err)
		}
		if _, err := almacen.ObtenerCategoria(ctx, "cat-404"); !errors.Is(err, ErrCategoriaNoEncontrada) {
			t.Fatalf("esperaba ErrCategoriaNoEncontrada, obtuve %v", err)
		}

		nombre := "Labiales mate"
		actualizada, err := almacen.ActualizarCategoria(ctx, "cat-1", CambiosCategoria{Nombre: &nombre})
		if err != nil || actualizada.Nombre != "Labiales mate" {
			t.Fatalf("actualizar inesperado: %+v, err=%v", actualizada, err)
		}
		if _, err := almacen.ActualizarCategoria(ctx, "cat-404", CambiosCategoria{Nombre: &nombre}); !errors.Is(err, ErrCategoriaNoEncontrada) {
			t.Fatalf("esperaba ErrCategoriaNoEncontrada, obtuve %v", err)
		}
		if _, err := almacen.ActualizarCategoria(ctx, "cat-1", CambiosCategoria{Nombre: &nombre}); !errors.Is(err, ErrCategoriaNombreDuplicado) {
			t.Fatalf("esperaba ErrCategoriaNombreDuplicado, obtuve %v", err)
		}

		if err := almacen.EliminarCategoria(ctx, "cat-1"); err != nil {
			t.Fatalf("eliminar: %v", err)
		}
		if err := almacen.EliminarCategoria(ctx, "cat-404"); !errors.Is(err, ErrCategoriaNoEncontrada) {
			t.Fatalf("esperaba ErrCategoriaNoEncontrada, obtuve %v", err)
		}
		if err := almacen.EliminarCategoria(ctx, "cat-1"); !errors.Is(err, ErrCategoriaEnUso) {
			t.Fatalf("esperaba ErrCategoriaEnUso, obtuve %v", err)
		}
	})

	t.Run("propaga errores de base de datos en catalogo", func(t *testing.T) {
		errDB := errors.New("fallo de conexión")
		if _, err := nuevoConBase(&baseFalsa{pasos: []pasoSQL{{err: errDB}}}).CrearDepartamento(ctx, NuevoDepartamento{}); !errors.Is(err, errDB) {
			t.Errorf("CrearDepartamento: esperaba %v, obtuve %v", errDB, err)
		}
		if _, err := nuevoConBase(&baseFalsa{pasos: []pasoSQL{{err: errDB}}}).ObtenerDepartamento(ctx, "id"); !errors.Is(err, errDB) {
			t.Errorf("ObtenerDepartamento: esperaba %v, obtuve %v", errDB, err)
		}
		if _, err := nuevoConBase(&baseFalsa{pasos: []pasoSQL{{err: errDB}}}).ActualizarDepartamento(ctx, "id", CambiosDepartamento{}); !errors.Is(err, errDB) {
			t.Errorf("ActualizarDepartamento: esperaba %v, obtuve %v", errDB, err)
		}
		if err := nuevoConBase(&baseFalsa{pasos: []pasoSQL{{err: errDB}}}).EliminarDepartamento(ctx, "id"); !errors.Is(err, errDB) {
			t.Errorf("EliminarDepartamento: esperaba %v, obtuve %v", errDB, err)
		}
		if _, err := nuevoConBase(&baseFalsa{pasos: []pasoSQL{{err: errDB}}}).CrearCategoria(ctx, NuevoCategoria{}); !errors.Is(err, errDB) {
			t.Errorf("CrearCategoria: esperaba %v, obtuve %v", errDB, err)
		}
		if _, err := nuevoConBase(&baseFalsa{pasos: []pasoSQL{{err: errDB}}}).ObtenerCategoria(ctx, "id"); !errors.Is(err, errDB) {
			t.Errorf("ObtenerCategoria: esperaba %v, obtuve %v", errDB, err)
		}
		if _, err := nuevoConBase(&baseFalsa{pasos: []pasoSQL{{err: errDB}}}).ActualizarCategoria(ctx, "id", CambiosCategoria{}); !errors.Is(err, errDB) {
			t.Errorf("ActualizarCategoria: esperaba %v, obtuve %v", errDB, err)
		}
		if err := nuevoConBase(&baseFalsa{pasos: []pasoSQL{{err: errDB}}}).EliminarCategoria(ctx, "id"); !errors.Is(err, errDB) {
			t.Errorf("EliminarCategoria: esperaba %v, obtuve %v", errDB, err)
		}
	})
}
