// Package db abre el pool de PostgreSQL y aplica las migraciones embebidas.
package db

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

//go:embed migrations/*.sql
var migrations embed.FS

func Open(ctx context.Context, url string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("TIO_DATABASE_URL inválida: %w", err)
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("no se pudo conectar a PostgreSQL: %w", err)
	}
	return pool, nil
}

// EnsureDatabase crea la base de TIO_DATABASE_URL si el servidor responde que no existe (SQLSTATE 3D000).
// Se conecta a la base "postgres" del mismo servidor con el mismo usuario, que necesita permiso CREATEDB.
// Devuelve true si la creó.
func EnsureDatabase(ctx context.Context, url string) (bool, error) {
	cfg, err := pgx.ParseConfig(url)
	if err != nil {
		return false, fmt.Errorf("TIO_DATABASE_URL inválida: %w", err)
	}
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err == nil {
		return false, conn.Close(ctx)
	}
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "3D000" {
		return false, fmt.Errorf("no se pudo conectar a PostgreSQL: %w", err)
	}
	nombre := cfg.Database
	admin := cfg.Copy()
	admin.Database = "postgres"
	conn, err = pgx.ConnectConfig(ctx, admin)
	if err != nil {
		return false, fmt.Errorf("la base %q no existe y no se pudo entrar a \"postgres\" para crearla: %w", nombre, err)
	}
	defer conn.Close(ctx)
	// CREATE DATABASE no admite parámetros: el nombre va como identificador escapado.
	if _, err := conn.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{nombre}.Sanitize()); err != nil {
		return false, fmt.Errorf("creando la base %q: %w", nombre, err)
	}
	return true, nil
}

// Migrate ejecuta un comando de goose ("up", "down", "status", "redo"...) sobre el pool.
func Migrate(ctx context.Context, pool *pgxpool.Pool, command string) error {
	sqlDB := stdlib.OpenDBFromPool(pool)
	defer sqlDB.Close()
	return runGoose(ctx, sqlDB, command)
}

func runGoose(ctx context.Context, sqlDB *sql.DB, command string) error {
	goose.SetBaseFS(migrations)
	goose.SetLogger(goose.NopLogger())
	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}
	return goose.RunContext(ctx, command, sqlDB, "migrations")
}
