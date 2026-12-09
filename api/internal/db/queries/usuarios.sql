-- name: UsuarioPorLogin :one
SELECT id, usuario, cedula, nombre, clave_hash, activo, debe_cambiar_clave
FROM usuarios
WHERE lower(usuario) = lower(@usuario);

-- name: UsuarioPorID :one
SELECT id, usuario, cedula, nombre, clave_hash, activo, debe_cambiar_clave
FROM usuarios
WHERE id = @id;

-- name: PermisosDeUsuario :many
SELECT DISTINCT rp.permiso
FROM usuario_roles ur
JOIN rol_permisos rp ON rp.rol_id = ur.rol_id
WHERE ur.usuario_id = @usuario_id
ORDER BY rp.permiso;

-- name: RolesDeUsuario :many
SELECT r.codigo, r.nombre
FROM usuario_roles ur
JOIN roles r ON r.id = ur.rol_id
WHERE ur.usuario_id = @usuario_id
ORDER BY r.nombre;

-- name: ActualizarClave :exec
UPDATE usuarios
SET clave_hash = @clave_hash, debe_cambiar_clave = @debe_cambiar_clave, actualizado_en = now()
WHERE id = @id;

-- name: MarcarAcceso :exec
UPDATE usuarios SET ultimo_acceso = now() WHERE id = @id;

-- name: GuardarUsuario :one
INSERT INTO usuarios (usuario, cedula, nombre, clave_hash, debe_cambiar_clave)
VALUES (@usuario, @cedula, @nombre, @clave_hash, @debe_cambiar_clave)
ON CONFLICT (cedula) DO UPDATE
SET usuario = EXCLUDED.usuario,
    nombre = EXCLUDED.nombre,
    clave_hash = EXCLUDED.clave_hash,
    debe_cambiar_clave = EXCLUDED.debe_cambiar_clave,
    actualizado_en = now()
RETURNING id;

-- name: AsignarRol :execrows
INSERT INTO usuario_roles (usuario_id, rol_id)
SELECT @usuario_id, r.id FROM roles r WHERE r.codigo = @rol
ON CONFLICT DO NOTHING;

-- name: ExisteCedula :one
SELECT EXISTS (SELECT 1 FROM usuarios WHERE cedula = @cedula);
