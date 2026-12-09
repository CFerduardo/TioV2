// Package costos reúne las tareas de Costos y precios que trabajan directo contra Stellar: la ficha de
// productos (lectura en Central) y la actualización de precios (escritura en Central e Importadora).
package costos

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
)

// Códigos de las sedes en la tabla sedes.
const (
	Central     = "CENTRAL"
	Importadora = "IMPORTADORA"
)

// SQL Server admite 2100 parámetros por consulta: los códigos se piden en bloques.
const bloqueCodigos = 500

// enBloques llama fn con los códigos partidos en bloques y sus marcadores (@p1, @p2...).
func enBloques(codigos []string, fn func(marcadores string, args []any) error) error {
	for i := 0; i < len(codigos); i += bloqueCodigos {
		parte := codigos[i:min(i+bloqueCodigos, len(codigos))]
		var b strings.Builder
		args := make([]any, len(parte))
		for j, c := range parte {
			if j > 0 {
				b.WriteByte(',')
			}
			b.WriteString("@p" + strconv.Itoa(j+1))
			args[j] = c
		}
		if err := fn(b.String(), args); err != nil {
			return err
		}
	}
	return nil
}

// productoStellar es una fila de MA_PRODUCTOS con lo que usan las dos tareas.
type productoStellar struct {
	Codigo, CodigoBase, Descripcion, Marca, Modelo string
	Costo, Precio, Impuesto                        float64
	ConImagen                                      bool
}

func leerProductos(ctx context.Context, db *sql.DB, codigos []string) (map[string]productoStellar, error) {
	out := make(map[string]productoStellar, len(codigos))
	err := enBloques(codigos, func(m string, args []any) error {
		rows, err := db.QueryContext(ctx, `
SELECT c_Codigo, ISNULL(c_Codigo_Base, ''), ISNULL(c_Descri, ''), ISNULL(c_Marca, ''), ISNULL(c_Modelo, ''),
       CAST(ISNULL(n_CostoAct, 0) AS float), CAST(ISNULL(n_Precio1, 0) AS float), CAST(ISNULL(n_Impuesto1, 0) AS float),
       CASE WHEN DATALENGTH(c_FileImagen) > 0 THEN 1 ELSE 0 END
FROM MA_PRODUCTOS
WHERE c_Codigo IN (`+m+`)`, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var p productoStellar
			var img int
			if err := rows.Scan(&p.Codigo, &p.CodigoBase, &p.Descripcion, &p.Marca, &p.Modelo, &p.Costo, &p.Precio, &p.Impuesto, &img); err != nil {
				return err
			}
			p.Codigo = strings.TrimSpace(p.Codigo)
			p.ConImagen = img == 1
			out[p.Codigo] = p
		}
		return rows.Err()
	})
	return out, err
}

// leerHijos devuelve, por código padre, los códigos que lo tienen como c_Codigo_Base.
func leerHijos(ctx context.Context, db *sql.DB, padres []string) (map[string][]string, error) {
	out := map[string][]string{}
	err := enBloques(padres, func(m string, args []any) error {
		rows, err := db.QueryContext(ctx, `SELECT c_Codigo, c_Codigo_Base FROM MA_PRODUCTOS WHERE c_Codigo_Base IN (`+m+`)`, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var hijo, padre string
			if err := rows.Scan(&hijo, &padre); err != nil {
				return err
			}
			padre = strings.TrimSpace(padre)
			out[padre] = append(out[padre], strings.TrimSpace(hijo))
		}
		return rows.Err()
	})
	return out, err
}

// leerPromociones devuelve las promociones vigentes (f_Final >= hoy) por código.
func leerPromociones(ctx context.Context, db *sql.DB, codigos []string) (map[string]string, error) {
	out := map[string]string{}
	err := enBloques(codigos, func(m string, args []any) error {
		rows, err := db.QueryContext(ctx, `SELECT c_Codigo, ISNULL(Descripcion, '') FROM MA_PROMOCION WHERE c_Codigo IN (`+m+`) AND f_Final >= GETDATE()`, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var c, d string
			if err := rows.Scan(&c, &d); err != nil {
				return err
			}
			out[strings.TrimSpace(c)] = strings.TrimSpace(d)
		}
		return rows.Err()
	})
	return out, err
}

// leerImagenes devuelve las imágenes reparadas por código; omite las vacías o de un formato desconocido.
func leerImagenes(ctx context.Context, db *sql.DB, codigos []string) (map[string][]byte, error) {
	out := map[string][]byte{}
	err := enBloques(codigos, func(m string, args []any) error {
		rows, err := db.QueryContext(ctx, `SELECT c_Codigo, c_FileImagen FROM MA_PRODUCTOS WHERE c_Codigo IN (`+m+`) AND DATALENGTH(c_FileImagen) > 0`, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var c string
			var b []byte
			if err := rows.Scan(&c, &b); err != nil {
				return err
			}
			out[strings.TrimSpace(c)] = repararImagen(b)
		}
		return rows.Err()
	})
	return out, err
}
