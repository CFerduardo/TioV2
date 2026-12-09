package reportes

import (
	"context"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
)

// Tablas de recepciones en el PostgreSQL del sistema anterior (TIO2). Las llena otro proceso; aquí solo
// se leen. El nombre de tabla sale de esta lista cerrada, nunca del cliente.
var tablasRecepcion = map[string]struct{ tabla, titulo string }{
	"yaguara": {"recepciones_yaguara", "Recepciones Yaguara"},
	"tiendas": {"recepcion_tienda", "Recepciones de tiendas"},
}

// Recepciones devuelve las filas del rango tal como están en la tabla de origen.
func (s *Servicio) Recepciones(ctx context.Context, origen, desdeS, hastaS string) (*Tabla, error) {
	desde, hasta, err := rango(desdeS, hastaS)
	if err != nil {
		return nil, err
	}
	t, ok := tablasRecepcion[origen]
	if !ok {
		return nil, huma.Error400BadRequest("Origen desconocido")
	}
	if s.legacy == nil {
		return nil, huma.Error503ServiceUnavailable("Falta configurar TIO_LEGACY_DATABASE_URL (base TIO2 del sistema anterior)")
	}
	rows, err := s.legacy.Query(ctx, `SELECT * FROM `+pgx.Identifier{t.tabla}.Sanitize()+`
		WHERE fecha >= $1 AND fecha < $2::date + 1 ORDER BY fecha LIMIT 100000`, desde, hasta)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var cols []Columna
	for _, f := range rows.FieldDescriptions() {
		cols = append(cols, Columna{Clave: f.Name, Titulo: tituloColumna(f.Name), Tipo: tipoColumna(f.DataTypeOID)})
	}
	fs := []map[string]any{}
	for rows.Next() {
		vals, err := rows.Values()
		if err != nil {
			return nil, err
		}
		m := make(map[string]any, len(cols))
		for i, c := range cols {
			m[c.Clave] = valor(vals[i])
		}
		fs = append(fs, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var numericas []string
	for _, c := range cols {
		if c.Tipo == "numero" || c.Tipo == "moneda" {
			numericas = append(numericas, c.Clave)
		}
	}
	return &Tabla{Titulo: t.titulo, Columnas: cols, Filas: fs, Totales: sumar(fs, numericas...), Avisos: []string{}}, nil
}

func tituloColumna(n string) string {
	n = strings.ReplaceAll(n, "_", " ")
	if n == "" {
		return n
	}
	return strings.ToUpper(n[:1]) + n[1:]
}

// tipoColumna por OID de PostgreSQL: numéricos, fechas o texto.
func tipoColumna(oid uint32) string {
	switch oid {
	case 20, 21, 23, 700, 701, 1700:
		return "numero"
	case 1082, 1114, 1184:
		return "fecha"
	}
	return "texto"
}
