# 1) Interfaz: Vite compila la SPA dentro de api/internal/webui/dist
FROM node:24-alpine AS web
WORKDIR /src
RUN corepack enable
COPY web/package.json web/pnpm-lock.yaml web/pnpm-workspace.yaml* ./web/
RUN cd web && pnpm install --frozen-lockfile
COPY web ./web
RUN mkdir -p api/internal/webui && cd web && pnpm exec vite build

# 2) Binario Go con la SPA embebida
FROM golang:1.27-alpine AS api
WORKDIR /src/api
COPY api/go.mod api/go.sum ./
RUN go mod download
COPY api ./
COPY --from=web /src/api/internal/webui/dist ./internal/webui/dist
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/tio ./cmd/tio

# 3) Imagen final mínima, sin shell y sin root
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=api /out/tio /tio
ENV TIO_ADDR=:8080
EXPOSE 8080
USER nonroot
ENTRYPOINT ["/tio"]
CMD ["serve"]
