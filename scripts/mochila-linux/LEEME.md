# Mochila de desarrollo para Linux x64

Estos guiones construyen la mochila de Linux: Python, R, Go, Git y GCC en una
sola carpeta que funciona donde se descomprima, sin instalar nada en el equipo.
Lleva las mismas series de versiones y los mismos paquetes de Python que la
mochila 6.0 de Windows, y todos sus paquetes de R.

    scripts/mochila-linux/construir.sh /ruta/de/trabajo

Hace falta `podman` o `docker` (`CONTENEDOR=docker`), unos 12 GB libres y red.
El resultado es `Mochila-Linux-x64-<versión>.zip`, que se instala desde
RunExecAi con **Elegir ZIP…**, igual que la de Windows.

## De dónde sale cada herramienta

| Herramienta | Origen | Qué se hace aquí |
|---|---|---|
| Python | [python-build-standalone](https://github.com/astral-sh/python-build-standalone), sin modificar | Se instalan los paquetes de `python-paquetes.txt` con ruedas binarias |
| R | [Compilación portable de Posit](https://github.com/rstudio/r-builds#portable-builds-experimental), sin modificar | Se instalan los paquetes de `r-paquetes.txt` como binarios portables |
| Go | Distribución oficial, sin modificar | Nada |
| Git | Fuentes originales | Se compila reubicable, con curl, OpenSSL y zlib dentro |
| GCC | Fuentes originales de GCC, binutils y make | Se compila con una raíz de sistema propia (C, C++ y Fortran) |

Todo se compila o se instala dentro de la imagen `manylinux_2_28` (glibc 2.28).
Por eso la mochila sirve en cualquier distribución con glibc 2.28 o posterior:
RHEL 8, Debian 10, Ubuntu 20.04 y las que vinieron después.

`versiones.env` fija cada versión y su dirección. `descargas.sha256` guarda la
huella de cada descarga, y `construir.sh` no usa ninguna sin comprobarla.

## Decisiones que conviene conocer

- **GCC lleva su propia raíz de sistema** (`gcc/sysroot`), con las cabeceras y
  bibliotecas de glibc 2.28 y del núcleo. Así compila en equipos que no tienen
  instalados los archivos de desarrollo de C, y lo que compila corre en
  cualquier Linux con glibc 2.28 o posterior. A cambio, no ve las cabeceras
  instaladas en `/usr/include` del equipo: para usar una biblioteca del sistema
  hay que pasarle sus rutas con `-I` y `-L`.
- **Los programas de C++ y Fortran guardan la ruta de las bibliotecas de este
  GCC** (`gcc/lib64`), que son más nuevas que las del sistema. Funcionan
  mientras la mochila siga en su sitio. Para llevar un programa a otro equipo,
  enlázalo con `-static-libstdc++ -static-libgcc`.
- **`git/bin/git` es un lanzador.** Busca el almacén de certificados del
  equipo, que cada distribución guarda en un sitio distinto, y arranca el Git
  verdadero, que está en `git/libexec/git-core`.
- **Git se compila sin Perl, sin Tcl/Tk y sin la parte opcional en Rust.** No
  trae `git send-email`, `git svn`, `gitk` ni `git gui`.
- **El ZIP guarda enlaces simbólicos y permisos.** RunExecAi los restaura al
  instalar y comprueba que ningún enlace lleve fuera de la mochila. Un
  descompresor corriente puede no respetarlos: instala siempre desde RunExecAi.

## Qué debe tener el equipo

Lo que cualquier escritorio Linux ya trae: glibc 2.28 o posterior, los
certificados raíz (`ca-certificates`), `fontconfig` con alguna tipografía,
`libexpat`, `glib` y la orden `which`. R usa los cinco últimos para las
gráficas y para arrancar. Los paquetes `rgl` y `tcltk` de R usan además
OpenGL y X11 para abrir ventanas.

## Probarla

`probar.sh` comprueba una mochila ya extraída sin nada más que ella en el
`PATH`. `probar-en.sh` lo ejecuta en contenedores limpios de siete
distribuciones, con la mochila montada de solo lectura en una ruta distinta de
donde se construyó:

    scripts/mochila-linux/probar-en.sh /ruta/a/RunExecAi/runtime

Si una imagen no logra instalar su base (sin red o con el espejo de paquetes
caído), esa distribución se cuenta como no probada y el guion termina con 75.
La versión 1.0 pasó en AlmaLinux 8, Debian 12, Ubuntu 22.04 y 24.04, Fedora 45,
Arch y openSUSE Tumbleweed; openSUSE Leap 15.6 no se pudo preparar.

La prueba del programa entero instala el ZIP por la API y hace un encargo con
las cinco herramientas (la instalación mueve el ZIP, así que pásale una copia):

    python3 tests/smoke.py --app <RunExecAi descomprimido> --work <carpeta> --mochila <copia del ZIP> --portable-python

`probar-aislada.sh` hace esa misma prueba dentro de un contenedor sin ninguna
herramienta instalada y exige que el aislamiento de comandos quede activo.
Sirve en equipos donde el aislamiento no arranca, como Ubuntu con AppArmor:

    scripts/mochila-linux/probar-aislada.sh <RunExecAi-…-linux-x64.tar.gz> <Mochila-Linux-x64-1.0.zip> <carpeta de trabajo>

## Las fuentes que la acompañan

GCC, binutils, make, Git, glibc, R y buena parte de los paquetes de R tienen
licencias GPL o LGPL: permiten redistribuir los programas compilados a
condición de ofrecer su código fuente en el mismo sitio. Por eso la mochila se
publica junto a tres archivos de fuentes, que arma este guion:

    python3 scripts/mochila-linux/fuentes.py <carpeta de trabajo>

Toma de `descargas` lo que compiló `construir.sh`, baja los paquetes fuente
de AlmaLinux de los que sale `gcc/sysroot`, las fuentes de R y de CPython, y
las de cada paquete en la versión instalada. Cada ZIP lleva un
`PROCEDENCIA.txt` con archivo, huella y origen. PyPI no ofrece distribución de
fuentes de `faiss-cpu`, `flatbuffers` ni `onnxruntime` (licencias MIT y
Apache, que no la exigen). Las bibliotecas de terceros que van dentro de los
binarios de Posit y de las ruedas de PyPI se redistribuyen tal como las
compilaron esos proyectos.
