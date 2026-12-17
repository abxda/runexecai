#!/bin/sh
# Prueba una mochila ya extraída con nada más que ella en el PATH. Sirve dentro
# de un contenedor limpio de cualquier distribución:
#
#   podman run --rm -v <runtime>:/opt/otra/ruta/runtime:ro -v <este guion>:/probar.sh:ro IMAGEN sh /probar.sh /opt/otra/ruta/runtime
#
# Cada línea «ok» o «FALLA» es una comprobación; sale con 1 si alguna falla.
RT="${1:?uso: probar.sh <carpeta runtime>}"
RED="${RED:-si}"
T="$(mktemp -d)"; cd "$T" || exit 2
export HOME="$T" PATH="$RT/python/bin:$RT/R/bin:$RT/go/bin:$RT/git/bin:$RT/gcc/bin:/usr/bin:/bin"
export PYTHONNOUSERSITE=1 R_LIBS_USER=NULL GOPROXY=off GOFLAGS=-mod=mod GOTOOLCHAIN=local GOCACHE="$T/gocache" MPLBACKEND=Agg
fails=0
check() { # nombre, salida esperada al final, comando...
  name="$1"; want="$2"; shift 2
  out="$("$@" 2>&1)"; code=$?
  last="$(printf '%s' "$out" | tail -n 1)"
  if [ $code -eq 0 ] && [ "$last" = "$want" ]; then echo "ok    $name"; else echo "FALLA $name -> ($code) $(printf '%s' "$out" | tail -n 6 | cut -c1-300)"; fails=$((fails+1)); fi
}
. /etc/os-release 2>/dev/null; echo "== ${PRETTY_NAME:-?} · $(ldd --version 2>&1 | head -n 1)"
for c in python3 Rscript go git gcc make; do printf '   %s -> %s\n' "$c" "$(command -v $c)"; done

cat > t.py <<'PY'
import numpy, pandas, scipy, sklearn, pyarrow, duckdb, faiss, onnxruntime, lxml, statsmodels, matplotlib, PIL, ssl, sqlite3
import openpyxl, matplotlib.pyplot as plt
df = pandas.DataFrame({"mes": ["ene", "ene", "feb"], "importe": [40, 2, 80]})
df.groupby("mes", as_index=False).sum().to_excel("r.xlsx", index=False)
back = pandas.read_excel("r.xlsx")
plt.plot([1, 2, 3]); plt.title("prueba"); plt.savefig("g.png")
df.to_parquet("d.parquet"); n = duckdb.sql("select sum(importe) from 'd.parquet'").fetchone()[0]
import os; assert os.path.getsize("g.png") > 2000 and n == 122
print(int(back.loc[back.mes == "ene", "importe"].iloc[0]))
PY
check "Python: pandas, Excel, gráfica, Parquet y DuckDB" 42 python3 t.py
check "python (sin el 3) es el mismo" 42 python t.py
check "pip check" "No broken requirements found." pip check
check "pytest arranca desde su guion" 42 sh -c 'pytest --version >/dev/null && echo 42'
check "ruff arranca" 42 sh -c 'ruff --version >/dev/null && echo 42'

cat > t.R <<'RS'
suppressPackageStartupMessages({library(ggplot2); library(dplyr)})
d <- data.frame(mes = c("ene", "ene", "feb"), importe = c(40, 2, 80)) |> group_by(mes) |> summarise(importe = sum(importe))
ggsave("r.png", ggplot(d, aes(mes, importe)) + geom_col(), width = 4, height = 3, dpi = 80)
stopifnot(file.size("r.png") > 2000)
cat(d$importe[d$mes == "ene"], "\n")
RS
check "R: dplyr y gráfica con ggplot2" "42 " Rscript --vanilla t.R
cat > todos.R <<'RS'
pk <- rownames(installed.packages())
options(rgl.useNULL = TRUE)
bad <- character()
for (p in pk) {
  ok <- tryCatch(suppressWarnings(suppressPackageStartupMessages(requireNamespace(p, quietly = TRUE))), error = function(e) FALSE)
  if (!isTRUE(ok)) bad <- c(bad, p)
}
# rgl y tcltk abren bibliotecas gráficas del escritorio (OpenGL, X11): sin
# pantalla no cargan, y eso no es un defecto de la mochila.
screen <- intersect(bad, c("rgl", "tcltk"))
bad <- setdiff(bad, screen)
cat(length(pk), "paquetes;", length(bad), "no cargan:", bad, "| piden escritorio gráfico:", screen, "\n")
cat(if (length(bad) == 0) "42" else "falla", "\n")
RS
check "R: cargan todos los paquetes instalados" "42 " Rscript --vanilla todos.R
Rscript --vanilla todos.R 2>/dev/null | head -n 1 | cut -c1-400 | sed 's/^/   /'
cat > geo.R <<'RS'
suppressPackageStartupMessages(library(sf))
p <- st_sfc(st_point(c(-99.13, 19.43)), crs = 4326)
q <- st_transform(p, 32614)
stopifnot(abs(st_coordinates(q)[1] - 486356) < 2000)
cat(42, "\n")
RS
check "R: sf transforma coordenadas con su PROJ" "42 " Rscript --vanilla geo.R

printf 'package main\nimport "fmt"\nfunc main(){fmt.Println(6*7)}\n' > sum.go
printf 'package main\n// int f(void){return 42;}\nimport "C"\nimport "fmt"\nfunc main(){fmt.Println(C.f())}\n' > cgo.go
check "Go compila y ejecuta" 42 sh -c 'go build -o sumgo sum.go && ./sumgo'
check "Go con C (cgo) usa el GCC de la mochila" 42 sh -c 'CGO_ENABLED=1 go build -o sumcgo cgo.go && ./sumcgo'

printf '#include <stdio.h>\n#include <math.h>\n#include <pthread.h>\nint main(void){printf("%%d\\n",(int)sqrt(1764.0));return 0;}\n' > s.c
printf '#include <iostream>\n#include <vector>\n#include <numeric>\n#include <format>\nint main(){std::vector<int> v{40,2};std::cout<<std::format("{}",std::accumulate(v.begin(),v.end(),0))<<std::endl;}\n' > s.cpp
printf 'program s\n  print "(I0)", 6*7\nend program s\n' > s.f90
check "GCC compila C sin archivos de desarrollo en el equipo" 42 sh -c 'gcc s.c -o sc -lm -lpthread && ./sc'
check "cc es el mismo compilador" 42 sh -c 'cc s.c -o scc -lm && ./scc'
check "C++ (con su biblioteca más nueva que la del sistema)" 42 sh -c 'g++ -std=c++20 s.cpp -o scpp && ./scpp'
check "C++ enlazado estático" 42 sh -c 'g++ -std=c++20 -static-libstdc++ -static-libgcc s.cpp -o scpp2 && ./scpp2'
check "Fortran" 42 sh -c 'gfortran s.f90 -o sf && ./sf'
check "OpenMP" 42 sh -c 'gcc -fopenmp s.c -o somp -lm && ./somp'
check "make" 42 sh -c 'printf "r:\n\t@echo 42\n" > Makefile && make -s r'

check "Git: iniciar, añadir y confirmar" 42 sh -c 'git init -q rep && cd rep && echo a > a && git add a && git -c user.name=p -c user.email=p@example.invalid commit -q -m uno && git log --oneline | wc -l | grep -q 1 && echo 42'
if [ "$RED" = si ]; then
  check "Git: HTTPS con los certificados del equipo" 42 sh -c 'git ls-remote https://github.com/git/git.git HEAD | grep -q HEAD && echo 42'
fi
cd /; rm -rf "$T"
[ $fails -eq 0 ] && echo "Todas las comprobaciones pasaron." || echo "FALLARON $fails comprobaciones."
[ $fails -eq 0 ]
