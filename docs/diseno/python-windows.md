# Prueba de Python en Windows

Esta rama es un laboratorio independiente. Su flujo manual reemplaza temporalmente el de empaquetado **solo en esta rama**. No fusionar el flujo con main. Ningún paso instala componentes en Windows.

## Dispositivo criptográfico

En la cuenta local sin elevar, la apertura de \Device\CNG con WRITE_DAC falla con error 5. El token restringido puede leer el dispositivo pero recibe error 5 al pedir lectura y escritura. La carga de bcrypt.dll devuelve 1114 y python313.dll falla a continuación. Esta correlación no identifica la llamada interna exacta. No hay evidencia de que escribir en un almacén de certificados lo solucione.

No se cambiaron permisos sobre dispositivos ni se añadieron identidades colectivas al token. Para reproducir el diagnóstico compilar tests/cng_windows.c.txt con la orden de su cabecera y ejecutar el resultado dentro y fuera del aislamiento.

## Compilación independiente

La fuente de [CPython 3.13.15](https://github.com/python/cpython/blob/4061bc4c35f7c26f25264666d4ba083b93d2f6f9/Python/bootstrap_hash.c) usa BCryptGenRandom. El ensayo utiliza [ProcessPrng de Microsoft](https://learn.microsoft.com/en-us/windows/win32/seccng/processprng) desde la biblioteca del sistema. Si no está disponible falla, sin recurrir a una fuente débil. Dos muestras distintas solo comprueban que la función respondió. No constituyen una evaluación criptográfica.

Ejecutar build.yml manualmente sobre trabajo/python-aislado. Descargar el artefacto python-test-only. Copiar el ejecutable y la biblioteca de PCbuild/amd64 únicamente en una copia desechable de CPython 3.13.15 x64 con sus extensiones originales. Conservar las licencias y marcar la copia modificada. No sustituir archivos de una instalación existente.

## Resultado en Windows de escritorio

La [compilación 50150711423](https://github.com/abxda/runexecai/actions/runs/50150711423) generó python313.dll con SHA-256 b605519f988eac94e1d4c0e60f7e272ba1965f7fa92fb15ccef63184190ed28d. Con RunExecAi 11d31f4 y Zero a829b795, smoke.py --expect-isolation si --portable-python y ui.mjs pasaron con el modelo simulado. El token negó modificación, borrado y creación de archivos fuera del proyecto en una prueba separada. La red sigue sin bloquearse.

Para repetir la prueba ampliada, copiar tests/python_trial_windows_test.go.txt como internal/sandbox/python_trial_windows_test.go en un clon desechable del motor. Establecer ZERO_TEST_RUNTIME al directorio que contiene python y ZERO_WINDOWS_COMMAND_RUNNER_EXE al auxiliar compilado. Ejecutar go test -count=1 -v -run TestPythonTrial ./internal/sandbox.

El permiso ordinario del proyecto permite crear archivos, pero no eliminarlos. Esto bloqueó tempfile, Excel y pip. El ensayo crea una subcarpeta nueva de trabajo en un proyecto desechable. Solo los descendientes de esa subcarpeta reciben DELETE para la capacidad del proyecto. Nunca se otorga DELETE_CHILD en el directorio padre. La prueba confirmó escritura y lectura de Excel con pandas, NumPy y openpyxl, generación de un PNG con Matplotlib, importación de ssl y sqlite3 e instalación sin red de la rueda de pip con --prefix en esa carpeta. Un segundo proceso importó el paquete instalado. pip informó de cuatro directorios temporales que no pudo limpiar. La prueba no certifica otros paquetes ni conexiones TLS.

La aplicación de prueba incorpora la compilación de Python. La carpeta temporal especial existe solo en el ensayo. Para integrarla en el motor hay que conservar la separación entre proyectos, comprobar rutas redirigidas y el modo de solo lectura, auditar la limpieza y evitar ampliar permisos sobre carpetas existentes. No publicar mientras este trabajo siga pendiente.
