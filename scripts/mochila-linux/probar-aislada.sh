#!/usr/bin/env bash
# Prueba RunExecAi entero con la mochila y con el aislamiento de comandos
# activo, dentro de un contenedor sin ninguna herramienta instalada. Sirve en
# equipos donde el aislamiento no arranca (por ejemplo, Ubuntu con AppArmor):
# el contenedor sí deja a bubblewrap crear sus espacios de nombres.
#
#   scripts/mochila-linux/probar-aislada.sh <RunExecAi-…-linux-x64.tar.gz> <Mochila-Linux-x64-….zip> <carpeta de trabajo>
#
# Instala la mochila por la API, hace los encargos de tests/smoke.py con el
# modelo simulado y exige que el aislamiento quede activo. El Python que mueve
# la prueba es el de <carpeta de trabajo>/etapa/python (lo deja construir.sh),
# o el que indique PYTHON_PRUEBA.
set -euo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
PACKAGE="$(realpath "${1:?uso: probar-aislada.sh <paquete> <mochila.zip> <carpeta de trabajo>}")"
ZIP="$(realpath "${2:?falta el ZIP de la mochila}")"
W="$(realpath "${3:?falta la carpeta de trabajo}")"
ENGINE="${CONTENEDOR:-podman}"
PY="${PYTHON_PRUEBA:-$W/etapa/python}"
[ -x "$PY/bin/python3" ] || { echo "No hay Python de prueba en $PY" >&2; exit 2; }
T="$W/aislada"
rm -rf "$T" && mkdir -p "$T/app" "$T/zip"
tar -C "$T/app" -xzf "$PACKAGE"
cp --reflink=auto "$ZIP" "$T/zip/"   # la instalación mueve el ZIP: se le da una copia
"$ENGINE" run --rm --security-opt seccomp=unconfined --security-opt apparmor=unconfined --security-opt unmask=ALL \
  --cap-add=SYS_ADMIN --cap-add=NET_ADMIN \
  -v "$T":/prueba -v "$PY":/pyprueba:ro -v "$HERE/../../tests":/tests:ro "${IMAGEN:-docker.io/library/ubuntu:24.04}" bash -c '
    export DEBIAN_FRONTEND=noninteractive
    apt-get update -qq >/dev/null && apt-get install -y -qq --no-install-recommends bubblewrap ca-certificates fontconfig fonts-dejavu-core libexpat1 libglib2.0-0 >/dev/null 2>&1
    cd /tests && /pyprueba/bin/python3 smoke.py --app /prueba/app/RunExecAi --work /prueba/trabajo \
      --mochila "/prueba/zip/$(ls /prueba/zip)" --portable-python --expect-isolation si'
