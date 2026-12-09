#!/usr/bin/env sh
# Construye la imagen de producción y la exporta a un .tar para llevarla al servidor (docker load o
# Portainer > Images > Import). La imagen no lleva configuración: las variables van en .env.production
# (o en el stack de Portainer, ver deploy/docker-compose.portainer.yml).
#   sh scripts/docker-build.sh                 -> tio:latest  y  tio.tar
#   sh scripts/docker-build.sh 1.2.0           -> tio:1.2.0 (y :latest)  y  tio-1.2.0.tar
set -eu
cd "$(dirname "$0")/.."

NAME=tio
TAG=${1:-latest}
FILE=$NAME$([ "$TAG" = latest ] && echo "" || echo "-$TAG").tar

docker build -t "$NAME:$TAG" .
[ "$TAG" = latest ] || docker tag "$NAME:$TAG" "$NAME:latest"
docker save -o "$FILE" "$NAME:$TAG" "$NAME:latest"
# docker save lo crea solo legible por root; con sudo, el archivo se entrega al usuario que lo ejecutó.
chmod 644 "$FILE"
[ -n "${SUDO_USER:-}" ] && chown "$SUDO_USER:$(id -gn "$SUDO_USER")" "$FILE"
echo "Imagen exportada en $FILE ($(du -h "$FILE" | cut -f1))."
