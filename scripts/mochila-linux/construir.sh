#!/usr/bin/env bash
# Construye la mochila de desarrollo para Linux x64: Python, R, Go, Git y GCC
# en una carpeta que funciona donde se descomprima, sin instalar nada.
#
#   scripts/mochila-linux/construir.sh <carpeta de trabajo>
#
# Necesita podman o docker (CONTENEDOR=docker), unos 12 GB libres y red. Todo se
# compila o se instala dentro de una imagen con glibc 2.28, así que el resultado
# sirve en cualquier distribución con esa versión o una posterior. Tarda unos
# 25 minutos en una máquina de 24 núcleos; casi todo es GCC.
#
# Deja <carpeta>/Mochila-Linux-x64-<versión>.zip, que se instala desde
# RunExecAi con «Elegir ZIP…». Las etapas ya terminadas no se repiten: para
# rehacer una, borra su carpeta en <carpeta>/etapa.
set -euo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
. "$HERE/versiones.env"
W="$(mkdir -p "${1:?uso: construir.sh <carpeta de trabajo>}" && cd "$1" && pwd)"
ENGINE="${CONTENEDOR:-podman}"
mkdir -p "$W/descargas" "$W/registros" "$W/etapa"

for url in "$PYTHON_URL" "$R_URL" "$GO_URL" "$GIT_URL" "$ZLIB_URL" "$OPENSSL_URL" "$CURL_URL" "$GCC_URL" "$BINUTILS_URL" "$MAKE_URL"; do
  file="$W/descargas/$(basename "$url")"
  [ -s "$file" ] || { echo "Descargando $(basename "$url")"; curl -sSL --fail -o "$file.part" "$url" && mv "$file.part" "$file"; }
done
# Ninguna descarga se usa sin comprobar su huella.
(cd "$W/descargas" && sha256sum --check --quiet "$HERE/descargas.sha256")

inside() { # guion, registro
  echo "== $1 (registro en $W/registros/$2)"
  "$ENGINE" run --rm -v "$W":/w -v "$HERE":/scripts:ro "$BASE_IMAGE" bash "/scripts/$1" > "$W/registros/$2" 2>&1 \
    || { tail -n 40 "$W/registros/$2"; echo "Falló $1" >&2; exit 1; }
}

[ -x "$W/etapa/gcc/bin/gcc" ] || inside gcc.sh gcc.log
[ -x "$W/etapa/git/bin/git" ] || inside git.sh git.log
[ -x "$W/etapa/go/bin/go" ] || tar -C "$W/etapa" -xzf "$W/descargas/$(basename "$GO_URL")"
if [ ! -x "$W/etapa/python/bin/python3" ]; then
  tar -C "$W/etapa" -xzf "$W/descargas/$(basename "$PYTHON_URL")"
  inside python.sh python.log
fi
if [ ! -x "$W/etapa/R/bin/Rscript" ]; then
  rm -rf "$W/etapa/R.tmp" && mkdir "$W/etapa/R.tmp"
  tar -C "$W/etapa/R.tmp" -xzf "$W/descargas/$(basename "$R_URL")"
  mv "$W/etapa/R.tmp/$R_VERSION" "$W/etapa/R" && rmdir "$W/etapa/R.tmp"
  inside r.sh r.log
fi

ZIP="$W/Mochila-Linux-x64-$MOCHILA_VERSION.zip"
rm -f "$ZIP"
python3 "$HERE/empaquetar.py" "$W/etapa" "$ZIP"
(cd "$W" && sha256sum "$(basename "$ZIP")" | tee "SHA256SUMS-Mochila-Linux-$MOCHILA_VERSION.txt")
