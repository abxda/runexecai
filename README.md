<p align="center"><img src="web/img/logo.svg" width="88" alt="RunExecAi"></p>
<h1 align="center">RunExecAi</h1>
<p align="center">Dirige a un agente de IA que trabaja sobre una carpeta.<br>Tú encargas, él hace, y tú ves qué hizo, qué le permitiste y cuánto llevas gastado.</p>

[Descargar la mochila 6.0 para Windows x64](https://github.com/abxda/runexecai/releases/download/v0.3.1/Mochila-Windows-x64-6.0-sin-VC.zip) · [Cómo instalarla](#mochila-60-para-windows-x64)

![RunExecAi crea un resumen mensual en Excel y conserva el libro original](docs/img/bitacora.png)

*RunExecAi 0.4.0 en Windows. Ejemplo con un libro de ventas y un modelo simulado. El agente creó Resumen.xlsx y conservó el original.*

RunExecAi es un programa portable para Windows y Linux. Se parece a un entorno de desarrollo en que trabaja sobre una carpeta de proyecto, pero **no edita código**: el trabajo lo hace un agente, y la pantalla está hecha para que una persona lo dirija y lo vigile. Funciona con cualquier modelo que hable el protocolo de OpenAI (vLLM, Ollama, LM Studio…), incluido uno que corra dentro de tu red.

## Descargar

Baja el paquete de tu sistema desde la **[última versión](https://github.com/abxda/runexecai/releases/latest)**, descomprímelo donde tengas permiso de escritura y abre el programa:

| Sistema | Paquete | Abrir |
|---|---|---|
| Windows (x64) | `RunExecAi-…-windows-x64.zip` | doble clic en `runexecai.exe` |
| Linux (x64) | `RunExecAi-…-linux-x64.tar.gz` | `./runexecai` |

No se instala nada. La primera vez te pide la dirección de tu modelo; después eliges o creas una carpeta de proyecto y escribes tu primer encargo. La ventana usa Edge o Chrome si están en el equipo; si no, se abre en tu navegador.

Puedes pegar la dirección del servidor terminada en `/v1` o `/v1/models`. Si ofrece varios modelos, comprueba el elegido en **Proyectos → Cambiar**. Usa un servidor de confianza: recibirá tus encargos y los archivos que lea la IA.

Para empezar sin archivos elige **Nuevo proyecto**. En la bitácora, pulsa un ejemplo para añadirlo al borrador, ajústalo y pulsa **Enviar encargo**. Puedes consultar otras vistas sin perder el borrador mientras mantengas abierto el proyecto. En ventanas estrechas, alterna entre **Archivos**, **Encargos** y **Resultados**.

El ejecutable de Windows no está firmado: Windows avisa la primera vez («Más información» → «Ejecutar de todas formas»).

## Qué ves

- **Bitácora.** Cada encargo es una tarjeta con sus pasos: qué leyó, qué archivo creó o cambió, qué comando ejecutó y con qué permiso. Cada encargo se puede deshacer: los archivos vuelven a como estaban y lo retirado queda en una papelera dentro del proyecto.
- **Panel de instrumentos.** Qué hace el agente ahora, botón de detener, memoria de trabajo del modelo en porcentaje, gasto de la sesión en tokens y nivel de autonomía.
- **Mapa de archivos.** El proyecto, con marcas de lo que el agente creó, cambió o solo leyó. Vista previa, diferencias y «abrir con el programa del sistema». RunExecAi no trae editor.
- **Resultados.** Las tablas, gráficas y documentos que produce el agente, listos para abrir.
- **Memoria.** Cada sesión se guarda sola dentro del proyecto con un resumen escrito por el modelo. Se puede buscar en ellas y retomarlas: el agente parte del resumen, no de la conversación entera.
- **Gasto.** Cuánto leyó y escribió el modelo, encargo por encargo, y «Resumir y seguir» cuando la memoria de trabajo se llena.
- **Permisos.** El nivel de autonomía, lo que el agente puede hacer ahora sin preguntar y el historial de todas las decisiones.

| Pide permiso antes de actuar | Tema oscuro |
|---|---|
| ![Permiso](docs/img/permiso.png) | ![Oscuro](docs/img/oscuro.png) |

## Cómo protege tu equipo

El agente trabaja **dentro de la carpeta del proyecto**. Salir de ella requiere que tú lo apruebes en ese momento, sea cual sea el nivel de autonomía.

| | |
|---|---|
| Escribir archivos | Las herramientas de archivos del motor no escriben fuera del proyecto (ni de las carpetas que añadas en Ajustes), ni siquiera con permiso. |
| Aislamiento del sistema | Al abrir, un programa de prueba intenta crear un archivo dentro de su carpeta y otro fuera. Para dar por buena la protección debe poder escribir dentro y recibir una denegación fuera. También intenta conectarse a un servicio de prueba en este equipo. «Solo archivos» significa que debes contar con que los comandos pueden usar la red. Salir del aislamiento requiere permiso aparte. |
| Ejecutar comandos | Cada comando te pide permiso, salvo que el nivel de autonomía o una regla de la sesión lo cubran. Si el comando nombra una ruta de fuera del proyecto (`..`, `C:\…`, `~`, `$HOME`…), pregunta siempre, también en automático. |
| Niveles | «Pregúntame todo», «Pregunta antes de ejecutar» y «Automático». El automático se confirma, dura un encargo o una sesión y vuelve solo al nivel anterior. |
| Internet | El motor no tiene herramientas de red de fábrica. La búsqueda web se enciende a mano, dura una sesión y cada consulta te pide permiso mostrando el texto que saldría. |
| Tu modelo | Lo que encargas y lo que el agente lee viaja al servidor del modelo que configures. Si está en tu red, no sale de ella; la pantalla indica si es interno o externo. |
| El programa | Solo escucha en `127.0.0.1`, exige un token por arranque y rechaza peticiones de otras páginas. Guarda sus ajustes en su propia carpeta y la bitácora en la del proyecto; no escribe en ningún otro sitio. |

**Dónde está el límite.** La cabecera dice siempre en cuál de los dos casos estás:

- **Comandos aislados.** El sistema operativo impide que un comando escriba fuera del proyecto o use la red. Es el caso de Linux cuando el sistema permite a `bubblewrap` crear espacios de nombres.
- **Sin aislamiento.** Un comando aprobado tiene los permisos de tu cuenta. RunExecAi pregunta si el texto menciona una ruta de fuera, pero no puede controlar lo que haga el programa por dentro.
- **Windows en pruebas.** Con aislamiento se usa cmd. En el equipo de prueba la escritura de fuera quedó bloqueada y la conexión local funcionó. No se probaron los filtros de red con administrador. R y Python devolvieron 42. Git de la mochila sigue fallando con la restricción. La prueba de conexión local no certifica todos los destinos ni protocolos.

## Herramientas portables

### Mochila 6.0 para Windows x64

[Descargar el ZIP de la mochila 6.0](https://github.com/abxda/runexecai/releases/download/v0.3.1/Mochila-Windows-x64-6.0-sin-VC.zip) (1,15 GB) · [Comprobar la descarga con SHA-256](https://github.com/abxda/runexecai/releases/download/v0.3.1/SHA256SUMS-Mochila-6.0.txt)

La mochila es opcional. Incluye Python 3.13.15 con pandas, NumPy, openpyxl y Matplotlib, además de R 4.6.1, Go 1.26.5, Git 2.55.0 y GCC 16.2.0. La novedad de la 6.0 es que Python puede arrancar con el aislamiento de archivos de Windows. La protección la aplica el motor cuando está disponible y activada. Instalar la mochila por sí sola no activa el aislamiento.

1. Reserva 5 GB libres y descarga la mochila. **Deja el ZIP sin descomprimir.**
2. Abre RunExecAi 0.3.1 o posterior. Pulsa **Elegir ZIP…** al inicio o en **Ajustes → Mochila de desarrollo**.
3. Selecciona el ZIP y confirma **Mover y configurar**. El programa comprueba las cinco herramientas antes de retirar el ZIP de su ubicación inicial.

**Si ya tienes la 5.0**, descomprime el programa en una carpeta nueva e instala allí la 6.0. Así puedes conservar la copia anterior. El instalador no sobrescribe otra carpeta `runtime` ni otro ZIP del mismo nombre.

**Pruebas en Windows.** Se comprobó la instalación en 0.3.1. Con el motor de la versión 0.4.0 se probaron Excel, gráficos y la denegación de escrituras externas. En este equipo, R imprimió el resultado y falló al cerrar después de cargar ggplot2 o dplyr. Git sigue teniendo limitaciones dentro del aislamiento. Usa solo mochilas de confianza.

**Visual C++ en Windows.** Para la variante sin bibliotecas de Microsoft usa una versión de RunExecAi con comprobación de Visual C++ (posterior a 0.3.0). Si falta este componente, pulsa **Descargar de Microsoft**, abre el instalador, comprueba que el editor sea Microsoft Corporation y sigue sus instrucciones. Vuelve al asistente y pulsa **Ya lo instalé · Comprobar**. No se mueve el ZIP hasta que el equipo esté preparado. En una red sin internet, trae el [instalador oficial x64](https://aka.ms/vc14/vc_redist.x64.exe) desde otro equipo. Windows puede solicitar permisos de administrador.

Las herramientas se ejecutan en Windows sin modificar el `PATH` del sistema. La mochila no incluye un modelo: los encargos siguen yendo al servidor de IA configurado. El ZIP no incluye los redistribuibles de Microsoft. Al instalar, RunExecAi crea copias locales de las bibliotecas del propio equipo con los nombres y rutas que necesitan NumPy, pandas, PyArrow y scikit-learn. No redistribuyas la carpeta extraída: usa el ZIP original y comprueba los requisitos en cada equipo.

<details>
<summary>Fuentes, licencias y preparación de la mochila</summary>

[Fuentes de CPython y modificación de la 6.0](https://github.com/abxda/runexecai/releases/download/v0.3.1/Fuentes-6.0-CPython.zip). El resto de componentes comparte los siete archivos de fuentes de la [mochila 5.0](https://github.com/abxda/runexecai/releases/tag/v0.3.1). Los avisos de licencia están en `runtime/avisos-licencias` y `runtime/python`.

El script `scripts/mochila6.py` comprueba la huella del ZIP original de la 5.0 sin VC. Usa el artefacto `python-windows` descomprimido en una carpeta llamada `adapter`. Conserva el ZIP original y crea otro con el intérprete adaptado.

```powershell
python scripts/mochila6.py Mochila-Windows-x64-5.0-sin-VC.zip adapter Mochila-Windows-x64-6.0-sin-VC.zip
```

</details>

### Mochila 1.0 para Linux x64

Lleva las mismas cinco herramientas que la de Windows: Python 3.13.18 con los mismos 86 paquetes y versiones, R 4.6.1 con todos los paquetes de aquella (ggplot2, dplyr, sf y 290 más), Go 1.26.5, Git 2.55.0 y GCC 16.2.0 con C, C++, Fortran y `make`. Funciona en cualquier distribución con glibc 2.28 o posterior (RHEL 8, Debian 10, Ubuntu 20.04 y las que vinieron después) y se instala igual: **Elegir ZIP…** al inicio o en **Ajustes → Mochila de desarrollo**. RunExecAi rechaza una mochila de Windows en Linux y al revés, antes de mover nada.

Descarga la [mochila 1.0 para Linux](https://github.com/abxda/runexecai/releases/download/v0.3.1/Mochila-Linux-x64-1.0.zip) (1,24 GB; 3,3 GB al extraer) y comprueba su huella con [SHA256SUMS-Mochila-Linux-1.0.txt](https://github.com/abxda/runexecai/releases/download/v0.3.1/SHA256SUMS-Mochila-Linux-1.0.txt). **No la descomprimas.**

**Necesita una versión de RunExecAi posterior a la 0.4.0.** La 0.4.0 solo instala mochilas en Windows. Hasta que se publique la siguiente, en Linux hay que compilar el programa desde `main` con `scripts/package.sh`.

Código fuente de lo que contiene, con su procedencia: [GCC, Git y glibc](https://github.com/abxda/runexecai/releases/download/v0.3.1/Fuentes-Linux-1.0-GCC-Git.zip), [R y sus paquetes](https://github.com/abxda/runexecai/releases/download/v0.3.1/Fuentes-Linux-1.0-R.zip) y [Python y sus paquetes](https://github.com/abxda/runexecai/releases/download/v0.3.1/Fuentes-Linux-1.0-Python.zip). No hacen falta para usarla.

También puedes construirla tú en unos diez minutos con un solo guion, que necesita `podman` o `docker`:

```bash
scripts/mochila-linux/construir.sh /ruta/de/trabajo
```

[De dónde sale cada herramienta, qué decisiones se tomaron y cómo probarla](scripts/mochila-linux/LEEME.md).

**Qué debe tener el equipo.** Lo que un escritorio Linux ya trae: certificados raíz, `fontconfig` con alguna tipografía, `libexpat`, `glib` y la orden `which`. No hace falta tener instalados Python, R, Go, Git ni un compilador.

**Pruebas en Linux.** Con la mochila montada de solo lectura en otra ruta y nada más en el `PATH`, las cinco herramientas pasaron en contenedores limpios de AlmaLinux 8, Debian 12, Ubuntu 22.04 y 24.04, Fedora 45, Arch y openSUSE Tumbleweed: Excel, Parquet y gráficas con Python; carga de los 293 paquetes de R y una gráfica con ggplot2; compilación de C, C++, Fortran, Go y Go con C; y Git por HTTPS. RunExecAi la instaló por la interfaz y con el aislamiento de comandos activo hizo encargos con las cinco. Con un modelo real se probaron un resumen en Excel, una gráfica con R y programas en C y Go.

**Límites.** GCC trae su propia raíz de sistema y no ve las cabeceras instaladas en `/usr/include`. Los programas de C++ y Fortran que compila guardan la ruta de las bibliotecas de la mochila: para llevarlos a otro equipo hay que enlazarlos con `-static-libstdc++ -static-libgcc`. No hay enlace estático completo (`-static`). Git no incluye `gitk`, `git gui`, `git svn` ni `git send-email`. No se probó instalar paquetes nuevos de R o de Python que necesiten compilarse.

### Trabajar con Excel en Windows

Con la mochila de Python 3.13.15 de 64 bits y openpyxl, puedes pedir «Lee las ventas, agrúpalas por mes y guarda el resultado en un libro nuevo llamado Resumen.xlsx. Conserva el original». El paquete de Windows preparado por GitHub incluye un intérprete compatible con el aislamiento. Utiliza las bibliotecas de la mochila sin reemplazar sus archivos. El intérprete por sí solo no incluye la mochila ni sus bibliotecas.

Comprueba en Permisos que el aislamiento de archivos esté activo. Cada comando crea una carpeta temporal propia dentro del proyecto. Al terminar quita la carpeta si queda vacía. Si el programa deja archivos, podrás verlos en una carpeta cuyo nombre empieza por `.rx-temp-`. Otras versiones de Python no se sustituyen automáticamente.

### Elegir el acceso a archivos y a internet

Pulsa el escudo para ver las opciones que se han comprobado en tu equipo. Con «Solo archivos» los comandos pueden usar la red. «Sin aislamiento» permite que un comando aprobado actúe con los permisos de tu cuenta. Al elegirlo verás una advertencia. El cambio se aplica al siguiente encargo. La búsqueda web del agente se enciende por separado. Desactivarla por sí sola no corta el acceso a internet de otros programas.

Para añadir una biblioteca, pide que se guarde en una carpeta nueva del proyecto y que se compruebe con otro encargo. Una biblioteca puede ejecutar programas. Usa solo fuentes de confianza.

### Usar una carpeta sin comprimir

Si tienes una carpeta con Python, R, Go, Git o GCC portables, ponla junto al programa con el nombre `runtime`, o indícala en Ajustes. No se copia: se usa donde está.

```
RunExecAi\
  runexecai.exe
  engine\            el agente (Zero, rama lean)
  runtime\           tus herramientas portables (opcional)
    python\python.exe
    R\bin\Rscript.exe
    go\bin\go.exe
    git\cmd\git.exe
    w64devkit\bin\gcc.exe
  data\              tus ajustes (se crea al abrir)
```

Al abrir, RunExecAi comprueba cada herramienta, escribe `INVENTARIO.md` con versiones y paquetes de Python y de R, pone esas carpetas al principio del `PATH` del agente y deja una copia del inventario en cada proyecto para que el agente lo consulte. Lo que no esté en `runtime` se busca en el equipo.

## Actualizaciones

Al abrir, RunExecAi consulta la página pública de versiones de este repositorio. Si hay una más nueva lo avisa; con «Descargar y reiniciar» baja el paquete, comprueba su suma SHA-256 contra la publicada, reemplaza el programa y el motor, y vuelve a arrancar en la misma ventana. Tus ajustes, tu `runtime` y tus proyectos no se tocan. No se envía nada tuyo, y se apaga en Ajustes. En una red sin salida a internet simplemente no encuentra nada.

## Cómo está hecho

Un solo ejecutable en Go, sin dependencias externas. Sirve la interfaz (HTML, CSS y JavaScript sin bibliotecas, incrustados en el binario) en un puerto local y la abre en una ventana de aplicación. Al agente lo maneja por [ACP](https://agentclientprotocol.com) hablando con `engine/zero acp --lean`.

El motor es [Zero](https://github.com/Twigpine/zero) en una variante con modo «lean» (instrucciones y herramientas recortadas para modelos locales, sin servidores de internet de fábrica), mantenida en [abxda/zero, rama `lean`](https://github.com/abxda/zero/tree/lean). El commit exacto que se empaqueta está en `engine.ref`. RunExecAi mantiene al motor en modo «preguntar» y es RunExecAi quien responde cada permiso según tu nivel de autonomía y tus reglas, y quien lo anota.

```
cmd/runexecai     arranque, ventana, reinicio tras actualizar
internal/core     estado, permisos, proyecto, puntos de restauración, memoria, actualizador
internal/acp      cliente JSON-RPC del motor
internal/server   API local y eventos para la interfaz
web/              la interfaz
tests/            modelo simulado, prueba por la API y prueba de la interfaz en navegador
```

### Compilar

Hace falta Go 1.22 o posterior (el motor descarga solo la versión que necesita) y Git.

```
scripts/package.sh 0.1.0      # deja los paquetes de Windows y Linux en dist/
```

### Probar

```
go test ./...
python tests/smoke.py --app <carpeta RunExecAi> --work <carpeta temporal>
node tests/ui.mjs <carpeta RunExecAi> <carpeta temporal> <carpeta de capturas>
```

Las dos últimas arrancan un paquete ya descomprimido contra un modelo simulado y comprueban que el agente escribe archivos y ejecuta comandos de verdad, los permisos, los niveles, deshacer, la memoria y la interfaz. El flujo de GitHub Actions las corre en Windows y en Linux en cada cambio; al publicar una versión, comprueba además que una copia vieja se actualiza sola hasta ella.

## Estado

Windows x64 y Linux x64. macOS no tiene paquete todavía; el código no tiene nada específico que lo impida, pero no se ha probado.

## Licencia

[Apache 2.0](LICENSE). El motor incluido en los paquetes es Zero, bajo licencia MIT ([texto](third_party/zero/LICENSE)); ver [NOTICE](NOTICE). RunExecAi no está afiliado al proyecto Zero.

## Novedades de 0.4.0

La franja superior separa lo que está disponible de lo que el agente usa. Al pulsar el escudo puedes revisar la prueba de escritura y cambiar la protección para el próximo encargo. En la bitácora, pulsa un contador para ver solo esos pasos. Un permiso rechazado no cuenta como ejecución.

### Habilidades

En **Habilidades** puedes guardar una instrucción corta. Empieza pausada. Al activarla podrá consultarse en tus proyectos, sin permisos nuevos. Se guardan en `data/habilidades`. Se eligen hasta tres según las palabras de tu encargo. El texto completo se entrega al consultarlo. Los ejemplos y las cifras de uso quedan en el equipo.

**Habilidades automáticas** empieza apagado. Tras un minuto sin encargos, examina textos y tipos de pasos de los proyectos recientes. No usa las respuestas de las herramientas. Elimina datos reconocibles, pero puede quedar información sensible. En modo local compara en el equipo y envía ejemplos limpios al servidor del modelo para redactar la propuesta. En modo de red también envía los extractos para compararlos. Para el modo local hace falta instalar por separado el servidor y los pesos descritos en [el diseño](docs/diseno/plan.md). Revisa cada propuesta antes de activarla.

![Biblioteca de habilidades](docs/img/habilidades.png)

### Conexiones

En **Ajustes → Conexiones (MCP)** registra un programa de confianza o una dirección HTTPS y las acciones que ofrece. Se guarda apagada. Elige las acciones y enciéndela para la sesión. El programa puede arrancar y consultar el catálogo en cada encargo. Cada llamada requiere tu permiso, también en Automático. Revisa el destino y los datos antes de permitirla. El texto de respuesta procede de otra aplicación. Deshacer un encargo no revierte acciones en otros servicios.

| Antes de enviar | Durante la consulta |
|---|---|
| ![Permiso de una conexión local](docs/img/permiso-conexion.png) | ![Conexión en uso](docs/img/conexion.png) |


Para incluir el intérprete compatible en una compilación local, define `PYTHON_ADAPTER` con la ruta al artefacto `python-windows` descomprimido del flujo de compilación. [Detalles de la compilación y pruebas de Excel](docs/diseno/python-windows.md).
