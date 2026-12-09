package auth

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"tio/internal/audit"
)

type ctxKey struct{}

// FromContext devuelve el usuario autenticado que puso el middleware, o nil.
func FromContext(ctx context.Context) *Principal {
	p, _ := ctx.Value(ctxKey{}).(*Principal)
	return p
}

// AuditEntry arma una entrada de auditoría con los datos del usuario de la sesión.
func (p *Principal) AuditEntry(modulo, accion string, detalle map[string]any) audit.Entry {
	return audit.Entry{UsuarioID: &p.ID, Usuario: p.Usuario, Modulo: modulo, Accion: accion, Detalle: detalle, IP: p.IP}
}

// ClientIP extrae la IP del cliente (RemoteAddr ya viene corregido por RealIP si hay proxy de confianza).
func ClientIP(ctx huma.Context) string {
	host, _, err := net.SplitHostPort(ctx.RemoteAddr())
	if err != nil {
		return ctx.RemoteAddr()
	}
	return host
}

// Guard crea middlewares de Huma que exigen sesión y permisos.
type Guard struct {
	api huma.API
	svc *Service
}

func NewGuard(api huma.API, svc *Service) *Guard { return &Guard{api: api, svc: svc} }

// Require exige sesión válida, clave ya cambiada y todos los permisos indicados.
func (g *Guard) Require(perms ...string) huma.Middlewares {
	return huma.Middlewares{g.middleware(false, perms)}
}

// Session exige solo una sesión válida, aunque la clave esté pendiente de cambio.
func (g *Guard) Session() huma.Middlewares {
	return huma.Middlewares{g.middleware(true, nil)}
}

func (g *Guard) middleware(allowPending bool, perms []string) func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		token := ""
		if c, err := huma.ReadCookie(ctx, CookieName); err == nil {
			token = c.Value
		}
		p, err := g.svc.Authenticate(ctx.Context(), token, ClientIP(ctx))
		if err != nil {
			if errors.Is(err, ErrSinSesion) {
				_ = huma.WriteErr(g.api, ctx, http.StatusUnauthorized, "Inicie sesión para continuar")
				return
			}
			slog.Error("error autenticando", "err", err)
			_ = huma.WriteErr(g.api, ctx, http.StatusInternalServerError, "Error interno al validar la sesión")
			return
		}
		if p.DebeCambiarClave && !allowPending {
			_ = huma.WriteErr(g.api, ctx, http.StatusForbidden, "Debe cambiar su clave antes de continuar")
			return
		}
		for _, perm := range perms {
			if !p.Can(perm) {
				_ = huma.WriteErr(g.api, ctx, http.StatusForbidden, "No tiene permiso para esta acción")
				return
			}
		}
		next(huma.WithValue(ctx, ctxKey{}, p))
	}
}

// ---- Endpoints --------------------------------------------------------------------------------

type Me struct {
	ID               int64    `json:"id"`
	Usuario          string   `json:"usuario"`
	Nombre           string   `json:"nombre"`
	Cedula           string   `json:"cedula"`
	Roles            []Rol    `json:"roles"`
	Permisos         []string `json:"permisos"`
	DebeCambiarClave bool     `json:"debeCambiarClave"`
}

func toMe(p *Principal) Me {
	return Me{ID: p.ID, Usuario: p.Usuario, Nombre: p.Nombre, Cedula: p.Cedula, Roles: p.Roles, Permisos: p.Permisos, DebeCambiarClave: p.DebeCambiarClave}
}

type loginInput struct {
	UserAgent string `header:"User-Agent"`
	Body      struct {
		Usuario string `json:"usuario" minLength:"1" maxLength:"100"`
		Clave   string `json:"clave" minLength:"1" maxLength:"128"`
	}
	ip string
}

func (i *loginInput) Resolve(ctx huma.Context) []error {
	i.ip = ClientIP(ctx)
	return nil
}

type meOutput struct {
	SetCookie http.Cookie `header:"Set-Cookie"`
	Body      Me
}

type logoutInput struct {
	Cookie string `cookie:"tio_sesion"`
}

type logoutOutput struct {
	SetCookie http.Cookie `header:"Set-Cookie"`
}

type meOnly struct{ Body Me }

type claveInput struct {
	Body struct {
		Actual string `json:"actual" minLength:"1" maxLength:"128"`
		Nueva  string `json:"nueva" minLength:"10" maxLength:"128"`
	}
}

// Register expone login, logout, sesión actual y cambio de clave.
func Register(api huma.API, svc *Service, g *Guard, log *audit.Log, cookieSecure bool) {
	cookie := func(value string, maxAge int) http.Cookie {
		return http.Cookie{Name: CookieName, Value: value, Path: "/", HttpOnly: true, Secure: cookieSecure, SameSite: http.SameSiteLaxMode, MaxAge: maxAge}
	}

	huma.Register(api, huma.Operation{
		OperationID: "login", Method: http.MethodPost, Path: "/api/auth/login",
		Summary: "Iniciar sesión", Tags: []string{"Autenticación"},
	}, func(ctx context.Context, in *loginInput) (*meOutput, error) {
		token, p, err := svc.Login(ctx, in.Body.Usuario, in.Body.Clave, in.ip, in.UserAgent)
		var blocked BloqueadoError
		switch {
		case err == nil:
		case errors.Is(err, ErrCredenciales):
			log.Record(ctx, audit.Entry{Usuario: in.Body.Usuario, Modulo: "auth", Accion: "Intento de inicio de sesión fallido", IP: in.ip})
			return nil, huma.Error401Unauthorized(err.Error())
		case errors.Is(err, ErrInactivo):
			return nil, huma.Error403Forbidden(err.Error())
		case errors.As(err, &blocked):
			return nil, huma.Error429TooManyRequests(blocked.Error())
		default:
			slog.Error("error en login", "err", err)
			return nil, huma.Error500InternalServerError("No se pudo iniciar sesión")
		}
		log.Record(ctx, p.AuditEntry("auth", "Inició sesión", nil))
		return &meOutput{SetCookie: cookie(token, int(svc.ttl.Seconds())), Body: toMe(p)}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "logout", Method: http.MethodPost, Path: "/api/auth/logout",
		Summary: "Cerrar sesión", Tags: []string{"Autenticación"}, DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *logoutInput) (*logoutOutput, error) {
		if p, err := svc.Authenticate(ctx, in.Cookie, ""); err == nil {
			log.Record(ctx, p.AuditEntry("auth", "Cerró sesión", nil))
		}
		if err := svc.Logout(ctx, in.Cookie); err != nil {
			slog.Error("error cerrando sesión", "err", err)
		}
		return &logoutOutput{SetCookie: cookie("", -1)}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "me", Method: http.MethodGet, Path: "/api/me",
		Summary: "Usuario de la sesión actual", Tags: []string{"Autenticación"}, Middlewares: g.Session(),
	}, func(ctx context.Context, _ *struct{}) (*meOnly, error) {
		return &meOnly{Body: toMe(FromContext(ctx))}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "cambiar-clave", Method: http.MethodPost, Path: "/api/me/clave",
		Summary: "Cambiar mi clave", Tags: []string{"Autenticación"}, Middlewares: g.Session(),
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *claveInput) (*struct{}, error) {
		p := FromContext(ctx)
		err := svc.CambiarClave(ctx, p, in.Body.Actual, in.Body.Nueva)
		switch {
		case err == nil:
			log.Record(ctx, p.AuditEntry("auth", "Cambió su clave", nil))
			return nil, nil
		case errors.Is(err, ErrClaveActual), errors.Is(err, ErrClaveRepetida):
			return nil, huma.Error422UnprocessableEntity(err.Error())
		default:
			if verr := ValidarClaveNueva(in.Body.Nueva); verr != nil {
				return nil, huma.Error422UnprocessableEntity(verr.Error())
			}
			slog.Error("error cambiando clave", "err", err)
			return nil, huma.Error500InternalServerError("No se pudo cambiar la clave")
		}
	})
}
