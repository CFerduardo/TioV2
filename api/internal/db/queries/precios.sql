-- name: CrearLotePrecios :one
INSERT INTO precios_lotes (usuario_id, usuario, archivo, items)
VALUES (@usuario_id, @usuario, @archivo, @items)
RETURNING id;

-- name: CrearServidorLote :exec
INSERT INTO precios_lote_servidores (lote_id, servidor) VALUES (@lote_id, @servidor);

-- name: ResultadoServidorLote :exec
UPDATE precios_lote_servidores
SET estado = @estado, productos = @productos, filas = @filas, error = @error, actualizado_en = now()
WHERE lote_id = @lote_id AND servidor = @servidor;

-- name: ServidoresPendientesLote :many
SELECT servidor FROM precios_lote_servidores
WHERE lote_id = @lote_id AND estado <> 'aplicado'
ORDER BY servidor;

-- name: ItemsLotePrecios :one
SELECT items FROM precios_lotes WHERE id = @id;

-- name: ListarLotesPrecios :many
SELECT l.id, l.usuario, l.archivo, jsonb_array_length(l.items)::int AS productos, l.creado_en,
       COALESCE((
           SELECT jsonb_agg(jsonb_build_object(
                      'servidor', s.servidor, 'estado', s.estado, 'productos', s.productos,
                      'filas', s.filas, 'error', s.error, 'actualizadoEn', s.actualizado_en)
                  ORDER BY s.servidor)
           FROM precios_lote_servidores s WHERE s.lote_id = l.id
       ), '[]'::jsonb)::jsonb AS servidores
FROM precios_lotes l
WHERE (sqlc.narg(id)::bigint IS NULL OR l.id = sqlc.narg(id)::bigint)
ORDER BY l.id DESC
LIMIT @limite;
