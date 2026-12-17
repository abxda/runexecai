# Trabajo para 0.4.0

Base ead4005 y motor e165b9f1. La mochila publicada queda intacta.

1. Medir primero en Windows de escritorio con PowerShell 5.1. El gestor elige el nivel sin administrador por ausencia del marcador, pero basta la existencia del archivo para elegir el nivel superior. Separar la identidad de los filtros del plan de cada carpeta. Mantener el rechazo estricto si se exige protección. MSYS usa permisos explícitos en objetos de comunicación, por lo que cambiar la lista predeterminada no basta. Ningún SID amplio. Probar escritura y conexión a un oyente local por separado. Una prueba inconclusa no acredita bloqueo.
2. Conservar la evidencia en cada paso. Separar solicitud, aprobación, ejecución y resultado. Mostrar nivel comprobado y configuración por separado. Los cambios de motor esperan al reposo.
3. Comprobar las raíces efectivas antes de activar. ZERO_SKILLS_DIR no suprime AgentsDir. La herramienta vuelve a leer el disco en cada consulta. Exigir aprobación del contenido exacto, también para fuentes externas. Medir el primer mensaje antes de decidir la selección.
4. Análisis opcional cancelable en reposo. Solo extractos limpios, nunca resultados de herramientas. Una propuesta espera revisión. Sin reproducción ni intercambio, verificada queda en falso.
5. ACP acepta el campo de servidores pero no lo consume. Verificar la selección de herramientas y el permiso previo con un servidor de prueba antes de ofrecer conexiones.

Para cada paquete, comprobar los eventos con el modelo simulado y registrar límites. Si falta una garantía en el protocolo, detener la integración que la necesita.

## Resultados del paquete 1

La prueba de escritorio con PowerShell 5.1 falló al iniciar CLR con 80070005. No se concedieron permisos al almacén criptográfico. Con cmd, el ayudante real recibió una denegación al crear fuera, escribió dentro y conectó a 127.0.0.1. La prueba solo mide esa conexión. No se hizo una preparación elevada ni se verificó WFP. El directorio compartido de preparación de esta instalación es data/aislamiento-windows. Para usar el mismo marcador con el motor, ZERO_WINDOWS_SANDBOX_HOME debe apuntar a esa carpeta.

La lista original ya incluía el SID de inicio de sesión. Al reemplazarlo en la DACL predeterminada por una capacidad y retirarlo de la lista restringida, R dejó de arrancar. No se amplió la lista para recuperar compatibilidad. La prueba TestPortableCommands con ZERO_TEST_RUNTIME y ZERO_WINDOWS_COMMAND_RUNNER_EXE dio 0xc0000142 para Python, R y Git. Go y GCC respondieron a la consulta de versión. TestWindowsBackpack por sí sola ejecuta cmd directamente sin el token.

En Windows pasaron gofmt, go vet para Windows y Linux, go test ./... y, en el motor, go test -count=1 ./internal/sandbox con TEMP y TMP en un directorio de prueba. Dos ejecuciones redundantes de Go siguieron consumiendo CPU después de terminar el proceso de pruebas y se detuvieron. smoke.py y ui.mjs fallaron al esperar 42 de Python. La prueba oculta que usa Python no acredita el bloqueo cuando Python no arranca. La sonda compilada sí verifica la denegación. Linux y el servidor de CI no se ejecutaron.

## Límite de ACP encontrado al preparar el paquete 2

En Zero, internal/agent/loop.go invoca OnToolCall antes de executeToolCall en la ruta normal. Una llamada rechazada también genera ese evento. Para lecturas paralelas, el resultado incluso puede estar precalculado. internal/acp/agent.go envía los avisos de llamada y resultado. internal/tools/exec_command.go incorpora los datos del aislamiento a Meta, pero internal/acp/translate.go en toolCallResult transmite estado, contenido y ubicaciones sin esos datos. La aprobación tampoco demuestra que CreateProcessAsUser haya tenido éxito.

La sonda acredita una capacidad del equipo. No permite afirmar el nivel efectivo de un comando concreto. Para mostrar «Comando aislado» mientras corre y conservar el nivel real en Step se necesita un aviso del motor posterior al arranque, vinculado al identificador de llamada, con el nivel efectivo y cualquier salida del aislamiento. El resultado debe conservar esos datos. No se debe analizar la salida del comando para obtenerlos, porque la controla el programa ejecutado. Por la restricción sobre cambios al motor fuera del paquete 1, la implementación se detiene aquí.

## Integración pendiente

No publicar. Primero resolver el arranque de las herramientas, la señal de ejecución y los paquetes pendientes. Subir únicamente trabajo/windows-lean9 al remoto abxda/zero antes de subir trabajo/aislamiento-040 a abxda/runexecai para que el CI encuentre engine.ref. Si cambia el motor, volver a fijar su hash y versión y repetir las pruebas. Antes de cualquier publicación debe pasar el CI de ambos sistemas. La publicación oficial requerirá autorización aparte.

## Extensión de ACP autorizada

Se confirmó en sesiones de prueba de Windows que un comando rechazado queda sin marca, uno aislado registra archivos y una salida aprobada registra fuera. El resultado de la sonda limita el nivel de red mostrado. Los procesos largos pueden seguir después de que termine la llamada. Falta señal del proceso interior en Linux. Las pruebas de ACP, ejecución y aislamiento pasaron en Windows. El problema de inicio de Python sigue presente.

## Biblioteca

La ruta ACP de internal/cli/acp.go construye newCoreRegistryScoped sin activar los complementos. CoreToolsScoped registra NewSkillTool, que usa skills.Load sobre el directorio explícito. La mezcla con .agents y complementos está en plugins.mergeSkills, fuera de esta ruta. El motor recibe un directorio temporal con copias de los documentos aprobados. El texto se vuelve a validar al preparar la selección. Los cambios externos no se aceptan automáticamente.

Medición de tests/smoke.py --features con el simulador, que divide los bytes del cuerpo entre cuatro. En proyectos nuevos con el mismo encargo, 0, 3 y 20 activas dieron 2914, 3129 y 3129 unidades de entrada. Se seleccionan como máximo tres por coincidencia de palabras y después por nombre. Las cifras incluyen el esquema de la herramienta. No son medidas del tokenizador de un modelo real.

## Análisis opcional

La ficha de [google/embeddinggemma-2](https://huggingface.co/google/embeddinggemma-2) indica Apache 2.0, salida de 768 dimensiones y reducción a 256. Se usa el prefijo de agrupación `task: clustering | query: `. El [GGUF Q8_0 de ggml-org](https://huggingface.co/ggml-org/embeddinggemma-2-GGUF/blob/main/embeddinggemma-2-Q8_0.gguf) se coloca en embed/embeddinggemma-2-Q8_0.gguf junto a llama-server de llama.cpp, sin proyector multimedia. No se distribuye ni se descarga automáticamente. Falta probar esa combinación con los binarios reales.

El modo de red usa el servidor ya configurado para el modelo. Cambiar de servidor apaga el análisis. Las dos opciones envían ejemplos limpios para redactar propuestas. Los patrones de limpieza reducen datos privados pero no pueden garantizar anonimato. El índice comparte el espacio de vectores entre modos y presupone el mismo modelo. No hay reproducción ni intercambio. La marca verificada permanece en falso.

## Conexiones y pruebas

Zero lee mcpServers del archivo de configuración. ACP no consume esa lista en session/new. La función withoutUnconfiguredDefaultMCPServers solo descarta servidores integrados no configurados. Por ello se escriben únicamente los aprobados para la sesión y se limita la lista de herramientas a las acciones elegidas. La conexión puede intercambiar datos de inicio antes de una llamada. El permiso individual contiene los argumentos de la acción. La estimación divide por cuatro el número de bytes del esquema registrado.

Con el servidor de prueba por entrada y salida estándar, la solicitud rechazada no produjo uso, la autorizada devolvió el saludo y una escritura de prueba fuera del proyecto fue denegada en Windows. Esto no acredita la protección de cualquier servidor. En WSL sin Bubblewrap pasaron las pruebas del núcleo y de la API sin aislamiento. La suite del motor falló en la selección de adaptador y la detección del auxiliar. No se han comprobado filtros elevados.

## Verificación posterior y límites para publicar

La compilación 5238e25 pasó en Linux en GitHub Actions (50108738121). En Windows la prueba del modelo y la interfaz fallaron al pedir 42 a Python. La revisión lean.12 da a cada comando un escritorio privado y conserva la restricción de escritura. Así recuperamos R en las dos copias de prueba, sin añadir el SID de sesión. Python sigue sin arrancar y Git no puede abrir /dev/null. Conservar estas pruebas como requisito para publicar. No instalar ni anunciar filtros de red sin una prueba elevada con varios proyectos.

La prueba con --analysis esperó 60 segundos, procesó cuatro encargos de dos sesiones y registró una propuesta pendiente con 224 tokens simulados. El servidor simulado se ejecutó en 127.0.0.1. Falta probar llama-server con pesos reales. La papelera de habilidades conserva la versión archivada en data/habilidades/papelera.

## Revisión de Excel con lean.13

La [integración de Python en Windows](python-windows.md) resuelve el fallo de arranque observado en las revisiones anteriores para la mochila 3.13.15 x64. En Windows de escritorio pasaron la interfaz y la prueba del libro con el adaptador separado de la mochila. Se mantienen los límites de Git y de la red elevada.
