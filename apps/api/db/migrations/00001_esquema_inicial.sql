-- +goose Up
CREATE TABLE departamentos (
    id uuid PRIMARY KEY,
    codigo text NOT NULL UNIQUE,
    nombre text NOT NULL,
    ultimo_secuencial bigint NOT NULL DEFAULT 0 CHECK (ultimo_secuencial >= 0)
);

CREATE TABLE categorias (
    id uuid PRIMARY KEY,
    nombre text NOT NULL UNIQUE
);

CREATE TABLE productos (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    sku text NOT NULL UNIQUE,
    departamento_id uuid NOT NULL REFERENCES departamentos(id),
    nombre text NOT NULL,
    descripcion text NOT NULL DEFAULT '',
    costo_unitario bigint NOT NULL CHECK (costo_unitario >= 0),
    precio_venta bigint NULL CHECK (precio_venta IS NULL OR precio_venta >= 0),
    tipo_impuesto text NOT NULL CHECK (tipo_impuesto IN ('IVA', 'EXENTO')),
    permite_venta boolean NOT NULL,
    activo boolean NOT NULL DEFAULT true,
    creado_en timestamptz NOT NULL DEFAULT now(),
    actualizado_en timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT chk_productos_precio_venta_requerido CHECK (NOT permite_venta OR (precio_venta IS NOT NULL AND precio_venta > 0))
);

CREATE INDEX idx_productos_activo_sku ON productos (sku) WHERE activo;
CREATE INDEX idx_productos_departamento ON productos (departamento_id);

CREATE TABLE producto_categorias (
    producto_id uuid NOT NULL REFERENCES productos(id) ON DELETE CASCADE,
    categoria_id uuid NOT NULL REFERENCES categorias(id) ON DELETE RESTRICT,
    PRIMARY KEY (producto_id, categoria_id)
);

CREATE INDEX idx_producto_categorias_categoria ON producto_categorias (categoria_id);

-- +goose Down
DROP TABLE IF EXISTS producto_categorias;
DROP TABLE IF EXISTS productos;
DROP TABLE IF EXISTS categorias;
DROP TABLE IF EXISTS departamentos;
