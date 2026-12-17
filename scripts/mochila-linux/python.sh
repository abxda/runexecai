#!/bin/bash
# Se ejecuta DENTRO del contenedor base: así pip elige ruedas que sirven desde
# glibc 2.28, y no las de la máquina que construye.
set -euo pipefail
PY=/w/etapa/python/bin/python3
# odfpy solo se publica como fuente; es Python puro.
"$PY" -I -m pip install --no-cache-dir --no-warn-script-location --only-binary=:all: --no-binary=odfpy --disable-pip-version-check -r /scripts/python-paquetes.txt
"$PY" -I -m pip check
"$PY" -I -m pip list --format=freeze > /w/registros/python-instalado.txt
"$PY" -I -c "import numpy, pandas, pyarrow, sklearn, faiss, onnxruntime, scipy, matplotlib, openpyxl, duckdb, lxml, statsmodels; print('python listo', pandas.__version__)"
