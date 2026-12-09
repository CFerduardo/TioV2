package costos

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5/pgxpool"

	"tio/internal/db/dbq"
	"tio/internal/sedes"
)

// Límites del archivo de precios.
const (
	maxLineasPrecios = 5000
	maxLargoCodigo   = 30
)

// LineaPrecio es una línea válida del TXT: Código, Descripción, Costo, Precio, Impuesto.
type LineaPrecio struct {
	Linea       int     `json:"linea"`
	Codigo      string  `json:"codigo"`
	Descripcion string  `json:"descripcion"`
	Costo       float64 `json:"costo"`
	Precio      float64 `json:"precio"`
	Impuesto    float64 `json:"impuesto"`
}

type ErrorLinea struct {
	Linea   int    `json:"linea"`
	Texto   string `json:"texto"`
	Mensaje string `json:"mensaje"`
}

// leerTXT interpreta el archivo de precios. Cada línea: código, descripción, costo, precio, impuesto (%),
// separados por coma. La descripción puede traer comas: se toman el primer campo y los tres últimos.
// Un código repetido con los mismos valores cuenta una vez; con valores distintos es un error.
func leerTXT(contenido string) ([]LineaPrecio, []ErrorLinea) {
	var lineas []LineaPrecio
	var errs []ErrorLinea
	vistos := map[string]int{} // código -> índice en lineas
	for i, raw := range strings.Split(strings.ReplaceAll(contenido, "\r\n", "\n"), "\n") {
		n := i + 1
		texto := strings.TrimSpace(strings.TrimPrefix(raw, "\uFEFF"))
		if texto == "" {
			continue
		}
		mal := func(msg string) { errs = append(errs, ErrorLinea{Linea: n, Texto: recortar(texto, 120), Mensaje: msg}) }
		campos := strings.Split(texto, ",")
		if len(campos) < 5 {
			mal("Faltan campos: se esperan código, descripción, costo, precio e impuesto separados por coma")
			continue
		}
		codigo := strings.TrimSpace(campos[0])
		desc := strings.TrimSpace(strings.Join(campos[1:len(campos)-3], ","))
		costo, e1 := numero(campos[len(campos)-3])
		precio, e2 := numero(campos[len(campos)-2])
		imp, e3 := numero(campos[len(campos)-1])
		switch {
		case codigo == "":
			mal("Falta el código")
		case len(codigo) > maxLargoCodigo || strings.ContainsAny(codigo, " \t'\""):
			mal("El código no es válido")
		case e1 != nil || e2 != nil || e3 != nil:
			mal("Costo, precio e impuesto deben ser números (use punto para los decimales)")
		case costo < 0:
			mal("El costo no puede ser negativo")
		case precio <= 0:
			mal("El precio debe ser mayor que cero")
		case imp < 0 || imp > 100:
			mal("El impuesto debe estar entre 0 y 100")
		default:
			l := LineaPrecio{Linea: n, Codigo: codigo, Descripcion: desc, Costo: costo, Precio: precio, Impuesto: imp}
			if j, ok := vistos[codigo]; ok {
				p := lineas[j]
				if p.Costo != l.Costo || p.Precio != l.Precio || p.Impuesto != l.Impuesto {
					mal(fmt.Sprintf("El código %s ya está en la línea %d con otros valores", codigo, p.Linea))
				}
				continue
			}
			vistos[codigo] = len(lineas)
			lineas = append(lineas, l)
		}
	}
	return lineas, errs
}

func numero(s string) (float64, error) {
	f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, errors.New("número inválido")
	}
	return f, nil
}

func recortar(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

// esPadre: en Stellar los códigos con letras agrupan variantes (c_Codigo_Base); sus hijos se actualizan con ellos.
func esPadre(codigo string) bool {
	for _, r := range codigo {
		if r < '0' || r > '9' {
			return true
		}
	}
	return false
}

func redondear(f float64) float64 { return math.Round(f*100) / 100 }

// ItemAnalisis es un producto del archivo con lo que tiene hoy en Central y sus alertas.
type ItemAnalisis struct {
	LineaPrecio
	Encontrado     bool    `json:"encontrado"`
	DescripcionBD  string  `json:"descripcionBD"`
	CostoActual    float64 `json:"costoActual"`
	PrecioActual   float64 `json:"precioActual"`
	ImpuestoActual float64 `json:"impuestoActual"`
	PrecioNeto     float64 `json:"precioNeto" doc:"Precio sin impuesto"`
	Padre          bool    `json:"padre"`
	Hijos          int     `json:"hijos" doc:"Variantes que se actualizan junto con el código padre"`
	Promocion      string  `json:"promocion,omitempty" doc:"Promoción vigente del producto o de alguno de sus hijos"`
	Perdida        bool    `json:"perdida" doc:"El precio sin impuesto queda por debajo del costo actual o del nuevo"`
}

type Analisis struct {
	Items   []ItemAnalisis `json:"items"`
	Errores []ErrorLinea   `json:"errores"`
	Avisos  []string       `json:"avisos"`
}

// Servicio de las tareas de Costos y precios.
type Servicio struct {
	reg *sedes.Registry
	q   *dbq.Queries
	// Un lote a la vez: dos aplicaciones simultáneas podrían pisarse en los mismos productos.
	aplicando sync.Mutex
}

func New(pool *pgxpool.Pool, reg *sedes.Registry) *Servicio {
	return &Servicio{reg: reg, q: dbq.New(pool)}
}

// central ejecuta fn contra Central, con un mensaje claro si no responde o falta su credencial.
func (s *Servicio) central(ctx context.Context, fn func(ctx context.Context, db *sql.DB) error) error {
	if err := s.reg.Do(ctx, Central, fn); err != nil {
		if errors.Is(err, sedes.ErrSinCredencial) {
			return huma.Error503ServiceUnavailable("Falta configurar la credencial de Central: " + err.Error())
		}
		var se huma.StatusError
		if errors.As(err, &se) {
			return err
		}
		return huma.Error502BadGateway("Central no respondió: " + err.Error())
	}
	return nil
}

// Analizar valida el archivo y lo compara con Central: existencia, hijos de los códigos padre,
// promociones vigentes y venta a pérdida. No modifica nada.
func (s *Servicio) Analizar(ctx context.Context, contenido string) (*Analisis, error) {
	lineas, errs := leerTXT(contenido)
	if len(lineas)+len(errs) > maxLineasPrecios {
		return nil, huma.Error400BadRequest(fmt.Sprintf("El archivo tiene más de %d líneas: divídalo en varios", maxLineasPrecios))
	}
	out := &Analisis{Items: []ItemAnalisis{}, Errores: errs, Avisos: []string{}}
	if errs == nil {
		out.Errores = []ErrorLinea{}
	}
	if len(lineas) == 0 {
		return out, nil
	}
	codigos := make([]string, len(lineas))
	var padres []string
	for i, l := range lineas {
		codigos[i] = l.Codigo
		if esPadre(l.Codigo) {
			padres = append(padres, l.Codigo)
		}
	}

	var prods map[string]productoStellar
	var hijos map[string][]string
	var promos map[string]string
	err := s.central(ctx, func(ctx context.Context, db *sql.DB) error {
		var err error
		if prods, err = leerProductos(ctx, db, codigos); err != nil {
			return err
		}
		if hijos, err = leerHijos(ctx, db, padres); err != nil {
			return err
		}
		todos := append([]string{}, codigos...)
		for _, hs := range hijos {
			todos = append(todos, hs...)
		}
		// Igual que antes: si la tabla de promociones falla, el análisis sigue y se avisa.
		if promos, err = leerPromociones(ctx, db, todos); err != nil {
			promos = map[string]string{}
			out.Avisos = append(out.Avisos, "No se pudieron revisar las promociones vigentes en Central: revíselas antes de aplicar.")
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	for _, l := range lineas {
		it := ItemAnalisis{LineaPrecio: l, Padre: esPadre(l.Codigo)}
		p, ok := prods[l.Codigo]
		if ok {
			it.Encontrado = true
			it.DescripcionBD = p.Descripcion
			it.CostoActual, it.PrecioActual, it.ImpuestoActual = redondear(p.Costo), redondear(p.Precio), redondear(p.Impuesto)
		}
		it.PrecioNeto = redondear(l.Precio / (1 + l.Impuesto/100))
		if it.Padre {
			it.Hijos = len(hijos[l.Codigo])
		}
		if d, ok := promos[l.Codigo]; ok {
			it.Promocion = d
		} else {
			for _, h := range hijos[l.Codigo] {
				if d, ok := promos[h]; ok {
					it.Promocion = "Hijo " + h + ": " + d
					break
				}
			}
		}
		// El sistema anterior comparaba con el costo actual; también se compara con el nuevo, que es el que queda.
		it.Perdida = it.Encontrado && (it.PrecioNeto < redondear(p.Costo) || it.PrecioNeto < redondear(l.Costo))
		out.Items = append(out.Items, it)
	}
	return out, nil
}

// ItemAplicar es un producto a escribir en Stellar.
type ItemAplicar struct {
	Codigo   string  `json:"codigo" minLength:"1" maxLength:"30"`
	Costo    float64 `json:"costo" minimum:"0"`
	Precio   float64 `json:"precio" exclusiveMinimum:"0"`
	Impuesto float64 `json:"impuesto" minimum:"0" maximum:"100"`
	Padre    bool    `json:"padre,omitempty" doc:"Lo calcula el servidor a partir del código"`
}

// ResultadoServidor es cómo quedó un lote en Central o Importadora.
type ResultadoServidor struct {
	Servidor      string     `json:"servidor"`
	Estado        string     `json:"estado" enum:"pendiente,aplicado,error"`
	Productos     int        `json:"productos" doc:"Productos del lote actualizados en este servidor"`
	Filas         int        `json:"filas" doc:"Filas de MA_PRODUCTOS modificadas, con los hijos de los códigos padre"`
	Error         string     `json:"error"`
	ActualizadoEn *time.Time `json:"actualizadoEn,omitempty"`
}

type Lote struct {
	ID         int64               `json:"id"`
	Usuario    string              `json:"usuario"`
	Archivo    string              `json:"archivo"`
	Productos  int                 `json:"productos"`
	CreadoEn   time.Time           `json:"creadoEn"`
	Servidores []ResultadoServidor `json:"servidores"`
}

// Aplicar registra el lote y lo escribe en Central e Importadora. Antes vuelve a comprobar en Central
// que todos los códigos existen: no se confía en el análisis que mandó el navegador.
func (s *Servicio) Aplicar(ctx context.Context, items []ItemAplicar, archivo string, usuarioID int64, usuario string) (*Lote, error) {
	vistos := map[string]bool{}
	codigos := make([]string, 0, len(items))
	for i := range items {
		items[i].Codigo = strings.TrimSpace(items[i].Codigo)
		c := items[i].Codigo
		if vistos[c] {
			return nil, huma.Error400BadRequest("El código " + c + " está repetido")
		}
		vistos[c] = true
		codigos = append(codigos, c)
		items[i].Padre = esPadre(c)
	}
	var prods map[string]productoStellar
	if err := s.central(ctx, func(ctx context.Context, db *sql.DB) error {
		var err error
		prods, err = leerProductos(ctx, db, codigos)
		return err
	}); err != nil {
		return nil, err
	}
	var faltan []string
	for _, c := range codigos {
		if _, ok := prods[c]; !ok {
			faltan = append(faltan, c)
		}
	}
	if len(faltan) > 0 {
		return nil, huma.Error400BadRequest(fmt.Sprintf("%d códigos no existen en Central: %s", len(faltan), strings.Join(faltan[:min(len(faltan), 10)], ", ")))
	}

	js, err := json.Marshal(items)
	if err != nil {
		return nil, err
	}
	id, err := s.q.CrearLotePrecios(ctx, dbq.CrearLotePreciosParams{UsuarioID: &usuarioID, Usuario: usuario, Archivo: recortar(archivo, 200), Items: js})
	if err != nil {
		return nil, err
	}
	for _, sv := range []string{Central, Importadora} {
		if err := s.q.CrearServidorLote(ctx, dbq.CrearServidorLoteParams{LoteID: id, Servidor: sv}); err != nil {
			return nil, err
		}
	}
	return s.ejecutar(ctx, id, items)
}

// Reintentar vuelve a escribir el lote en los servidores donde no quedó aplicado.
func (s *Servicio) Reintentar(ctx context.Context, id int64) (*Lote, error) {
	js, err := s.q.ItemsLotePrecios(ctx, id)
	if err != nil {
		return nil, huma.Error404NotFound("El lote no existe")
	}
	var items []ItemAplicar
	if err := json.Unmarshal(js, &items); err != nil {
		return nil, err
	}
	return s.ejecutar(ctx, id, items)
}

// ejecutar escribe el lote en cada servidor pendiente, en una transacción por servidor: si algo falla
// en uno, ese servidor queda como estaba y se puede reintentar sin duplicar nada.
func (s *Servicio) ejecutar(ctx context.Context, id int64, items []ItemAplicar) (*Lote, error) {
	s.aplicando.Lock()
	defer s.aplicando.Unlock()
	pendientes, err := s.q.ServidoresPendientesLote(ctx, id)
	if err != nil {
		return nil, err
	}
	for _, sv := range pendientes {
		res := dbq.ResultadoServidorLoteParams{LoteID: id, Servidor: sv, Estado: "aplicado"}
		err := s.reg.Do(ctx, sv, func(ctx context.Context, db *sql.DB) error {
			p, f, err := escribir(ctx, db, items, sv == Central)
			res.Productos, res.Filas = int32(p), int32(f)
			return err
		})
		if err != nil {
			res.Estado, res.Productos, res.Filas, res.Error = "error", 0, 0, recortar(err.Error(), 500)
		}
		// El resultado se guarda aunque el cliente se haya ido: lo escrito en Stellar ya quedó.
		if err := s.q.ResultadoServidorLote(context.WithoutCancel(ctx), res); err != nil {
			return nil, err
		}
	}
	return s.Lote(ctx, id)
}

const sqlActualizar = `
UPDATE MA_PRODUCTOS
SET n_CostoAct = @costo, n_CostoAnt = @costo, n_CostoPro = @costo, n_CostoRep = @costo,
    n_Precio1 = @precio, n_Precio2 = @precio, n_Precio3 = @precio, n_Impuesto1 = @impuesto
WHERE `

// Copia en TR_PENDIENTE_PROD para que Stellar replique el cambio a las tiendas (solo en Central, como antes).
const sqlPendiente = `
INSERT INTO TR_PENDIENTE_PROD (
    c_Codigo, c_Descri, c_Departamento, c_Grupo, c_Subgrupo, c_Marca, c_Modelo,
    c_Procede, n_CostoAct, n_CostoAnt, n_CostoPro, n_CostoRep, n_Precio1,
    n_Precio2, n_Precio3, c_Seriales, c_Compuesto, c_Presenta, n_Peso,
    n_Volumen, n_CantiBul, n_PesoBul, n_VolBul, c_FileImagen, n_Impuesto1,
    n_Impuesto2, n_Impuesto3, c_Cod_Arancel, c_Des_Arancel, n_Por_Arancel,
    n_Costo_Original, c_Observacio, n_Activo, n_TipoPeso, n_PrecioO,
    f_Inicial, f_Final, h_Inicial, h_Final, Add_Date, Update_Date,
    c_CodFabricante, Hablador, c_CodMoneda, Cant_Decimales, Moneda_Ant,
    Moneda_Act, Moneda_Pro, c_Codigo_Base, c_Descri_Base, Text1, Text2,
    Text3, Text4, Text5, Text6, Text7, Text8, Date1, Nume1, n_Cantidad_Tmp,
    c_Cod_Plantilla, c_UsuarioAdd, c_UsuarioUpd, n_Prod_Ext, n_Pro_Ext,
    nu_Tipo_Producto, nu_InsumoInterno, nu_PrecioRegulado, nu_PocentajeMerma,
    nu_NivelClave, cu_Descripcion_Corta, bs_PermiteTeclado, bs_PermiteCantidad,
    nu_StockMin, nu_StockMax
)
SELECT
    c_Codigo, c_Descri, c_Departamento, c_Grupo, c_Subgrupo, c_Marca, c_Modelo,
    c_Procede, n_CostoAct, n_CostoAnt, n_CostoPro, n_CostoRep, n_Precio1,
    n_Precio2, n_Precio3, c_Seriales, c_Compuesto, c_Presenta, n_Peso,
    n_Volumen, n_CantiBul, n_PesoBul, n_VolBul, c_FileImagen, n_Impuesto1,
    n_Impuesto2, n_Impuesto3, c_Cod_Arancel, c_Des_Arancel, n_Por_Arancel,
    n_Costo_Original, c_Observacio, n_Activo, n_TipoPeso, n_PrecioO,
    f_Inicial, f_Final, h_Inicial, h_Final, Add_Date, Update_Date,
    c_CodFabricante, Hablador, c_CodMoneda, Cant_Decimales, Moneda_Ant,
    Moneda_Act, Moneda_Pro, c_Codigo_Base, c_Descri_Base, Text1, Text2,
    Text3, Text4, Text5, Text6, Text7, Text8, Date1, Nume1, n_Cantidad_Tmp,
    c_Cod_Plantilla, c_UsuarioAdd, c_UsuarioUpd, n_Prod_Ext, n_Pro_Ext,
    nu_Tipo_Producto, nu_InsumoInterno, nu_PrecioRegulado, nu_PocentajeMerma,
    nu_NivelClave, cu_Descripcion_Corta, bs_PermiteTeclado, bs_PermiteCantidad,
    nu_StockMin, nu_StockMax
FROM MA_PRODUCTOS
WHERE c_Codigo = @codigo`

// escribir aplica los items en una transacción. Devuelve los productos del lote encontrados en el
// servidor y las filas modificadas (incluidos los hijos de los padres).
func escribir(ctx context.Context, db *sql.DB, items []ItemAplicar, pendientes bool) (productos, filas int, err error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback()
	for _, it := range items {
		args := []any{sql.Named("costo", it.Costo), sql.Named("precio", it.Precio), sql.Named("impuesto", it.Impuesto), sql.Named("codigo", it.Codigo)}
		r, err := tx.ExecContext(ctx, sqlActualizar+"c_Codigo = @codigo", args...)
		if err != nil {
			return 0, 0, fmt.Errorf("%s: %w", it.Codigo, err)
		}
		n, _ := r.RowsAffected()
		if n == 0 {
			continue // el producto no existe en este servidor
		}
		productos++
		filas += int(n)
		if it.Padre {
			r, err := tx.ExecContext(ctx, sqlActualizar+"c_Codigo_Base = @codigo AND c_Codigo <> @codigo", args...)
			if err != nil {
				return 0, 0, fmt.Errorf("%s (hijos): %w", it.Codigo, err)
			}
			h, _ := r.RowsAffected()
			filas += int(h)
		}
		if pendientes {
			if _, err := tx.ExecContext(ctx, sqlPendiente, sql.Named("codigo", it.Codigo)); err != nil {
				return 0, 0, fmt.Errorf("%s (pendientes): %w", it.Codigo, err)
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, 0, err
	}
	return productos, filas, nil
}

// Lotes devuelve los últimos lotes, del más reciente al más viejo.
func (s *Servicio) Lotes(ctx context.Context, limite int32) ([]Lote, error) {
	return s.lotes(ctx, nil, limite)
}

func (s *Servicio) Lote(ctx context.Context, id int64) (*Lote, error) {
	ls, err := s.lotes(ctx, &id, 1)
	if err != nil {
		return nil, err
	}
	if len(ls) == 0 {
		return nil, huma.Error404NotFound("El lote no existe")
	}
	return &ls[0], nil
}

func (s *Servicio) lotes(ctx context.Context, id *int64, limite int32) ([]Lote, error) {
	rows, err := s.q.ListarLotesPrecios(ctx, dbq.ListarLotesPreciosParams{ID: id, Limite: limite})
	if err != nil {
		return nil, err
	}
	out := make([]Lote, 0, len(rows))
	for _, r := range rows {
		l := Lote{ID: r.ID, Usuario: r.Usuario, Archivo: r.Archivo, Productos: int(r.Productos), CreadoEn: r.CreadoEn, Servidores: []ResultadoServidor{}}
		if err := json.Unmarshal(r.Servidores, &l.Servidores); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, nil
}
