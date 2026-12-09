package costos

import (
	"bytes"
	"encoding/hex"
	"strconv"
	"strings"
	"testing"
)

func TestLeerTXT(t *testing.T) {
	txt := "\uFEFFRPDA00200248,Camiseta P/Damas,1.03,6.9,16\r\n" +
		"\n" +
		"CZDA01900160,ZAPATO, DEPORTIVO ,14.5,24.14,16\n" + // descripción con coma
		"CZDA01900160,ZAPATO, DEPORTIVO ,14.5,24.14,16\n" + // repetido igual: cuenta una vez
		"CZDA01900160,otro,14.5,25,16\n" + // repetido distinto: error
		"123,sin precio,1,0,16\n" +
		"124,texto,1,abc,16\n" +
		"125,impuesto,1,2,160\n" +
		"126,pocos campos\n"
	lineas, errs := leerTXT(txt)
	if len(lineas) != 2 {
		t.Fatalf("líneas válidas = %d, want 2: %+v", len(lineas), lineas)
	}
	if l := lineas[0]; l.Codigo != "RPDA00200248" || l.Costo != 1.03 || l.Precio != 6.9 || l.Impuesto != 16 || l.Linea != 1 {
		t.Errorf("primera línea = %+v", l)
	}
	if l := lineas[1]; l.Descripcion != "ZAPATO, DEPORTIVO" || l.Precio != 24.14 {
		t.Errorf("descripción con coma = %+v", l)
	}
	if len(errs) != 5 {
		t.Fatalf("errores = %d, want 5: %+v", len(errs), errs)
	}
	for _, e := range errs {
		if e.Linea < 5 {
			t.Errorf("error en línea inesperada: %+v", e)
		}
	}
	if !strings.Contains(errs[0].Mensaje, "línea 3") {
		t.Errorf("el repetido debe citar la línea original: %q", errs[0].Mensaje)
	}
}

func TestEsPadre(t *testing.T) {
	for c, want := range map[string]bool{"RPDA00200248": true, "0012345": false, "12A": true} {
		if got := esPadre(c); got != want {
			t.Errorf("esPadre(%q) = %v", c, got)
		}
	}
}

func TestRepararImagen(t *testing.T) {
	jpeg := []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x80, 0x41, 0x9F, 0x00}
	// Como lo guarda Stellar: cada byte como carácter UTF-16LE; 0x80 y 0x9F son € y Ÿ en cp1252.
	codificada := []byte{0xFF, 0x00, 0xD8, 0x00, 0xFF, 0x00, 0xE0, 0x00, 0xAC, 0x20, 0x41, 0x00, 0x78, 0x01, 0x00, 0x00}
	if got := repararImagen(codificada); !bytes.Equal(got, jpeg) {
		t.Errorf("reparada = % X, want % X", got, jpeg)
	}
	if got := repararImagen(jpeg); !bytes.Equal(got, jpeg) {
		t.Errorf("una imagen normal no debe cambiar: % X", got)
	}
	if got := repararImagen([]byte(hex.EncodeToString(codificada))); !bytes.Equal(got, jpeg) {
		t.Errorf("desde hexadecimal = % X", got)
	}
	if tipo, ok := tipoImagen(append(jpeg, make([]byte, 16)...)); !ok || tipo != "image/jpeg" {
		t.Errorf("tipo = %q %v", tipo, ok)
	}
}

func TestEnBloques(t *testing.T) {
	codigos := make([]string, 1201)
	for i := range codigos {
		codigos[i] = "C"
	}
	var tam []int
	err := enBloques(codigos, func(m string, args []any) error {
		if strings.Count(m, "@p") != len(args) || !strings.HasSuffix(m, "@p"+strconv.Itoa(len(args))) {
			t.Errorf("marcadores no coinciden con %d args", len(args))
		}
		tam = append(tam, len(args))
		return nil
	})
	if err != nil || len(tam) != 3 || tam[0] != 500 || tam[2] != 201 {
		t.Errorf("bloques = %v, %v", tam, err)
	}
}
