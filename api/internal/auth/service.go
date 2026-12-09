// Package auth maneja claves, sesiones de servidor y permisos.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"tio/internal/db/dbq"
)

const CookieName = "tio_sesion"

var (
	ErrCredenciales  = errors.New("usuario o clave incorrectos")
	ErrInactivo      = errors.New("el usuario está desactivado")
	ErrSinSesion     = errors.New("sesión no válida o vencida")
	ErrClaveActual   = errors.New("la clave actual no es correcta")
	ErrClaveRepetida = errors.New("la clave nueva debe ser distinta de la actual")
)

// BloqueadoError indica demasiados intentos fallidos.
type BloqueadoError struct{ Espera time.Duration }

func (e BloqueadoError) Error() string {
	min := int(e.Espera.Round(time.Minute).Minutes())
	if min < 1 {
		min = 1
	}
	return fmt.Sprintf("demasiados intentos fallidos; espere %d min", min)
}

type Rol struct {
	Codigo string `json:"codigo"`
	Nombre string `json:"nombre"`
}

// Principal es el usuario autenticado de la petición en curso.
type Principal struct {
	ID               int64
	Usuario          string
	Cedula           string
	Nombre           string
	Roles            []Rol
	Permisos         []string
	DebeCambiarClave bool
	IP               string
	tokenHash        []byte
	set              map[string]bool
}

func (p *Principal) Can(permiso string) bool { return p != nil && p.set[permiso] }

type Service struct {
	pool    *pgxpool.Pool
	q       *dbq.Queries
	ttl     time.Duration
	limiter *limiter
}

func NewService(pool *pgxpool.Pool, ttl time.Duration) *Service {
	return &Service{pool: pool, q: dbq.New(pool), ttl: ttl, limiter: newLimiter(5, 15*time.Minute)}
}

func hashToken(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

func newToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// Login valida credenciales y crea una sesión. Devuelve el token (para la cookie) y el usuario.
func (s *Service) Login(ctx context.Context, usuario, clave, ip, userAgent string) (string, *Principal, error) {
	usuario = strings.TrimSpace(usuario)
	key := ip + "|" + strings.ToLower(usuario)
	if blocked, wait := s.limiter.Blocked(key); blocked {
		return "", nil, BloqueadoError{Espera: wait}
	}

	u, err := s.q.UsuarioPorLogin(ctx, usuario)
	if errors.Is(err, pgx.ErrNoRows) {
		_, _ = VerifyPassword(clave, dummyHash)
		s.limiter.Fail(key)
		return "", nil, ErrCredenciales
	}
	if err != nil {
		return "", nil, err
	}
	ok, err := VerifyPassword(clave, u.ClaveHash)
	if err != nil {
		slog.Error("hash de clave inválido", "usuario_id", u.ID, "err", err)
	}
	if !ok {
		s.limiter.Fail(key)
		return "", nil, ErrCredenciales
	}
	if !u.Activo {
		return "", nil, ErrInactivo
	}
	s.limiter.Reset(key)

	token, err := newToken()
	if err != nil {
		return "", nil, err
	}
	th := hashToken(token)
	if len(userAgent) > 300 {
		userAgent = userAgent[:300]
	}
	if err := s.q.CrearSesion(ctx, dbq.CrearSesionParams{
		TokenHash: th, UsuarioID: u.ID, ExpiraEn: time.Now().Add(s.ttl), Ip: ip, UserAgent: userAgent,
	}); err != nil {
		return "", nil, err
	}
	_ = s.q.MarcarAcceso(ctx, u.ID)

	p, err := s.load(ctx, u.ID, th, ip)
	if err != nil {
		return "", nil, err
	}
	return token, p, nil
}

// Authenticate resuelve el token de la cookie. Renueva la expiración (sesión deslizante) como
// máximo una vez cada 5 minutos para no escribir en cada petición.
func (s *Service) Authenticate(ctx context.Context, token, ip string) (*Principal, error) {
	if token == "" {
		return nil, ErrSinSesion
	}
	th := hashToken(token)
	ses, err := s.q.SesionVigente(ctx, th)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrSinSesion
	}
	if err != nil {
		return nil, err
	}
	if time.Since(ses.UltimoUso) > 5*time.Minute {
		if err := s.q.ExtenderSesion(ctx, dbq.ExtenderSesionParams{TokenHash: th, ExpiraEn: time.Now().Add(s.ttl)}); err != nil {
			slog.Warn("no se pudo extender la sesión", "err", err)
		}
	}
	return s.load(ctx, ses.UsuarioID, th, ip)
}

func (s *Service) load(ctx context.Context, id int64, th []byte, ip string) (*Principal, error) {
	u, err := s.q.UsuarioPorID(ctx, id)
	if err != nil {
		return nil, err
	}
	perms, err := s.q.PermisosDeUsuario(ctx, id)
	if err != nil {
		return nil, err
	}
	rows, err := s.q.RolesDeUsuario(ctx, id)
	if err != nil {
		return nil, err
	}
	roles := make([]Rol, 0, len(rows))
	for _, r := range rows {
		roles = append(roles, Rol{Codigo: r.Codigo, Nombre: r.Nombre})
	}
	set := make(map[string]bool, len(perms))
	for _, p := range perms {
		set[p] = true
	}
	return &Principal{
		ID: u.ID, Usuario: u.Usuario, Cedula: u.Cedula, Nombre: u.Nombre, Roles: roles, Permisos: perms,
		DebeCambiarClave: u.DebeCambiarClave, IP: ip, tokenHash: th, set: set,
	}, nil
}

func (s *Service) Logout(ctx context.Context, token string) error {
	if token == "" {
		return nil
	}
	return s.q.EliminarSesion(ctx, hashToken(token))
}

// CambiarClave verifica la clave actual, guarda la nueva y cierra las demás sesiones del usuario.
func (s *Service) CambiarClave(ctx context.Context, p *Principal, actual, nueva string) error {
	u, err := s.q.UsuarioPorID(ctx, p.ID)
	if err != nil {
		return err
	}
	if ok, _ := VerifyPassword(actual, u.ClaveHash); !ok {
		return ErrClaveActual
	}
	if actual == nueva {
		return ErrClaveRepetida
	}
	if err := ValidarClaveNueva(nueva); err != nil {
		return err
	}
	hash, err := HashPassword(nueva)
	if err != nil {
		return err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	q := s.q.WithTx(tx)
	if err := q.ActualizarClave(ctx, dbq.ActualizarClaveParams{ID: p.ID, ClaveHash: hash, DebeCambiarClave: false}); err != nil {
		return err
	}
	if err := q.EliminarOtrasSesiones(ctx, dbq.EliminarOtrasSesionesParams{UsuarioID: p.ID, TokenHash: p.tokenHash}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// PurgeLoop borra sesiones vencidas periódicamente hasta que ctx termine.
func (s *Service) PurgeLoop(ctx context.Context) {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		if n, err := s.q.PurgarSesionesVencidas(ctx); err == nil && n > 0 {
			slog.Info("sesiones vencidas eliminadas", "cantidad", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
