#!/bin/bash
# Se ejecuta DENTRO del contenedor base. Instala los paquetes de R como
# binarios portables (con sus bibliotecas dentro), nunca compilando.
set -euo pipefail
. /scripts/versiones.env
export R_REPO
/w/etapa/R/bin/Rscript --vanilla - <<'RS'
options(repos = c(CRAN = Sys.getenv("R_REPO")), Ncpus = parallel::detectCores(), timeout = 600,
        HTTPUserAgent = sprintf("R/%s R (%s)", getRversion(),
                                paste(getRversion(), R.version[["platform"]], R.version[["arch"]], R.version[["os"]])))
want <- read.table("/scripts/r-paquetes.txt", comment.char = "#", stringsAsFactors = FALSE)$V1
only <- Sys.getenv("SOLO")
if (nzchar(only)) want <- strsplit(only, ",")[[1]]
missing <- setdiff(want, rownames(installed.packages()))
cat(length(want), "pedidos,", length(missing), "por instalar\n")
if (length(missing)) install.packages(missing, type = "source")   # el servidor responde con binarios
have <- installed.packages()
left <- setdiff(want, rownames(have))
write.csv(have[, c("Package", "Version", "Built", "NeedsCompilation")], "/w/registros/r-instalado.csv", row.names = FALSE)
if (length(left)) { cat("FALTAN:", left, "\n"); quit(status = 1) }
cat("R listo:", nrow(have), "paquetes\n")
RS
