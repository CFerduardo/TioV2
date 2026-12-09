-- name: CrearSesion :exec
INSERT INTO sesiones (token_hash, usuario_id, expira_en, ip, user_agent)
VALUES (@token_hash, @usuario_id, @expira_en, @ip, @user_agent);

-- name: SesionVigente :one
SELECT s.usuario_id, s.ultimo_uso, s.expira_en
FROM sesiones s
JOIN usuarios u ON u.id = s.usuario_id
WHERE s.token_hash = @token_hash AND s.expira_en > now() AND u.activo;

-- name: ExtenderSesion :exec
UPDATE sesiones SET ultimo_uso = now(), expira_en = @expira_en WHERE token_hash = @token_hash;

-- name: EliminarSesion :exec
DELETE FROM sesiones WHERE token_hash = @token_hash;

-- name: EliminarOtrasSesiones :exec
DELETE FROM sesiones WHERE usuario_id = @usuario_id AND token_hash <> @token_hash;

-- name: PurgarSesionesVencidas :execrows
DELETE FROM sesiones WHERE expira_en <= now();
