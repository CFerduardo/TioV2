package reportes

import (
	"context"
	"sort"
	"strconv"

	"tio/internal/carga"
)

func monedaValida(m string) string {
	if m == "VES" {
		return "VES"
	}
	return "USD"
}

// VentasDetalladas: ventas netas (ventas − devoluciones) por producto en una sede o en todas.
func (s *Servicio) VentasDetalladas(ctx context.Context, sede, desdeS, hastaS, moneda string) (*Tabla, error) {
	desde, hasta, err := rango(desdeS, hastaS)
	if err != nil {
		return nil, err
	}
	ss, err := s.sedesPara(carga.Ventas, sede, true)
	if err != nil {
		return nil, err
	}
	moneda = monedaValida(moneda)
	sufijo := "usd"
	if moneda == "VES" {
		sufijo = "ves"
	}
	cols := []Columna{
		{"departamento", "Departamento", "texto"},
		{"codigo", "Código", "codigo"},
		{"descripcion", "Descripción", "texto"},
		{"cantidad", "Cantidad", "numero"},
		{"precio", "Precio", "moneda"},
		{"impuesto", "Impuesto", "moneda"},
		{"total", "Total", "moneda"},
	}
	// sufijo sale de una lista cerrada (usd/ves), no del cliente.
	fs, err := filas(ctx, s.pool, claves(cols), `
		SELECT max(departamento), codigo, max(descripcion), sum(cantidad)::float8,
		       max(precio_`+sufijo+`)::float8, sum(impuesto_`+sufijo+`)::float8, sum(total_`+sufijo+`)::float8
		FROM ventas_dia
		WHERE sede = ANY($1) AND fecha BETWEEN $2 AND $3
		GROUP BY codigo
		HAVING sum(cantidad) <> 0 OR sum(total_`+sufijo+`) <> 0
		ORDER BY 1, 2`, codigos(ss), desde, hasta)
	if err != nil {
		return nil, err
	}
	cob, err := s.cobertura(ctx, carga.Ventas, ss, desde, hasta)
	if err != nil {
		return nil, err
	}
	return &Tabla{Titulo: "Ventas detalladas", Moneda: moneda, Columnas: cols, Filas: fs,
		Totales: sumar(fs, "cantidad", "impuesto", "total"), Cobertura: cob, Avisos: []string{}}, nil
}

// porSede completa una fila por cada sede (aunque no tenga datos) y agrega el nombre.
func (s *Servicio) porSede(fs []map[string]any, cods []string, vacia func() map[string]any) []map[string]any {
	tiene := map[string]bool{}
	for _, f := range fs {
		c, _ := f["sede"].(string)
		tiene[c] = true
	}
	for _, c := range cods {
		if !tiene[c] {
			f := vacia()
			f["sede"] = c
			fs = append(fs, f)
		}
	}
	for _, f := range fs {
		c, _ := f["sede"].(string)
		f["tienda"] = s.nombre(c)
	}
	sort.SliceStable(fs, func(i, j int) bool { return fs[i]["tienda"].(string) < fs[j]["tienda"].(string) })
	return fs
}

// estadoSede marca cada fila según la cobertura de su sede.
func estadoSede(fs []map[string]any, c *Cobertura) {
	faltan := map[string]int{}
	for _, f := range c.Faltantes {
		faltan[f.Sede] = len(f.Fechas)
	}
	for _, f := range fs {
		sede, _ := f["sede"].(string)
		switch n := faltan[sede]; {
		case n == 0:
			f["estado"] = "Completo"
		case n == 1:
			f["estado"] = "Falta 1 día"
		default:
			f["estado"] = "Faltan " + strconv.Itoa(n) + " días"
		}
	}
}

// EfectividadPOS: facturas y montos por sede (y por grupo si el procedimiento lo devuelve).
func (s *Servicio) EfectividadPOS(ctx context.Context, desdeS, hastaS, moneda string) (*Tabla, error) {
	desde, hasta, err := rango(desdeS, hastaS)
	if err != nil {
		return nil, err
	}
	ss, err := s.sedesPara(carga.POS, "", false)
	if err != nil {
		return nil, err
	}
	moneda = monedaValida(moneda)
	fs, err := filas(ctx, s.pool, []string{"sede", "grupo", "facturas", "productos", "subtotal", "impuestos", "total"}, `
		SELECT sede, grupo, sum(facturas)::float8, sum(productos)::float8, sum(subtotal)::float8, sum(impuestos)::float8, sum(total)::float8
		FROM pos_dia WHERE sede = ANY($1) AND fecha BETWEEN $2 AND $3 AND moneda = $4
		GROUP BY sede, grupo`, codigos(ss), desde, hasta, moneda)
	if err != nil {
		return nil, err
	}
	fs = s.porSede(fs, codigos(ss), func() map[string]any {
		return map[string]any{"grupo": "", "facturas": 0.0, "productos": 0.0, "subtotal": 0.0, "impuestos": 0.0, "total": 0.0}
	})
	conGrupo := false
	for _, f := range fs {
		f["promedio"] = dividir(num(f, "total"), num(f, "facturas"))
		f["porFactura"] = dividir(num(f, "productos"), num(f, "facturas"))
		if g, _ := f["grupo"].(string); g != "" {
			conGrupo = true
		}
	}
	cob, err := s.cobertura(ctx, carga.POS, ss, desde, hasta)
	if err != nil {
		return nil, err
	}
	estadoSede(fs, cob)
	cols := []Columna{{"tienda", "Tienda", "texto"}}
	if conGrupo {
		cols = append(cols, Columna{"grupo", "Grupo", "texto"})
	}
	cols = append(cols,
		Columna{"facturas", "Facturas", "entero"},
		Columna{"productos", "Productos", "entero"},
		Columna{"porFactura", "Productos por factura", "numero"},
		Columna{"subtotal", "Subtotal", "moneda"},
		Columna{"impuestos", "Impuestos", "moneda"},
		Columna{"total", "Total", "moneda"},
		Columna{"promedio", "Promedio por factura", "moneda"},
		Columna{"estado", "Datos", "estado"},
	)
	tot := sumar(fs, "facturas", "productos", "subtotal", "impuestos", "total")
	tot["promedio"] = dividir(tot["total"], tot["facturas"])
	tot["porFactura"] = dividir(tot["productos"], tot["facturas"])
	return &Tabla{Titulo: "Efectividad POS", Moneda: moneda, Columnas: cols, Filas: fs, Totales: tot, Cobertura: cob, Avisos: []string{}}, nil
}

// Cashea: ventas pagadas con Cashea por sede.
func (s *Servicio) Cashea(ctx context.Context, sede, desdeS, hastaS string) (*Tabla, error) {
	desde, hasta, err := rango(desdeS, hastaS)
	if err != nil {
		return nil, err
	}
	ss, err := s.sedesPara(carga.Cashea, sede, false)
	if err != nil {
		return nil, err
	}
	fs, err := filas(ctx, s.pool, []string{"sede", "operaciones", "subtotal", "impuestos", "total", "cancelado", "vuelto"}, `
		SELECT sede, sum(operaciones)::float8, sum(subtotal)::float8, sum(impuestos)::float8, sum(total)::float8,
		       sum(cancelado)::float8, sum(vuelto)::float8
		FROM cashea_dia WHERE sede = ANY($1) AND fecha BETWEEN $2 AND $3
		GROUP BY sede`, codigos(ss), desde, hasta)
	if err != nil {
		return nil, err
	}
	fs = s.porSede(fs, codigos(ss), func() map[string]any {
		return map[string]any{"operaciones": 0.0, "subtotal": 0.0, "impuestos": 0.0, "total": 0.0, "cancelado": 0.0, "vuelto": 0.0}
	})
	cob, err := s.cobertura(ctx, carga.Cashea, ss, desde, hasta)
	if err != nil {
		return nil, err
	}
	estadoSede(fs, cob)
	cols := []Columna{
		{"tienda", "Tienda", "texto"},
		{"operaciones", "Operaciones", "entero"},
		{"subtotal", "Subtotal", "moneda"},
		{"impuestos", "Impuestos", "moneda"},
		{"total", "Total", "moneda"},
		{"cancelado", "Cancelado", "moneda"},
		{"vuelto", "Vuelto", "moneda"},
		{"estado", "Datos", "estado"},
	}
	return &Tabla{Titulo: "Pagos Cashea", Columnas: cols, Filas: fs,
		Totales: sumar(fs, "operaciones", "subtotal", "impuestos", "total", "cancelado", "vuelto"), Cobertura: cob, Avisos: []string{}}, nil
}

// CierresTributarios: facturas y montos (convertidos con la tasa VES de cada pago) por tienda y caja.
func (s *Servicio) CierresTributarios(ctx context.Context, desdeS, hastaS string) (*Tabla, error) {
	desde, hasta, err := rango(desdeS, hastaS)
	if err != nil {
		return nil, err
	}
	ss, err := s.sedesPara(carga.Tributos, "", false)
	if err != nil {
		return nil, err
	}
	fs, err := filas(ctx, s.pool, []string{"sede", "caja", "facturas", "subtotal", "impuesto", "total"}, `
		SELECT sede, caja, sum(facturas)::float8, sum(subtotal)::float8, sum(impuesto)::float8, sum(total)::float8
		FROM tributos_dia WHERE sede = ANY($1) AND fecha BETWEEN $2 AND $3
		GROUP BY sede, caja`, codigos(ss), desde, hasta)
	if err != nil {
		return nil, err
	}
	for _, f := range fs {
		f["tienda"] = s.nombre(f["sede"].(string))
		f["promedio"] = dividir(num(f, "subtotal"), num(f, "facturas"))
	}
	sort.SliceStable(fs, func(i, j int) bool {
		a, b := fs[i]["tienda"].(string), fs[j]["tienda"].(string)
		if a != b {
			return a < b
		}
		ca, _ := strconv.Atoi(fs[i]["caja"].(string))
		cb, _ := strconv.Atoi(fs[j]["caja"].(string))
		return ca < cb
	})
	cob, err := s.cobertura(ctx, carga.Tributos, ss, desde, hasta)
	if err != nil {
		return nil, err
	}
	cols := []Columna{
		{"tienda", "Tienda", "texto"},
		{"caja", "Caja", "codigo"},
		{"facturas", "Facturas", "entero"},
		{"subtotal", "Subtotal", "moneda"},
		{"impuesto", "Impuesto", "moneda"},
		{"total", "Total", "moneda"},
		{"promedio", "Promedio por factura", "moneda"},
	}
	tot := sumar(fs, "facturas", "subtotal", "impuesto", "total")
	tot["promedio"] = dividir(tot["subtotal"], tot["facturas"])
	return &Tabla{Titulo: "Cierres tributarios", Columnas: cols, Filas: fs, Totales: tot, Cobertura: cob, Avisos: []string{}}, nil
}
