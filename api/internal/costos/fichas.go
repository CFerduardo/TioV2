package costos

import (
	"context"
	"database/sql"
	"encoding/base64"
	"strings"

	"github.com/danielgtaylor/huma/v2"
)

const (
	maxCodigosFicha   = 3000
	maxImagenesPedido = 40
)

// Ficha es un producto de la lista con sus datos en Central. Las imágenes se piden aparte, en bloques.
type Ficha struct {
	Codigo      string  `json:"codigo"`
	Encontrado  bool    `json:"encontrado"`
	Descripcion string  `json:"descripcion"`
	Marca       string  `json:"marca"`
	Modelo      string  `json:"modelo"`
	Costo       float64 `json:"costo"`
	Precio      float64 `json:"precio" doc:"Precio sin impuesto (USD)"`
	Impuesto    float64 `json:"impuesto" doc:"Porcentaje"`
	PrecioTotal float64 `json:"precioTotal" doc:"Precio con impuesto (USD)"`
	ConImagen   bool    `json:"conImagen"`
}

type Imagen struct {
	Codigo string `json:"codigo"`
	Tipo   string `json:"tipo" enum:"image/jpeg,image/png,image/gif"`
	Datos  string `json:"datos" doc:"Contenido en base64"`
}

// limpiarCodigos quita espacios, vacíos y repetidos, y conserva el orden de la lista.
func limpiarCodigos(codigos []string) []string {
	out := make([]string, 0, len(codigos))
	vistos := map[string]bool{}
	for _, c := range codigos {
		c = strings.TrimSpace(c)
		if c == "" || vistos[c] {
			continue
		}
		vistos[c] = true
		out = append(out, c)
	}
	return out
}

func validarCodigos(codigos []string, max int) error {
	if len(codigos) == 0 {
		return huma.Error400BadRequest("La lista no tiene códigos")
	}
	if len(codigos) > max {
		return huma.Error400BadRequest("La lista tiene demasiados códigos: divídala en partes")
	}
	for _, c := range codigos {
		if len(c) > maxLargoCodigo {
			return huma.Error400BadRequest("Código no válido: " + recortar(c, 40))
		}
	}
	return nil
}

// Fichas devuelve un producto por código, en el orden recibido; los que no existen quedan marcados.
func (s *Servicio) Fichas(ctx context.Context, codigos []string) ([]Ficha, error) {
	codigos = limpiarCodigos(codigos)
	if err := validarCodigos(codigos, maxCodigosFicha); err != nil {
		return nil, err
	}
	var prods map[string]productoStellar
	if err := s.central(ctx, func(ctx context.Context, db *sql.DB) error {
		var err error
		prods, err = leerProductos(ctx, db, codigos)
		return err
	}); err != nil {
		return nil, err
	}
	out := make([]Ficha, len(codigos))
	for i, c := range codigos {
		p, ok := prods[c]
		if !ok {
			out[i] = Ficha{Codigo: c}
			continue
		}
		out[i] = Ficha{
			Codigo: c, Encontrado: true, Descripcion: p.Descripcion, Marca: p.Marca, Modelo: p.Modelo,
			Costo: redondear(p.Costo), Precio: redondear(p.Precio), Impuesto: redondear(p.Impuesto),
			PrecioTotal: redondear(p.Precio * (1 + p.Impuesto/100)), ConImagen: p.ConImagen,
		}
	}
	return out, nil
}

// Imagenes devuelve las imágenes de hasta maxImagenesPedido códigos, ya reparadas.
func (s *Servicio) Imagenes(ctx context.Context, codigos []string) ([]Imagen, error) {
	codigos = limpiarCodigos(codigos)
	if err := validarCodigos(codigos, maxImagenesPedido); err != nil {
		return nil, err
	}
	var imgs map[string][]byte
	if err := s.central(ctx, func(ctx context.Context, db *sql.DB) error {
		var err error
		imgs, err = leerImagenes(ctx, db, codigos)
		return err
	}); err != nil {
		return nil, err
	}
	out := make([]Imagen, 0, len(imgs))
	for _, c := range codigos {
		b, ok := imgs[c]
		if !ok {
			continue
		}
		if t, ok := tipoImagen(b); ok {
			out = append(out, Imagen{Codigo: c, Tipo: t, Datos: base64.StdEncoding.EncodeToString(b)})
		}
	}
	return out, nil
}
