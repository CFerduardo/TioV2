-- +goose Up

-- Ver los registros de los reportes en pantalla (tablas y cifras). Sin este permiso el usuario
-- solo elige filtros y descarga el Excel. Solo Tecnología (administradores) lo tiene.
INSERT INTO permisos (codigo, area, nombre) VALUES
    ('reportes.registros', 'admin', 'Ver registros de los reportes en pantalla');

INSERT INTO rol_permisos (rol_id, permiso)
SELECT r.id, 'reportes.registros' FROM roles r WHERE r.codigo = 'tecnologia';

-- +goose Down
DELETE FROM permisos WHERE codigo = 'reportes.registros';
