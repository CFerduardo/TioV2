// Package carga trae cada noche los datos de las sedes (SQL Server de Stellar) a PostgreSQL, para que
// los reportes se armen sin consultar las tiendas en el momento.
//
// Cada carga es una fila de la tabla `cargas` (tipo, sede, fecha). Las que fallan quedan pendientes y
// se reintentan solas, solo esas, con esperas crecientes. Cada carga reemplaza en una transacción los
// datos de su sede y fecha, así que repetirla nunca duplica registros.
package carga

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/sync/errgroup"

	"tio/internal/sedes"
)

type Config struct {
	Activa bool
	// Hora local (HH:MM) en que se programa la carga del día anterior.
	Hora string
	Zona *time.Location
	// Concurrencia: cargas simultáneas en total (cada sede atiende de a una).
	Concurrencia int
	// RetomaDias: cuántos días anteriores a ayer se vuelven a tomar cada noche, para recoger
	// devoluciones y cajas que sincronizan tarde.
	RetomaDias int
	// AbandonarDias: una carga pendiente de una fecha más vieja que esto deja de reintentarse sola.
	AbandonarDias int
}

type Servicio struct {
	pool *pgxpool.Pool
	reg  *sedes.Registry
	cfg  Config

	mu      sync.Mutex
	porSede map[string]*sync.Mutex
	despert chan struct{}
}

func New(pool *pgxpool.Pool, reg *sedes.Registry, cfg Config) *Servicio {
	if cfg.Zona == nil {
		cfg.Zona = time.Local
	}
	if cfg.Concurrencia <= 0 {
		cfg.Concurrencia = 8
	}
	if cfg.AbandonarDias <= 0 {
		cfg.AbandonarDias = 7
	}
	if cfg.Hora == "" {
		cfg.Hora = "00:00"
	}
	return &Servicio{pool: pool, reg: reg, cfg: cfg, porSede: map[string]*sync.Mutex{}, despert: make(chan struct{}, 1)}
}

// Zona devuelve la zona horaria con la que se definen los días.
func (s *Servicio) Zona() *time.Location { return s.cfg.Zona }

// Hoy es la fecha local (medianoche, en UTC para que viaje como DATE sin corrimientos).
func (s *Servicio) Hoy() time.Time { return dia(time.Now().In(s.cfg.Zona)) }

func dia(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC) }

// Run programa la carga diaria y procesa las pendientes hasta que ctx termine.
func (s *Servicio) Run(ctx context.Context) {
	if !s.cfg.Activa {
		slog.Info("carga nocturna desactivada (TIO_CARGA_ACTIVA=false)")
		return
	}
	if err := s.liberarTrabadas(ctx, 0); err != nil {
		slog.Error("carga: liberando cargas en curso", "err", err)
	}
	// Al arrancar, ponerse al día si el servidor estuvo apagado a la hora programada.
	if s.pasoLaHora(time.Now()) {
		if err := s.ProgramarHasta(ctx, s.Hoy()); err != nil {
			slog.Error("carga: programando al arrancar", "err", err)
		}
	}
	s.Despertar()

	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	proxima := s.proximaHora(time.Now())
	slog.Info("carga nocturna activa", "proxima", proxima.Format(time.RFC3339), "concurrencia", s.cfg.Concurrencia)
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-tick.C:
			if !now.Before(proxima) {
				if err := s.ProgramarHasta(ctx, s.Hoy()); err != nil {
					slog.Error("carga: programando el día", "err", err)
				}
				proxima = s.proximaHora(now)
			}
			_ = s.liberarTrabadas(ctx, 30*time.Minute)
			s.procesarTodo(ctx)
		case <-s.despert:
			s.procesarTodo(ctx)
		}
	}
}

// Despertar pide revisar las pendientes ya, sin esperar al próximo minuto.
func (s *Servicio) Despertar() {
	select {
	case s.despert <- struct{}{}:
	default:
	}
}

func (s *Servicio) horaMinuto() (int, int) {
	var h, m int
	if _, err := fmt.Sscanf(s.cfg.Hora, "%d:%d", &h, &m); err != nil {
		return 0, 0
	}
	return h, m
}

func (s *Servicio) proximaHora(now time.Time) time.Time {
	h, m := s.horaMinuto()
	l := now.In(s.cfg.Zona)
	t := time.Date(l.Year(), l.Month(), l.Day(), h, m, 0, 0, s.cfg.Zona)
	if !t.After(now) {
		t = t.AddDate(0, 0, 1)
	}
	return t
}

func (s *Servicio) pasoLaHora(now time.Time) bool {
	h, m := s.horaMinuto()
	l := now.In(s.cfg.Zona)
	return !l.Before(time.Date(l.Year(), l.Month(), l.Day(), h, m, 0, 0, s.cfg.Zona))
}

// ProgramarHasta crea las cargas del día `hoy`: los datos diarios de ayer (y de los días que falten
// desde la última programación, hasta AbandonarDias atrás) y la foto de stock y productos de hoy.
// Es idempotente: lo ya programado no se repite.
func (s *Servicio) ProgramarHasta(ctx context.Context, hoy time.Time) error {
	ayer := hoy.AddDate(0, 0, -1)
	var ultima *time.Time
	if err := s.pool.QueryRow(ctx, `SELECT max(fecha) FROM cargas WHERE tipo = $1`, string(Ventas)).Scan(&ultima); err != nil {
		return err
	}
	desde := ayer
	if ultima != nil {
		u := dia(*ultima).AddDate(0, 0, 1)
		limite := hoy.AddDate(0, 0, -s.cfg.AbandonarDias)
		if u.Before(limite) {
			u = limite
		}
		if u.Before(desde) {
			desde = u
		}
	}
	var yaProgramado bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM cargas WHERE tipo = $1 AND fecha = $2)`, string(Ventas), ayer).Scan(&yaProgramado); err != nil {
		return err
	}
	nuevas := 0
	for f := desde; !f.After(ayer); f = f.AddDate(0, 0, 1) {
		n, err := s.encolar(ctx, Tipos(), nil, f, f, false, true)
		if err != nil {
			return err
		}
		nuevas += n
	}
	// La retoma de días anteriores se hace una sola vez por día: cuando ayer recién se programó.
	if !yaProgramado && s.cfg.RetomaDias > 0 {
		if _, err := s.encolar(ctx, Tipos(), nil, ayer.AddDate(0, 0, -s.cfg.RetomaDias), ayer.AddDate(0, 0, -1), true, true); err != nil {
			return err
		}
	}
	fotos, err := s.encolar(ctx, Tipos(), nil, hoy, hoy, false, false)
	if err != nil {
		return err
	}
	// Una foto pendiente de un día anterior ya no hace falta: la de hoy la reemplaza.
	if _, err := s.pool.Exec(ctx, `UPDATE cargas SET estado = 'abandonada', ultimo_error = 'Reemplazada por la foto de hoy'
		WHERE tipo = ANY($1) AND fecha < $2 AND estado = 'pendiente'`, tiposFoto(), hoy); err != nil {
		return err
	}
	if nuevas+fotos > 0 {
		slog.Info("carga programada", "desde", desde.Format(time.DateOnly), "hasta", ayer.Format(time.DateOnly), "cargas", nuevas+fotos)
		s.Despertar()
	}
	return nil
}

func tiposFoto() []string {
	var out []string
	for _, e := range extractores {
		if !e.diario {
			out = append(out, string(e.tipo))
		}
	}
	return out
}

// Encolar programa (o reprograma) cargas para un rango de fechas: los tipos diarios por cada día
// y las fotos solo una vez, con fecha de hoy. Con `rehacer`, las ya listas vuelven a pendiente.
func (s *Servicio) Encolar(ctx context.Context, tipos []Tipo, sedesFiltro []string, desde, hasta time.Time, rehacer bool) (int, error) {
	n, err := s.encolar(ctx, tipos, sedesFiltro, desde, hasta, rehacer, true)
	if err != nil {
		return n, err
	}
	hoy := s.Hoy()
	m, err := s.encolar(ctx, tipos, sedesFiltro, hoy, hoy, rehacer, false)
	s.Despertar()
	return n + m, err
}

// encolar inserta las filas de control; diarios elige si se programan los tipos diarios (true)
// o las fotos (false).
func (s *Servicio) encolar(ctx context.Context, tipos []Tipo, sedesFiltro []string, desde, hasta time.Time, rehacer, diarios bool) (int, error) {
	filtro := map[string]bool{}
	for _, c := range sedesFiltro {
		filtro[c] = true
	}
	conflicto := "ON CONFLICT DO NOTHING"
	if rehacer {
		conflicto = `ON CONFLICT (tipo, sede, fecha) DO UPDATE SET estado = 'pendiente', intentos = 0, ultimo_error = '',
			proximo_intento = now() WHERE cargas.estado <> 'en_curso'`
	}
	batch := &pgx.Batch{}
	for _, t := range tipos {
		e, ok := buscar(t)
		if !ok || e.diario != diarios {
			continue
		}
		for _, sd := range s.reg.List() {
			if !sd.Activa || !e.aplica(sd) || (len(filtro) > 0 && !filtro[sd.Codigo]) {
				continue
			}
			for f := desde; !f.After(hasta); f = f.AddDate(0, 0, 1) {
				batch.Queue(`INSERT INTO cargas (tipo, sede, fecha) VALUES ($1, $2, $3) `+conflicto, string(t), sd.Codigo, f)
			}
		}
	}
	if batch.Len() == 0 {
		return 0, nil
	}
	res := s.pool.SendBatch(ctx, batch)
	defer res.Close()
	total := 0
	for range batch.Len() {
		tag, err := res.Exec()
		if err != nil {
			return total, err
		}
		total += int(tag.RowsAffected())
	}
	return total, nil
}

// Reintentar adelanta el próximo intento de las cargas pendientes o abandonadas que coincidan.
func (s *Servicio) Reintentar(ctx context.Context, tipo, sede string, fecha *time.Time) (int, error) {
	tag, err := s.pool.Exec(ctx, `
		UPDATE cargas SET estado = 'pendiente', proximo_intento = now()
		WHERE estado IN ('pendiente', 'abandonada')
		  AND ($1 = '' OR tipo = $1) AND ($2 = '' OR sede = $2) AND ($3::date IS NULL OR fecha = $3)`, tipo, sede, fecha)
	if err != nil {
		return 0, err
	}
	s.Despertar()
	return int(tag.RowsAffected()), nil
}

// liberarTrabadas devuelve a pendiente las cargas que quedaron en curso (por ejemplo, si el
// servidor se reinició a mitad de una).
func (s *Servicio) liberarTrabadas(ctx context.Context, edad time.Duration) error {
	_, err := s.pool.Exec(ctx, `UPDATE cargas SET estado = 'pendiente', proximo_intento = now()
		WHERE estado = 'en_curso' AND iniciada_en < now() - $1::interval`, fmt.Sprintf("%d seconds", int(edad.Seconds())))
	return err
}

type tarea struct {
	tipo     Tipo
	sede     string
	fecha    time.Time
	intentos int
}

// procesarTodo toma lotes de cargas vencidas hasta que no quede ninguna.
func (s *Servicio) procesarTodo(ctx context.Context) {
	for ctx.Err() == nil {
		n, err := s.ProcesarLote(ctx)
		if err != nil {
			slog.Error("carga: procesando", "err", err)
			return
		}
		if n == 0 {
			return
		}
	}
}

// ProcesarLote reclama cargas vencidas (FOR UPDATE SKIP LOCKED: varias instancias no se pisan) y las
// ejecuta en paralelo, de a una por sede. Devuelve cuántas tomó.
func (s *Servicio) ProcesarLote(ctx context.Context) (int, error) {
	rows, err := s.pool.Query(ctx, `
		UPDATE cargas c SET estado = 'en_curso', intentos = c.intentos + 1, iniciada_en = now()
		FROM (
			SELECT tipo, sede, fecha FROM cargas
			WHERE estado = 'pendiente' AND proximo_intento <= now()
			ORDER BY (tipo = 'productos') DESC, fecha DESC, proximo_intento
			LIMIT $1
			FOR UPDATE SKIP LOCKED
		) x
		WHERE c.tipo = x.tipo AND c.sede = x.sede AND c.fecha = x.fecha
		RETURNING c.tipo, c.sede, c.fecha, c.intentos`, s.cfg.Concurrencia*4)
	if err != nil {
		return 0, err
	}
	tareas, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (tarea, error) {
		var t tarea
		var tipo string
		err := r.Scan(&tipo, &t.sede, &t.fecha, &t.intentos)
		t.tipo = Tipo(tipo)
		return t, err
	})
	if err != nil {
		return 0, err
	}
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(s.cfg.Concurrencia)
	for _, t := range tareas {
		g.Go(func() error {
			s.ejecutar(gctx, t)
			return nil
		})
	}
	_ = g.Wait()
	return len(tareas), nil
}

func (s *Servicio) candado(sede string) *sync.Mutex {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.porSede[sede]
	if m == nil {
		m = &sync.Mutex{}
		s.porSede[sede] = m
	}
	return m
}

func (s *Servicio) ejecutar(ctx context.Context, t tarea) {
	l := s.candado(t.sede)
	l.Lock()
	defer l.Unlock()

	inicio := time.Now()
	filas, err := s.cargar(ctx, t)
	log := slog.With("tipo", t.tipo, "sede", t.sede, "fecha", t.fecha.Format(time.DateOnly), "intento", t.intentos, "ms", time.Since(inicio).Milliseconds())
	// El resultado se guarda aunque el contexto se esté cerrando.
	wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if err == nil {
		_, err = s.pool.Exec(wctx, `UPDATE cargas SET estado = 'lista', filas = $4, ultimo_error = '', terminada_en = now(), cargada_en = now()
			WHERE tipo = $1 AND sede = $2 AND fecha = $3`, string(t.tipo), t.sede, t.fecha, filas)
		if err == nil {
			log.Info("carga lista", "filas", filas)
			return
		}
	}
	espera := esperaReintento(t.intentos)
	log.Warn("carga fallida", "err", err, "reintento_en", espera.String())
	_, _ = s.pool.Exec(wctx, `UPDATE cargas SET
			estado = CASE WHEN fecha < $5::date THEN 'abandonada' ELSE 'pendiente' END,
			ultimo_error = $4, terminada_en = now(), proximo_intento = now() + $6::interval
		WHERE tipo = $1 AND sede = $2 AND fecha = $3`,
		string(t.tipo), t.sede, t.fecha, recortar(err.Error(), 500),
		s.Hoy().AddDate(0, 0, -s.cfg.AbandonarDias), fmt.Sprintf("%d seconds", int(espera.Seconds())))
}

// esperaReintento: 5, 10, 20, 40 minutos y luego cada hora.
func esperaReintento(intentos int) time.Duration {
	d := 5 * time.Minute
	for i := 1; i < intentos && d < time.Hour; i++ {
		d *= 2
	}
	return min(d, time.Hour)
}

func recortar(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

// cargar consulta la sede y reemplaza sus datos en una sola transacción.
func (s *Servicio) cargar(ctx context.Context, t tarea) (int, error) {
	e, ok := buscar(t.tipo)
	if !ok {
		return 0, fmt.Errorf("tipo de carga desconocido: %s", t.tipo)
	}
	sd, ok := s.reg.Get(t.sede)
	if !ok {
		return 0, sedes.ErrSedeDesconocida
	}
	var bloques []bloque
	qctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	err := s.reg.Do(qctx, t.sede, func(ctx context.Context, db *sql.DB) error {
		var err error
		bloques, err = e.run(ctx, db, sd, t.fecha)
		return err
	})
	if err != nil {
		return 0, err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	total := 0
	for _, b := range bloques {
		var args []any
		switch {
		case strings.Contains(b.borrar, "$2"):
			args = []any{t.sede, t.fecha}
		case strings.Contains(b.borrar, "$1"):
			args = []any{t.sede}
		}
		if _, err := tx.Exec(ctx, b.borrar, args...); err != nil {
			return 0, fmt.Errorf("%s: %w", b.tabla, err)
		}
		if len(b.filas) == 0 {
			continue
		}
		n, err := tx.CopyFrom(ctx, pgx.Identifier{b.tabla}, b.columnas, pgx.CopyFromRows(b.filas))
		if err != nil {
			return 0, fmt.Errorf("%s: %w", b.tabla, err)
		}
		total += int(n)
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return total, nil
}

// ErrDesactivada se devuelve cuando se pide procesar con la carga apagada.
var ErrDesactivada = errors.New("la carga nocturna está desactivada")
