// Comando tio: servidor HTTP (API + SPA) y tareas de administración.
//
//	tio                       inicia el servidor (igual que `tio serve`)
//	tio migrate [up|down|status]
//	tio openapi               imprime la especificación OpenAPI (para generar el cliente TS)
//	tio usuarios crear-admin -usuario admin -nombre "..." -cedula V123
//	tio usuarios importar-legacy [-sobrescribir]
//	tio cargas encolar -desde 2026-01-01 -hasta 2026-01-31 [-tipos ventas,pos] [-sedes CATIA]
//	tio cargas ejecutar        procesa ahora las cargas pendientes y termina
package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"math/big"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata" // zona America/Caracas aunque el sistema no traiga la base de zonas

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"tio/internal/audit"
	"tio/internal/auth"
	"tio/internal/carga"
	"tio/internal/config"
	"tio/internal/costos"
	"tio/internal/db"
	"tio/internal/db/dbq"
	"tio/internal/httpapi"
	"tio/internal/reportes"
	"tio/internal/sedes"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	cmd := "serve"
	if len(args) > 0 {
		cmd, args = args[0], args[1:]
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	setupLogger(cfg.Dev)

	switch cmd {
	case "serve":
		return serve(cfg)
	case "migrate":
		action := "up"
		if len(args) > 0 {
			action = args[0]
		}
		if action == "up" {
			if creada, err := db.EnsureDatabase(context.Background(), cfg.DatabaseURL); err != nil {
				return err
			} else if creada {
				fmt.Println("base de datos creada:", redactar(cfg.DatabaseURL))
			}
		}
		return withPool(cfg, func(ctx context.Context, q *dbq.Queries, d deps) error {
			if err := db.Migrate(ctx, d.pool, action); err != nil {
				return err
			}
			fmt.Println("migraciones:", action, "ok")
			return nil
		})
	case "openapi":
		r := chi.NewRouter()
		api := httpapi.NewAPI(r, httpapi.Deps{Config: cfg, Auth: auth.NewService(nil, cfg.SessionTTL)})
		b, err := json.MarshalIndent(api.OpenAPI(), "", "  ")
		if err != nil {
			return err
		}
		fmt.Println(string(b))
		return nil
	case "usuarios":
		if len(args) == 0 {
			return errors.New("uso: tio usuarios crear|crear-admin|importar-legacy")
		}
		switch args[0] {
		case "crear":
			return crearUsuario(cfg, args[1:])
		case "crear-admin":
			return crearAdmin(cfg, args[1:])
		case "importar-legacy":
			return importarLegacy(cfg, args[1:])
		}
		return fmt.Errorf("subcomando desconocido: usuarios %s", args[0])
	case "cargas":
		return cargas(cfg, args)
	default:
		return fmt.Errorf("comando desconocido: %s", cmd)
	}
}

func setupLogger(dev bool) {
	var h slog.Handler = slog.NewJSONHandler(os.Stdout, nil)
	if dev {
		h = slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug})
	}
	slog.SetDefault(slog.New(h))
}

func serve(cfg config.Config) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if cfg.AutoMigrate {
		if creada, err := db.EnsureDatabase(ctx, cfg.DatabaseURL); err != nil {
			return err
		} else if creada {
			slog.Info("base de datos creada", "url", redactar(cfg.DatabaseURL))
		}
	}
	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if cfg.AutoMigrate {
		if err := db.Migrate(ctx, pool, "up"); err != nil {
			return fmt.Errorf("migraciones: %w", err)
		}
	}

	authSvc := auth.NewService(pool, cfg.SessionTTL)
	go authSvc.PurgeLoop(ctx)

	reg := sedes.NewRegistry(pool, cfg)
	if err := reg.Load(ctx); err != nil {
		return fmt.Errorf("cargando sedes: %w", err)
	}
	defer reg.Close()

	cargaSvc, err := nuevaCarga(pool, reg, cfg)
	if err != nil {
		return err
	}
	go cargaSvc.Run(ctx)

	var legacy *pgxpool.Pool
	if cfg.LegacyDatabaseURL != "" {
		if legacy, err = pgxpool.New(ctx, cfg.LegacyDatabaseURL); err != nil {
			return fmt.Errorf("TIO_LEGACY_DATABASE_URL: %w", err)
		}
		defer legacy.Close()
	}

	handler := httpapi.NewRouter(httpapi.Deps{
		Config: cfg, Pool: pool, Auth: authSvc, Audit: audit.New(pool), Sedes: reg, Monitor: sedes.NewMonitor(reg),
		Carga: cargaSvc, Reportes: reportes.New(pool, reg, legacy, cargaSvc.Hoy), Costos: costos.New(pool, reg),
	})
	srv := &http.Server{
		Addr: cfg.Addr, Handler: handler,
		ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 2 * time.Minute, WriteTimeout: 5 * time.Minute, IdleTimeout: 2 * time.Minute,
	}

	errCh := make(chan error, 1)
	go func() {
		slog.Info("servidor iniciado", "addr", cfg.Addr, "dev", cfg.Dev)
		errCh <- srv.ListenAndServe()
	}()
	select {
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		slog.Info("cerrando servidor")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	}
	return nil
}

type deps struct{ pool *pgxpool.Pool }

func withPool(cfg config.Config, fn func(ctx context.Context, q *dbq.Queries, d deps) error) error {
	ctx := context.Background()
	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	return fn(ctx, dbq.New(pool), deps{pool: pool})
}

func crearAdmin(cfg config.Config, args []string) error {
	fs := flag.NewFlagSet("crear-admin", flag.ExitOnError)
	usuario := fs.String("usuario", "admin", "nombre de usuario")
	nombre := fs.String("nombre", "Administrador", "nombre completo")
	cedula := fs.String("cedula", "", "cédula (obligatoria)")
	_ = fs.Parse(args)
	if *cedula == "" {
		return errors.New("-cedula es obligatoria")
	}
	clave := os.Getenv("TIO_ADMIN_CLAVE")
	generada := clave == ""
	if generada {
		clave = randomPassword(16)
	} else if err := auth.ValidarClaveNueva(clave); err != nil {
		return err
	}
	return withPool(cfg, func(ctx context.Context, q *dbq.Queries, d deps) error {
		if err := db.Migrate(ctx, d.pool, "up"); err != nil {
			return err
		}
		hash, err := auth.HashPassword(clave)
		if err != nil {
			return err
		}
		id, err := q.GuardarUsuario(ctx, dbq.GuardarUsuarioParams{Usuario: *usuario, Cedula: *cedula, Nombre: *nombre, ClaveHash: hash, DebeCambiarClave: true})
		if err != nil {
			return err
		}
		if _, err := q.AsignarRol(ctx, dbq.AsignarRolParams{UsuarioID: id, Rol: "tecnologia"}); err != nil {
			return err
		}
		fmt.Printf("usuario %q listo (rol Tecnología). Deberá cambiar la clave al entrar.\n", *usuario)
		if generada {
			fmt.Printf("clave temporal: %s\n", clave)
		}
		return nil
	})
}

// crearUsuario crea (o actualiza, por cédula) un usuario con uno de los roles existentes. La clave
// sale de TIO_USUARIO_CLAVE o se genera; con -sin-cambio no se exige cambiarla al entrar (pruebas).
func crearUsuario(cfg config.Config, args []string) error {
	fs := flag.NewFlagSet("crear", flag.ExitOnError)
	usuario := fs.String("usuario", "", "nombre de usuario (obligatorio)")
	nombre := fs.String("nombre", "", "nombre completo (obligatorio)")
	cedula := fs.String("cedula", "", "cédula (obligatoria)")
	rol := fs.String("rol", "", "código del rol: tecnologia, inventario, costo, reposicion, ventas, gerencia, tributos")
	sinCambio := fs.Bool("sin-cambio", false, "no exigir cambio de clave en el primer ingreso")
	_ = fs.Parse(args)
	if *usuario == "" || *nombre == "" || *cedula == "" || *rol == "" {
		return errors.New("-usuario, -nombre, -cedula y -rol son obligatorios")
	}
	clave := os.Getenv("TIO_USUARIO_CLAVE")
	generada := clave == ""
	if generada {
		clave = randomPassword(16)
	} else if err := auth.ValidarClaveNueva(clave); err != nil {
		return err
	}
	return withPool(cfg, func(ctx context.Context, q *dbq.Queries, d deps) error {
		if err := db.Migrate(ctx, d.pool, "up"); err != nil {
			return err
		}
		hash, err := auth.HashPassword(clave)
		if err != nil {
			return err
		}
		tx, err := d.pool.Begin(ctx)
		if err != nil {
			return err
		}
		defer tx.Rollback(ctx) //nolint:errcheck
		qt := q.WithTx(tx)
		id, err := qt.GuardarUsuario(ctx, dbq.GuardarUsuarioParams{Usuario: *usuario, Cedula: *cedula, Nombre: *nombre, ClaveHash: hash, DebeCambiarClave: !*sinCambio})
		if err != nil {
			return err
		}
		// Un usuario de departamento tiene un solo rol: se reemplazan los que tuviera.
		if _, err := tx.Exec(ctx, "DELETE FROM usuario_roles WHERE usuario_id = $1", id); err != nil {
			return err
		}
		n, err := qt.AsignarRol(ctx, dbq.AsignarRolParams{UsuarioID: id, Rol: *rol})
		if err != nil {
			return err
		}
		if n == 0 {
			return fmt.Errorf("el rol %q no existe", *rol)
		}
		if err := tx.Commit(ctx); err != nil {
			return err
		}
		fmt.Printf("usuario %q listo (rol %s).\n", *usuario, *rol)
		if generada {
			fmt.Printf("clave temporal: %s\n", clave)
		}
		return nil
	})
}

// importarLegacy copia los usuarios del Postgres del sistema Flask. Las claves estaban en texto
// plano: se guardan con hash y cada usuario deberá cambiarla en su primer ingreso.
func importarLegacy(cfg config.Config, args []string) error {
	fs := flag.NewFlagSet("importar-legacy", flag.ExitOnError)
	sobrescribir := fs.Bool("sobrescribir", false, "reemplaza usuarios ya importados (pierde claves cambiadas)")
	_ = fs.Parse(args)
	if cfg.LegacyDatabaseURL == "" {
		return errors.New("defina TIO_LEGACY_DATABASE_URL (Postgres del sistema anterior)")
	}
	ctx := context.Background()
	legacy, err := pgx.Connect(ctx, cfg.LegacyDatabaseURL)
	if err != nil {
		return fmt.Errorf("conectando al sistema anterior: %w", err)
	}
	defer legacy.Close(ctx)

	rows, err := legacy.Query(ctx, `SELECT cedula, usuario, password, departamento, COALESCE(descripcion, '') FROM usuarios ORDER BY usuario`)
	if err != nil {
		return err
	}
	type legacyUser struct{ cedula, usuario, clave, depto, desc string }
	var users []legacyUser
	for rows.Next() {
		var u legacyUser
		if err := rows.Scan(&u.cedula, &u.usuario, &u.clave, &u.depto, &u.desc); err != nil {
			return err
		}
		users = append(users, u)
	}
	if err := rows.Err(); err != nil {
		return err
	}

	return withPool(cfg, func(ctx context.Context, q *dbq.Queries, d deps) error {
		if err := db.Migrate(ctx, d.pool, "up"); err != nil {
			return err
		}
		var creados, omitidos int
		for _, u := range users {
			cedula := strings.TrimSpace(u.cedula)
			if existe, err := q.ExisteCedula(ctx, cedula); err != nil {
				return err
			} else if existe && !*sobrescribir {
				omitidos++
				continue
			}
			if strings.TrimSpace(u.clave) == "" {
				fmt.Printf("  omitido %s: sin clave\n", u.usuario)
				omitidos++
				continue
			}
			hash, err := auth.HashPassword(u.clave)
			if err != nil {
				return err
			}
			nombre := strings.TrimSpace(u.desc)
			if nombre == "" {
				nombre = u.usuario
			}
			id, err := q.GuardarUsuario(ctx, dbq.GuardarUsuarioParams{
				Usuario: strings.TrimSpace(u.usuario), Cedula: cedula, Nombre: nombre, ClaveHash: hash, DebeCambiarClave: true,
			})
			if err != nil {
				return fmt.Errorf("usuario %s: %w", u.usuario, err)
			}
			rol := strings.ToLower(strings.TrimSpace(u.depto))
			if n, err := q.AsignarRol(ctx, dbq.AsignarRolParams{UsuarioID: id, Rol: rol}); err != nil {
				return err
			} else if n == 0 {
				fmt.Printf("  %s: el departamento %q no corresponde a ningún rol; quedó sin permisos\n", u.usuario, u.depto)
			}
			creados++
		}
		fmt.Printf("importación terminada: %d importados, %d omitidos\n", creados, omitidos)
		return nil
	})
}

func randomPassword(n int) string {
	const alphabet = "abcdefghijkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	b := make([]byte, n)
	for i := range b {
		k, _ := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
		b[i] = alphabet[k.Int64()]
	}
	return string(b)
}

func nuevaCarga(pool *pgxpool.Pool, reg *sedes.Registry, cfg config.Config) (*carga.Servicio, error) {
	zona, err := time.LoadLocation(cfg.Carga.Zona)
	if err != nil {
		return nil, fmt.Errorf("TIO_CARGA_ZONA: %w", err)
	}
	return carga.New(pool, reg, carga.Config{
		Activa: cfg.Carga.Activa, Hora: cfg.Carga.Hora, Zona: zona, Concurrencia: cfg.Carga.Concurrencia,
		RetomaDias: cfg.Carga.RetomaDias, AbandonarDias: cfg.Carga.AbandonarDias,
	}), nil
}

// cargas: programar fechas anteriores (por ejemplo, la carga inicial) y procesarlas desde la consola.
func cargas(cfg config.Config, args []string) error {
	if len(args) == 0 {
		return errors.New("uso: tio cargas encolar|ejecutar")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	reg := sedes.NewRegistry(pool, cfg)
	if err := reg.Load(ctx); err != nil {
		return err
	}
	defer reg.Close()
	svc, err := nuevaCarga(pool, reg, cfg)
	if err != nil {
		return err
	}

	switch args[0] {
	case "encolar":
		fs := flag.NewFlagSet("encolar", flag.ExitOnError)
		desde := fs.String("desde", "", "primer día (AAAA-MM-DD)")
		hasta := fs.String("hasta", "", "último día (AAAA-MM-DD); por defecto, ayer")
		tiposF := fs.String("tipos", "", "tipos separados por coma (vacío = todos): "+strings.Join(nombresTipos(), ","))
		sedesF := fs.String("sedes", "", "códigos de sede separados por coma (vacío = todas)")
		rehacer := fs.Bool("rehacer", false, "vuelve a cargar también lo que ya está listo")
		_ = fs.Parse(args[1:])
		d, err := time.Parse(time.DateOnly, *desde)
		if err != nil {
			return errors.New("-desde es obligatorio (AAAA-MM-DD)")
		}
		h := svc.Hoy().AddDate(0, 0, -1)
		if *hasta != "" {
			if h, err = time.Parse(time.DateOnly, *hasta); err != nil {
				return errors.New("-hasta inválido")
			}
		}
		var tipos []carga.Tipo
		for _, t := range partir(*tiposF) {
			tipos = append(tipos, carga.Tipo(t))
		}
		if len(tipos) == 0 {
			tipos = carga.Tipos()
		}
		n, err := svc.Encolar(ctx, tipos, partir(*sedesF), d, h, *rehacer)
		if err != nil {
			return err
		}
		fmt.Printf("%d cargas programadas. El servidor las procesa solo, o ejecute: tio cargas ejecutar\n", n)
		return nil
	case "ejecutar":
		total := 0
		for ctx.Err() == nil {
			n, err := svc.ProcesarLote(ctx)
			if err != nil {
				return err
			}
			if n == 0 {
				break
			}
			total += n
		}
		fmt.Printf("%d cargas procesadas (las fallidas quedan pendientes para reintento).\n", total)
		return nil
	}
	return fmt.Errorf("subcomando desconocido: cargas %s", args[0])
}

func nombresTipos() []string {
	var out []string
	for _, t := range carga.Tipos() {
		out = append(out, string(t))
	}
	return out
}

func partir(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// redactar quita la clave de una URL de conexión para poder mostrarla en logs.
func redactar(u string) string {
	p, err := url.Parse(u)
	if err != nil {
		return "(url inválida)"
	}
	return p.Redacted()
}
