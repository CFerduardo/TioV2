-- name: ListarSedes :many
SELECT codigo, nombre, sucursal, tipo, host, base_datos, credencial, activa, en_consolidados, orden
FROM sedes
ORDER BY orden, nombre;
