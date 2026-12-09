package carga

import (
	"testing"
	"time"
)

func TestEsperaReintento(t *testing.T) {
	casos := map[int]time.Duration{1: 5 * time.Minute, 2: 10 * time.Minute, 3: 20 * time.Minute, 4: 40 * time.Minute, 5: time.Hour, 12: time.Hour}
	for intentos, want := range casos {
		if got := esperaReintento(intentos); got != want {
			t.Errorf("intentos=%d: %v, quería %v", intentos, got, want)
		}
	}
}

func TestUnicasDescartaRepetidos(t *testing.T) {
	filas := [][]any{{"A", 1.0}, {"B", 2.0}, {"A", 3.0}}
	got := unicas(filas, 0)
	if len(got) != 2 || got[0][0] != "A" || got[1][0] != "B" {
		t.Fatalf("unicas = %v", got)
	}
}

func TestProximaHora(t *testing.T) {
	zona, _ := time.LoadLocation("America/Caracas")
	s := New(nil, nil, Config{Hora: "00:00", Zona: zona})
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, zona)
	if got, want := s.proximaHora(now), time.Date(2026, 12, 2, 0, 0, 0, 0, zona); !got.Equal(want) {
		t.Fatalf("proximaHora = %v, quería %v", got, want)
	}
	if !s.pasoLaHora(now) {
		t.Fatal("a las 10:00 ya pasó la hora de las 00:00")
	}
}
