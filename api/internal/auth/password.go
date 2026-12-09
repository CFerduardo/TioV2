package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

// Parámetros argon2id (RFC 9106, perfil de memoria reducida). Se guardan en el hash, así que
// subirlos más adelante no invalida claves existentes.
const (
	argonTime    uint32 = 3
	argonMemory  uint32 = 64 * 1024
	argonThreads uint8  = 2
	argonKeyLen  uint32 = 32
	saltLen             = 16
)

var errHashInvalido = errors.New("hash de clave con formato inválido")

// HashPassword devuelve el hash en formato PHC: $argon2id$v=19$m=...,t=...,p=...$salt$hash
func HashPassword(plain string) (string, error) {
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(plain), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	b64 := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, argonMemory, argonTime, argonThreads, b64.EncodeToString(salt), b64.EncodeToString(key)), nil
}

// VerifyPassword compara en tiempo constante.
func VerifyPassword(plain, encoded string) (bool, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false, errHashInvalido
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false, errHashInvalido
	}
	var m, t uint32
	var p uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &m, &t, &p); err != nil {
		return false, errHashInvalido
	}
	b64 := base64.RawStdEncoding
	salt, err := b64.DecodeString(parts[4])
	if err != nil {
		return false, errHashInvalido
	}
	want, err := b64.DecodeString(parts[5])
	if err != nil {
		return false, errHashInvalido
	}
	got := argon2.IDKey([]byte(plain), salt, t, m, p, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}

// dummyHash se usa cuando el usuario no existe, para que el tiempo de respuesta no revele
// qué usuarios están registrados.
var dummyHash, _ = HashPassword("tio-ammi-usuario-inexistente")

// ValidarClaveNueva aplica la política mínima de claves.
func ValidarClaveNueva(clave string) error {
	if len([]rune(clave)) < 10 {
		return errors.New("la clave debe tener al menos 10 caracteres")
	}
	if len(clave) > 128 {
		return errors.New("la clave no puede superar 128 caracteres")
	}
	return nil
}
