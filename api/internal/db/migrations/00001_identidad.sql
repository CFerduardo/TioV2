-- +goose Up

-- Usuarios del sistema. La clave se guarda solo como hash argon2id (formato PHC).
CREATE TABLE usuarios (
    id                  BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    usuario             TEXT        NOT NULL,
    cedula              TEXT        NOT NULL,
    nombre              TEXT        NOT NULL,
    clave_hash          TEXT        NOT NULL,
    activo              BOOLEAN     NOT NULL DEFAULT TRUE,
    debe_cambiar_clave  BOOLEAN     NOT NULL DEFAULT TRUE,
    ultimo_acceso       TIMESTAMPTZ,
    creado_en           TIMESTAMPTZ NOT NULL DEFAULT now(),
    actualizado_en      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX usuarios_usuario_key ON usuarios (lower(usuario));
CREATE UNIQUE INDEX usuarios_cedula_key ON usuarios (cedula);

-- Catálogo de permisos: un código por capacidad (area.modulo).
CREATE TABLE permisos (
    codigo      TEXT PRIMARY KEY,
    area        TEXT NOT NULL,
    nombre      TEXT NOT NULL
);

CREATE TABLE roles (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    codigo      TEXT NOT NULL UNIQUE,
    nombre      TEXT NOT NULL,
    descripcion TEXT NOT NULL DEFAULT ''
);

CREATE TABLE rol_permisos (
    rol_id  BIGINT NOT NULL REFERENCES roles (id) ON DELETE CASCADE,
    permiso TEXT   NOT NULL REFERENCES permisos (codigo) ON DELETE CASCADE,
    PRIMARY KEY (rol_id, permiso)
);

CREATE TABLE usuario_roles (
    usuario_id BIGINT NOT NULL REFERENCES usuarios (id) ON DELETE CASCADE,
    rol_id     BIGINT NOT NULL REFERENCES roles (id) ON DELETE CASCADE,
    PRIMARY KEY (usuario_id, rol_id)
);

-- Sesiones de servidor. Solo se guarda el SHA-256 del token; el token viaja en una cookie httpOnly.
CREATE TABLE sesiones (
    token_hash  BYTEA       PRIMARY KEY,
    usuario_id  BIGINT      NOT NULL REFERENCES usuarios (id) ON DELETE CASCADE,
    creada_en   TIMESTAMPTZ NOT NULL DEFAULT now(),
    ultimo_uso  TIMESTAMPTZ NOT NULL DEFAULT now(),
    expira_en   TIMESTAMPTZ NOT NULL,
    ip          TEXT        NOT NULL DEFAULT '',
    user_agent  TEXT        NOT NULL DEFAULT ''
);
CREATE INDEX sesiones_usuario_idx ON sesiones (usuario_id);
CREATE INDEX sesiones_expira_idx ON sesiones (expira_en);

-- Registro de sedes (antes sedes.py). Las credenciales NO viven aquí: `credencial` nombra un perfil
-- definido en variables de entorno (TIO_MSSQL_<PERFIL>_USER / _PASS).
CREATE TABLE sedes (
    codigo          TEXT PRIMARY KEY,
    nombre          TEXT    NOT NULL,
    sucursal        TEXT,
    tipo            TEXT    NOT NULL CHECK (tipo IN ('tienda', 'importadora', 'central', 'ecommerce')),
    host            TEXT    NOT NULL,
    base_datos      TEXT    NOT NULL,
    credencial      TEXT    NOT NULL,
    activa          BOOLEAN NOT NULL DEFAULT TRUE,
    en_consolidados BOOLEAN NOT NULL DEFAULT TRUE,
    orden           INT     NOT NULL DEFAULT 100
);

-- Bitácora de auditoría. El usuario sale siempre de la sesión, nunca del cliente.
CREATE TABLE auditoria (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    usuario_id  BIGINT REFERENCES usuarios (id) ON DELETE SET NULL,
    usuario     TEXT        NOT NULL,
    modulo      TEXT        NOT NULL,
    accion      TEXT        NOT NULL,
    detalle     JSONB       NOT NULL DEFAULT '{}'::jsonb,
    ip          TEXT        NOT NULL DEFAULT '',
    creado_en   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX auditoria_creado_idx ON auditoria (creado_en DESC);
CREATE INDEX auditoria_usuario_idx ON auditoria (usuario_id, creado_en DESC);

-- +goose Down
DROP TABLE auditoria;
DROP TABLE sedes;
DROP TABLE sesiones;
DROP TABLE usuario_roles;
DROP TABLE rol_permisos;
DROP TABLE roles;
DROP TABLE permisos;
DROP TABLE usuarios;
