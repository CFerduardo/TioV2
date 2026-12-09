# Desarrollo diario:  make dev  (levanta la base si hace falta; abrir http://localhost:5173)

dev: db       ## Base + API + web juntas (Ctrl+C detiene API y web; la base sigue arriba)
	$(MAKE) -j2 dev-api dev-web
.PHONY: tar dev db db-down migrate-prod release dev-api dev-web gen gen-sql gen-api web build test lint docker admin

db:            ## PostgreSQL de desarrollo en Docker (puerto 5861)
	docker compose -f deploy/docker-compose.yml up -d --wait

db-down:
	docker compose -f deploy/docker-compose.yml down

migrate-prod:  ## Migraciones en producción (lee deploy/.env.production; base "TioV2"; requiere la red interna)
	@test -f deploy/.env.production || { echo "Falta deploy/.env.production (plantilla: deploy/.env.production.example)"; exit 1; }
	@printf 'Se van a aplicar las migraciones en PRODUCCIÓN (base "TioV2"). Escriba si para continuar: '; read r; [ "$$r" = "si" ]
	cd api && set -a && . ../deploy/.env.production && set +a && go run ./cmd/tio migrate up

tar:           ## Imagen de producción exportada a tio.tar (VERSION=1.2.0 -> tio-1.2.0.tar)
	sh scripts/docker-build.sh $(VERSION)

release:       ## Imagen de producción y carpeta lista para copiar al servidor: release/tio-AAAAMMDD-HHMMSS
	@test -f deploy/.env.production || { echo "Falta deploy/.env.production (plantilla: deploy/.env.production.example)"; exit 1; }
	docker build -t tio:latest .
	@dir=release/tio-$$(date +%Y%m%d-%H%M%S); mkdir -p $$dir && \
	docker save tio:latest -o $$dir/tio.tar && \
	cp deploy/docker-compose.production.yml deploy/docker-compose.portainer.yml $$dir/ && \
	install -m 600 deploy/.env.production $$dir/.env.production && \
	grep -vE '^\s*#|^\s*$$' deploy/.env.production > $$dir/portainer.env && chmod 600 $$dir/portainer.env && \
	echo "Listo: $$dir (copiar la carpeta al servidor y seguir los pasos de docker-compose.production.yml)"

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
