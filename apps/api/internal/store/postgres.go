package store

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	pgCodigoFK          = "23503"
	pgCodigoUnique      = "23505"
	pgCodigoCheck       = "23514"
	queryIncrementarSKU = `
		UPDATE departamentos
		SET ultimo_secuencial = ultimo_secuencial + 1
		WHERE id = $1
		RETURNING codigo, ultimo_secuencial`
	queryValidarCategorias = `
		SELECT id::text
		FROM categorias
		WHERE id::text = ANY($1)`
	queryInsertarProducto = `
		INSERT INTO productos (
			sku, departamento_id, nombre, descripcion,
			costo_unitario, precio_venta, tipo_impuesto, permite_venta
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING
			id::text, sku, departamento_id::text, nombre, descripcion,
			costo_unitario, precio_venta, tipo_impuesto, permite_venta,
			activo, creado_en, actualizado_en`
	queryInsertarProductoCategoria = `
		INSERT INTO producto_categorias (producto_id, categoria_id)
		VALUES ($1, $2)`
	queryObtenerProducto = `
		SELECT
			p.id::text,
			p.sku,
			p.departamento_id::text,
			p.nombre,
			p.descripcion,
			COALESCE(
				array_agg(pc.categoria_id::text ORDER BY pc.categoria_id)
					FILTER (WHERE pc.categoria_id IS NOT NULL),
				'{}'
			) AS categoria_ids,
			p.costo_unitario,
			p.precio_venta,
			p.tipo_impuesto,
			p.permite_venta,
			p.activo,
			p.creado_en,
			p.actualizado_en,
			MAX(pi.clave) AS imagen_clave,
			MAX(pi.content_type) AS imagen_content_type,
			MAX(pi.tamano) AS imagen_tamano,
			MAX(pi.hash) AS imagen_hash,
			MAX(pi.alt) AS imagen_alt
		FROM productos p
		LEFT JOIN producto_categorias pc ON pc.producto_id = p.id
		LEFT JOIN producto_imagenes pi ON pi.producto_id = p.id AND pi.es_principal
		WHERE p.id = $1 AND p.activo = true
		GROUP BY p.id`
	queryObtenerParaActualizar = `
		SELECT
			id::text, sku, departamento_id::text, nombre, descripcion,
			costo_unitario, precio_venta, tipo_impuesto, permite_venta,
			activo, creado_en, actualizado_en
		FROM productos
		WHERE id = $1 AND activo = true
		FOR UPDATE`
	queryCategoriasDelProducto = `
		SELECT categoria_id::text
		FROM producto_categorias
		WHERE producto_id = $1
		ORDER BY categoria_id`
	queryImagenPrincipalProducto = `
		SELECT clave, content_type, tamano, hash, COALESCE(alt, '')
		FROM producto_imagenes
		WHERE producto_id = $1 AND es_principal`
	queryGuardarImagenProducto = `
		INSERT INTO producto_imagenes (
			producto_id, clave, content_type, tamano, hash, alt, es_principal
		)
		SELECT p.id, $2, $3, $4, $5, NULLIF($6::text, ''), true
		FROM productos p
		WHERE p.id = $1 AND p.activo = true
		ON CONFLICT (producto_id) WHERE es_principal
		DO UPDATE SET
			clave = EXCLUDED.clave,
			content_type = EXCLUDED.content_type,
			tamano = EXCLUDED.tamano,
			hash = EXCLUDED.hash,
			alt = EXCLUDED.alt,
			creado_en = now()`
	queryEliminarImagenProducto = `
		WITH producto AS (
			SELECT id
			FROM productos
			WHERE id = $1 AND activo = true
		), borrado AS (
			DELETE FROM producto_imagenes
			WHERE producto_id = (SELECT id FROM producto)
			  AND es_principal
		)
		SELECT EXISTS (SELECT 1 FROM producto)`
	queryActualizarProducto = `
		UPDATE productos
		SET
			nombre = $2,
			descripcion = $3,
			costo_unitario = $4,
			precio_venta = $5,
			tipo_impuesto = $6,
			permite_venta = $7,
			actualizado_en = now()
		WHERE id = $1
		RETURNING actualizado_en`
	queryEliminarCategoriasProducto = `
		DELETE FROM producto_categorias
		WHERE producto_id = $1`
	queryDesactivarProducto = `
		UPDATE productos
		SET
			activo = false,
			actualizado_en = CASE WHEN activo THEN now() ELSE actualizado_en END
		WHERE id = $1`
	queryListarDepartamentos = `
		SELECT id::text, codigo, nombre
		FROM departamentos
		ORDER BY codigo ASC`
	queryObtenerDepartamento = `
		SELECT id::text, codigo, nombre
		FROM departamentos
		WHERE id = $1`
	queryCrearDepartamento = `
		INSERT INTO departamentos (id, codigo, nombre)
		VALUES (gen_random_uuid(), $1, $2)
		RETURNING id::text, codigo, nombre`
	queryActualizarDepartamento = `
		UPDATE departamentos
		SET nombre = COALESCE($2::text, nombre)
		WHERE id = $1
		RETURNING id::text, codigo, nombre`
	queryEliminarDepartamento = `DELETE FROM departamentos WHERE id = $1`
	queryListarCategorias     = `
		SELECT id::text, nombre
		FROM categorias
		ORDER BY nombre ASC`
	queryObtenerCategoria = `
		SELECT id::text, nombre
		FROM categorias
		WHERE id = $1`
	queryCrearCategoria = `
		INSERT INTO categorias (id, nombre)
		VALUES (gen_random_uuid(), $1)
		RETURNING id::text, nombre`
	queryActualizarCategoria = `
		UPDATE categorias
		SET nombre = COALESCE($2::text, nombre)
		WHERE id = $1
		RETURNING id::text, nombre`
	queryEliminarCategoria = `DELETE FROM categorias WHERE id = $1`
)

type ejecutor interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type transaccion interface {
	ejecutor
	Commit(ctx context.Context) error
	Rollback(ctx context.Context) error
}

type baseDatos interface {
	ejecutor
	Begin(ctx context.Context) (transaccion, error)
}

type adaptadorPool struct {
	pool *pgxpool.Pool
}

func (a adaptadorPool) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	return a.pool.Exec(ctx, sql, args...)
}

func (a adaptadorPool) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	return a.pool.Query(ctx, sql, args...)
}

func (a adaptadorPool) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	return a.pool.QueryRow(ctx, sql, args...)
}

func (a adaptadorPool) Begin(ctx context.Context) (transaccion, error) {
	return a.pool.Begin(ctx)
}

// Postgres implementa AlmacenProductos sobre PostgreSQL mediante pgxpool.
type Postgres struct {
	db baseDatos
}

var _ AlmacenProductos = (*Postgres)(nil)

// Nuevo crea el almacén persistente sobre el pool de PostgreSQL.
func Nuevo(pool *pgxpool.Pool) AlmacenProductos {
	return nuevoConBase(adaptadorPool{pool: pool})
}

func nuevoConBase(db baseDatos) *Postgres {
	return &Postgres{db: db}
}

func (p *Postgres) Crear(ctx context.Context, entrada NuevoProducto) (Producto, error) {
	if entrada.PermiteVenta && (entrada.PrecioVenta == nil || *entrada.PrecioVenta <= 0) {
		return Producto{}, ErrPrecioRequerido
	}

	tx, err := p.db.Begin(ctx)
	if err != nil {
		return Producto{}, err
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	var codigo string
	var secuencial int64
	if err := tx.QueryRow(ctx, queryIncrementarSKU, entrada.DepartamentoID).Scan(&codigo, &secuencial); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Producto{}, ErrDepartamentoNoExiste
		}
		return Producto{}, err
	}

	if err := validarCategoriasTx(ctx, tx, entrada.CategoriaIDs); err != nil {
		return Producto{}, err
	}

	sku := formatearSKU(codigo, secuencial)
	producto, err := escanearProductoSinCategorias(tx.QueryRow(
		ctx,
		queryInsertarProducto,
		sku,
		entrada.DepartamentoID,
		entrada.Nombre,
		entrada.Descripcion,
		entrada.CostoUnitario,
		int64APgInt8(entrada.PrecioVenta),
		entrada.TipoImpuesto,
		entrada.PermiteVenta,
	))
	if err != nil {
		return Producto{}, traducirErrorProducto(err)
	}

	if err := insertarCategoriasTx(ctx, tx, producto.ID, entrada.CategoriaIDs); err != nil {
		return Producto{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return Producto{}, err
	}

	producto.CategoriaIDs = append([]string(nil), entrada.CategoriaIDs...)
	return producto, nil
}

func (p *Postgres) Listar(ctx context.Context, filtros Filtros) ([]Producto, error) {
	query, args := construirConsultaListar(filtros)
	rows, err := p.db.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	productos := make([]Producto, 0)
	for rows.Next() {
		producto, err := escanearProductoConCategorias(rows)
		if err != nil {
			return nil, err
		}
		productos = append(productos, producto)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return productos, nil
}

func (p *Postgres) Obtener(ctx context.Context, id string) (Producto, error) {
	producto, err := escanearProductoConCategorias(p.db.QueryRow(ctx, queryObtenerProducto, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Producto{}, ErrProductoNoExiste
		}
		return Producto{}, err
	}
	return producto, nil
}

func (p *Postgres) Actualizar(ctx context.Context, id string, cambios CambiosProducto) (Producto, error) {
	tx, err := p.db.Begin(ctx)
	if err != nil {
		return Producto{}, err
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	actual, err := escanearProductoSinCategorias(tx.QueryRow(ctx, queryObtenerParaActualizar, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Producto{}, ErrProductoNoExiste
		}
		return Producto{}, err
	}

	actual.CategoriaIDs, err = cargarCategoriasProductoTx(ctx, tx, id)
	if err != nil {
		return Producto{}, err
	}

	if cambios.CategoriaIDs != nil {
		if err := validarCategoriasTx(ctx, tx, *cambios.CategoriaIDs); err != nil {
			return Producto{}, err
		}
	}

	actualizado := actual.ConCambios(cambios)
	if !actualizado.PrecioValido() {
		return Producto{}, ErrPrecioRequerido
	}

	err = tx.QueryRow(
		ctx,
		queryActualizarProducto,
		id,
		actualizado.Nombre,
		actualizado.Descripcion,
		actualizado.CostoUnitario,
		int64APgInt8(actualizado.PrecioVenta),
		actualizado.TipoImpuesto,
		actualizado.PermiteVenta,
	).Scan(&actualizado.ActualizadoEn)
	if err != nil {
		return Producto{}, traducirErrorProducto(err)
	}

	if cambios.CategoriaIDs != nil {
		if _, err := tx.Exec(ctx, queryEliminarCategoriasProducto, id); err != nil {
			return Producto{}, err
		}
		if err := insertarCategoriasTx(ctx, tx, id, *cambios.CategoriaIDs); err != nil {
			return Producto{}, err
		}
	}

	actualizado.Imagen, err = cargarImagenProductoTx(ctx, tx, id)
	if err != nil {
		return Producto{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return Producto{}, err
	}

	return clonarProducto(actualizado), nil
}

func (p *Postgres) Desactivar(ctx context.Context, id string) error {
	tag, err := p.db.Exec(ctx, queryDesactivarProducto, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrProductoNoExiste
	}
	return nil
}

func (p *Postgres) GuardarImagen(ctx context.Context, productoID string, imagen ImagenProducto) error {
	tag, err := p.db.Exec(
		ctx,
		queryGuardarImagenProducto,
		productoID,
		imagen.Clave,
		imagen.ContentType,
		imagen.Tamano,
		imagen.Hash,
		imagen.Alt,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrProductoNoExiste
	}
	return nil
}

func (p *Postgres) EliminarImagen(ctx context.Context, productoID string) error {
	var existe bool
	if err := p.db.QueryRow(ctx, queryEliminarImagenProducto, productoID).Scan(&existe); err != nil {
		return err
	}
	if !existe {
		return ErrProductoNoExiste
	}
	return nil
}

func (p *Postgres) ListarDepartamentos(ctx context.Context) ([]Departamento, error) {
	rows, err := p.db.Query(ctx, queryListarDepartamentos)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	departamentos := make([]Departamento, 0)
	for rows.Next() {
		var d Departamento
		if err := rows.Scan(&d.ID, &d.Codigo, &d.Nombre); err != nil {
			return nil, err
		}
		departamentos = append(departamentos, d)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return departamentos, nil
}

func (p *Postgres) ObtenerDepartamento(ctx context.Context, id string) (Departamento, error) {
	var d Departamento
	err := p.db.QueryRow(ctx, queryObtenerDepartamento, id).Scan(&d.ID, &d.Codigo, &d.Nombre)
	if errors.Is(err, pgx.ErrNoRows) {
		return Departamento{}, ErrDepartamentoNoEncontrado
	}
	if err != nil {
		return Departamento{}, err
	}
	return d, nil
}

func (p *Postgres) CrearDepartamento(ctx context.Context, entrada NuevoDepartamento) (Departamento, error) {
	var d Departamento
	err := p.db.QueryRow(ctx, queryCrearDepartamento, entrada.Codigo, entrada.Nombre).Scan(&d.ID, &d.Codigo, &d.Nombre)
	if esErrorPg(err, pgCodigoUnique) {
		return Departamento{}, ErrDepartamentoCodigoDuplicado
	}
	if err != nil {
		return Departamento{}, err
	}
	return d, nil
}

func (p *Postgres) ActualizarDepartamento(ctx context.Context, id string, cambios CambiosDepartamento) (Departamento, error) {
	var d Departamento
	err := p.db.QueryRow(ctx, queryActualizarDepartamento, id, cambios.Nombre).Scan(&d.ID, &d.Codigo, &d.Nombre)
	if errors.Is(err, pgx.ErrNoRows) {
		return Departamento{}, ErrDepartamentoNoEncontrado
	}
	if err != nil {
		return Departamento{}, err
	}
	return d, nil
}

func (p *Postgres) EliminarDepartamento(ctx context.Context, id string) error {
	tag, err := p.db.Exec(ctx, queryEliminarDepartamento, id)
	if esErrorPg(err, pgCodigoFK) {
		return ErrDepartamentoEnUso
	}
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrDepartamentoNoEncontrado
	}
	return nil
}

func (p *Postgres) ListarCategorias(ctx context.Context) ([]Categoria, error) {
	rows, err := p.db.Query(ctx, queryListarCategorias)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	categorias := make([]Categoria, 0)
	for rows.Next() {
		var c Categoria
		if err := rows.Scan(&c.ID, &c.Nombre); err != nil {
			return nil, err
		}
		categorias = append(categorias, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return categorias, nil
}

func (p *Postgres) ObtenerCategoria(ctx context.Context, id string) (Categoria, error) {
	var c Categoria
	err := p.db.QueryRow(ctx, queryObtenerCategoria, id).Scan(&c.ID, &c.Nombre)
	if errors.Is(err, pgx.ErrNoRows) {
		return Categoria{}, ErrCategoriaNoEncontrada
	}
	if err != nil {
		return Categoria{}, err
	}
	return c, nil
}

func (p *Postgres) CrearCategoria(ctx context.Context, entrada NuevoCategoria) (Categoria, error) {
	var c Categoria
	err := p.db.QueryRow(ctx, queryCrearCategoria, entrada.Nombre).Scan(&c.ID, &c.Nombre)
	if esErrorPg(err, pgCodigoUnique) {
		return Categoria{}, ErrCategoriaNombreDuplicado
	}
	if err != nil {
		return Categoria{}, err
	}
	return c, nil
}

func (p *Postgres) ActualizarCategoria(ctx context.Context, id string, cambios CambiosCategoria) (Categoria, error) {
	var c Categoria
	err := p.db.QueryRow(ctx, queryActualizarCategoria, id, cambios.Nombre).Scan(&c.ID, &c.Nombre)
	if errors.Is(err, pgx.ErrNoRows) {
		return Categoria{}, ErrCategoriaNoEncontrada
	}
	if esErrorPg(err, pgCodigoUnique) {
		return Categoria{}, ErrCategoriaNombreDuplicado
	}
	if err != nil {
		return Categoria{}, err
	}
	return c, nil
}

func (p *Postgres) EliminarCategoria(ctx context.Context, id string) error {
	tag, err := p.db.Exec(ctx, queryEliminarCategoria, id)
	if esErrorPg(err, pgCodigoFK) {
		return ErrCategoriaEnUso
	}
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrCategoriaNoEncontrada
	}
	return nil
}

func construirConsultaListar(filtros Filtros) (string, []any) {
	var b strings.Builder
	b.WriteString(`
		SELECT
			p.id::text,
			p.sku,
			p.departamento_id::text,
			p.nombre,
			p.descripcion,
			COALESCE(
				array_agg(pc.categoria_id::text ORDER BY pc.categoria_id)
					FILTER (WHERE pc.categoria_id IS NOT NULL),
				'{}'
			) AS categoria_ids,
			p.costo_unitario,
			p.precio_venta,
			p.tipo_impuesto,
			p.permite_venta,
			p.activo,
			p.creado_en,
			p.actualizado_en,
			MAX(pi.clave) AS imagen_clave,
			MAX(pi.content_type) AS imagen_content_type,
			MAX(pi.tamano) AS imagen_tamano,
			MAX(pi.hash) AS imagen_hash,
			MAX(pi.alt) AS imagen_alt
		FROM productos p
		LEFT JOIN producto_categorias pc ON pc.producto_id = p.id
		LEFT JOIN producto_imagenes pi ON pi.producto_id = p.id AND pi.es_principal
		WHERE p.activo = true`)

	args := make([]any, 0, 3)
	if filtros.DepartamentoID != "" {
		args = append(args, filtros.DepartamentoID)
		fmt.Fprintf(&b, " AND p.departamento_id = $%d", len(args))
	}
	if filtros.PermiteVenta != nil {
		args = append(args, *filtros.PermiteVenta)
		fmt.Fprintf(&b, " AND p.permite_venta = $%d", len(args))
	}
	if filtros.CategoriaID != "" {
		args = append(args, filtros.CategoriaID)
		fmt.Fprintf(&b, " AND EXISTS (SELECT 1 FROM producto_categorias fpc WHERE fpc.producto_id = p.id AND fpc.categoria_id = $%d)", len(args))
	}

	b.WriteString(" GROUP BY p.id ORDER BY p.sku ASC")
	return b.String(), args
}

func validarCategoriasTx(ctx context.Context, tx ejecutor, ids []string) error {
	if len(ids) == 0 {
		return nil
	}

	rows, err := tx.Query(ctx, queryValidarCategorias, ids)
	if err != nil {
		return err
	}
	defer rows.Close()

	existentes := make(map[string]bool, len(ids))
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return err
		}
		existentes[id] = true
	}
	if err := rows.Err(); err != nil {
		return err
	}

	var faltantes []CategoriaInexistente
	for indice, id := range ids {
		if !existentes[id] {
			faltantes = append(faltantes, CategoriaInexistente{Indice: indice, ID: id})
		}
	}
	if len(faltantes) > 0 {
		return &CategoriasInexistentesError{Faltantes: faltantes}
	}
	return nil
}

func insertarCategoriasTx(ctx context.Context, tx ejecutor, productoID string, ids []string) error {
	for indice, categoriaID := range ids {
		if _, err := tx.Exec(ctx, queryInsertarProductoCategoria, productoID, categoriaID); err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == pgCodigoFK {
				return &CategoriasInexistentesError{
					Faltantes: []CategoriaInexistente{{Indice: indice, ID: categoriaID}},
				}
			}
			return err
		}
	}
	return nil
}

func cargarCategoriasProductoTx(ctx context.Context, tx ejecutor, productoID string) ([]string, error) {
	rows, err := tx.Query(ctx, queryCategoriasDelProducto, productoID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	categorias := make([]string, 0)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		categorias = append(categorias, id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return categorias, nil
}

func cargarImagenProductoTx(ctx context.Context, tx ejecutor, productoID string) (*ImagenProducto, error) {
	var imagen ImagenProducto
	err := tx.QueryRow(ctx, queryImagenPrincipalProducto, productoID).Scan(
		&imagen.Clave,
		&imagen.ContentType,
		&imagen.Tamano,
		&imagen.Hash,
		&imagen.Alt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &imagen, nil
}

func escanearProductoSinCategorias(row pgx.Row) (Producto, error) {
	var prod Producto
	var precio pgtype.Int8
	err := row.Scan(
		&prod.ID,
		&prod.SKU,
		&prod.DepartamentoID,
		&prod.Nombre,
		&prod.Descripcion,
		&prod.CostoUnitario,
		&precio,
		&prod.TipoImpuesto,
		&prod.PermiteVenta,
		&prod.Activo,
		&prod.CreadoEn,
		&prod.ActualizadoEn,
	)
	if err != nil {
		return Producto{}, err
	}
	prod.PrecioVenta = pgInt8APuntero(precio)
	return prod, nil
}

func escanearProductoConCategorias(row pgx.Row) (Producto, error) {
	var prod Producto
	var precio pgtype.Int8
	var imagenClave, imagenContentType, imagenHash, imagenAlt pgtype.Text
	var imagenTamano pgtype.Int8
	err := row.Scan(
		&prod.ID,
		&prod.SKU,
		&prod.DepartamentoID,
		&prod.Nombre,
		&prod.Descripcion,
		&prod.CategoriaIDs,
		&prod.CostoUnitario,
		&precio,
		&prod.TipoImpuesto,
		&prod.PermiteVenta,
		&prod.Activo,
		&prod.CreadoEn,
		&prod.ActualizadoEn,
		&imagenClave,
		&imagenContentType,
		&imagenTamano,
		&imagenHash,
		&imagenAlt,
	)
	if err != nil {
		return Producto{}, err
	}
	prod.PrecioVenta = pgInt8APuntero(precio)
	if prod.CategoriaIDs == nil {
		prod.CategoriaIDs = []string{}
	}
	if imagenClave.Valid {
		prod.Imagen = &ImagenProducto{
			Clave:       imagenClave.String,
			ContentType: imagenContentType.String,
			Tamano:      imagenTamano.Int64,
			Hash:        imagenHash.String,
			Alt:         imagenAlt.String,
		}
	}
	return prod, nil
}

func int64APgInt8(valor *int64) pgtype.Int8 {
	if valor == nil {
		return pgtype.Int8{}
	}
	return pgtype.Int8{Int64: *valor, Valid: true}
}

func pgInt8APuntero(valor pgtype.Int8) *int64 {
	if !valor.Valid {
		return nil
	}
	copia := valor.Int64
	return &copia
}

func traducirErrorProducto(err error) error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return err
	}

	switch pgErr.Code {
	case pgCodigoUnique:
		return ErrSKUConflicto
	case pgCodigoFK:
		return ErrDepartamentoNoExiste
	case pgCodigoCheck:
		if pgErr.ConstraintName == "chk_productos_precio_venta_requerido" || strings.Contains(pgErr.ConstraintName, "precio") {
			return ErrPrecioRequerido
		}
	}
	return err
}

func esErrorPg(err error, codigo string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == codigo
}
