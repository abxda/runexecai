#!/bin/bash
# Se ejecuta DENTRO del contenedor base (glibc 2.28). Compila binutils, GCC y
# make con una raíz de sistema propia, para que el compilador funcione en
# equipos que no tienen instalados los archivos de desarrollo de C.
#
#   /w/descargas  fuentes ya descargadas      /w/etapa/gcc-crudo  lo compilado
#
# Los ajustes y la prueba de reubicación van aparte, en gcc-ajustes.sh.
set -euxo pipefail
. /scripts/versiones.env
J="$(nproc)"
P=/opt/mochila/gcc
SR="$P/sysroot"
B=/tmp/obra
rm -rf "$P" "$B"
mkdir -p "$B" "$SR/usr/lib64" "$SR/usr/include" "$SR/usr/lib"
ln -s usr/lib64 "$SR/lib64"
ln -s usr/lib "$SR/lib"

# Raíz de sistema: glibc 2.28 y cabeceras del núcleo de la imagen base. Lo que
# se compile con este GCC correrá en cualquier Linux con glibc 2.28 o posterior.
SYSROOT_PKGS="glibc glibc-devel glibc-headers kernel-headers libxcrypt libxcrypt-devel"
# La imagen base ya los trae; solo se instalan si alguno falta.
rpm -q $SYSROOT_PKGS >/dev/null || timeout 300 dnf -y -q install $SYSROOT_PKGS >/dev/null
rpm -q $SYSROOT_PKGS
for pkg in $SYSROOT_PKGS; do
  rpm -ql "$pkg" | while read -r f; do
    [ -d "$f" ] && [ ! -L "$f" ] && continue
    [ -e "$f" ] || [ -L "$f" ] || continue
    dir="$(realpath "$(dirname "$f")")"
    case "$dir" in
      /usr/include|/usr/include/*|/usr/lib64) ;;
      *) continue ;;
    esac
    mkdir -p "$SR$dir"
    cp -a "$f" "$SR$dir/"
  done
done
ls "$SR/usr/lib64" | head -80
test -f "$SR/usr/lib64/crt1.o" && test -f "$SR/usr/include/stdio.h" && test -f "$SR/usr/include/linux/limits.h"

cd "$B"
tar -xf "/w/descargas/binutils-$BINUTILS_VERSION.tar.xz"
mkdir b-binutils && cd b-binutils
"../binutils-$BINUTILS_VERSION/configure" --prefix="$P" --with-sysroot="$SR" \
  --disable-nls --disable-werror --disable-multilib --disable-gdb --disable-gdbserver --disable-sim \
  --disable-gprofng --enable-plugins --enable-deterministic-archives --enable-new-dtags \
  --without-zstd --without-debuginfod --without-msgpack >/dev/null
make -j"$J" MAKEINFO=true >/dev/null
make install-strip MAKEINFO=true >/dev/null
export PATH="$P/bin:$PATH"

cd "$B"
tar -xf "/w/descargas/gcc-$GCC_VERSION.tar.xz"
# GMP, MPFR, MPC e ISL se compilan dentro de GCC; sus fuentes se guardan con las demás.
(cd "gcc-$GCC_VERSION" && ./contrib/download_prerequisites >/dev/null && mkdir -p /w/descargas/gcc-requisitos && cp -n ./*.tar.* /w/descargas/gcc-requisitos/)
ls -la "gcc-$GCC_VERSION" | grep -E " (gmp|mpfr|mpc|isl)"
mkdir b-gcc && cd b-gcc
"../gcc-$GCC_VERSION/configure" --prefix="$P" --with-sysroot="$SR" \
  --enable-languages=c,c++,fortran --disable-multilib --disable-bootstrap --disable-nls \
  --enable-checking=release --enable-default-pie --enable-linker-build-id --enable-threads=posix \
  --enable-__cxa_atexit --enable-gnu-unique-object --without-zstd \
  --with-stage1-ldflags='-static-libstdc++ -static-libgcc' \
  --with-pkgversion="Mochila Linux x64" --with-bugurl=https://github.com/abxda/runexecai/issues >/dev/null
make -j"$J" >/w/registros/gcc-make.log 2>&1 || { tail -60 /w/registros/gcc-make.log; exit 1; }
make install-strip >/dev/null

cd "$B"
tar -xf "/w/descargas/make-$MAKE_VERSION.tar.gz"
(cd "make-$MAKE_VERSION" && ./configure --prefix="$P" --disable-nls --without-guile >/dev/null && make -j"$J" >/dev/null && make install-strip >/dev/null)


# Se guarda lo compilado tal cual: si un ajuste falla, no hay que recompilar.
mkdir -p "$P/licencias"
cp "$B/gcc-$GCC_VERSION/COPYING3" "$P/licencias/GCC-COPYING3.txt"
cp "$B/gcc-$GCC_VERSION/COPYING.RUNTIME" "$P/licencias/GCC-COPYING.RUNTIME.txt"
cp "$B/gcc-$GCC_VERSION/COPYING3.LIB" "$P/licencias/GCC-COPYING3.LIB.txt"
cp "$B/binutils-$BINUTILS_VERSION/COPYING3" "$P/licencias/binutils-COPYING3.txt"
cp "$B/make-$MAKE_VERSION/COPYING" "$P/licencias/make-COPYING.txt"
cp /usr/share/licenses/glibc/COPYING.LIB "$P/licencias/glibc-COPYING.LIB.txt"
cp /usr/share/licenses/glibc/LICENSES "$P/licencias/glibc-LICENSES.txt"
rpm -q --qf '%{NAME} %{VERSION}-%{RELEASE} %{SOURCERPM}\n' $SYSROOT_PKGS > "$P/licencias/sysroot-paquetes.txt"
rm -rf /w/etapa/gcc-crudo && mkdir -p /w/etapa && cp -a "$P" /w/etapa/gcc-crudo
bash /scripts/gcc-ajustes.sh
