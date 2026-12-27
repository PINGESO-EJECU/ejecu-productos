-- +goose Up
CREATE UNIQUE INDEX categorias_nombre_lower_unico ON categorias (lower(nombre));

-- +goose Down
DROP INDEX IF EXISTS categorias_nombre_lower_unico;
