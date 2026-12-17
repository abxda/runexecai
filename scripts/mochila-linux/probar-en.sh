#!/usr/bin/env bash
# Prueba una mochila ya extraída en contenedores limpios de varias
# distribuciones, montada de solo lectura en una ruta distinta de donde se
# construyó. Antes instala en cada contenedor lo poco que un escritorio Linux
# ya trae y la mochila espera encontrar (ver base_de_escritorio).
#
#   scripts/mochila-linux/probar-en.sh <carpeta runtime> [imagen...]
set -uo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
RT="$(cd "${1:?uso: probar-en.sh <carpeta runtime> [imagen...]}" && pwd)"; shift
ENGINE="${CONTENEDOR:-podman}"
[ $# -gt 0 ] || set -- docker.io/library/almalinux:8 docker.io/library/debian:12 docker.io/library/ubuntu:22.04 \
  docker.io/library/ubuntu:24.04 docker.io/library/fedora:latest docker.io/opensuse/leap:15.6 docker.io/library/archlinux:latest

# Certificados raíz, fontconfig con una tipografía, expat, glib y «which»:
# vienen en cualquier instalación de escritorio, pero no en estas imágenes mínimas.
read -r -d '' BASE <<'SH' || true
if command -v apt-get >/dev/null; then
  export DEBIAN_FRONTEND=noninteractive
  apt-get update -qq >/dev/null && apt-get install -y -qq --no-install-recommends ca-certificates fontconfig fonts-dejavu-core libexpat1 libglib2.0-0 >/dev/null
elif command -v dnf >/dev/null; then
  dnf -y -q install which ca-certificates fontconfig dejavu-sans-fonts expat glib2 >/dev/null
elif command -v zypper >/dev/null; then
  zypper -n -q install which ca-certificates fontconfig dejavu-fonts libexpat1 libglib-2_0-0 >/dev/null
elif command -v pacman >/dev/null; then
  pacman -Sy --noconfirm --needed which ca-certificates fontconfig ttf-dejavu expat glib2 >/dev/null
fi
SH
# Si la imagen no logra instalar esa base (sin red, espejo caído o lento), la
# distribución se cuenta como no probada, no como fallo de la mochila.
bad=0; skipped=0
for image in "$@"; do
  echo "##### $image"
  "$ENGINE" run --rm -e RED="${RED:-si}" -e BASE="$BASE" -e ESPERA="${ESPERA:-600}" -v "$RT":/opt/otra/ruta/runtime:ro -v "$HERE/probar.sh":/probar.sh:ro "$image" \
    sh -c 'if ! timeout "$ESPERA" sh -c "$BASE" >/tmp/base.log 2>&1; then tail -n 3 /tmp/base.log; exit 75; fi; sh /probar.sh /opt/otra/ruta/runtime' 2>&1 |
    grep -v -E '^(Trying to pull|Getting image|Copying |Writing manifest|Storing signatures)'
  code="${PIPESTATUS[0]}"
  case "$code" in
    0) ;;
    75) skipped=$((skipped+1)); echo "No se pudo preparar la imagen: no se probó." ;;
    *) bad=$((bad+1)) ;;
  esac
done
if [ $bad -gt 0 ]; then echo "##### Falló en $bad de $# distribuciones."; exit 1; fi
if [ $skipped -gt 0 ]; then echo "##### Pasó en $(($# - skipped)) distribuciones; $skipped no se pudieron preparar."; exit 75; fi
echo "##### La mochila pasó en las $# distribuciones."
