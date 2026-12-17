#!/bin/bash
# Se ejecuta DENTRO del contenedor base, después de gcc.sh. Parte de lo
# compilado (/w/etapa/gcc-crudo), lo deja listo para viajar y comprueba que
# sigue compilando C, C++ y Fortran después de cambiarlo de carpeta.
set -euxo pipefail
. /scripts/versiones.env
P=/opt/mochila/gcc
SR="$P/sysroot"
rm -rf "$P" && mkdir -p /opt/mochila && cp -a /w/etapa/gcc-crudo "$P"
export PATH="$P/bin:$PATH"
TARGET="$("$P/bin/gcc" -dumpmachine)"

ln -sf gcc "$P/bin/cc"
# El enlazador busca dentro de la raíz de sistema las bibliotecas que otra
# biblioteca necesita (libstdc++ pide libgcc_s). Las de GCC viven fuera, en
# lib64: un enlace por cada una las pone a su alcance.
for lib in "$P"/lib64/lib*.so.[0-9]; do
  ln -sf "../../../lib64/$(basename "$lib")" "$SR/usr/lib64/$(basename "$lib")"
done
# Las bibliotecas de C++ y Fortran de este GCC son más nuevas que las del
# sistema. Cada programa enlazado lleva la ruta de las suyas; %R es la raíz de
# sistema ya reubicada, así que sigue valiendo si la mochila cambia de carpeta.
# El archivo «specs» debe ser el juego completo: si GCC lo encuentra, deja de
# usar los suyos de fábrica.
SPECS="$P/lib/gcc/$TARGET/$GCC_VERSION/specs"
"$P/bin/gcc" -dumpspecs > "$SPECS.nuevo"
awk 'previa == "*link:" { $0 = $0 " %{!static:%{!static-pie:-rpath %R/../lib64}}" } { print; previa = $0 }' "$SPECS.nuevo" > "$SPECS"
rm "$SPECS.nuevo"
grep -A1 '^\*link:' "$SPECS" | grep -q -- '-rpath %R/../lib64'
find "$P/lib64" "$P/lib/gcc" -type f \( -name '*.a' -o -name '*.so.*' -o -name '*.o' \) -print0 | xargs -0 -n 50 "$P/bin/strip" --strip-debug 2>/dev/null || true
rm -rf "$P/share/info" "$P/share/locale" "$P/share/doc" "$P/lib64/"*.la "$P/lib/"*.la

# Prueba de reubicación: el árbol se mueve y debe seguir compilando.
rm -rf /tmp/otra && mkdir -p /tmp/otra && cp -a "$P" /tmp/otra/gcc && mv "$P" "$P.fuera"
cd /tmp && G=/tmp/otra/gcc/bin
printf '#include <stdio.h>\nint main(void){printf("%%d\\n",6*7);return 0;}\n' > t.c
printf '#include <iostream>\n#include <vector>\n#include <numeric>\nint main(){std::vector<int> v{40,2};std::cout<<std::accumulate(v.begin(),v.end(),0)<<std::endl;}\n' > t.cpp
printf 'program t\n  print "(I0)", 6*7\nend program t\n' > t.f90
run() { env -i PATH="$G:/usr/bin" "$@"; }
run gcc t.c -o tc; test "$(./tc)" = 42
run g++ t.cpp -o tcpp; test "$(./tcpp)" = 42
run gfortran t.f90 -o tf; test "$(./tf)" = 42
run gcc -fopenmp t.c -o tomp; test "$(./tomp)" = 42
run gcc -fsanitize=address t.c -o tasan; test "$(./tasan)" = 42
run g++ -static-libstdc++ -static-libgcc t.cpp -o tcpp2; test "$(./tcpp2)" = 42
run gcc -static t.c -o tstatic || echo "sin enlace estático completo (la raíz de sistema no trae libc.a)"
readelf -d tcpp | grep -E "RUNPATH|NEEDED"
ldd tcpp
run gcc -v t.c -o tc 2>&1 | grep -E "^COLLECT_GCC_OPTIONS|collect2" | tail -n 1 | cut -c1-600
mv "$P.fuera" "$P"
rm -rf /w/etapa/gcc && cp -a "$P" /w/etapa/gcc
du -sh /w/etapa/gcc
