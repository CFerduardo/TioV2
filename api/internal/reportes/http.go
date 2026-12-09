package reportes

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"tio/internal/audit"
	"tio/internal/auth"
	"tio/internal/carga"
)

type rangoInput struct {
	Desde string `query:"desde" format:"date" required:"true"`
	Hasta string `query:"hasta" format:"date" required:"true"`
}

type ventasInput struct {
	Desde  string `query:"desde" format:"date" required:"true"`
	Hasta  string `query:"hasta" format:"date" required:"true"`
	Sede   string `query:"sede" doc:"Vacío = todas las tiendas de consolidados"`
	Moneda string `query:"moneda" enum:"USD,VES" default:"USD"`
}

type posInput struct {
	Desde  string `query:"desde" format:"date" required:"true"`
	Hasta  string `query:"hasta" format:"date" required:"true"`
	Moneda string `query:"moneda" enum:"USD,VES" default:"USD"`
}

type sedeRangoInput struct {
	Desde string `query:"desde" format:"date" required:"true"`
	Hasta string `query:"hasta" format:"date" required:"true"`
	Sede  string `query:"sede"`
}

type stockInput struct {
	Sede         string `query:"sede" required:"true"`
	Departamento string `query:"departamento"`
}

type recepcionesInput struct {
	Origen string `path:"origen" enum:"yaguara,tiendas"`
	Desde  string `query:"desde" format:"date" required:"true"`
	Hasta  string `query:"hasta" format:"date" required:"true"`
}

type SedeOpcion struct {
	Codigo         string `json:"codigo"`
	Nombre         string `json:"nombre"`
	Tipo           string `json:"tipo"`
	EnConsolidados bool   `json:"enConsolidados"`
}

type sedesInput struct {
	Tipo string `query:"tipo" enum:"productos,ventas,pos,cashea,tributos,movimientos,stock" required:"true"`
}

type sedesOutput struct{ Body []SedeOpcion }

type listaOutput struct{ Body []string }

// operacion registra un reporte con su permiso y deja constancia en la auditoría.
func operacion[I any](api huma.API, g *auth.Guard, log *audit.Log, id, path, resumen, permiso, modulo string,
	fn func(ctx context.Context, in *I) (*Tabla, error), detalle func(in *I) map[string]any) {
	huma.Register(api, huma.Operation{
		OperationID: id, Method: http.MethodGet, Path: path, Summary: resumen, Tags: []string{"Reportes"},
		Middlewares: g.Require(permiso),
	}, func(ctx context.Context, in *I) (*tablaOutput, error) {
		t, err := fn(ctx, in)
		if err != nil {
			return nil, err
		}
		log.Record(ctx, auth.FromContext(ctx).AuditEntry(modulo, "Consultó "+resumen, detalle(in)))
		return &tablaOutput{Body: t}, nil
	})
}

func Register(api huma.API, g *auth.Guard, s *Servicio, log *audit.Log) {
	operacion(api, g, log, "reporte-ventas-detalladas", "/api/reportes/ventas/detalladas", "ventas detalladas", "ventas.detalladas", "ventas",
		func(ctx context.Context, in *ventasInput) (*Tabla, error) {
			return s.VentasDetalladas(ctx, in.Sede, in.Desde, in.Hasta, in.Moneda)
		}, func(in *ventasInput) map[string]any {
			return map[string]any{"sede": in.Sede, "desde": in.Desde, "hasta": in.Hasta, "moneda": in.Moneda}
		})
	operacion(api, g, log, "reporte-pos", "/api/reportes/ventas/pos", "efectividad POS", "ventas.pos", "ventas",
		func(ctx context.Context, in *posInput) (*Tabla, error) {
			return s.EfectividadPOS(ctx, in.Desde, in.Hasta, in.Moneda)
		}, func(in *posInput) map[string]any {
			return map[string]any{"desde": in.Desde, "hasta": in.Hasta, "moneda": in.Moneda}
		})
	operacion(api, g, log, "reporte-cashea", "/api/reportes/ventas/cashea", "pagos Cashea", "ventas.cashea", "ventas",
		func(ctx context.Context, in *sedeRangoInput) (*Tabla, error) {
			return s.Cashea(ctx, in.Sede, in.Desde, in.Hasta)
		}, detalleSede)
	operacion(api, g, log, "reporte-tributos", "/api/reportes/tributos/cierres", "cierres tributarios", "tributos.cierres", "tributos",
		func(ctx context.Context, in *rangoInput) (*Tabla, error) {
			return s.CierresTributarios(ctx, in.Desde, in.Hasta)
		}, func(in *rangoInput) map[string]any { return map[string]any{"desde": in.Desde, "hasta": in.Hasta} })
	operacion(api, g, log, "reporte-existencias", "/api/reportes/inventario/existencias", "inventario por tienda", "inventario.existencias", "inventario",
		func(ctx context.Context, in *sedeRangoInput) (*Tabla, error) {
			return s.Existencias(ctx, in.Sede, in.Desde, in.Hasta)
		}, detalleSede)
	operacion(api, g, log, "reporte-reposicion", "/api/reportes/inventario/reposicion", "sugerido de reposición", "inventario.reposicion", "inventario",
		func(ctx context.Context, in *sedeRangoInput) (*Tabla, error) {
			return s.Reposicion(ctx, in.Sede, in.Desde, in.Hasta)
		}, detalleSede)
	operacion(api, g, log, "reporte-stock", "/api/reportes/inventario/stock", "stock por departamento", "inventario.stock", "inventario",
		func(ctx context.Context, in *stockInput) (*Tabla, error) {
			return s.StockDepartamento(ctx, in.Sede, in.Departamento)
		}, func(in *stockInput) map[string]any {
			return map[string]any{"sede": in.Sede, "departamento": in.Departamento}
		})
	operacion(api, g, log, "reporte-compras", "/api/reportes/compras/reposicion", "reposición de compras", "compras.reposicion", "compras",
		func(ctx context.Context, in *sedeRangoInput) (*Tabla, error) {
			return s.Compras(ctx, in.Sede, in.Desde, in.Hasta)
		}, detalleSede)
	for origen, permiso := range map[string]string{"yaguara": "inventario.yaguara", "tiendas": "inventario.tiendas"} {
		operacion(api, g, log, "reporte-recepciones-"+origen, "/api/reportes/recepciones/"+origen, tablasRecepcion[origen].titulo, permiso, "inventario",
			func(ctx context.Context, in *rangoInput) (*Tabla, error) {
				return s.Recepciones(ctx, origen, in.Desde, in.Hasta)
			}, func(in *rangoInput) map[string]any { return map[string]any{"desde": in.Desde, "hasta": in.Hasta} })
	}

	huma.Register(api, huma.Operation{
		OperationID: "reporte-departamentos", Method: http.MethodGet, Path: "/api/reportes/departamentos",
		Summary: "Departamentos de productos", Tags: []string{"Reportes"}, Middlewares: g.Require("inventario.stock"),
	}, func(ctx context.Context, _ *struct{}) (*listaOutput, error) {
		d, err := s.Departamentos(ctx)
		if err != nil {
			return nil, err
		}
		return &listaOutput{Body: d}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "reporte-sedes", Method: http.MethodGet, Path: "/api/reportes/sedes",
		Summary: "Sedes con datos para un tipo de reporte", Tags: []string{"Reportes"}, Middlewares: g.Require(),
	}, func(ctx context.Context, in *sedesInput) (*sedesOutput, error) {
		out := []SedeOpcion{}
		for _, sd := range carga.SedesDe(s.reg, carga.Tipo(in.Tipo)) {
			out = append(out, SedeOpcion{Codigo: sd.Codigo, Nombre: sd.Nombre, Tipo: sd.Tipo, EnConsolidados: sd.EnConsolidados})
		}
		return &sedesOutput{Body: out}, nil
	})
}

func detalleSede(in *sedeRangoInput) map[string]any {
	return map[string]any{"sede": in.Sede, "desde": in.Desde, "hasta": in.Hasta}
}
