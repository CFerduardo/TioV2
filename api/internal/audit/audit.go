// Package audit escribe la bitácora de auditoría. Los datos del usuario vienen de la sesión,
// nunca del cliente.
package audit

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"tio/internal/db/dbq"
)

type Entry struct {
	UsuarioID *int64
	Usuario   string
	Modulo    string
	Accion    string
	Detalle   map[string]any
	IP        string
}

type Log struct {
	q *dbq.Queries
}

func New(pool *pgxpool.Pool) *Log { return &Log{q: dbq.New(pool)} }

// Record guarda la entrada. Un fallo de auditoría se registra en el log del servidor pero no
// interrumpe la operación del usuario.
func (l *Log) Record(ctx context.Context, e Entry) {
	detalle := []byte("{}")
	if len(e.Detalle) > 0 {
		if b, err := json.Marshal(e.Detalle); err == nil {
			detalle = b
		}
	}
	// La auditoría no debe cancelarse si el cliente cierra la conexión.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	err := l.q.RegistrarAuditoria(ctx, dbq.RegistrarAuditoriaParams{
		UsuarioID: e.UsuarioID, Usuario: e.Usuario, Modulo: e.Modulo, Accion: e.Accion, Detalle: detalle, Ip: e.IP,
	})
	if err != nil {
		slog.Error("no se pudo registrar auditoría", "err", err, "modulo", e.Modulo, "accion", e.Accion)
	}
}

type Item struct {
	ID       int64           `json:"id"`
	Usuario  string          `json:"usuario"`
	Modulo   string          `json:"modulo"`
	Accion   string          `json:"accion"`
	Detalle  json.RawMessage `json:"detalle"`
	IP       string          `json:"ip"`
	CreadoEn time.Time       `json:"creadoEn"`
}

func (l *Log) List(ctx context.Context, antesDe *int64, modulo *string, limite int32) ([]Item, error) {
	rows, err := l.q.ListarAuditoria(ctx, dbq.ListarAuditoriaParams{AntesDe: antesDe, Modulo: modulo, Limite: limite})
	if err != nil {
		return nil, err
	}
	out := make([]Item, 0, len(rows))
	for _, r := range rows {
		out = append(out, Item{ID: r.ID, Usuario: r.Usuario, Modulo: r.Modulo, Accion: r.Accion, Detalle: r.Detalle, IP: r.Ip, CreadoEn: r.CreadoEn})
	}
	return out, nil
}
