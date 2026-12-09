package carga

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"tio/internal/audit"
	"tio/internal/auth"
	"tio/internal/sedes"
)

type Fila struct {
	Tipo           string     `json:"tipo"`
	Sede           string     `json:"sede"`
	Nombre         string     `json:"nombre"`
	Fecha          string     `json:"fecha" format:"date"`
	Estado         string     `json:"estado" enum:"pendiente,en_curso,lista,abandonada"`
	Intentos       int        `json:"intentos"`
	Filas          int        `json:"filas"`
	Error          string     `json:"error"`
	ProximoIntento time.Time  `json:"proximoIntento"`
	TerminadaEn    *time.Time `json:"terminadaEn"`
}

type EstadoCargas struct {
	Fecha     string   `json:"fecha" format:"date" doc:"Día de los datos diarios mostrados"`
	Hora      string   `json:"hora" doc:"Hora local de la carga nocturna"`
	Activa    bool     `json:"activa"`
	Tipos     []string `json:"tipos"`
	Del       []Fila   `json:"del" doc:"Cargas del día (diarias de esa fecha y fotos tomadas la noche siguiente)"`
	Atrasadas []Fila   `json:"atrasadas" doc:"Cargas de otros días que todavía no están listas"`
}

type estadoInput struct {
	Fecha string `query:"fecha" format:"date" doc:"Día a revisar; por defecto, ayer"`
}

type estadoOutput struct{ Body *EstadoCargas }

type reintentarInput struct {
	Body struct {
		Tipo  string `json:"tipo,omitempty"`
		Sede  string `json:"sede,omitempty"`
		Fecha string `json:"fecha,omitempty" format:"date"`
	}
}

type reintentarOutput struct {
	Body struct {
		Reprogramadas int `json:"reprogramadas"`
	}
}

type encolarInput struct {
	Body struct {
		Tipos []string `json:"tipos,omitempty" doc:"Vacío = todos"`
		Sedes []string `json:"sedes,omitempty" doc:"Vacío = todas las que aplican"`
		Desde string   `json:"desde" format:"date"`
		Hasta string   `json:"hasta" format:"date"`
	}
}

func Register(api huma.API, g *auth.Guard, s *Servicio, reg *sedes.Registry, log *audit.Log) {
	huma.Register(api, huma.Operation{
		OperationID: "estado-cargas", Method: http.MethodGet, Path: "/api/cargas",
		Summary: "Estado de la carga nocturna", Tags: []string{"Cargas"}, Middlewares: g.Require("sedes.ver"),
	}, func(ctx context.Context, in *estadoInput) (*estadoOutput, error) {
		f := s.Hoy().AddDate(0, 0, -1)
		if in.Fecha != "" {
			t, err := time.Parse(time.DateOnly, in.Fecha)
			if err != nil {
				return nil, huma.Error400BadRequest("Fecha inválida")
			}
			f = t
		}
		e, err := s.Estado(ctx, reg, f)
		if err != nil {
			return nil, err
		}
		return &estadoOutput{Body: e}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "reintentar-cargas", Method: http.MethodPost, Path: "/api/cargas/reintentar",
		Summary: "Reintentar ahora las cargas pendientes", Tags: []string{"Cargas"}, Middlewares: g.Require("sedes.ver"),
	}, func(ctx context.Context, in *reintentarInput) (*reintentarOutput, error) {
		var fecha *time.Time
		if in.Body.Fecha != "" {
			t, err := time.Parse(time.DateOnly, in.Body.Fecha)
			if err != nil {
				return nil, huma.Error400BadRequest("Fecha inválida")
			}
			fecha = &t
		}
		n, err := s.Reintentar(ctx, in.Body.Tipo, in.Body.Sede, fecha)
		if err != nil {
			return nil, err
		}
		log.Record(ctx, auth.FromContext(ctx).AuditEntry("cargas", "Pidió reintentar cargas pendientes",
			map[string]any{"tipo": in.Body.Tipo, "sede": in.Body.Sede, "fecha": in.Body.Fecha, "reprogramadas": n}))
		out := &reintentarOutput{}
		out.Body.Reprogramadas = n
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "encolar-cargas", Method: http.MethodPost, Path: "/api/cargas/encolar",
		Summary: "Cargar (o volver a cargar) un rango de fechas", Tags: []string{"Cargas"}, Middlewares: g.Require("admin.usuarios"),
	}, func(ctx context.Context, in *encolarInput) (*reintentarOutput, error) {
		desde, err1 := time.Parse(time.DateOnly, in.Body.Desde)
		hasta, err2 := time.Parse(time.DateOnly, in.Body.Hasta)
		if err1 != nil || err2 != nil || hasta.Before(desde) {
			return nil, huma.Error400BadRequest("Rango de fechas inválido")
		}
		if hasta.Sub(desde) > 400*24*time.Hour {
			return nil, huma.Error400BadRequest("El rango no puede superar 400 días")
		}
		if ayer := s.Hoy().AddDate(0, 0, -1); hasta.After(ayer) {
			hasta = ayer
		}
		tipos := Tipos()
		if len(in.Body.Tipos) > 0 {
			tipos = nil
			for _, t := range in.Body.Tipos {
				if _, ok := buscar(Tipo(t)); !ok {
					return nil, huma.Error400BadRequest("Tipo de carga desconocido: " + t)
				}
				tipos = append(tipos, Tipo(t))
			}
		}
		n, err := s.Encolar(ctx, tipos, in.Body.Sedes, desde, hasta, true)
		if err != nil {
			return nil, err
		}
		log.Record(ctx, auth.FromContext(ctx).AuditEntry("cargas", "Programó una carga de fechas anteriores",
			map[string]any{"desde": in.Body.Desde, "hasta": in.Body.Hasta, "tipos": in.Body.Tipos, "sedes": in.Body.Sedes, "cargas": n}))
		out := &reintentarOutput{}
		out.Body.Reprogramadas = n
		return out, nil
	})
}

// Estado devuelve las cargas de un día y las atrasadas de otros días.
func (s *Servicio) Estado(ctx context.Context, reg *sedes.Registry, fecha time.Time) (*EstadoCargas, error) {
	nombre := func(c string) string {
		if sd, ok := reg.Get(c); ok {
			return sd.Nombre
		}
		return c
	}
	scan := func(rows pgx.Rows) ([]Fila, error) {
		return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Fila, error) {
			var f Fila
			var t time.Time
			err := r.Scan(&f.Tipo, &f.Sede, &t, &f.Estado, &f.Intentos, &f.Filas, &f.Error, &f.ProximoIntento, &f.TerminadaEn)
			f.Fecha = t.Format(time.DateOnly)
			f.Nombre = nombre(f.Sede)
			return f, err
		})
	}
	const cols = `tipo, sede, fecha, estado, intentos, filas, ultimo_error, proximo_intento, terminada_en`
	rows, err := s.pool.Query(ctx, `SELECT `+cols+` FROM cargas
		WHERE (fecha = $1 AND NOT (tipo = ANY($2))) OR (fecha = $1 + 1 AND tipo = ANY($2))
		ORDER BY tipo, sede`, fecha, tiposFoto())
	if err != nil {
		return nil, err
	}
	del, err := scan(rows)
	if err != nil {
		return nil, err
	}
	rows, err = s.pool.Query(ctx, `SELECT `+cols+` FROM cargas
		WHERE estado IN ('pendiente', 'en_curso', 'abandonada') AND fecha >= $2 AND NOT ((fecha = $1 AND NOT (tipo = ANY($3))) OR (fecha = $1 + 1 AND tipo = ANY($3)))
		  AND NOT (estado = 'abandonada' AND tipo = ANY($3))
		ORDER BY fecha DESC, tipo, sede LIMIT 500`, fecha, s.Hoy().AddDate(0, 0, -60), tiposFoto())
	if err != nil {
		return nil, err
	}
	atrasadas, err := scan(rows)
	if err != nil {
		return nil, err
	}
	tipos := make([]string, 0, len(extractores))
	for _, t := range Tipos() {
		tipos = append(tipos, string(t))
	}
	return &EstadoCargas{Fecha: fecha.Format(time.DateOnly), Hora: s.cfg.Hora, Activa: s.cfg.Activa, Tipos: tipos, Del: del, Atrasadas: atrasadas}, nil
}

// SedesDe devuelve las sedes activas a las que aplica un tipo de carga.
func SedesDe(reg *sedes.Registry, t Tipo) []sedes.Sede {
	e, ok := buscar(t)
	if !ok {
		return nil
	}
	var out []sedes.Sede
	for _, s := range reg.List() {
		if s.Activa && e.aplica(s) {
			out = append(out, s)
		}
	}
	return out
}
