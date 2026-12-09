# TIO AMMI · Operaciones

Sistema de reportes y operaciones de las sedes. Esta es la versión en uso: todo cambio va en `api/` y `web/`. El sistema Flask anterior queda en `legacy/` solo como referencia (no se usa ni se despliega; no se borra por ahora).

## Arquitectura

```
web/  Vite + React + TS ──build──▶ api/internal/webui/dist ──embed──▶ binario `tio`
api/  Go (chi + Huma/OpenAPI) ──pgx/sqlc──▶ PostgreSQL (usuarios, permisos, sesiones, sedes, auditoría)
                              └─go-mssqldb─▶ SQL Server de cada sede (pool + circuit breaker por sede)
```

- **Un solo binario** sirve la API (`/api/*`) y la interfaz. Sin Node en producción ni CORS.
- **Sesiones de servidor**: cookie `httpOnly` + `SameSite=Lax`, token guardado como SHA-256, expiración deslizante. Claves con argon2id. Bloqueo tras 5 intentos fallidos. Protección CSRF con `http.CrossOriginProtection`.
- **Permisos (RBAC)** en la base de datos y verificados en el servidor en cada operación (`auth.Guard.Require("permiso")`). La interfaz solo los usa para mostrar u ocultar.
- **Auditoría** automática con el usuario de la sesión, nunca con datos que mande el cliente.
- **Sedes** en la tabla `sedes`; las credenciales vienen de variables de entorno por perfil (`TIO_MSSQL_<PERFIL>_USER/_PASS`).
- **Contrato tipado de punta a punta**: SQL → sqlc → Go → OpenAPI (Huma) → tipos TS (openapi-typescript).

## Desarrollo

Requisitos: Go 1.27+, Node 24 + pnpm, Docker.

```bash
cp api/.env.example api/.env       # y complete los perfiles TIO_MSSQL_* para ver sedes reales
make db                            # PostgreSQL en el puerto 5861
make admin CEDULA=V12345678        # usuario admin con clave temporal (se pide cambiarla al entrar)
make dev-api                       # API en :8080 (aplica migraciones al arrancar)
make dev-web                       # interfaz en http://localhost:5173
```

Documentación interactiva de la API (solo con `TIO_DEV=true`): http://localhost:8080/api/docs

| Tarea | Comando |
| --- | --- |
| Cambié una consulta en `api/internal/db/queries` | `make gen-sql` |
| Cambié un endpoint (entrada o salida) | `make gen-api` |
| Pruebas y tipos | `make test` |
| Binario de producción | `make build` → `bin/tio` |
| Imagen Docker (~33 MB, distroless) | `make docker` |
| Carga inicial de datos (por ejemplo, 90 días) | `go run ./cmd/tio cargas encolar -desde 2026-09-01` y luego `go run ./cmd/tio cargas ejecutar` (o deje que el servidor la procese) |
| Migrar usuarios del sistema viejo | `TIO_LEGACY_DATABASE_URL=... go run ./cmd/tio usuarios importar-legacy` (en `api/`) |

Importar usuarios: las claves viejas estaban en texto plano; se guardan con hash y **cada usuario debe cambiarla en su primer ingreso**. El departamento se convierte en el rol del mismo nombre.

## Producción

La base es el PostgreSQL del servidor 172.21.250.38:50250 (el mismo que Accounts_Payable): base **`TioV2`**, dueño
`c_tioAdmin`. Se crean una vez como superusuario (`CREATE USER c_tioAdmin ...; CREATE DATABASE "TioV2" OWNER c_tioAdmin;`).
Al arrancar, la API aplica las migraciones pendientes (`TIO_AUTO_MIGRATE=true`): subir una versión nueva basta para migrar.

1. `deploy/.env.production` con las credenciales reales (plantilla: `deploy/.env.production.example`; no se versiona).
2. `make release` genera `release/tio-AAAAMMDD-HHMMSS/` con la imagen (`tio.tar`), el compose y el `.env.production`.
3. Copiar esa carpeta al servidor y, dentro de ella:

```bash
docker load -i tio.tar
docker compose -f docker-compose.production.yml up -d     # puerto 5860 (APP_PORT para otro)
docker compose -f docker-compose.production.yml logs -f app
```

Para migrar sin desplegar, desde un equipo con acceso a la red interna: `make migrate-prod`.

## Agregar un módulo migrado

1. SQL de la sede en `api/internal/<area>/queries/*.sql` (parametrizado, nunca con `fmt.Sprintf`).
2. Servicio + `Register(api, guard, ...)` con `Middlewares: g.Require("<permiso>")` y una entrada de auditoría.
3. `make gen-api`, página en `web/src/routes/_app/...` y `ruta` en `web/src/lib/modulos.ts`.
