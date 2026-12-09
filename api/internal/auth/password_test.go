package auth

import "testing"

func TestHashYVerificacion(t *testing.T) {
	h, err := HashPassword("una clave larga")
	if err != nil {
		t.Fatal(err)
	}
	ok, err := VerifyPassword("una clave larga", h)
	if err != nil || !ok {
		t.Fatalf("la clave correcta no verificó: ok=%v err=%v", ok, err)
	}
	ok, _ = VerifyPassword("otra clave", h)
	if ok {
		t.Fatal("una clave incorrecta verificó")
	}
	if _, err := VerifyPassword("x", "texto-plano"); err == nil {
		t.Fatal("se esperaba error con un hash inválido")
	}
}

func TestPoliticaDeClave(t *testing.T) {
	if ValidarClaveNueva("corta") == nil {
		t.Fatal("se aceptó una clave corta")
	}
	if ValidarClaveNueva("suficientemente-larga") != nil {
		t.Fatal("se rechazó una clave válida")
	}
}
