package costos

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"tio/internal/audit"
	"tio/internal/auth"
)

const (
	permisoPrecios = "costos.precios"
	permisoFichas  = "costos.catalogo"
	modulo         = "costos"
)

type analizarInput struct {
	Body struct {
		Archivo   string `json:"archivo" maxLength:"200"`
		Contenido string `json:"contenido" maxLength:"2000000" doc:"Texto del TXT: código, descripción, costo, precio, impuesto por línea"`
	}
}

type analizarOutput struct{ Body *Analisis }

type aplicarInput struct {
	Body struct {
		Archivo string        `json:"archivo" maxLength:"200"`
		Items   []ItemAplicar `json:"items" minItems:"1" maxItems:"5000"`
	}
}

type loteOutput struct{ Body *Lote }

type lotesInput struct {
	Limite int32 `query:"limite" minimum:"1" maximum:"100" default:"20"`
}

type lotesOutput struct{ Body []Lote }

type loteIDInput struct {
	ID int64 `path:"id"`
}

type codigosInput struct {
	Body struct {
		Codigos []string `json:"codigos" minItems:"1" maxItems:"3000"`
	}
}

type fichasOutput struct{ Body []Ficha }

type imagenesOutput struct{ Body []Imagen }

func Register(api huma.API, g *auth.Guard, s *Servicio, log *audit.Log) {
	huma.Register(api, huma.Operation{
		OperationID: "precios-analizar", Method: http.MethodPost, Path: "/api/costos/precios/analisis",
		Summary: "Valida un archivo de precios contra Central (no modifica nada)", Tags: []string{"Costos"},
		Middlewares: g.Require(permisoPrecios),
	}, func(ctx context.Context, in *analizarInput) (*analizarOutput, error) {
		a, err := s.Analizar(ctx, in.Body.Contenido)
		if err != nil {
			return nil, err
		}
		log.Record(ctx, auth.FromContext(ctx).AuditEntry(modulo, "Analizó un archivo de precios", map[string]any{
			"archivo": in.Body.Archivo, "productos": len(a.Items), "errores": len(a.Errores),
		}))
		return &analizarOutput{Body: a}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "precios-aplicar", Method: http.MethodPost, Path: "/api/costos/precios/lotes",
		Summary: "Aplica precios en Central e Importadora y registra el lote", Tags: []string{"Costos"},
		Middlewares: g.Require(permisoPrecios),
	}, func(ctx context.Context, in *aplicarInput) (*loteOutput, error) {
		p := auth.FromContext(ctx)
		l, err := s.Aplicar(ctx, in.Body.Items, in.Body.Archivo, p.ID, p.Usuario)
		if err != nil {
			return nil, err
		}
		log.Record(ctx, p.AuditEntry(modulo, "Aplicó un lote de precios", map[string]any{
			"lote": l.ID, "archivo": in.Body.Archivo, "productos": len(in.Body.Items), "servidores": l.Servidores,
		}))
		return &loteOutput{Body: l}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "precios-reintentar", Method: http.MethodPost, Path: "/api/costos/precios/lotes/{id}/reintento",
		Summary: "Reintenta un lote en los servidores donde falló", Tags: []string{"Costos"},
		Middlewares: g.Require(permisoPrecios),
	}, func(ctx context.Context, in *loteIDInput) (*loteOutput, error) {
		l, err := s.Reintentar(ctx, in.ID)
		if err != nil {
			return nil, err
		}
		log.Record(ctx, auth.FromContext(ctx).AuditEntry(modulo, "Reintentó un lote de precios", map[string]any{
			"lote": l.ID, "servidores": l.Servidores,
		}))
		return &loteOutput{Body: l}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "precios-lotes", Method: http.MethodGet, Path: "/api/costos/precios/lotes",
		Summary: "Últimos lotes de precios aplicados", Tags: []string{"Costos"},
		Middlewares: g.Require(permisoPrecios),
	}, func(ctx context.Context, in *lotesInput) (*lotesOutput, error) {
		ls, err := s.Lotes(ctx, in.Limite)
		if err != nil {
			return nil, err
		}
		return &lotesOutput{Body: ls}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "fichas-productos", Method: http.MethodPost, Path: "/api/costos/fichas",
		Summary: "Datos de Central para una lista de códigos", Tags: []string{"Costos"},
		Middlewares: g.Require(permisoFichas),
	}, func(ctx context.Context, in *codigosInput) (*fichasOutput, error) {
		fs, err := s.Fichas(ctx, in.Body.Codigos)
		if err != nil {
			return nil, err
		}
		encontrados := 0
		for _, f := range fs {
			if f.Encontrado {
				encontrados++
			}
		}
		log.Record(ctx, auth.FromContext(ctx).AuditEntry(modulo, "Consultó fichas de productos", map[string]any{
			"codigos": len(fs), "encontrados": encontrados,
		}))
		return &fichasOutput{Body: fs}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "fichas-imagenes", Method: http.MethodPost, Path: "/api/costos/fichas/imagenes",
		Summary: "Imágenes de productos de Central (hasta 40 por pedido)", Tags: []string{"Costos"},
		Middlewares: g.Require(permisoFichas),
	}, func(ctx context.Context, in *codigosInput) (*imagenesOutput, error) {
		imgs, err := s.Imagenes(ctx, in.Body.Codigos)
		if err != nil {
			return nil, err
		}
		return &imagenesOutput{Body: imgs}, nil
	})
}
