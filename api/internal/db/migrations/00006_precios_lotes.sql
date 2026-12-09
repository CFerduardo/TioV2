-- +goose Up

-- Lotes de actualización de precios: cada aplicación de un archivo TXT queda registrada con sus productos
-- y el resultado por servidor (Central e Importadora), para revisar o reintentar el que falló.
CREATE TABLE precios_lotes (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    usuario_id  BIGINT REFERENCES usuarios (id) ON DELETE SET NULL,
    usuario     TEXT        NOT NULL,
    archivo     TEXT        NOT NULL DEFAULT '',
    -- [{codigo, costo, precio, impuesto, padre}]
    items       JSONB       NOT NULL,
    creado_en   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE precios_lote_servidores (
    lote_id        BIGINT      NOT NULL REFERENCES precios_lotes (id) ON DELETE CASCADE,
    servidor       TEXT        NOT NULL,
    estado         TEXT        NOT NULL DEFAULT 'pendiente' CHECK (estado IN ('pendiente', 'aplicado', 'error')),
    -- productos del lote encontrados y actualizados en ese servidor; filas incluye los hijos de los códigos padre
    productos      INT         NOT NULL DEFAULT 0,
    filas          INT         NOT NULL DEFAULT 0,
    error          TEXT        NOT NULL DEFAULT '',
    actualizado_en TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (lote_id, servidor)
);

-- +goose Down
DROP TABLE precios_lote_servidores;
DROP TABLE precios_lotes;
