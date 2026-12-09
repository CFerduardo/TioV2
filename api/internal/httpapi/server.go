// Package httpapi arma el router HTTP: API (Huma + OpenAPI), seguridad y la SPA.
package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"

	"tio/internal/audit"
	"tio/internal/auth"
	"tio/internal/carga"
	"tio/internal/config"
	"tio/internal/costos"
	"tio/internal/reportes"
	"tio/internal/sedes"
	"tio/internal/webui"
)

type Deps struct {
	Config   config.Config
	Pool     *pgxpool.Pool
	Auth     *auth.Service
	Audit    *audit.Log
	Sedes    *sedes.Registry
	Monitor  *sedes.Monitor
	Carga    *carga.Servicio
	Reportes *reportes.Servicio
	Costos   *costos.Servicio
}

const Version = "0.1.0"

// NewAPI registra todas las operaciones sobre un router dado. Se usa también para exportar
// el OpenAPI sin levantar el servidor.
func init() {
	// Los slices se crean siempre no nulos: en el OpenAPI los arrays no son anulables.
	huma.DefaultArrayNullable = false
}

func NewAPI(r chi.Router, d Deps) huma.API {
	cfg := huma.DefaultConfig("TIO AMMI · Operaciones", Version)
	cfg.Info.Description = "API del sistema de operaciones de TIO AMMI."
	cfg.OpenAPIPath = "/api/openapi"
	cfg.DocsPath = ""
	if d.Config.Dev {
		cfg.DocsPath = "/api/docs"
	}
	cfg.SchemasPath = "/api/schemas"
	cfg.CreateHooks = nil // sin el campo $schema en las respuestas
	cfg.Components.SecuritySchemes = map[string]*huma.SecurityScheme{
		"sesion": {Type: "apiKey", In: "cookie", Name: auth.CookieName},
	}
	api := humachi.New(r, cfg)

	guard := auth.NewGuard(api, d.Auth)
	auth.Register(api, d.Auth, guard, d.Audit, d.Config.CookieSecure)
	sedes.Register(api, guard, d.Sedes, d.Monitor)
	registerAuditoria(api, guard, d.Audit)
	carga.Register(api, guard, d.Carga, d.Sedes, d.Audit)
	reportes.Register(api, guard, d.Reportes, d.Audit)
	costos.Register(api, guard, d.Costos, d.Audit)

	huma.Register(api, huma.Operation{
		OperationID: "salud", Method: http.MethodGet, Path: "/api/salud", Summary: "Estado del servicio", Tags: []string{"Sistema"},
	}, func(ctx context.Context, _ *struct{}) (*saludOutput, error) {
		out := &saludOutput{}
		out.Body.Version = Version
		out.Body.BaseDatos = "ok"
		if d.Pool != nil {
			if err := d.Pool.Ping(ctx); err != nil {
				out.Body.BaseDatos = "error"
			}
		}
		return out, nil
	})
	return api
}

type saludOutput struct {
	Body struct {
		Version   string `json:"version"`
		BaseDatos string `json:"baseDatos"`
	}
}

type auditoriaInput struct {
	AntesDe int64  `query:"antesDe" doc:"Cursor: id de la última entrada recibida"`
	Modulo  string `query:"modulo"`
	Limite  int32  `query:"limite" minimum:"1" maximum:"200" default:"50"`
}

type auditoriaOutput struct {
	Body struct {
		Items     []audit.Item `json:"items"`
		Siguiente *int64       `json:"siguiente"`
	}
}

func registerAuditoria(api huma.API, g *auth.Guard, log *audit.Log) {
	huma.Register(api, huma.Operation{
		OperationID: "listar-auditoria", Method: http.MethodGet, Path: "/api/auditoria",
		Summary: "Bitácora de auditoría", Tags: []string{"Administración"}, Middlewares: g.Require("admin.auditoria"),
	}, func(ctx context.Context, in *auditoriaInput) (*auditoriaOutput, error) {
		var antes *int64
		if in.AntesDe > 0 {
			antes = &in.AntesDe
		}
		var modulo *string
		if in.Modulo != "" {
			modulo = &in.Modulo
		}
		items, err := log.List(ctx, antes, modulo, in.Limite)
		if err != nil {
			return nil, err
		}
		out := &auditoriaOutput{}
		out.Body.Items = items
		if len(items) == int(in.Limite) {
			out.Body.Siguiente = &items[len(items)-1].ID
		}
		return out, nil
	})
}

// NewRouter arma el handler completo con middlewares de seguridad.
func NewRouter(d Deps) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	if d.Config.TrustProxy {
		r.Use(middleware.RealIP)
	}
	r.Use(requestLog)
	r.Use(middleware.Recoverer)
	r.Use(securityHeaders(d.Config.Dev))
	r.Use(middleware.Timeout(2 * time.Minute))

	NewAPI(r, d)
	r.NotFound(func(w http.ResponseWriter, req *http.Request) {
		if strings.HasPrefix(req.URL.Path, "/api/") {
			w.Header().Set("Content-Type", "application/problem+json")
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"title":"Not Found","status":404,"detail":"Ruta no encontrada"}`))
			return
		}
		webui.Handler().ServeHTTP(w, req)
	})

	// Bloquea peticiones que cambian estado desde otro origen (CSRF), con Sec-Fetch-Site/Origin.
	return http.NewCrossOriginProtection().Handler(r)
}

func securityHeaders(dev bool) func(http.Handler) http.Handler {
	csp := strings.Join([]string{
		"default-src 'self'",
		"img-src 'self' data: blob:",
		"style-src 'self' 'unsafe-inline'",
		"script-src 'self'",
		"font-src 'self' data:",
		"connect-src 'self'",
		"frame-ancestors 'none'",
		"base-uri 'self'",
		"form-action 'self'",
	}, "; ")
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := w.Header()
			h.Set("X-Content-Type-Options", "nosniff")
			h.Set("Referrer-Policy", "same-origin")
			h.Set("X-Frame-Options", "DENY")
			if !(dev && strings.HasPrefix(r.URL.Path, "/api/docs")) {
				h.Set("Content-Security-Policy", csp)
			}
			if strings.HasPrefix(r.URL.Path, "/api/") {
				h.Set("Cache-Control", "no-store")
			}
			next.ServeHTTP(w, r)
		})
	}
}

func requestLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		next.ServeHTTP(ww, r)
		if !strings.HasPrefix(r.URL.Path, "/api/") {
			return
		}
		slog.Info("http", "metodo", r.Method, "ruta", r.URL.Path, "estado", ww.Status(),
			"ms", time.Since(start).Milliseconds(), "id", middleware.GetReqID(r.Context()))
	})
}
