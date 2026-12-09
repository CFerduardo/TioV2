package sedes

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/sony/gobreaker/v2"
	"golang.org/x/sync/errgroup"
)

type Estado struct {
	Codigo     string    `json:"codigo"`
	Nombre     string    `json:"nombre"`
	Tipo       string    `json:"tipo"`
	Host       string    `json:"host"`
	Estado     string    `json:"estado" enum:"en_linea,fuera_de_linea,en_pausa,sin_configurar"`
	LatenciaMs *int64    `json:"latenciaMs"`
	Detalle    string    `json:"detalle,omitempty"`
	Revisado   time.Time `json:"revisado"`
	orden      int
}

type Resumen struct {
	Sedes        []Estado  `json:"sedes"`
	EnLinea      int       `json:"enLinea"`
	FueraDeLinea int       `json:"fueraDeLinea"`
	Revisado     time.Time `json:"revisado"`
}

// Monitor revisa la conectividad de todas las sedes activas en paralelo y guarda el resultado
// unos segundos, para que varios usuarios mirando la pantalla no multipliquen las conexiones.
type Monitor struct {
	reg *Registry
	ttl time.Duration

	mu     sync.Mutex
	cache  *Resumen
	flight chan struct{}
}

func NewMonitor(reg *Registry) *Monitor { return &Monitor{reg: reg, ttl: 30 * time.Second} }

func (m *Monitor) Estado(ctx context.Context, refrescar bool) (*Resumen, error) {
	m.mu.Lock()
	if !refrescar && m.cache != nil && time.Since(m.cache.Revisado) < m.ttl {
		c := m.cache
		m.mu.Unlock()
		return c, nil
	}
	if m.flight != nil { // ya hay una revisión en curso: esperarla
		ch := m.flight
		m.mu.Unlock()
		select {
		case <-ch:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		m.mu.Lock()
		c := m.cache
		m.mu.Unlock()
		return c, nil
	}
	ch := make(chan struct{})
	m.flight = ch
	m.mu.Unlock()

	res := m.revisar(context.WithoutCancel(ctx))

	m.mu.Lock()
	m.cache, m.flight = res, nil
	m.mu.Unlock()
	close(ch)
	return res, nil
}

func (m *Monitor) revisar(ctx context.Context) *Resumen {
	sedes := m.reg.List()
	out := make([]Estado, 0, len(sedes))
	var mu sync.Mutex
	g := errgroup.Group{}
	g.SetLimit(16)
	for i, s := range sedes {
		if !s.Activa {
			continue
		}
		g.Go(func() error {
			e := m.ping(ctx, s)
			e.orden = i
			mu.Lock()
			out = append(out, e)
			mu.Unlock()
			return nil
		})
	}
	_ = g.Wait()
	sortByName(out)

	r := &Resumen{Sedes: out, Revisado: time.Now()}
	for _, e := range out {
		if e.Estado == "en_linea" {
			r.EnLinea++
		} else {
			r.FueraDeLinea++
		}
	}
	return r
}

func (m *Monitor) ping(ctx context.Context, s Sede) Estado {
	e := Estado{Codigo: s.Codigo, Nombre: s.Nombre, Tipo: s.Tipo, Host: s.Host, Revisado: time.Now()}
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	start := time.Now()
	err := m.reg.Do(ctx, s.Codigo, func(ctx context.Context, db *sql.DB) error { return db.PingContext(ctx) })
	switch {
	case err == nil:
		ms := time.Since(start).Milliseconds()
		e.Estado, e.LatenciaMs = "en_linea", &ms
	case errors.Is(err, ErrSinCredencial):
		e.Estado, e.Detalle = "sin_configurar", "Faltan las credenciales de este perfil en el servidor"
	case errors.Is(err, gobreaker.ErrOpenState):
		e.Estado, e.Detalle = "en_pausa", "Falló varias veces seguidas; se reintenta en un minuto"
	default:
		e.Estado, e.Detalle = "fuera_de_linea", resumirError(err)
	}
	return e
}

func resumirError(err error) string {
	msg := strings.ToLower(err.Error())
	switch {
	case errors.Is(err, context.DeadlineExceeded), strings.Contains(msg, "timeout"):
		return "No respondió a tiempo"
	case strings.Contains(msg, "login"):
		return "Credenciales rechazadas"
	case strings.Contains(msg, "refused"):
		return "Conexión rechazada"
	case strings.Contains(msg, "tls"):
		return "Error de cifrado TLS (revise TIO_MSSQL_ENCRYPT)"
	default:
		return "No se pudo conectar"
	}
}
