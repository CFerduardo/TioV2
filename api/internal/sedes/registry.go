// Package sedes mantiene el registro de sedes (SQL Server de Stellar) y sus pools de conexión.
package sedes

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/microsoft/go-mssqldb"
	"github.com/sony/gobreaker/v2"

	"tio/internal/config"
	"tio/internal/db/dbq"
)

type Sede struct {
	Codigo         string  `json:"codigo"`
	Nombre         string  `json:"nombre"`
	Sucursal       *string `json:"sucursal"`
	Tipo           string  `json:"tipo" enum:"tienda,importadora,central,ecommerce"`
	Host           string  `json:"host"`
	BaseDatos      string  `json:"baseDatos"`
	Activa         bool    `json:"activa"`
	EnConsolidados bool    `json:"enConsolidados"`
	credencial     string
}

var (
	ErrSedeDesconocida = errors.New("sede no registrada")
	ErrSinCredencial   = errors.New("perfil de credenciales no configurado")
)

// Registry da acceso a las sedes. Cada sede tiene un pool pequeño y un circuit breaker: si una
// sede falla repetidamente, las consultas se cortan al instante por un tiempo en vez de esperar
// el timeout en cada petición.
type Registry struct {
	q       *dbq.Queries
	creds   map[string]config.MSSQLCred
	encrypt string

	mu       sync.RWMutex
	sedes    map[string]Sede
	orden    []string
	pools    map[string]*sql.DB
	breakers map[string]*gobreaker.CircuitBreaker[any]
}

func NewRegistry(pool *pgxpool.Pool, cfg config.Config) *Registry {
	return &Registry{
		q: dbq.New(pool), creds: cfg.MSSQLCreds, encrypt: cfg.MSSQLEncrypt,
		sedes: map[string]Sede{}, pools: map[string]*sql.DB{}, breakers: map[string]*gobreaker.CircuitBreaker[any]{},
	}
}

// Load (re)carga las sedes desde PostgreSQL. Los pools de sedes cuya configuración cambió se cierran.
func (r *Registry) Load(ctx context.Context) error {
	rows, err := r.q.ListarSedes(ctx)
	if err != nil {
		return err
	}
	next := make(map[string]Sede, len(rows))
	orden := make([]string, 0, len(rows))
	for _, s := range rows {
		next[s.Codigo] = Sede{
			Codigo: s.Codigo, Nombre: s.Nombre, Sucursal: s.Sucursal, Tipo: s.Tipo, Host: s.Host, BaseDatos: s.BaseDatos,
			Activa: s.Activa, EnConsolidados: s.EnConsolidados, credencial: strings.ToLower(s.Credencial),
		}
		orden = append(orden, s.Codigo)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for code, db := range r.pools {
		if old, ok := r.sedes[code]; !ok || old.conexion() != next[code].conexion() {
			db.Close()
			delete(r.pools, code)
			delete(r.breakers, code)
		}
	}
	r.sedes, r.orden = next, orden
	return nil
}

func (s Sede) conexion() string { return s.Host + "|" + s.BaseDatos + "|" + s.credencial }

// List devuelve las sedes en el orden configurado.
func (r *Registry) List() []Sede {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Sede, 0, len(r.orden))
	for _, c := range r.orden {
		out = append(out, r.sedes[c])
	}
	return out
}

func (r *Registry) dsn(s Sede) (string, error) {
	cred, ok := r.creds[s.credencial]
	if !ok || cred.User == "" {
		return "", fmt.Errorf("%w: %q (defina TIO_MSSQL_%s_USER)", ErrSinCredencial, s.credencial, strings.ToUpper(s.credencial))
	}
	q := url.Values{}
	q.Set("database", s.BaseDatos)
	q.Set("encrypt", r.encrypt)
	q.Set("TrustServerCertificate", "true")
	q.Set("dial timeout", "5")
	q.Set("connection timeout", "10")
	q.Set("app name", "tio")
	u := url.URL{Scheme: "sqlserver", User: url.UserPassword(cred.User, cred.Pass), Host: s.Host, RawQuery: q.Encode()}
	return u.String(), nil
}

func (r *Registry) conn(code string) (*sql.DB, *gobreaker.CircuitBreaker[any], Sede, error) {
	r.mu.RLock()
	s, ok := r.sedes[code]
	db, cb := r.pools[code], r.breakers[code]
	r.mu.RUnlock()
	if !ok {
		return nil, nil, Sede{}, ErrSedeDesconocida
	}
	if db != nil {
		return db, cb, s, nil
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if db := r.pools[code]; db != nil {
		return db, r.breakers[code], s, nil
	}
	dsn, err := r.dsn(s)
	if err != nil {
		return nil, nil, s, err
	}
	db, err = sql.Open("sqlserver", dsn)
	if err != nil {
		return nil, nil, s, err
	}
	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(2)
	db.SetConnMaxIdleTime(5 * time.Minute)
	db.SetConnMaxLifetime(30 * time.Minute)
	cb = gobreaker.NewCircuitBreaker[any](gobreaker.Settings{
		Name:    code,
		Timeout: 60 * time.Second, // tiempo en abierto antes de reintentar
		ReadyToTrip: func(c gobreaker.Counts) bool {
			return c.ConsecutiveFailures >= 3
		},
		// Un error de la consulta (SQL inválido, datos) no indica que la sede esté caída.
		IsSuccessful: func(err error) bool { return err == nil || errors.Is(err, context.Canceled) || !isConnError(err) },
	})
	r.pools[code], r.breakers[code] = db, cb
	return db, cb, s, nil
}

// Do ejecuta fn con el pool de la sede, a través de su circuit breaker.
func (r *Registry) Do(ctx context.Context, code string, fn func(ctx context.Context, db *sql.DB) error) error {
	db, cb, _, err := r.conn(code)
	if err != nil {
		return err
	}
	_, err = cb.Execute(func() (any, error) { return nil, fn(ctx, db) })
	return err
}

func isConnError(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	msg := strings.ToLower(err.Error())
	for _, s := range []string{"dial", "connection", "i/o timeout", "login error", "network", "tls", "eof", "refused"} {
		if strings.Contains(msg, s) {
			return true
		}
	}
	return false
}

func (r *Registry) Close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, db := range r.pools {
		db.Close()
	}
}

func sortByName(s []Estado) {
	sort.SliceStable(s, func(i, j int) bool { return s[i].orden < s[j].orden })
}

// Get devuelve una sede por código.
func (r *Registry) Get(code string) (Sede, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	s, ok := r.sedes[code]
	return s, ok
}
