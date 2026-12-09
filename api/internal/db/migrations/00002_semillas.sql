-- +goose Up

-- Permisos: uno por módulo del sistema anterior, agrupados por área.
INSERT INTO permisos (codigo, area, nombre) VALUES
    ('inventario.yaguara',     'inventario', 'Recepciones Yaguara'),
    ('inventario.tiendas',     'inventario', 'Recepciones de tiendas'),
    ('inventario.existencias', 'inventario', 'Inventario por tienda'),
    ('inventario.stock',       'inventario', 'Stock por departamento'),
    ('inventario.reposicion',  'inventario', 'Sugerido de reposición'),
    ('ventas.pos',             'ventas',     'Efectividad POS'),
    ('ventas.detalladas',      'ventas',     'Ventas detalladas'),
    ('ventas.cashea',          'ventas',     'Pagos Cashea'),
    ('compras.reposicion',     'compras',    'Reposición de compras'),
    ('costos.precios',         'costos',     'Actualización de precios'),
    ('costos.catalogo',        'costos',     'Ficha de productos'),
    ('tributos.cierres',       'tributos',   'Cierres tributarios'),
    ('sedes.ver',              'sedes',      'Estado de sedes'),
    ('admin.usuarios',         'admin',      'Usuarios y roles'),
    ('admin.auditoria',        'admin',      'Auditoría');

-- Roles: los departamentos del sistema anterior, con los mismos accesos que tenía cada uno.
INSERT INTO roles (codigo, nombre, descripcion) VALUES
    ('tecnologia', 'Tecnología', 'Acceso total y administración'),
    ('inventario', 'Inventario', 'Recepciones, inventario y reposición'),
    ('costo',      'Costos',     'Recepciones, inventario, ventas detalladas y precios'),
    ('reposicion', 'Reposición', 'Recepciones, inventario y reposición'),
    ('ventas',     'Ventas',     'POS, ventas detalladas, Cashea y ficha de productos'),
    ('gerencia',   'Gerencia',   'POS, ventas detalladas y estado de sedes'),
    ('tributos',   'Tributos',   'Cierres tributarios');

INSERT INTO rol_permisos (rol_id, permiso)
SELECT r.id, p.codigo FROM roles r CROSS JOIN permisos p WHERE r.codigo = 'tecnologia';

INSERT INTO rol_permisos (rol_id, permiso)
SELECT r.id, x.permiso
FROM (VALUES
    ('inventario', 'inventario.yaguara'), ('inventario', 'inventario.tiendas'),
    ('inventario', 'inventario.existencias'), ('inventario', 'inventario.stock'),
    ('inventario', 'inventario.reposicion'),
    ('costo', 'inventario.yaguara'), ('costo', 'inventario.tiendas'),
    ('costo', 'inventario.existencias'), ('costo', 'inventario.stock'),
    ('costo', 'ventas.detalladas'), ('costo', 'costos.precios'), ('costo', 'costos.catalogo'),
    ('reposicion', 'inventario.yaguara'), ('reposicion', 'inventario.tiendas'),
    ('reposicion', 'inventario.existencias'), ('reposicion', 'inventario.stock'),
    ('reposicion', 'inventario.reposicion'),
    ('ventas', 'ventas.pos'), ('ventas', 'ventas.detalladas'), ('ventas', 'ventas.cashea'),
    ('ventas', 'costos.catalogo'),
    ('gerencia', 'ventas.pos'), ('gerencia', 'ventas.detalladas'), ('gerencia', 'sedes.ver'),
    ('tributos', 'tributos.cierres')
) AS x (rol, permiso)
JOIN roles r ON r.codigo = x.rol;

-- Sedes tomadas de sedes.py. `credencial`: legacy = user_old/psw_old, nuevo = user_new/psw_new.
-- Verificar `base_datos` contra el .env viejo (bd20 / bdimp / DB_CENTRAL_NAME).
INSERT INTO sedes (codigo, nombre, sucursal, tipo, host, base_datos, credencial, en_consolidados, orden) VALUES
    ('CENTRAL',     'Central',     NULL,   'central',     '10.21.5.151',   'VAD10',     'central', FALSE, 1),
    ('IMPORTADORA', 'Importadora', NULL,   'importadora', '10.100.115.2',  'VAD10_IMP', 'legacy',  FALSE, 2),
    ('ANACO',       'Anaco',       '0212', 'tienda', '10.221.101.10', 'VAD20', 'nuevo',  TRUE, 100),
    ('APURE',       'Apure',       '0215', 'tienda', '10.24.0.10',    'VAD20', 'nuevo',  TRUE, 100),
    ('BABILON',     'Babilón',     '0203', 'tienda', '10.2.9.10',     'VAD20', 'legacy', TRUE, 100),
    ('BARALT',      'Baralt',      '0301', 'tienda', '10.201.101.10', 'VAD20', 'legacy', TRUE, 100),
    ('BOLIVAR',     'Bolívar',     '0210', 'tienda', '10.218.101.10', 'VAD20', 'nuevo',  TRUE, 100),
    ('CABIMAS',     'Cabimas',     '0202', 'tienda', '10.4.7.10',     'VAD20', 'legacy', TRUE, 100),
    ('CABUDARE',    'Cabudare',    '0205', 'tienda', '10.2.13.10',    'VAD20', 'legacy', TRUE, 100),
    ('CAGUA',       'Cagua',       '0501', 'tienda', '10.2.5.10',     'VAD20', 'legacy', TRUE, 100),
    ('CARORA',      'Carora',      '0211', 'tienda', '10.42.2.10',    'VAD20', 'nuevo',  TRUE, 100),
    ('CATIA',       'Catia',       '0207', 'tienda', '10.2.15.10',    'VAD20', 'legacy', TRUE, 100),
    ('CRUZ VERDE',  'Cruz Verde',  '0201', 'tienda', '10.1.2.10',     'VAD20', 'legacy', TRUE, 100),
    ('CUMANA',      'Cumaná',      '0214', 'tienda', '10.23.101.10',  'VAD20', 'nuevo',  TRUE, 100),
    ('GUACARA',     'Guacara',     '0103', 'tienda', '10.2.8.10',     'VAD20', 'legacy', TRUE, 100),
    ('GUANARE',     'Guanare',     '0204', 'tienda', '10.212.101.10', 'VAD20', 'legacy', TRUE, 100),
    ('KAPITANA',    'Kapitana',    '0101', 'tienda', '10.1.3.10',     'VAD20', 'legacy', TRUE, 100),
    ('MARACAIBO',   'Maracaibo',   '0209', 'tienda', '10.46.1.10',    'VAD20', 'nuevo',  TRUE, 100),
    ('MARACAY',     'Maracay',     '0104', 'tienda', '10.15.1.10',    'VAD20', 'nuevo',  TRUE, 100),
    ('MATURIN',     'Maturín',     '0302', 'tienda', '10.3.11.10',    'VAD20', 'legacy', TRUE, 100),
    ('PROPATRIA',   'Propatria',   '0401', 'tienda', '10.1.4.10',     'VAD20', 'legacy', TRUE, 100),
    ('TIGRE',       'El Tigre',    '0208', 'tienda', '10.10.1.10',    'VAD20', 'nuevo',  TRUE, 100),
    ('UPATA',       'Upata',       '0402', 'tienda', '10.3.10.10',    'VAD20', 'legacy', TRUE, 100),
    ('VALENCIA',    'Valencia',    '0102', 'tienda', '10.2.6.10',     'VAD20', 'legacy', TRUE, 100),
    ('VALERA',      'Valera',      '0206', 'tienda', '10.2.14.10',    'VAD20', 'legacy', TRUE, 100),
    ('VIGIA',       'El Vigía',    '0213', 'tienda', '10.222.101.10', 'VAD20', 'nuevo',  TRUE, 100),
    ('VALLES',      'Valles del Tuy', '0216', 'tienda', '10.26.1.10', 'VAD20', 'nuevo',  TRUE, 100),
    ('CASCADA',     'Cascada',     NULL,   'tienda', '10.33.101.10',  'VAD20', 'legacy', FALSE, 100),
    ('CEMENTERIO',  'Cementerio',  NULL,   'tienda', '10.32.101.10',  'VAD20', 'legacy', FALSE, 100),
    ('CANDELARIA',  'Candelaria',  NULL,   'tienda', '10.34.101.10',  'VAD20', 'legacy', FALSE, 100),
    ('E-COMERCE',   'E-commerce',  NULL,   'ecommerce', '10.100.40.37', 'VAD20', 'legacy', FALSE, 200);

-- +goose Down
DELETE FROM sedes;
DELETE FROM rol_permisos;
DELETE FROM roles;
DELETE FROM permisos;
