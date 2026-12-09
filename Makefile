# Desarrollo diario:  make dev  (levanta la base si hace falta; abrir http://localhost:5173)

dev: db       ## Base + API + web juntas (Ctrl+C detiene API y web; la base sigue arriba)
	$(MAKE) -j2 dev-api dev-web
.PHONY: dev db db-down dev-api dev-web gen gen-sql gen-api web build test lint docker admin

db:            ## PostgreSQL de desarrollo en Docker (puerto 5433)
	docker compose -f deploy/docker-compose.yml up -d --wait

db-down:
	docker compose -f deploy/docker-compose.yml down

dev-api:       ## API en :8080 (lee api/.env)
	cd api && go run ./cmd/tio serve

dev-web:       ## Vite en :5173 con proxy de /api hacia :8080
	cd web && pnpm dev

gen: gen-sql gen-api   ## Regenera código desde SQL y desde el OpenAPI

gen-sql:       ## sqlc: consultas tipadas desde api/internal/db/queries
	cd api && go tool sqlc generate

gen-api:       ## Tipos TS del cliente desde el OpenAPI de la API
	cd web && pnpm gen:api

web:           ## Compila la SPA dentro del binario
	cd web && pnpm build

build: web     ## Binario único en bin/tio (API + SPA)
	cd api && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o ../bin/tio ./cmd/tio

test:
	cd api && go vet ./... && go test ./...
	cd web && pnpm typecheck

docker:
	docker build -t tio:latest .

admin:         ## Crea o actualiza el usuario administrador: make admin CEDULA=V123
	cd api && go run ./cmd/tio usuarios crear-admin -cedula $(CEDULA)
