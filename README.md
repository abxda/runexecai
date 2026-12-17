<p align="center"><img src="web/img/logo.svg" width="88" alt="RunExecAi"></p>
<h1 align="center">RunExecAi</h1>
<p align="center">Dirige a un agente de IA que trabaja sobre una carpeta.<br>Tú encargas, él hace, y tú ves qué hizo, qué le permitiste y cuánto llevas gastado.</p>

![Bitácora de RunExecAi](docs/img/bitacora.png)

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
| Aislamiento del sistema | Al abrir, RunExecAi comprueba con una prueba real si el aislamiento de Zero funciona en ese equipo (un comando escribe dentro y debe funcionar; otro intenta escribir fuera y debe quedar bloqueado). Si pasa, lo activa: los comandos no pueden escribir fuera del proyecto ni usar la red, hagan lo que hagan, y salir del aislamiento es un permiso aparte que siempre se pregunta. Si no pasa, lo dice en pantalla con el motivo. |
| Ejecutar comandos | Cada comando te pide permiso, salvo que el nivel de autonomía o una regla de la sesión lo cubran. Si el comando nombra una ruta de fuera del proyecto (`..`, `C:\…`, `~`, `$HOME`…), pregunta siempre, también en automático. |
| Niveles | «Pregúntame todo», «Pregunta antes de ejecutar» y «Automático». El automático se confirma, dura un encargo o una sesión y vuelve solo al nivel anterior. |
| Internet | El motor no tiene herramientas de red de fábrica. La búsqueda web se enciende a mano, dura una sesión y cada consulta te pide permiso mostrando el texto que saldría. |
| Tu modelo | Lo que encargas y lo que el agente lee viaja al servidor del modelo que configures. Si está en tu red, no sale de ella; la pantalla indica si es interno o externo. |
| El programa | Solo escucha en `127.0.0.1`, exige un token por arranque y rechaza peticiones de otras páginas. Guarda sus ajustes en su propia carpeta y la bitácora en la del proyecto; no escribe en ningún otro sitio. |

**Dónde está el límite.** La cabecera dice siempre en cuál de los dos casos estás:

- **Comandos aislados.** El sistema operativo impide que un comando escriba fuera del proyecto o use la red. Es el caso de Linux cuando el sistema permite a `bubblewrap` crear espacios de nombres.
- **Sin aislamiento.** Un comando que apruebas corre con tu cuenta: RunExecAi decide si se ejecuta, pero no puede vigilar lo que ese programa haga por dentro, y la detección de rutas de fuera es una lectura del texto del comando, no una barrera. Hoy es el caso de Windows: con el aislamiento de Zero 0.14 encendido no llega a ejecutarse ningún comando (pasa igual en el Zero original; lo comprueban las pruebas de este repositorio y las del motor). Que funcione en Windows es el trabajo pendiente más importante.

## Herramientas portables

### Mochila para Windows x64

La mochila es un ZIP independiente del programa. Si no hay herramientas portables configuradas, al abrir RunExecAi pulsa **Elegir ZIP…** (también en **Ajustes → Mochila de desarrollo**). Busca la carpeta donde guardaste el ZIP, selecciónalo y confirma **Mover y configurar**. Si eliges **Ahora no**, puedes seguir con las herramientas del equipo.

Usa solo una mochila de confianza: el programa ejecuta las cinco herramientas para comprobarlas. Para la versión 5.0 reserva 5 GB libres. RunExecAi copia el ZIP junto al ejecutable, extrae `runtime` y solo retira el original tras comprobar la instalación. Si el ZIP ya está junto al ejecutable, lo usa allí. No reemplaza otra carpeta `runtime` ni otro ZIP del mismo nombre.

**Visual C++ en Windows.** Para la variante sin bibliotecas de Microsoft usa una versión de RunExecAi con comprobación de Visual C++ (posterior a 0.3.0). Si falta este componente, pulsa **Descargar de Microsoft**, abre el instalador, comprueba que el editor sea Microsoft Corporation y sigue sus instrucciones. Vuelve al asistente y pulsa **Ya lo instalé · Comprobar**. No se mueve el ZIP hasta que el equipo esté preparado. En una red sin internet, trae el [instalador oficial x64](https://aka.ms/vc14/vc_redist.x64.exe) desde otro equipo. Windows puede solicitar permisos de administrador.

Las herramientas se ejecutan en Windows sin modificar el `PATH` del sistema. La mochila no incluye un modelo: los encargos siguen yendo al servidor de IA configurado. El ZIP no incluye los redistribuibles de Microsoft. Al instalar, RunExecAi crea copias locales de las bibliotecas del propio equipo con los nombres y rutas que necesitan NumPy, pandas, PyArrow y scikit-learn. No redistribuyas la carpeta extraída: usa el ZIP original y comprueba los requisitos en cada equipo.

Para reconstruir el ZIP desde un laboratorio Windows ya preparado, usa Python 3.13 y un nombre de salida nuevo:

```powershell
& C:\00_test_zero\runtime\python\python.exe scripts\mochila.py C:\00_test_zero\runtime ..\Mochila-Windows-x64-5.0.zip
```

El empaquetador omite cachés, símbolos de depuración, bibliotecas de Visual C++ y las dos de inicio de sesión de Microsoft que no se pueden redistribuir (`msalruntime.dll` y `Microsoft.Identity.Client.NativeInterop.dll`), y genera lanzadores relativos para Python. Con `--avisos <carpeta>` añade avisos de licencia en `runtime/avisos-licencias`. Para probar los cinco programas con el entorno del agente, asigna a `RUNEXECAI_TEST_BACKPACK` la ruta absoluta de una copia de prueba ya equipada y ejecuta `go test -count=1 -v -run TestWindowsBackpack ./internal/core`.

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
