![Logo de go-control: flujo de control conectado a un plugin](assets/logo.svg)

[English](README.md) | [Español](README.es.md)

# go-control — harness experimental de Go + Python

Un host pequeño en Go que ejecuta plugins como procesos independientes. Su contrato JSON versionado admite mensajes de texto y multimodales, por lo que se pueden añadir proveedores sin acoplarlos al host.

## Ventajas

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

## Pruébalo gratis, sin API key

El workflow manual ofrece un proveedor **mock** que no llama a ningún LLM, no necesita claves y devuelve una respuesta simulada. Sirve para comprobar el runner remoto, Go, Python, el protocolo y el workflow.

El workflow está en `.github/workflows/go-control.yml`, donde GitHub Actions lo detecta.

## Integración continua y releases

La CI se ejecuta en cada pull request y en cada push de rama. Prueba los paquetes de Go con `go test` y `go vet`, comprueba la sintaxis de los plugins Python y ejecuta el harness con el plugin mock.

Para publicar una versión, crea y sube un tag con formato `vX.Y.Z` (por ejemplo, `v0.1.0`). GitHub Actions repite las validaciones y publica una GitHub Release con archivos `.tar.gz` para Linux `amd64` y `arm64`, además de checksums SHA-256. Cada archivo incluye el binario, los plugins y este README. Se requiere Python 3 para ejecutar los plugins.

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
