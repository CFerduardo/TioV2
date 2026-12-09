// Package reportes arma los reportes de cada módulo desde los datos que la carga nocturna dejó en
// PostgreSQL. Ningún reporte consulta las tiendas en el momento.
package reportes

import (
	"context"
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"tio/internal/carga"
	"tio/internal/sedes"
)

// Columna describe cómo mostrar una columna: la interfaz formatea según `tipo`.
type Columna struct {
	Clave  string `json:"clave"`
	Titulo string `json:"titulo"`
	Tipo   string `json:"tipo" enum:"texto,codigo,numero,entero,moneda,porcentaje,fecha,estado"`
}

type Faltante struct {
	Sede   string   `json:"sede"`
	Nombre string   `json:"nombre"`
	Fechas []string `json:"fechas"`
}

// Cobertura dice qué parte del rango pedido ya está cargada.
type Cobertura struct {
	Desde     string     `json:"desde" format:"date"`
	Hasta     string     `json:"hasta" format:"date"`
	Esperadas int        `json:"esperadas" doc:"Cargas (sede × día) que el reporte necesita"`
	Listas    int        `json:"listas"`
	Faltantes []Faltante `json:"faltantes"`
	// Foto: para reportes con stock, cuándo se tomó la foto más vieja que se usó.
	Foto *time.Time `json:"foto,omitempty"`
}

type Tabla struct {
	Titulo    string             `json:"titulo"`
	Moneda    string             `json:"moneda,omitempty"`
	Columnas  []Columna          `json:"columnas"`
	Filas     []map[string]any   `json:"filas"`
	Totales   map[string]float64 `json:"totales"`
	Cobertura *Cobertura         `json:"cobertura,omitempty"`
	Avisos    []string           `json:"avisos"`
}

type tablaOutput struct{ Body *Tabla }

type Servicio struct {
	pool   *pgxpool.Pool
	reg    *sedes.Registry
	legacy *pgxpool.Pool
	hoy    func() time.Time
}

func New(pool *pgxpool.Pool, reg *sedes.Registry, legacy *pgxpool.Pool, hoy func() time.Time) *Servicio {
	return &Servicio{pool: pool, reg: reg, legacy: legacy, hoy: hoy}
}

// rango valida y convierte las fechas (inclusive). Máximo 366 días.
func rango(desde, hasta string) (time.Time, time.Time, error) {
	d, err1 := time.Parse(time.DateOnly, desde)
	h, err2 := time.Parse(time.DateOnly, hasta)
	if err1 != nil || err2 != nil {
		return d, h, huma.Error400BadRequest("Fechas inválidas: use AAAA-MM-DD")
	}
	if h.Before(d) {
		return d, h, huma.Error400BadRequest("La fecha final es anterior a la inicial")
	}
	if h.Sub(d) > 366*24*time.Hour {
		return d, h, huma.Error400BadRequest("El rango no puede superar un año")
	}
	return d, h, nil
}

// sedesPara elige las sedes del reporte: la pedida (si aplica al tipo) o todas las de consolidados.
func (s *Servicio) sedesPara(t carga.Tipo, codigo string, soloConsolidados bool) ([]sedes.Sede, error) {
	todas := carga.SedesDe(s.reg, t)
	if codigo != "" {
		for _, sd := range todas {
			if sd.Codigo == codigo {
				return []sedes.Sede{sd}, nil
			}
		}
		return nil, huma.Error400BadRequest("La sede no tiene datos para este reporte")
	}
	if !soloConsolidados {
		return todas, nil
	}
	var out []sedes.Sede
	for _, sd := range todas {
		if sd.EnConsolidados {
			out = append(out, sd)
		}
	}
	return out, nil
}

func codigos(ss []sedes.Sede) []string {
	out := make([]string, len(ss))
	for i, s := range ss {
		out[i] = s.Codigo
	}
	return out
}

func (s *Servicio) nombre(codigo string) string {
	if sd, ok := s.reg.Get(codigo); ok {
		return sd.Nombre
	}
	return codigo
}

// cobertura cuenta las cargas diarias listas para las sedes y el rango, y lista las que faltan.
func (s *Servicio) cobertura(ctx context.Context, t carga.Tipo, ss []sedes.Sede, desde, hasta time.Time) (*Cobertura, error) {
	c := &Cobertura{Desde: desde.Format(time.DateOnly), Hasta: hasta.Format(time.DateOnly), Faltantes: []Faltante{}}
	// Hoy (y después) todavía no se cargó: no se cuenta como faltante.
	if ayer := s.hoy().AddDate(0, 0, -1); hasta.After(ayer) {
		hasta = ayer
	}
	if hasta.Before(desde) {
		return c, nil
	}
	rows, err := s.pool.Query(ctx, `
		SELECT x0.sede, x1.fecha::date
		FROM unnest($1::text[]) AS x0(sede)
		CROSS JOIN generate_series($2::date, $3::date, interval '1 day') AS x1(fecha)
		WHERE NOT EXISTS (SELECT 1 FROM cargas c WHERE c.tipo = $4 AND c.sede = x0.sede AND c.fecha = x1.fecha::date AND c.cargada_en IS NOT NULL)
		ORDER BY 1, 2`, codigos(ss), desde, hasta, string(t))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	por := map[string]*Faltante{}
	faltan := 0
	for rows.Next() {
		var sede string
		var f time.Time
		if err := rows.Scan(&sede, &f); err != nil {
			return nil, err
		}
		faltan++
		x := por[sede]
		if x == nil {
			x = &Faltante{Sede: sede, Nombre: s.nombre(sede)}
			por[sede] = x
		}
		x.Fechas = append(x.Fechas, f.Format(time.DateOnly))
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, x := range por {
		c.Faltantes = append(c.Faltantes, *x)
	}
	sort.Slice(c.Faltantes, func(i, j int) bool { return c.Faltantes[i].Nombre < c.Faltantes[j].Nombre })
	dias := int(hasta.Sub(desde).Hours()/24) + 1
	c.Esperadas = dias * len(ss)
	c.Listas = c.Esperadas - faltan
	return c, nil
}

// foto agrega a la cobertura cuándo se tomó el stock más viejo usado y qué sedes no tienen foto.
func (s *Servicio) foto(ctx context.Context, c *Cobertura, ss []sedes.Sede) error {
	rows, err := s.pool.Query(ctx, `
		SELECT sede, max(cargada_en) FROM cargas
		WHERE tipo = 'stock' AND cargada_en IS NOT NULL AND sede = ANY($1)
		GROUP BY sede`, codigos(ss))
	if err != nil {
		return err
	}
	defer rows.Close()
	tiene := map[string]bool{}
	for rows.Next() {
		var sede string
		var t time.Time
		if err := rows.Scan(&sede, &t); err != nil {
			return err
		}
		tiene[sede] = true
		if c.Foto == nil || t.Before(*c.Foto) {
			c.Foto = &t
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, sd := range ss {
		if !tiene[sd.Codigo] {
			c.Faltantes = append(c.Faltantes, Faltante{Sede: sd.Codigo, Nombre: sd.Nombre, Fechas: []string{"stock"}})
		}
	}
	return nil
}

// filas ejecuta la consulta y arma un mapa por fila con las claves dadas (en el orden del SELECT).
func filas(ctx context.Context, pool *pgxpool.Pool, claves []string, q string, args ...any) ([]map[string]any, error) {
	rows, err := pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (map[string]any, error) {
		vals, err := r.Values()
		if err != nil {
			return nil, err
		}
		if len(vals) != len(claves) {
			return nil, fmt.Errorf("consulta con %d columnas, se esperaban %d", len(vals), len(claves))
		}
		m := make(map[string]any, len(claves))
		for i, k := range claves {
			m[k] = valor(vals[i])
		}
		return m, nil
	})
}

func valor(v any) any {
	switch x := v.(type) {
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return 0.0
		}
		return math.Round(x*10000) / 10000
	case pgtype.Numeric:
		f, err := x.Float64Value()
		if err != nil || !f.Valid {
			return nil
		}
		return valor(f.Float64)
	case time.Time:
		if x.Hour() == 0 && x.Minute() == 0 && x.Second() == 0 {
			return x.Format(time.DateOnly)
		}
		return x.Format("2006-01-02 15:04")
	case [16]byte:
		return fmt.Sprintf("%x", x)
	default:
		return v
	}
}

func claves(cols []Columna) []string {
	out := make([]string, len(cols))
	for i, c := range cols {
		out[i] = c.Clave
	}
	return out
}

func num(m map[string]any, k string) float64 {
	switch x := m[k].(type) {
	case float64:
		return x
	case int64:
		return float64(x)
	case int32:
		return float64(x)
	}
	return 0
}

// sumar calcula los totales de las columnas numéricas indicadas.
func sumar(fs []map[string]any, ks ...string) map[string]float64 {
	t := make(map[string]float64, len(ks))
	for _, f := range fs {
		for _, k := range ks {
			t[k] += num(f, k)
		}
	}
	for k, v := range t {
		t[k] = math.Round(v*100) / 100
	}
	return t
}

func dividir(a, b float64) float64 {
	if b == 0 {
		return 0
	}
	return math.Round(a/b*100) / 100
}

func sortStable(fs []map[string]any, less func(a, b map[string]any) bool) {
	sort.SliceStable(fs, func(i, j int) bool { return less(fs[i], fs[j]) })
}
