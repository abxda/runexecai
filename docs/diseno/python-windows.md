# Prueba de Python en Windows

La rama trabajo/python-aislado conserva los diagnósticos originales. La compilación habitual ya incorpora el intérprete en el paquete Windows. No hace falta instalar nada en el sistema.

## Dispositivo criptográfico

En la cuenta local sin elevar, la apertura de \Device\CNG con WRITE_DAC falla con error 5. El token restringido puede leer el dispositivo pero recibe error 5 al pedir lectura y escritura. La carga de bcrypt.dll devuelve 1114 y python313.dll falla a continuación. Esta correlación no identifica la llamada interna exacta. No hay evidencia de que escribir en un almacén de certificados lo solucione.

No se cambiaron permisos sobre dispositivos ni se añadieron identidades colectivas al token. Para reproducir el diagnóstico compilar tests/cng_windows.c.txt de la rama trabajo/python-aislado con la orden de su cabecera y ejecutar el resultado dentro y fuera del aislamiento.

## Compilación independiente

La fuente de [CPython 3.13.15](https://github.com/python/cpython/blob/4061bc4c35f7c26f25264666d4ba083b93d2f6f9/Python/bootstrap_hash.c) usa BCryptGenRandom. El ensayo utiliza [ProcessPrng de Microsoft](https://learn.microsoft.com/en-us/windows/win32/seccng/processprng) desde la biblioteca del sistema. Si no está disponible falla, sin recurrir a una fuente débil. Dos muestras distintas solo comprueban que la función respondió. No constituyen una evaluación criptográfica.

El trabajo python de build.yml descarga las fuentes fijadas, ejecuta scripts/build_python.py y compila para Windows x64. El artefacto python-windows contiene LICENSE y PCbuild/amd64 con python.exe y python313.dll. Para empaquetar localmente, establecer PYTHON_ADAPTER en la carpeta que contiene LICENSE. Sin esa variable, scripts/package.sh no incluye el intérprete. No se modifica la instalación de Python del equipo ni se descargan componentes al iniciar RunExecAi.

Cuando se reconoce Python portable 3.13.15, AgentEnv pone el intérprete de engine/python-3.13.15 al principio del PATH y dirige PYTHONHOME a la mochila. Esto no se aplica al Python del sistema. Los comandos que invoquen por ruta el ejecutable original de la mochila no usan esta adaptación.

## Pruebas con lean.13

El motor crea una carpeta aleatoria por comando en la raíz escribible del proyecto. Usa el identificador abierto de la raíz y rechaza rutas redirigidas. Los descendientes de esa carpeta reciben permiso de borrado mediante una capacidad única. No se añade permiso para borrar otros archivos. El auxiliar quita por identificador la carpeta vacía al terminar. No sigue enlaces ni recorre los contenidos para limpiarlos. Un programa que genere cachés o termine de forma inesperada puede dejar restos.

La prueba TestWindowsPythonExcel del motor requiere ZERO_EXCEL_RUNTIME con un Python adaptado de prueba y ZERO_WINDOWS_COMMAND_RUNNER_EXE. Comprueba Excel con NumPy, pandas y openpyxl, gráficos de Matplotlib, importaciones de ssl y sqlite3, y denegaciones sobre archivos internos y externos. No prueba conexiones TLS. TestPrivateTempScope comprueba el modo de solo lectura y la renovación de la capacidad.

La prueba de aplicación tests/smoke.py --portable-python --excel --expect-isolation si usa el Python original de la mochila y el adaptador por separado. Verifica el ejecutable, el origen de las bibliotecas y un libro con valores 40 y 2 que debe sumar 42 al volver a abrirlo. Se usa un modelo simulado. La instalación de paquetes con pip puede dejar temporales. No se ha verificado el bloqueo elevado de red. Git sigue fallando al abrir /dev/null.

## Prueba adicional con datos y paquetes locales

En una copia desechable, un encargo leyó Ventas.xlsx con pandas, agrupó los importes por mes y guardó Resumen.xlsx con openpyxl. El libro de salida contenía 42 y 80. Se comparó el original byte por byte antes y después de deshacer el encargo de resumen. Se conservaron las fórmulas y el formato.

Para comprobar la instalación sin internet se creó una rueda local de Python puro llamada suma_local. La instalación directa de pip con --target falló por las restricciones de borrado. Funcionó instalarla con --isolated, --no-index, --no-cache-dir, --no-compile, --no-deps y --prefix dentro de TEMP. Antes de terminar el mismo comando se copió Lib/site-packages a una carpeta nueva del proyecto. Un encargo posterior agregó esa carpeta a la ruta de importación de su proceso y obtuvo 42. No se activa la importación automática de archivos del proyecto. El ensayo no prueba ruedas nativas, descargas ni compilación de extensiones. Quedaron avisos de limpieza de pip. El agente debe esperar a que termine el proceso y comprobar la importación.
