package reportes

import (
	"context"
	"math"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"tio/internal/carga"
	"tio/internal/sedes"
)

// Reglas del sugerido de reposición (las mismas del sistema anterior).
const (
	factorSugerido   = 1.2 // se repone lo que falta para cubrir las salidas, más 20 %
	factorPreventivo = 1.3 // aviso preventivo si el stock no cubre las salidas más 30 %
)

func (s *Servicio) sedeInventario(codigo string) (sedes.Sede, error) {
	if codigo == "" {
		return sedes.Sede{}, huma.Error400BadRequest("Elija una sede")
	}
	ss, err := s.sedesPara(carga.Stock, codigo, false)
	if err != nil {
		return sedes.Sede{}, err
	}
	return ss[0], nil
}

// coberturaInventario junta la cobertura de movimientos del rango y la foto de stock.
func (s *Servicio) coberturaInventario(ctx context.Context, ss []sedes.Sede, desde, hasta time.Time) (*Cobertura, error) {
	c, err := s.cobertura(ctx, carga.Movimientos, ss, desde, hasta)
	if err != nil {
		return nil, err
	}
	return c, s.foto(ctx, c, ss)
}

func dias(desde, hasta time.Time) float64 { return hasta.Sub(desde).Hours()/24 + 1 }

// Existencias: stock por depósito con entradas y salidas del rango, para una sede.
func (s *Servicio) Existencias(ctx context.Context, sede, desdeS, hastaS string) (*Tabla, error) {
	desde, hasta, err := rango(desdeS, hastaS)
	if err != nil {
		return nil, err
	}
	sd, err := s.sedeInventario(sede)
	if err != nil {
		return nil, err
	}
	cols := []Columna{
		{"deposito", "Depósito", "texto"},
		{"codigo", "Código", "codigo"},
		{"descripcion", "Descripción", "texto"},
		{"marca", "Marca", "texto"},
		{"modelo", "Modelo", "texto"},
		{"proveedor", "Proveedor", "texto"},
		{"costo", "Costo", "moneda"},
		{"precio", "Precio", "moneda"},
		{"impuesto", "Impuesto %", "porcentaje"},
		{"stock", "Stock", "numero"},
		{"entradas", "Entradas", "numero"},
		{"salidas", "Salidas", "numero"},
	}
	fs, err := filas(ctx, s.pool, claves(cols), `
		WITH mov AS (
			SELECT codigo, sum(entradas) AS e, sum(salidas) AS s FROM movimientos_dia
			WHERE sede = $1 AND fecha BETWEEN $2 AND $3 GROUP BY codigo
		), st AS (
			SELECT deposito, codigo, cantidad FROM stock_actual WHERE sede = $1
		), base AS (
			SELECT deposito, codigo, cantidad FROM st
			UNION ALL
			SELECT '', m.codigo, 0 FROM mov m WHERE NOT EXISTS (SELECT 1 FROM st WHERE st.codigo = m.codigo)
		)
		SELECT COALESCE(NULLIF(TRIM(REGEXP_REPLACE(d.descripcion, 'piso de venta', '', 'i')), ''), NULLIF(b.deposito, ''), 'Sin stock'),
		       b.codigo, COALESCE(p.descripcion, ''), COALESCE(p.marca, ''), COALESCE(p.modelo, ''),
		       COALESCE(NULLIF(p.proveedor, ''), 'Sin proveedor'),
		       COALESCE(p.costo, 0)::float8, COALESCE(p.precio, 0)::float8, COALESCE(p.impuesto, 0)::float8,
		       b.cantidad::float8, COALESCE(m.e, 0)::float8, COALESCE(m.s, 0)::float8
		FROM base b
		LEFT JOIN mov m ON m.codigo = b.codigo
		LEFT JOIN productos p ON p.codigo = b.codigo
		LEFT JOIN depositos d ON d.sede = $1 AND d.codigo = b.deposito
		ORDER BY 1, 2
		LIMIT 200000`, sd.Codigo, desde, hasta)
	if err != nil {
		return nil, err
	}
	cob, err := s.coberturaInventario(ctx, []sedes.Sede{sd}, desde, hasta)
	if err != nil {
		return nil, err
	}
	return &Tabla{Titulo: "Inventario de " + sd.Nombre, Columnas: cols, Filas: fs,
		Totales: sumar(fs, "stock", "entradas", "salidas"), Cobertura: cob,
		Avisos: []string{"Entradas y salidas son del producto en toda la sede; el stock es por depósito."}}, nil
}

// Reposicion: productos cuyo stock (sumado en la sede) no cubre las salidas del rango.
func (s *Servicio) Reposicion(ctx context.Context, sede, desdeS, hastaS string) (*Tabla, error) {
	desde, hasta, err := rango(desdeS, hastaS)
	if err != nil {
		return nil, err
	}
	sd, err := s.sedeInventario(sede)
	if err != nil {
		return nil, err
	}
	fs, err := s.sugerido(ctx, sd.Codigo, desde, hasta, false)
	if err != nil {
		return nil, err
	}
	cob, err := s.coberturaInventario(ctx, []sedes.Sede{sd}, desde, hasta)
	if err != nil {
		return nil, err
	}
	tot := sumar(fs, "stock", "entradas", "salidas", "sugerido")
	return &Tabla{Titulo: "Sugerido de reposición de " + sd.Nombre, Columnas: columnasSugerido, Filas: fs, Totales: tot, Cobertura: cob,
		Avisos: []string{"Sugerido = (salidas − stock) × 1,2 cuando el stock no cubre las salidas del período. Preventiva: el stock cubre las salidas pero no un 30 % más."}}, nil
}

var columnasSugerido = []Columna{
	{"codigo", "Código", "codigo"},
	{"descripcion", "Descripción", "texto"},
	{"departamento", "Departamento", "texto"},
	{"stock", "Stock", "numero"},
	{"entradas", "Entradas", "numero"},
	{"salidas", "Salidas", "numero"},
	{"cobertura", "Días de cobertura", "numero"},
	{"estado", "Estado", "estado"},
	{"sugerido", "Sugerido", "entero"},
}

// sugerido calcula estado y sugerido por producto. Con `compras`, se limita a la lista de compras y
// muestra todos sus productos aunque no necesiten reposición.
func (s *Servicio) sugerido(ctx context.Context, sede string, desde, hasta time.Time, compras bool) ([]map[string]any, error) {
	filtro, todos := "", ""
	if compras {
		filtro = " AND codigo IN (SELECT codigo FROM compras_codigos)"
		todos = " UNION SELECT codigo FROM compras_codigos"
	}
	fs, err := filas(ctx, s.pool, []string{"codigo", "descripcion", "departamento", "stock", "entradas", "salidas"}, `
		WITH mov AS (
			SELECT codigo, sum(entradas) AS e, sum(salidas) AS s FROM movimientos_dia
			WHERE sede = $1 AND fecha BETWEEN $2 AND $3`+filtro+` GROUP BY codigo
		), st AS (
			SELECT codigo, sum(cantidad) AS q FROM stock_actual WHERE sede = $1`+filtro+` GROUP BY codigo
		), cods AS (
			SELECT codigo FROM mov UNION SELECT codigo FROM st`+todos+`
		)
		SELECT c.codigo, COALESCE(p.descripcion, ''), COALESCE(NULLIF(p.departamento, ''), 'Sin departamento'),
		       COALESCE(st.q, 0)::float8, COALESCE(mov.e, 0)::float8, COALESCE(mov.s, 0)::float8
		FROM cods c
		LEFT JOIN st ON st.codigo = c.codigo
		LEFT JOIN mov ON mov.codigo = c.codigo
		LEFT JOIN productos p ON p.codigo = c.codigo`, sede, desde, hasta)
	if err != nil {
		return nil, err
	}
	n := dias(desde, hasta)
	out := fs[:0]
	for _, f := range fs {
		q, sal := num(f, "stock"), num(f, "salidas")
		estado, sug := "No necesita", 0.0
		switch {
		case q <= 0 && sal > 0:
			estado, sug = "Agotado", sal*factorSugerido
		case q < sal:
			estado, sug = "Stock bajo", (sal-math.Max(q, 0))*factorSugerido
		case q < sal*factorPreventivo:
			estado = "Preventiva"
		}
		if estado == "No necesita" && !compras {
			continue
		}
		f["estado"] = estado
		f["sugerido"] = math.Round(sug)
		if sal > 0 {
			f["cobertura"] = math.Round(math.Max(q, 0)/(sal/n)*10) / 10
		} else {
			f["cobertura"] = nil
		}
		out = append(out, f)
	}
	ordenarPor(out, "salidas")
	return out, nil
}

// StockDepartamento: stock en el piso de venta de una sede, opcionalmente de un departamento.
// Incluye en cero los productos que se movieron en los últimos 90 días.
func (s *Servicio) StockDepartamento(ctx context.Context, sede, departamento string) (*Tabla, error) {
	sd, err := s.sedeInventario(sede)
	if err != nil {
		return nil, err
	}
	deposito := "0118"
	if sd.Tipo != "importadora" {
		if sd.Sucursal == nil {
			return nil, huma.Error400BadRequest("La sede no tiene código de sucursal: no se sabe cuál es su piso de venta")
		}
		deposito = *sd.Sucursal + "03"
	}
	cols := []Columna{
		{"codigo", "Código", "codigo"},
		{"descripcion", "Descripción", "texto"},
		{"departamento", "Departamento", "texto"},
		{"stock", "Stock", "numero"},
	}
	fs, err := filas(ctx, s.pool, claves(cols), `
		WITH st AS (
			SELECT codigo, cantidad FROM stock_actual WHERE sede = $1 AND deposito = $2
		), rec AS (
			SELECT DISTINCT codigo FROM movimientos_dia WHERE sede = $1 AND fecha >= $4
		)
		SELECT c.codigo, COALESCE(p.descripcion, ''), COALESCE(NULLIF(p.departamento, ''), 'Sin departamento'),
		       COALESCE(st.cantidad, 0)::float8
		FROM (SELECT codigo FROM st UNION SELECT codigo FROM rec) c
		LEFT JOIN st ON st.codigo = c.codigo
		LEFT JOIN productos p ON p.codigo = c.codigo
		WHERE $3 = '' OR p.departamento = $3
		ORDER BY 4, 1`, sd.Codigo, deposito, departamento, s.hoy().AddDate(0, 0, -90))
	if err != nil {
		return nil, err
	}
	c := &Cobertura{Faltantes: []Faltante{}}
	if err := s.foto(ctx, c, []sedes.Sede{sd}); err != nil {
		return nil, err
	}
	titulo := "Stock de " + sd.Nombre
	if departamento != "" {
		titulo += " · " + departamento
	}
	return &Tabla{Titulo: titulo, Columnas: cols, Filas: fs, Totales: sumar(fs, "stock"), Cobertura: c,
		Avisos: []string{"Depósito " + deposito + " (piso de venta). Los productos sin stock aparecen si se movieron en los últimos 90 días."}}, nil
}

// Departamentos para el filtro de stock.
func (s *Servicio) Departamentos(ctx context.Context) ([]string, error) {
	rows, err := s.pool.Query(ctx, `SELECT DISTINCT descripcion FROM departamentos WHERE descripcion <> '' ORDER BY 1`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// Compras: con sede, el detalle por producto de la lista de compras; sin sede, el consolidado por tienda.
func (s *Servicio) Compras(ctx context.Context, sede, desdeS, hastaS string) (*Tabla, error) {
	desde, hasta, err := rango(desdeS, hastaS)
	if err != nil {
		return nil, err
	}
	var lista int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM compras_codigos`).Scan(&lista); err != nil {
		return nil, err
	}
	importadora, err := s.stockImportadora(ctx)
	if err != nil {
		return nil, err
	}
	if sede != "" {
		sd, err := s.sedeInventario(sede)
		if err != nil {
			return nil, err
		}
		fs, err := s.sugerido(ctx, sd.Codigo, desde, hasta, true)
		if err != nil {
			return nil, err
		}
		cob, err := s.coberturaInventario(ctx, []sedes.Sede{sd}, desde, hasta)
		if err != nil {
			return nil, err
		}
		tot := sumar(fs, "stock", "entradas", "salidas", "sugerido")
		tot["lista"] = float64(lista)
		tot["importadora"] = importadora
		return &Tabla{Titulo: "Reposición de compras · " + sd.Nombre, Columnas: columnasSugerido, Filas: fs, Totales: tot, Cobertura: cob, Avisos: []string{}}, nil
	}

	ss, err := s.sedesPara(carga.Stock, "", true)
	if err != nil {
		return nil, err
	}
	var tiendas []sedes.Sede
	for _, x := range ss {
		if x.Tipo == "tienda" {
			tiendas = append(tiendas, x)
		}
	}
	fs, err := filas(ctx, s.pool, []string{"sede", "stock", "entradas", "salidas", "sugerido"}, `
		WITH st AS (
			SELECT sede, codigo, sum(cantidad) AS q FROM stock_actual
			WHERE sede = ANY($1) AND codigo IN (SELECT codigo FROM compras_codigos) GROUP BY 1, 2
		), mv AS (
			SELECT sede, codigo, sum(entradas) AS e, sum(salidas) AS s FROM movimientos_dia
			WHERE sede = ANY($1) AND fecha BETWEEN $2 AND $3 AND codigo IN (SELECT codigo FROM compras_codigos) GROUP BY 1, 2
		), x AS (
			SELECT COALESCE(st.sede, mv.sede) AS sede, COALESCE(st.q, 0) AS q, COALESCE(mv.e, 0) AS e, COALESCE(mv.s, 0) AS s
			FROM st FULL JOIN mv ON mv.sede = st.sede AND mv.codigo = st.codigo
		)
		SELECT sede, sum(q)::float8, sum(e)::float8, sum(s)::float8,
		       round(sum(CASE WHEN q < s THEN (s - GREATEST(q, 0)) * $4 ELSE 0 END))::float8
		FROM x GROUP BY sede`, codigos(tiendas), desde, hasta, factorSugerido)
	if err != nil {
		return nil, err
	}
	fs = s.porSede(fs, codigos(tiendas), func() map[string]any {
		return map[string]any{"stock": 0.0, "entradas": 0.0, "salidas": 0.0, "sugerido": 0.0}
	})
	cob, err := s.coberturaInventario(ctx, tiendas, desde, hasta)
	if err != nil {
		return nil, err
	}
	estadoSede(fs, cob)
	cols := []Columna{
		{"tienda", "Tienda", "texto"},
		{"stock", "Stock actual", "entero"},
		{"entradas", "Recepciones", "entero"},
		{"salidas", "Salidas (ventas)", "entero"},
		{"sugerido", "Sugerido a reponer", "entero"},
		{"estado", "Datos", "estado"},
	}
	tot := sumar(fs, "stock", "entradas", "salidas", "sugerido")
	tot["lista"] = float64(lista)
	tot["importadora"] = importadora
	return &Tabla{Titulo: "Reposición de compras · todas las tiendas", Columnas: cols, Filas: fs, Totales: tot, Cobertura: cob, Avisos: []string{}}, nil
}

func (s *Servicio) stockImportadora(ctx context.Context) (float64, error) {
	var q float64
	err := s.pool.QueryRow(ctx, `
		SELECT COALESCE(sum(st.cantidad), 0)::float8 FROM stock_actual st
		JOIN sedes sd ON sd.codigo = st.sede AND sd.tipo = 'importadora'
		WHERE st.deposito = '0118' AND st.codigo IN (SELECT codigo FROM compras_codigos)`).Scan(&q)
	return q, err
}

func ordenarPor(fs []map[string]any, k string) {
	sortStable(fs, func(a, b map[string]any) bool { return num(a, k) > num(b, k) })
}
