![Logo de go-control: flujo de control conectado a un plugin](assets/logo.svg)

[English](README.md) | [Español](README.es.md)

# go-control — harness experimental de Go + Python

Un harness de expertos en Go que selecciona un perfil especialista y ejecuta su modelo mediante un plugin de proveedor independiente. Los perfiles definen responsabilidades e instrucciones de sistema; el contrato JSON versionado valida peticiones de texto y multimodales sin acoplar expertos y proveedores.

## Ventajas

- Los perfiles estables identifican especialistas por responsabilidad; los proveedores son motores de inferencia intercambiables.
- Las implementaciones de proveedores permanecen aisladas del host en Go y se pueden sustituir sin cambiar el protocolo principal.
- La validación JSON estricta, las variables de entorno permitidas, la salida limitada y los timeouts reducen fallos de integración y fugas de secretos.
- El plugin mock permite pruebas sin clave, tanto en desarrollo local como en GitHub Actions.
- Los logs de ciclo de vida, las comprobaciones de CI, los checksums SHA-256 y los archivos `amd64`/`arm64` hacen las releases reproducibles y fáciles de diagnosticar.
- El protocolo está versionado y los procesos de plugin son independientes, lo que mantiene una superficie de extensión pequeña y controlada.

## Registro y observabilidad

El host escribe logs de ciclo de vida en `stderr` en este orden: fecha UTC, tiempo transcurrido, nivel y mensaje. Los niveles usan colores compatibles con terminales y GitHub Actions:

- `INFO` (azul): inicio del harness.
- `LOAD` (magenta): carga y validación básica de la petición.
- `RUN` (azul): selección y ejecución del plugin.
- `OK` (verde): respuesta válida y finalización correcta.
- `ERROR` (rojo): errores y respuestas fallidas.

En GitHub Actions, la salida del plugin aparece dentro de un grupo plegable y los errores generan una anotación. Los logs no exponen claves, payloads completos ni datos en base64.

En una ejecución CLI, `--trace-file ruta.jsonl` añade un registro estructurado por ejecución. Incluye fechas, identificadores del experto/proveedor/modelo, duración, resultado y hashes SHA-256 de la petición y respuesta efectivas; no guarda prompts, respuestas ni credenciales. Mantén los archivos de trazas en una ubicación privada, porque un hash puede revelar si coincide con una entrada que alguien pueda adivinar.

Ejecuta la suite determinista incluida sin una clave de modelo:

```sh
go run ./cmd/harness --eval evals/mock-demo.json --trace-file /tmp/go-control-eval.jsonl
```

Las suites usan JSON versionado con el ID del experto, prompts y aserciones explícitas `contains`/`not_contains`. El comando imprime un resumen legible por máquina y termina con error si falla algún caso. Son comprobaciones reproducibles del contrato y del flujo, no una puntuación de calidad semántica; los expertos conectados a modelos pueden variar sus respuestas y generar costes del proveedor.

## Pruébalo gratis, sin API key

El workflow manual ofrece un proveedor **mock** que no llama a ningún LLM, no necesita claves y devuelve una respuesta simulada. Sirve para comprobar el runner remoto, Go, Python, el protocolo y el workflow.

El workflow está en `.github/workflows/go-control.yml`, donde GitHub Actions lo detecta.

## Perfiles de expertos

Los perfiles de `experts/` definen el ID estable, el rol, las capacidades, el proveedor, el modelo y el prompt de sistema de cada especialista. El harness añade ese prompt como mensaje de sistema y ejecuta el plugin del proveedor seleccionado mediante el mismo protocolo validado.

```sh
go run ./cmd/harness --list-experts
go run ./cmd/harness --expert mock-demo --text "Comprueba la selección del experto"
```

`mock-demo` comprueba el recorrido de la petición sin llamar a un modelo y solo devuelve el último turno del usuario; no es un LLM y nunca repite instrucciones de sistema ni turnos previos. Los perfiles conectados a modelos, como `code-reviewer`, `research-analyst` y `technical-writer`, usan OpenRouter por defecto; configura `OPENROUTER_API_KEY` antes de ejecutarlos. Puedes cambiar el directorio con `--experts-dir`.

Ejecuta una secuencia declarada de expertos con `--mission`. Cada etapa recibe la tarea original y las respuestas anteriores como evidencias no confiables. La secuencia es fija en un archivo JSON versionado, se limita a ocho etapas y diez minutos, y cada etapa genera una traza sin guardar el contenido de los mensajes:

```sh
go run ./cmd/harness --mission missions/incident-response.json \
  --text "Analiza el incidente sintético de transferencias" \
  --trace-file /tmp/go-control-mission.jsonl
```

La misión de incidente usa perfiles conectados a modelos y puede generar costes del proveedor. Prueba el traspaso secuencial sin claves con:

```sh
go run ./cmd/harness --mission missions/mock-handoff.json --text "mission-handoff-marker"
```

La selección dinámica de expertos, la delegación paralela y la ejecución de herramientas todavía no están implementadas.

## Interfaz de chat en Astro

La app Astro bilingüe ofrece una interfaz de chat local para los perfiles de expertos. Inicia la API Go desde este directorio:

```sh
go run ./cmd/harness --serve
```

En otra terminal:

```sh
cd web
npm ci
npm run dev
```

Abre `http://127.0.0.1:4321`. La API Go escucha en `127.0.0.1:8080`, aplica una lista de orígenes locales y mantiene las claves de proveedores dentro del proceso Go. Después de compilar con `npm run build`, `go run ./cmd/harness --serve` sirve la interfaz y la API juntas desde loopback.

## Demos

Prueba el mismo caso con tres perfiles especialistas, pasa hallazgos de la revisión a la documentación, ejecuta el mock sin claves o cambia el proveedor de un perfil. Consulta la [guía de demos](../docs/es/demos.md); la orquestación automática de varios expertos es una capacidad futura.

## Integración continua y releases

La CI se ejecuta en cada pull request y en cada push de rama. Prueba los paquetes de Go con `go test` y `go vet`, comprueba la sintaxis de los plugins Python y ejecuta el harness con el plugin mock.

Para publicar una versión, crea y sube un tag con formato `vX.Y.Z` (por ejemplo, `v0.1.0`). GitHub Actions repite las validaciones y publica una GitHub Release con archivos `.tar.gz` para Linux `amd64` y `arm64`, además de checksums SHA-256. Cada archivo incluye el binario, los perfiles de expertos, los plugins, la interfaz Astro compilada y este README. Se requiere Python 3 para ejecutar los plugins.

```sh
tar -xzf go-control_v0.1.0_linux_amd64.tar.gz
cd go-control-linux-amd64
./go-control --text "Hola" -- python3 plugins/mock/main.py
```

## Usar un modelo real

Selecciona `openrouter` en el workflow y configura el secret de Actions `OPENROUTER_API_KEY`. Usa `openrouter/free` o un ID de modelo que termine en `:free`.

Para cualquier proveedor compatible con OpenAI, configura la variable `LLM_BASE_URL` y el secret `LLM_API_KEY`.

**Seguridad:** nunca pongas claves en archivos, prompts o logs.

## Ejecutar localmente

```sh
cd go-control
go run ./cmd/harness --text "Hola" -- python3 plugins/mock/main.py
```

## Multimodalidad y extensiones

El protocolo v1 acepta partes `text` e `image` (JPEG, PNG, GIF o WebP; las imágenes deben ser base64 y no se permiten URL remotas). Audio y vídeo todavía no están implementados. Los plugins pueden admitir un subconjunto de las modalidades del contrato.

Las peticiones y respuestas se validan estrictamente: se rechazan campos desconocidos, versiones no admitidas, roles o modalidades inválidos y JSON adicional al final. Los límites actuales son 20 MiB por petición, 64 mensajes, 128 partes, 64 KiB por parte de texto, 8 MiB por imagen y 1 MiB por respuesta del plugin. El plugin tiene dos minutos para responder. Su `stderr` no se reenvía al log, su salida estándar debe contener únicamente la respuesta JSON del protocolo y recibe solo las variables de entorno necesarias para su proveedor integrado.

Los plugins se ejecutan como el usuario actual; esto no es un sandbox. Ejecuta únicamente plugins de confianza: pueden acceder a los archivos y recursos del sistema disponibles para ese usuario.
