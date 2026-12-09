package costos

import (
	"encoding/hex"
	"net/http"
)

// repararImagen deshace cómo Stellar guarda c_FileImagen: cada byte del archivo ocupa dos bytes, como un
// carácter UTF-16LE cuyo valor es el carácter cp1252 de ese byte. Si el segundo byte es 0 se trata como
// imagen codificada (traducción de decode_sql_image del sistema anterior); si no, se devuelve igual.
// Un valor en texto hexadecimal se convierte primero a bytes.
func repararImagen(b []byte) []byte {
	if esHex(b) {
		if d, err := hex.DecodeString(string(b)); err == nil {
			b = d
		}
	}
	if len(b) < 2 || b[1] != 0 {
		return b
	}
	out := make([]byte, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		cur, next := b[i], b[i+1]
		if next == 0 {
			out = append(out, cur)
			continue
		}
		if c, ok := cp1252[rune(uint16(cur)|uint16(next)<<8)]; ok {
			out = append(out, c)
		} else {
			out = append(out, cur)
		}
	}
	return out
}

// esHex dice si el valor es texto hexadecimal (pares de dígitos), como lo devuelven algunas columnas de texto.
func esHex(b []byte) bool {
	if len(b) < 8 || len(b)%2 != 0 {
		return false
	}
	for _, c := range b[:min(len(b), 64)] {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
			return false
		}
	}
	return true
}

// tipoImagen devuelve el tipo MIME si los bytes son una imagen que Excel y el navegador muestran.
func tipoImagen(b []byte) (string, bool) {
	switch t := http.DetectContentType(b); t {
	case "image/jpeg", "image/png", "image/gif":
		return t, true
	}
	return "", false
}

// cp1252 lleva los caracteres Unicode de la zona 0x80-0x9F de Windows-1252 a su byte. Los demás
// caracteres que llegan aquí (valores de 16 bits con el segundo byte distinto de 0) no tienen byte en cp1252.
var cp1252 = map[rune]byte{
	0x20AC: 0x80, 0x201A: 0x82, 0x0192: 0x83, 0x201E: 0x84, 0x2026: 0x85, 0x2020: 0x86, 0x2021: 0x87,
	0x02C6: 0x88, 0x2030: 0x89, 0x0160: 0x8A, 0x2039: 0x8B, 0x0152: 0x8C, 0x017D: 0x8E, 0x2018: 0x91,
	0x2019: 0x92, 0x201C: 0x93, 0x201D: 0x94, 0x2022: 0x95, 0x2013: 0x96, 0x2014: 0x97, 0x02DC: 0x98,
	0x2122: 0x99, 0x0161: 0x9A, 0x203A: 0x9B, 0x0153: 0x9C, 0x017E: 0x9E, 0x0178: 0x9F,
}
