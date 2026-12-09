-- name: RegistrarAuditoria :exec
INSERT INTO auditoria (usuario_id, usuario, modulo, accion, detalle, ip)
VALUES (@usuario_id, @usuario, @modulo, @accion, @detalle, @ip);

-- name: ListarAuditoria :many
SELECT id, usuario, modulo, accion, detalle, ip, creado_en
FROM auditoria
WHERE (sqlc.narg(antes_de)::bigint IS NULL OR id < sqlc.narg(antes_de)::bigint)
  AND (sqlc.narg(modulo)::text IS NULL OR modulo = sqlc.narg(modulo)::text)
ORDER BY id DESC
LIMIT @limite;
