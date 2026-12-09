// Package config lee la configuración desde variables de entorno (y un .env opcional en desarrollo).
package config

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type MSSQLCred struct {
	User string
	Pass string
}

type Config struct {
	Addr         string
	DatabaseURL  string
	Dev          bool
	AutoMigrate  bool
	CookieSecure bool
	TrustProxy   bool
	SessionTTL   time.Duration
	// MSSQLEncrypt controla el cifrado TLS hacia los SQL Server de las sedes ("true", "false" o "disable").
	MSSQLEncrypt string
	// MSSQLCreds son los perfiles de credenciales por nombre (legacy, nuevo, central...).
	MSSQLCreds map[string]MSSQLCred
	// LegacyDatabaseURL apunta al Postgres del sistema Flask (TIO2): usuarios a importar y tablas
	// de recepciones que todavía llena otro proceso.
	LegacyDatabaseURL string
	Carga             CargaConfig
}

// CargaConfig controla la carga nocturna desde las sedes.
type CargaConfig struct {
	Activa        bool
	Hora          string
	Zona          string
	Concurrencia  int
	RetomaDias    int
	AbandonarDias int
}

// Load lee la configuración. Si existe un archivo .env en el directorio actual, sus valores
// se aplican sin pisar variables ya definidas en el entorno.
func Load() (Config, error) {
	loadDotEnv(".env")

	ttl, err := time.ParseDuration(env("TIO_SESSION_TTL", "12h"))
	if err != nil {
		return Config{}, fmt.Errorf("TIO_SESSION_TTL inválido: %w", err)
	}
	c := Config{
		Addr:              env("TIO_ADDR", ":8080"),
		DatabaseURL:       env("TIO_DATABASE_URL", "postgres://tio:tio@localhost:5432/tio?sslmode=disable"),
		Dev:               envBool("TIO_DEV", false),
		AutoMigrate:       envBool("TIO_AUTO_MIGRATE", true),
		CookieSecure:      envBool("TIO_COOKIE_SECURE", true),
		TrustProxy:        envBool("TIO_TRUST_PROXY", false),
		SessionTTL:        ttl,
		MSSQLEncrypt:      env("TIO_MSSQL_ENCRYPT", "true"),
		MSSQLCreds:        map[string]MSSQLCred{},
		LegacyDatabaseURL: os.Getenv("TIO_LEGACY_DATABASE_URL"),
		Carga: CargaConfig{
			Activa:        envBool("TIO_CARGA_ACTIVA", true),
			Hora:          env("TIO_CARGA_HORA", "00:00"),
			Zona:          env("TIO_CARGA_ZONA", "America/Caracas"),
			Concurrencia:  envInt("TIO_CARGA_CONCURRENCIA", 8),
			RetomaDias:    envInt("TIO_CARGA_RETOMA_DIAS", 1),
			AbandonarDias: envInt("TIO_CARGA_ABANDONAR_DIAS", 7),
		},
	}
	if _, _, ok := strings.Cut(c.Carga.Hora, ":"); !ok {
		return Config{}, fmt.Errorf("TIO_CARGA_HORA inválida (use HH:MM): %q", c.Carga.Hora)
	}
	// Perfiles: TIO_MSSQL_<PERFIL>_USER / TIO_MSSQL_<PERFIL>_PASS.
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if p, ok := strings.CutPrefix(k, "TIO_MSSQL_"); ok {
			if name, ok := strings.CutSuffix(p, "_USER"); ok {
				c.MSSQLCreds[strings.ToLower(name)] = MSSQLCred{User: os.Getenv(k), Pass: os.Getenv("TIO_MSSQL_" + name + "_PASS")}
			}
		}
	}
	return c, nil
}

func env(k, def string) string {
	if v, ok := os.LookupEnv(k); ok && v != "" {
		return v
	}
	return def
}

func envInt(k string, def int) int {
	v, err := strconv.Atoi(os.Getenv(k))
	if err != nil {
		return def
	}
	return v
}

func envBool(k string, def bool) bool {
	v, ok := os.LookupEnv(k)
	if !ok || v == "" {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return def
	}
	return b
}

func loadDotEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	for s.Scan() {
		line := strings.TrimSpace(s.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(strings.TrimPrefix(k, "export "))
		v = strings.Trim(strings.TrimSpace(v), `"'`)
		if _, exists := os.LookupEnv(k); !exists {
			os.Setenv(k, v)
		}
	}
}
