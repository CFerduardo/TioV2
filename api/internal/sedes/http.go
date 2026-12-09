package sedes

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"tio/internal/auth"
)

type listOutput struct {
	Body []Sede
}

type estadoInput struct {
	Refrescar bool `query:"refrescar" doc:"Ignora el resultado guardado y revisa de nuevo"`
}

type estadoOutput struct {
	Body *Resumen
}

func Register(api huma.API, g *auth.Guard, reg *Registry, mon *Monitor) {
	huma.Register(api, huma.Operation{
		OperationID: "listar-sedes", Method: http.MethodGet, Path: "/api/sedes",
		Summary: "Sedes registradas", Tags: []string{"Sedes"}, Middlewares: g.Require("sedes.ver"),
	}, func(ctx context.Context, _ *struct{}) (*listOutput, error) {
		return &listOutput{Body: reg.List()}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "estado-sedes", Method: http.MethodGet, Path: "/api/sedes/estado",
		Summary: "Conectividad de las sedes", Tags: []string{"Sedes"}, Middlewares: g.Require("sedes.ver"),
	}, func(ctx context.Context, in *estadoInput) (*estadoOutput, error) {
		r, err := mon.Estado(ctx, in.Refrescar)
		if err != nil {
			return nil, err
		}
		return &estadoOutput{Body: r}, nil
	})
}
