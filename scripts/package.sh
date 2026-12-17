#!/usr/bin/env bash
# Arma los paquetes de RunExecAi: el programa, el motor (Zero, rama lean) y los
# textos de licencia. Uso:
#
#   scripts/package.sh 0.1.0
#
# El motor se compila desde https://github.com/abxda/zero en el commit que fija
# engine.ref. Para usar una copia local ya descargada: ZERO_SRC=/ruta/a/zero.
set -euo pipefail

VERSION="${1:?uso: scripts/package.sh <versión>}"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
OUT="$ROOT/dist"
REF="$(tr -d '[:space:]' < "$ROOT/engine.ref")"
ENGINE_VERSION="$(tr -d '[:space:]' < "$ROOT/engine.version")"
ZERO_SRC="${ZERO_SRC:-$ROOT/.cache/zero}"

if [ ! -d "$ZERO_SRC/.git" ]; then
  git clone --quiet https://github.com/abxda/zero.git "$ZERO_SRC"
  git -C "$ZERO_SRC" checkout --quiet --detach "$REF"
fi
if [ "$(git -C "$ZERO_SRC" rev-parse HEAD)" != "$REF" ]; then
  echo "El motor en $ZERO_SRC no está en el commit de engine.ref ($REF)." >&2
  exit 1
fi
if [ -n "$(git -C "$ZERO_SRC" status --porcelain --untracked-files=no)" ]; then
  echo "El motor en $ZERO_SRC tiene cambios sin confirmar." >&2
  exit 1
fi

export CGO_ENABLED=0 GOFLAGS=-trimpath
rm -rf "$OUT"
mkdir -p "$OUT/test"

build() { # so arquitectura etiqueta extensión
  local goos="$1" goarch="$2" label="$3" ext="$4"
  local stage="$OUT/stage/$label/RunExecAi"
  mkdir -p "$stage/engine"
  local helpers=(zero)
  [ "$goos" = windows ] && helpers+=(zero-windows-command-runner zero-windows-sandbox-setup)
  [ "$goos" = linux ] && helpers+=(zero-linux-sandbox zero-seccomp)
  for cmd in "${helpers[@]}"; do
    (cd "$ZERO_SRC" && GOOS="$goos" GOARCH="$goarch" go build \
      -ldflags "-s -w -X github.com/Twigpine/zero/internal/cli.version=$ENGINE_VERSION" \
      -o "$stage/engine/$cmd$ext" "./cmd/$cmd")
  done
  cp "$ROOT/third_party/zero/LICENSE" "$stage/engine/LICENSE"
  cp "$ZERO_SRC/LEAN.md" "$stage/engine/LEAN.md"

  if [ "$goos" = windows ] && [ -n "${PYTHON_ADAPTER:-}" ]; then
    local adapter="$stage/engine/python-3.13.15"
    mkdir -p "$adapter"
    cp "$PYTHON_ADAPTER/PCbuild/amd64/python.exe" "$PYTHON_ADAPTER/PCbuild/amd64/python313.dll" "$PYTHON_ADAPTER/LICENSE" "$adapter/"
    echo "Modified CPython 3.13.15 uses ProcessPrng for random bytes on Windows. See scripts/build_python.py." > "$adapter/CHANGES.txt"
  fi

  local gui=""
  [ "$goos" = windows ] && gui="-H windowsgui"
  (cd "$ROOT" && GOOS="$goos" GOARCH="$goarch" go build \
    -ldflags "-s -w -X main.version=$VERSION $gui" -o "$stage/runexecai$ext" ./cmd/runexecai)
  # La misma compilación con un número viejo, para probar la actualización.
  (cd "$ROOT" && GOOS="$goos" GOARCH="$goarch" go build \
    -ldflags "-s -w -X main.version=0.0.1 $gui" -o "$OUT/test/runexecai-0.0.1-$label$ext" ./cmd/runexecai)

  cp "$ROOT/LICENSE" "$ROOT/NOTICE" "$stage/"
  cp "$ROOT/docs/LEEME.txt" "$stage/LEEME.txt"

  local name="RunExecAi-$VERSION-$label"
  if [ "$goos" = windows ]; then
    (cd "$OUT/stage/$label" && python3 -c "
import sys, zipfile, pathlib
with zipfile.ZipFile(sys.argv[1], 'w', zipfile.ZIP_DEFLATED, compresslevel=9) as z:
    for p in sorted(pathlib.Path('RunExecAi').rglob('*')):
        if p.is_file():
            z.write(p, p.as_posix())
" "$OUT/$name.zip")
  else
    tar -C "$OUT/stage/$label" --owner=0 --group=0 --numeric-owner -czf "$OUT/$name.tar.gz" RunExecAi
  fi
}

build windows amd64 windows-x64 .exe
build linux amd64 linux-x64 ""

(cd "$OUT" && sha256sum RunExecAi-* > SHA256SUMS.txt)
rm -rf "$OUT/stage"
ls -l "$OUT" "$OUT/test"
