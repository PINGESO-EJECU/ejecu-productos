-- +goose Up
CREATE TABLE producto_imagenes (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    producto_id uuid NOT NULL REFERENCES productos(id) ON DELETE CASCADE,
    clave text NOT NULL UNIQUE,
    content_type text NOT NULL,
    tamano bigint NOT NULL CHECK (tamano > 0),
    hash text NOT NULL,
    alt text NULL,
    es_principal boolean NOT NULL DEFAULT false,
    creado_en timestamptz NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX producto_imagen_unica_principal
    ON producto_imagenes (producto_id)
    WHERE es_principal;

CREATE INDEX idx_producto_imagenes_producto ON producto_imagenes (producto_id);

-- +goose Down
DROP TABLE IF EXISTS producto_imagenes;
