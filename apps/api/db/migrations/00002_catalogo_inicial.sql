-- +goose Up
INSERT INTO departamentos (id, codigo, nombre)
VALUES
    ('1b4e28ba-2fa1-11d2-883f-0016d3cca427', 'BEB', 'Bebidas'),
    ('2c4e28ba-2fa1-11d2-883f-0016d3cca428', 'HOG', 'Hogar')
ON CONFLICT (id) DO NOTHING;

INSERT INTO categorias (id, nombre)
VALUES
    ('7c9e6679-7425-40de-944b-e07fc1f90ae7', 'Cafetería'),
    ('16fd2706-8baf-433b-82eb-8c7fada847da', 'Cocina')
ON CONFLICT (id) DO NOTHING;

-- +goose Down
DELETE FROM categorias
WHERE id IN (
    '7c9e6679-7425-40de-944b-e07fc1f90ae7',
    '16fd2706-8baf-433b-82eb-8c7fada847da'
);

DELETE FROM departamentos
WHERE id IN (
    '1b4e28ba-2fa1-11d2-883f-0016d3cca427',
    '2c4e28ba-2fa1-11d2-883f-0016d3cca428'
);
