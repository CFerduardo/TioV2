package carga

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"tio/internal/sedes"
)

// Tipo identifica un conjunto de datos que se carga desde las sedes.
type Tipo string

const (
	Productos   Tipo = "productos"
	Ventas      Tipo = "ventas"
	POS         Tipo = "pos"
	Cashea      Tipo = "cashea"
	Tributos    Tipo = "tributos"
	Movimientos Tipo = "movimientos"
	Stock       Tipo = "stock"
)

// bloque es el contenido de una tabla de PostgreSQL que reemplaza una carga. `borrar` recibe
// $1 = sede y $2 = fecha (puede ignorar alguno) y deja la tabla lista para copiar las filas.
type bloque struct {
	tabla    string
	borrar   string
	columnas []string
	filas    [][]any
}

type extractor struct {
	tipo Tipo
	// diario: los datos pertenecen a un día ya cerrado y se piden por fecha. Si es false, la carga es
	// una foto del momento (stock, maestro de productos) y su fecha es el día en que se tomó.
	diario bool
	aplica func(s sedes.Sede) bool
	run    func(ctx context.Context, db *sql.DB, s sedes.Sede, fecha time.Time) ([]bloque, error)
}

var extractores = []extractor{
	{tipo: Productos, aplica: esTipo("central"), run: extraerProductos},
	{tipo: Ventas, diario: true, aplica: esTipo("tienda", "ecommerce"), run: extraerVentas},
	{tipo: POS, diario: true, aplica: esTipo("tienda", "ecommerce"), run: extraerPOS},
	{tipo: Cashea, diario: true, aplica: esTipo("tienda", "ecommerce"), run: extraerCashea},
	{tipo: Tributos, diario: true, aplica: func(s sedes.Sede) bool { return s.Tipo == "tienda" && s.Sucursal != nil && *s.Sucursal != "" }, run: extraerTributos},
	{tipo: Movimientos, diario: true, aplica: esTipo("tienda", "importadora"), run: extraerMovimientos},
	{tipo: Stock, aplica: esTipo("tienda", "importadora"), run: extraerStock},
}

// Tipos devuelve los tipos de carga conocidos, en orden.
func Tipos() []Tipo {
	out := make([]Tipo, len(extractores))
	for i, e := range extractores {
		out[i] = e.tipo
	}
	return out
}

func buscar(t Tipo) (extractor, bool) {
	for _, e := range extractores {
		if e.tipo == t {
			return e, true
		}
	}
	return extractor{}, false
}

func esTipo(tipos ...string) func(sedes.Sede) bool {
	return func(s sedes.Sede) bool {
		for _, t := range tipos {
			if s.Tipo == t {
				return true
			}
		}
		return false
	}
}

var identificador = regexp.MustCompile(`^[A-Za-z0-9_]+$`)

// baseInventario es la base de Stellar con productos e inventario: VAD10 en las tiendas, la propia
// en Central e Importadora. Se valida porque va dentro del texto SQL (nombre de base, no un valor).
func baseInventario(s sedes.Sede) (string, error) {
	db := "VAD10"
	if s.Tipo == "importadora" || s.Tipo == "central" {
		db = s.BaseDatos
	}
	if !identificador.MatchString(db) {
		return "", fmt.Errorf("nombre de base inválido: %q", db)
	}
	return db, nil
}

const fechaSQL = "20060102" // formato ISO básico; en SQL Server se convierte con el estilo 112

// --- Maestro de productos (Central) -------------------------------------------------------------

func extraerProductos(ctx context.Context, db *sql.DB, s sedes.Sede, _ time.Time) ([]bloque, error) {
	base, err := baseInventario(s)
	if err != nil {
		return nil, err
	}
	q := strings.ReplaceAll(`
SET NOCOUNT ON;
SELECT P.c_Codigo, ISNULL(P.c_Codigo_Base, ''), ISNULL(P.c_Descri, ''), ISNULL(P.c_Marca, ''), ISNULL(P.c_Modelo, ''),
       ISNULL(D.C_DESCRIPCIO, ''), ISNULL(PR.c_CodProveed, ''), ISNULL(PR.c_Descripcio, ''),
       ISNULL(P.n_CostoAct, 0), ISNULL(P.n_Precio1, 0), ISNULL(P.n_Impuesto1, 0)
FROM {db}.dbo.MA_PRODUCTOS P
LEFT JOIN {db}.dbo.MA_DEPARTAMENTOS D ON D.C_CODIGO = P.c_Departamento
OUTER APPLY (
    SELECT TOP 1 V.c_CodProveed, V.c_Descripcio
    FROM {db}.dbo.MA_PRODXPROV X
    JOIN {db}.dbo.MA_PROVEEDORES V ON V.c_CodProveed = X.c_codprovee
    WHERE X.c_codigo = P.c_Codigo
    ORDER BY V.c_CodProveed
) PR;`, "{db}", base)
	prods, err := leer(ctx, db, q, "ttttttttnnn")
	if err != nil {
		return nil, fmt.Errorf("productos: %w", err)
	}
	deps, err := leer(ctx, db, strings.ReplaceAll(`SELECT C_CODIGO, ISNULL(C_DESCRIPCIO, '') FROM {db}.dbo.MA_DEPARTAMENTOS;`, "{db}", base), "tt")
	if err != nil {
		return nil, fmt.Errorf("departamentos: %w", err)
	}
	return []bloque{
		{tabla: "productos", borrar: "DELETE FROM productos",
			columnas: []string{"codigo", "codigo_base", "descripcion", "marca", "modelo", "departamento", "proveedor_codigo", "proveedor", "costo", "precio", "impuesto"},
			filas:    unicas(prods, 0)},
		{tabla: "departamentos", borrar: "DELETE FROM departamentos",
			columnas: []string{"codigo", "descripcion"}, filas: unicas(deps, 0)},
	}, nil
}

// --- Ventas detalladas --------------------------------------------------------------------------

// Una sola pasada sobre TR_INVENTARIO (ventas y devoluciones con signo) y la tasa histórica calculada
// una vez por fecha de documento, no por cada línea. Se guardan USD y VES a la vez.
const sqlVentas = `
SET NOCOUNT ON;
DECLARE @d DATETIME = CONVERT(DATETIME, @fecha, 112);
DECLARE @h DATETIME = DATEADD(DAY, 1, @d);
DECLARE @baseUSD FLOAT = (SELECT TOP 1 n_Factor FROM {db}.dbo.MA_MONEDAS WHERE c_CodMoneda = 'USD');
DECLARE @baseVES FLOAT = (SELECT TOP 1 n_Factor FROM {db}.dbo.MA_MONEDAS WHERE c_CodMoneda = 'VES');

WITH lin AS (
    SELECT TI.c_CodArticulo AS codigo,
           CASE WHEN TI.c_Concepto = 'DEV' THEN -1.0 ELSE 1.0 END AS signo,
           TI.n_Cantidad AS cantidad, TI.n_Total AS total, TI.n_Impuesto AS impuesto, TI.n_Precio AS precio,
           TI.n_FactorCambio AS ft, MA.c_CodMoneda AS mon, MA.d_Fecha AS fdoc
    FROM {db}.dbo.TR_INVENTARIO TI
    JOIN {db}.dbo.MA_VENTAS MA
      ON MA.c_Documento = TI.c_Documento AND MA.c_Concepto = TI.c_Concepto AND MA.c_CodLocalidad = TI.c_CodLocalidad
    WHERE TI.c_Concepto IN ('VEN', 'DEV') AND TI.f_Fecha >= @d AND TI.f_Fecha < @h AND TI.c_Compuesto = ''
), tasas AS (
    SELECT f.fdoc,
        ISNULL((SELECT TOP 1 H.n_FactorPeriodo FROM {db}.dbo.MA_HISTORICO_MONEDAS H
                WHERE H.c_CodMoneda = 'USD' AND H.d_FechaCambioActual <= f.fdoc
                ORDER BY H.d_FechaCambioActual DESC, H.ID DESC), @baseUSD) AS hUSD,
        ISNULL((SELECT TOP 1 H.n_FactorPeriodo FROM {db}.dbo.MA_HISTORICO_MONEDAS H
                WHERE H.c_CodMoneda = 'VES' AND H.d_FechaCambioActual <= f.fdoc
                ORDER BY H.d_FechaCambioActual DESC, H.ID DESC), @baseVES) AS hVES
    FROM (SELECT DISTINCT fdoc FROM lin) f
), conv AS (
    SELECT l.codigo, l.signo, l.cantidad, l.total, l.impuesto, l.precio,
           CASE WHEN l.mon = 'USD' THEN 1.0 ELSE l.ft / NULLIF(t.hUSD, 0) END AS kUSD,
           CASE WHEN l.mon = 'VES' THEN 1.0 ELSE l.ft / NULLIF(t.hVES, 0) END AS kVES
    FROM lin l JOIN tasas t ON t.fdoc = l.fdoc
)
SELECT c.codigo, ISNULL(MAX(P.c_Descri), ''), ISNULL(MAX(D.c_Descripcio), 'SIN DEPARTAMENTO'),
       SUM(c.signo * c.cantidad),
       ISNULL(SUM(c.signo * c.total * c.kUSD), 0), ISNULL(SUM(c.signo * c.impuesto * c.kUSD), 0), ISNULL(MAX(c.precio * c.kUSD), 0),
       ISNULL(SUM(c.signo * c.total * c.kVES), 0), ISNULL(SUM(c.signo * c.impuesto * c.kVES), 0), ISNULL(MAX(c.precio * c.kVES), 0)
FROM conv c
LEFT JOIN {db}.dbo.MA_PRODUCTOS P ON P.c_Codigo = c.codigo
LEFT JOIN {db}.dbo.MA_DEPARTAMENTOS D ON D.c_Codigo = P.c_Departamento
GROUP BY c.codigo;`

func extraerVentas(ctx context.Context, db *sql.DB, s sedes.Sede, fecha time.Time) ([]bloque, error) {
	base, err := baseInventario(s)
	if err != nil {
		return nil, err
	}
	filas, err := leer(ctx, db, strings.ReplaceAll(sqlVentas, "{db}", base), "tttnnnnnnn", sql.Named("fecha", fecha.Format(fechaSQL)))
	if err != nil {
		return nil, err
	}
	return []bloque{diario("ventas_dia", s, fecha, unicas(filas, 0),
		"codigo", "descripcion", "departamento", "cantidad", "total_usd", "impuesto_usd", "precio_usd", "total_ves", "impuesto_ves", "precio_ves")}, nil
}

// --- Efectividad POS ----------------------------------------------------------------------------

// Columnas conocidas del procedimiento efectividad_pos_usd_ves; el resto se guarda en `extra`.
var columnasPOS = map[string]string{
	"nro_facturas": "facturas", "total_productos": "productos", "subtotal": "subtotal", "impuestos": "impuestos", "total": "total",
}

func extraerPOS(ctx context.Context, db *sql.DB, s sedes.Sede, fecha time.Time) ([]bloque, error) {
	f := fecha.Format(fechaSQL)
	var filas [][]any
	for _, moneda := range []string{"USD", "VES"} {
		rows, err := db.QueryContext(ctx, "EXEC dbo.efectividad_pos_usd_ves @p1, @p2, @p3", f, f, strings.ToLower(moneda))
		if err != nil {
			return nil, fmt.Errorf("efectividad_pos_usd_ves (%s): %w", moneda, err)
		}
		porGrupo, err := leerPOS(rows)
		if err != nil {
			return nil, err
		}
		for grupo, v := range porGrupo {
			extra, _ := json.Marshal(v.extra)
			filas = append(filas, []any{moneda, grupo, v.n["facturas"], v.n["productos"], v.n["subtotal"], v.n["impuestos"], v.n["total"], json.RawMessage(extra)})
		}
	}
	return []bloque{diario("pos_dia", s, fecha, filas, "moneda", "grupo", "facturas", "productos", "subtotal", "impuestos", "total", "extra")}, nil
}

type filaPOS struct {
	n     map[string]float64
	extra map[string]any
}

// leerPOS agrupa la salida del procedimiento: las columnas de texto forman el grupo (por ejemplo,
// la caja) y las numéricas conocidas se suman.
func leerPOS(rows *sql.Rows) (map[string]*filaPOS, error) {
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	out := map[string]*filaPOS{}
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		var grupo []string
		n := map[string]float64{}
		extra := map[string]any{}
		for i, c := range cols {
			k := strings.ToLower(c)
			if k == "tienda" || k == "estado" || k == "promedio_factura" {
				continue
			}
			if dest, ok := columnasPOS[k]; ok {
				n[dest] = numero(vals[i])
				continue
			}
			switch v := vals[i].(type) {
			case string:
				grupo = append(grupo, strings.TrimSpace(v))
			case nil:
			default:
				if f, ok := numeroOK(v); ok {
					extra[c] = f
				} else {
					extra[c] = fmt.Sprint(v)
				}
			}
		}
		key := strings.Join(grupo, " · ")
		f := out[key]
		if f == nil {
			f = &filaPOS{n: map[string]float64{}, extra: map[string]any{}}
			out[key] = f
		}
		for k, v := range n {
			f.n[k] += v
		}
		for k, v := range extra {
			f.extra[k] = v
		}
	}
	return out, rows.Err()
}

// --- Cashea -------------------------------------------------------------------------------------

// EXISTS sobre el detalle de pago en lugar de concatenar concepto + número en un IN: usa índices.
const sqlCashea = `
SET NOCOUNT ON;
DECLARE @d DATETIME = CONVERT(DATETIME, @fecha, 112);
DECLARE @h DATETIME = DATEADD(DAY, 1, @d);
SELECT ISNULL(SUC.c_Descripcion, 'N/A'),
       COUNT(P.c_Concepto),
       ISNULL(SUM(P.n_Subtotal), 0),
       ISNULL(SUM(P.n_Impuesto + P.n_Imp_IGTF), 0),
       ISNULL(SUM(P.n_Total + P.n_Imp_IGTF), 0),
       ISNULL(SUM(CASE WHEN ABS(P.n_Cancelado) >= ABS(P.n_Total) AND P.c_Concepto = 'DEV'
                       THEN (ABS(P.n_Cancelado) + ABS(P.n_Imp_IGTF)) * -1
                       ELSE (CASE WHEN P.c_Concepto = 'DEV' THEN -1 ELSE 1 END * P.n_Cancelado) END), 0),
       ISNULL(SUM(P.n_Vuelto), 0)
FROM dbo.MA_PAGOS P
LEFT JOIN {inv}.dbo.MA_SUCURSALES SUC ON SUC.c_Codigo = P.c_Sucursal
WHERE P.f_Fecha >= @d AND P.f_Fecha < @h
  AND P.c_Concepto = 'VEN'
  AND EXISTS (SELECT 1 FROM dbo.MA_DETALLEPAGO DP
              WHERE DP.c_Factura = P.c_Numero AND DP.c_CodDenominacion = 'CSH' AND DP.d_Fecha >= @d AND DP.d_Fecha < @h)
GROUP BY ISNULL(SUC.c_Descripcion, 'N/A');`

func extraerCashea(ctx context.Context, db *sql.DB, s sedes.Sede, fecha time.Time) ([]bloque, error) {
	inv, err := baseInventario(s)
	if err != nil {
		return nil, err
	}
	filas, err := leer(ctx, db, strings.ReplaceAll(sqlCashea, "{inv}", inv), "tinnnnn", sql.Named("fecha", fecha.Format(fechaSQL)))
	if err != nil {
		return nil, err
	}
	return []bloque{diario("cashea_dia", s, fecha, unicas(filas, 0), "sucursal", "operaciones", "subtotal", "impuestos", "total", "cancelado", "vuelto")}, nil
}

// --- Cierres tributarios ------------------------------------------------------------------------

// La tasa VES se busca una vez por pago (antes, tres subconsultas por pago) y el filtro por fecha va
// primero, para que el índice de MA_PAGOS haga el trabajo.
const sqlTributos = `
SET NOCOUNT ON;
DECLARE @d DATETIME = CONVERT(DATETIME, @fecha, 112);
DECLARE @h DATETIME = DATEADD(DAY, 1, @d);
DECLARE @base FLOAT = (SELECT TOP 1 n_Factor FROM {inv}.dbo.MA_MONEDAS WHERE c_CodMoneda = 'VES');
SELECT LTRIM(RTRIM(P.c_Caja)),
       SUM(CASE WHEN P.c_Concepto = 'VEN' THEN 1 ELSE 0 END),
       ISNULL(SUM(P.n_Subtotal / NULLIF(T.f, 0)), 0),
       ISNULL(SUM(P.n_Impuesto / NULLIF(T.f, 0)), 0),
       ISNULL(SUM(P.n_Total / NULLIF(T.f, 0)), 0)
FROM dbo.MA_PAGOS P
CROSS APPLY (
    SELECT ISNULL((SELECT TOP 1 H.n_FactorPeriodo FROM {inv}.dbo.MA_HISTORICO_MONEDAS H
                   WHERE H.c_CodMoneda = 'VES'
                     AND H.d_FechaCambioActual <= DATEADD(SECOND, ISNULL(TRY_CAST(P.f_Hora AS INT), 0), P.f_Fecha)
                   ORDER BY H.d_FechaCambioActual DESC, H.ID DESC), @base) AS f
) T
WHERE P.f_Fecha >= @d AND P.f_Fecha < @h
  AND P.c_Sucursal = @sucursal
  AND TRY_CAST(P.c_Caja AS INT) BETWEEN 1 AND 40
GROUP BY LTRIM(RTRIM(P.c_Caja));`

func extraerTributos(ctx context.Context, db *sql.DB, s sedes.Sede, fecha time.Time) ([]bloque, error) {
	inv, err := baseInventario(s)
	if err != nil {
		return nil, err
	}
	filas, err := leer(ctx, db, strings.ReplaceAll(sqlTributos, "{inv}", inv), "tinnn",
		sql.Named("fecha", fecha.Format(fechaSQL)), sql.Named("sucursal", *s.Sucursal))
	if err != nil {
		return nil, err
	}
	return []bloque{diario("tributos_dia", s, fecha, unicas(filas, 0), "caja", "facturas", "subtotal", "impuesto", "total")}, nil
}

// --- Movimientos de inventario ------------------------------------------------------------------

const sqlMovimientos = `
SET NOCOUNT ON;
DECLARE @d DATETIME = CONVERT(DATETIME, @fecha, 112);
DECLARE @h DATETIME = DATEADD(DAY, 1, @d);
SELECT TR.c_CodArticulo,
       SUM(CASE WHEN TR.c_TipoMov = 'CARGO' THEN TR.n_Cantidad ELSE 0 END),
       SUM(CASE WHEN TR.c_TipoMov = 'DESCARGO' THEN TR.n_Cantidad ELSE 0 END)
FROM {db}.dbo.TR_INVENTARIO TR
WHERE TR.f_Fecha >= @d AND TR.f_Fecha < @h
GROUP BY TR.c_CodArticulo;`

func extraerMovimientos(ctx context.Context, db *sql.DB, s sedes.Sede, fecha time.Time) ([]bloque, error) {
	base, err := baseInventario(s)
	if err != nil {
		return nil, err
	}
	filas, err := leer(ctx, db, strings.ReplaceAll(sqlMovimientos, "{db}", base), "tnn", sql.Named("fecha", fecha.Format(fechaSQL)))
	if err != nil {
		return nil, err
	}
	return []bloque{diario("movimientos_dia", s, fecha, unicas(filas, 0), "codigo", "entradas", "salidas")}, nil
}

// --- Foto de stock ------------------------------------------------------------------------------

func extraerStock(ctx context.Context, db *sql.DB, s sedes.Sede, _ time.Time) ([]bloque, error) {
	base, err := baseInventario(s)
	if err != nil {
		return nil, err
	}
	stock, err := leer(ctx, db, strings.ReplaceAll(`
SET NOCOUNT ON;
SELECT c_CodDeposito, c_CodArticulo, SUM(n_Cantidad)
FROM {db}.dbo.MA_DEPOPROD
WHERE n_Cantidad <> 0
GROUP BY c_CodDeposito, c_CodArticulo;`, "{db}", base), "ttn")
	if err != nil {
		return nil, fmt.Errorf("stock: %w", err)
	}
	deps, err := leer(ctx, db, strings.ReplaceAll(`SELECT c_CodDeposito, ISNULL(c_Descripcion, '') FROM {db}.dbo.MA_DEPOSITO;`, "{db}", base), "tt")
	if err != nil {
		return nil, fmt.Errorf("depósitos: %w", err)
	}
	return []bloque{
		{tabla: "stock_actual", borrar: "DELETE FROM stock_actual WHERE sede = $1",
			columnas: []string{"sede", "deposito", "codigo", "cantidad"}, filas: conSede(s, unicas(stock, 0, 1))},
		{tabla: "depositos", borrar: "DELETE FROM depositos WHERE sede = $1",
			columnas: []string{"sede", "codigo", "descripcion"}, filas: conSede(s, unicas(deps, 0))},
	}, nil
}

// --- utilidades ---------------------------------------------------------------------------------

// diario arma el bloque de una tabla (sede, fecha, ...): reemplaza exactamente ese día de esa sede.
func diario(tabla string, s sedes.Sede, fecha time.Time, filas [][]any, columnas ...string) bloque {
	out := make([][]any, len(filas))
	for i, f := range filas {
		out[i] = append([]any{s.Codigo, fecha}, f...)
	}
	return bloque{
		tabla: tabla, borrar: "DELETE FROM " + tabla + " WHERE sede = $1 AND fecha = $2",
		columnas: append([]string{"sede", "fecha"}, columnas...), filas: out,
	}
}

func conSede(s sedes.Sede, filas [][]any) [][]any {
	out := make([][]any, len(filas))
	for i, f := range filas {
		out[i] = append([]any{s.Codigo}, f...)
	}
	return out
}

// unicas descarta filas repetidas por la clave (columnas indicadas), por si el origen trae duplicados
// (por ejemplo, códigos con espacios). Así la copia nunca choca con la clave primaria.
func unicas(filas [][]any, clave ...int) [][]any {
	vistos := make(map[string]struct{}, len(filas))
	out := filas[:0]
	for _, f := range filas {
		var b strings.Builder
		for _, i := range clave {
			b.WriteString(fmt.Sprint(f[i]))
			b.WriteByte(0)
		}
		k := b.String()
		if _, ok := vistos[k]; ok {
			continue
		}
		vistos[k] = struct{}{}
		out = append(out, f)
	}
	return out
}

// leer ejecuta la consulta y convierte cada columna según `tipos`: t = texto (recortado),
// n = número (float64), i = entero.
func leer(ctx context.Context, db *sql.DB, q string, tipos string, args ...any) ([][]any, error) {
	rows, err := db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out [][]any
	for rows.Next() {
		vals := make([]any, len(tipos))
		ptrs := make([]any, len(tipos))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		fila := make([]any, len(tipos))
		for i, t := range tipos {
			switch t {
			case 't':
				fila[i] = texto(vals[i])
			case 'i':
				fila[i] = int64(numero(vals[i]))
			default:
				fila[i] = numero(vals[i])
			}
		}
		if fila[0] == "" && tipos[0] == 't' {
			continue // sin código no hay fila útil
		}
		out = append(out, fila)
	}
	return out, rows.Err()
}

func texto(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(x)
	case []byte:
		return strings.TrimSpace(string(x))
	default:
		return strings.TrimSpace(fmt.Sprint(x))
	}
}

func numero(v any) float64 {
	f, _ := numeroOK(v)
	return f
}

func numeroOK(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case float32:
		return float64(x), true
	case int64:
		return float64(x), true
	case int32:
		return float64(x), true
	case int:
		return float64(x), true
	case bool:
		if x {
			return 1, true
		}
		return 0, true
	case []byte:
		f, err := strconv.ParseFloat(strings.TrimSpace(string(x)), 64)
		return f, err == nil
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f, err == nil
	}
	return 0, false
}
