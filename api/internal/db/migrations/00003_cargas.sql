-- +goose Up

-- Control de la carga nocturna: una fila por (tipo de dato, sede, fecha). Cada fila se carga una sola
-- vez con éxito; si la sede no responde queda pendiente y se reintenta solo esa fila más tarde.
CREATE TABLE cargas (
    tipo            TEXT        NOT NULL,
    sede            TEXT        NOT NULL REFERENCES sedes (codigo) ON UPDATE CASCADE ON DELETE CASCADE,
    fecha           DATE        NOT NULL,
    estado          TEXT        NOT NULL DEFAULT 'pendiente' CHECK (estado IN ('pendiente', 'en_curso', 'lista', 'abandonada')),
    intentos        INT         NOT NULL DEFAULT 0,
    filas           INT         NOT NULL DEFAULT 0,
    ultimo_error    TEXT        NOT NULL DEFAULT '',
    proximo_intento TIMESTAMPTZ NOT NULL DEFAULT now(),
    iniciada_en     TIMESTAMPTZ,
    terminada_en    TIMESTAMPTZ,
    -- Última vez que se cargó con éxito. Mientras se retoma un día ya cargado, sus datos siguen
    -- disponibles y el reporte no lo cuenta como faltante.
    cargada_en      TIMESTAMPTZ,
    creada_en       TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (tipo, sede, fecha)
);
CREATE INDEX cargas_pendientes_idx ON cargas (proximo_intento) WHERE estado = 'pendiente';
CREATE INDEX cargas_fecha_idx ON cargas (fecha DESC, tipo);

-- Maestro de productos y departamentos, tomado de Central cada noche.
CREATE TABLE productos (
    codigo           TEXT PRIMARY KEY,
    codigo_base      TEXT          NOT NULL DEFAULT '',
    descripcion      TEXT          NOT NULL DEFAULT '',
    marca            TEXT          NOT NULL DEFAULT '',
    modelo           TEXT          NOT NULL DEFAULT '',
    departamento     TEXT          NOT NULL DEFAULT '',
    proveedor_codigo TEXT          NOT NULL DEFAULT '',
    proveedor        TEXT          NOT NULL DEFAULT '',
    costo            NUMERIC(20,4) NOT NULL DEFAULT 0,
    precio           NUMERIC(20,4) NOT NULL DEFAULT 0,
    impuesto         NUMERIC(9,4)  NOT NULL DEFAULT 0,
    actualizado_en   TIMESTAMPTZ   NOT NULL DEFAULT now()
);
CREATE INDEX productos_departamento_idx ON productos (departamento);

CREATE TABLE departamentos (
    codigo      TEXT PRIMARY KEY,
    descripcion TEXT NOT NULL
);

-- Ventas por producto y día en cada sede (ventas menos devoluciones), en USD y en VES con la tasa
-- histórica de cada documento.
CREATE TABLE ventas_dia (
    sede          TEXT          NOT NULL,
    fecha         DATE          NOT NULL,
    codigo        TEXT          NOT NULL,
    descripcion   TEXT          NOT NULL DEFAULT '',
    departamento  TEXT          NOT NULL DEFAULT '',
    cantidad      NUMERIC(20,4) NOT NULL DEFAULT 0,
    total_usd     NUMERIC(24,4) NOT NULL DEFAULT 0,
    impuesto_usd  NUMERIC(24,4) NOT NULL DEFAULT 0,
    precio_usd    NUMERIC(24,4) NOT NULL DEFAULT 0,
    total_ves     NUMERIC(24,4) NOT NULL DEFAULT 0,
    impuesto_ves  NUMERIC(24,4) NOT NULL DEFAULT 0,
    precio_ves    NUMERIC(24,4) NOT NULL DEFAULT 0,
    PRIMARY KEY (sede, fecha, codigo)
);
CREATE INDEX ventas_dia_fecha_idx ON ventas_dia (fecha, sede);

-- Efectividad POS por día (procedimiento efectividad_pos_usd_ves de cada tienda).
CREATE TABLE pos_dia (
    sede       TEXT          NOT NULL,
    fecha      DATE          NOT NULL,
    moneda     TEXT          NOT NULL CHECK (moneda IN ('USD', 'VES')),
    grupo      TEXT          NOT NULL DEFAULT '',
    facturas   NUMERIC(20,4) NOT NULL DEFAULT 0,
    productos  NUMERIC(20,4) NOT NULL DEFAULT 0,
    subtotal   NUMERIC(24,4) NOT NULL DEFAULT 0,
    impuestos  NUMERIC(24,4) NOT NULL DEFAULT 0,
    total      NUMERIC(24,4) NOT NULL DEFAULT 0,
    extra      JSONB         NOT NULL DEFAULT '{}'::jsonb,
    PRIMARY KEY (sede, fecha, moneda, grupo)
);
CREATE INDEX pos_dia_fecha_idx ON pos_dia (fecha);

-- Ventas pagadas con Cashea por día.
CREATE TABLE cashea_dia (
    sede        TEXT          NOT NULL,
    fecha       DATE          NOT NULL,
    sucursal    TEXT          NOT NULL DEFAULT '',
    operaciones INT           NOT NULL DEFAULT 0,
    subtotal    NUMERIC(24,4) NOT NULL DEFAULT 0,
    impuestos   NUMERIC(24,4) NOT NULL DEFAULT 0,
    total       NUMERIC(24,4) NOT NULL DEFAULT 0,
    cancelado   NUMERIC(24,4) NOT NULL DEFAULT 0,
    vuelto      NUMERIC(24,4) NOT NULL DEFAULT 0,
    PRIMARY KEY (sede, fecha, sucursal)
);
CREATE INDEX cashea_dia_fecha_idx ON cashea_dia (fecha);

-- Cierre tributario por caja y día, convertido con la tasa VES de cada pago.
CREATE TABLE tributos_dia (
    sede     TEXT          NOT NULL,
    fecha    DATE          NOT NULL,
    caja     TEXT          NOT NULL,
    facturas INT           NOT NULL DEFAULT 0,
    subtotal NUMERIC(24,4) NOT NULL DEFAULT 0,
    impuesto NUMERIC(24,4) NOT NULL DEFAULT 0,
    total    NUMERIC(24,4) NOT NULL DEFAULT 0,
    PRIMARY KEY (sede, fecha, caja)
);
CREATE INDEX tributos_dia_fecha_idx ON tributos_dia (fecha);

-- Entradas (CARGO) y salidas (DESCARGO) de inventario por producto y día.
CREATE TABLE movimientos_dia (
    sede     TEXT          NOT NULL,
    fecha    DATE          NOT NULL,
    codigo   TEXT          NOT NULL,
    entradas NUMERIC(20,4) NOT NULL DEFAULT 0,
    salidas  NUMERIC(20,4) NOT NULL DEFAULT 0,
    PRIMARY KEY (sede, fecha, codigo)
);
CREATE INDEX movimientos_dia_fecha_idx ON movimientos_dia (fecha, sede);

-- Foto del stock al cierre de la última carga (solo cantidades distintas de cero) y depósitos.
CREATE TABLE stock_actual (
    sede     TEXT          NOT NULL,
    deposito TEXT          NOT NULL,
    codigo   TEXT          NOT NULL,
    cantidad NUMERIC(20,4) NOT NULL,
    PRIMARY KEY (sede, deposito, codigo)
);
CREATE INDEX stock_actual_codigo_idx ON stock_actual (codigo);

CREATE TABLE depositos (
    sede        TEXT NOT NULL,
    codigo      TEXT NOT NULL,
    descripcion TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (sede, codigo)
);

-- Lista de productos que sigue Compras (antes fija en codigos_cmp.py).
CREATE TABLE compras_codigos (
    codigo     TEXT PRIMARY KEY,
    agregado_en TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE compras_codigos;
DROP TABLE depositos;
DROP TABLE stock_actual;
DROP TABLE movimientos_dia;
DROP TABLE tributos_dia;
DROP TABLE cashea_dia;
DROP TABLE pos_dia;
DROP TABLE ventas_dia;
DROP TABLE departamentos;
DROP TABLE productos;
DROP TABLE cargas;
