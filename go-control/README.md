![go-control logo: control flow connected to a plugin](assets/logo.svg)

# go-control — harness experimental Go + Python

Host Go pequeño que ejecuta plugins como procesos independientes. El contrato JSON versionado admite mensajes con partes textuales y multimodales; se pueden añadir proveedores sin acoplarlos al host.

## Registro y observabilidad

El host escribe logs de ciclo de vida en `stderr`, en este orden: fecha UTC, tiempo transcurrido desde el inicio, nivel y mensaje. Los niveles usan colores compatibles con terminal y GitHub Actions:

- `INFO` azul: inicio del harness.
- `LOAD` magenta: carga y validación básica de la petición.
- `RUN` azul: selección y ejecución del plugin.
- `OK` verde: respuesta válida y finalización.
- `ERROR` rojo: errores y respuesta fallida.

En GitHub Actions, la salida del plugin aparece dentro de un grupo plegable y los errores generan una anotación. Los logs no muestran claves, payloads completos ni datos base64.

## Probar gratis desde GitHub Mobile, sin API key

El workflow manual ofrece el proveedor **mock**, que no llama a un LLM, no necesita claves y devuelve una respuesta simulada. Sirve para comprobar el runner remoto, Go, Python, el contrato y el workflow.

El workflow está en `.github/workflows/go-control.yml`, la ubicación que GitHub Actions detecta.

## Integración continua y releases

La integración continua se ejecuta en cada pull request y en cada push de rama. Valida los paquetes Go con `go test` y `go vet`, comprueba la sintaxis de los plugins Python y ejecuta el harness con el plugin mock.

Para publicar una versión, crea y sube un tag con formato `vX.Y.Z` (por ejemplo, `v0.1.0`). GitHub Actions vuelve a ejecutar las validaciones y publica un GitHub Release con archivos `.tar.gz` para Linux `amd64` y `arm64`, además de sus sumas SHA-256. Cada archivo incluye el binario, los plugins y este README. Se requiere Python 3 para ejecutar los plugins.

Los tags con un sufijo de prerelease, como `v0.0.0-test.1`, se publican como prereleases y no reemplazan la versión marcada como **Latest**.

Si falla una ejecución después de subir el tag, puedes reintentarlo desde **Actions → go-control release → Run workflow**, indicando el tag existente.

Después de descargar `checksums.txt` y los paquetes en el mismo directorio, verifica los archivos con `sha256sum -c checksums.txt`.

```sh
tar -xzf go-control_v0.1.0_linux_amd64.tar.gz
cd go-control-linux-amd64
./go-control --text "Hola" -- python3 plugins/mock/main.py
```

## Usar un modelo real

Selecciona `openrouter` en el workflow y configura el Actions secret `OPENROUTER_API_KEY`. Usa `openrouter/free` o un ID terminado en `:free`.

Para cualquier proveedor compatible con la API OpenAI, configura la variable `LLM_BASE_URL` y el secret `LLM_API_KEY`.

**Seguridad:** nunca pongas claves en archivos, prompts o logs.

## Ejecutar localmente

```sh
cd go-control
go run ./cmd/harness --text "Hola" -- python3 plugins/mock/main.py
```

## Multimodalidad y extensión

El contrato de protocolo v1 acepta partes `text` e `image` (JPEG, PNG, GIF o WebP; imágenes en base64, sin URL remotas). Audio y vídeo todavía no están implementados. Los plugins pueden admitir un subconjunto de las modalidades del contrato.

Las peticiones y respuestas se validan estrictamente: se rechazan campos desconocidos, versiones no admitidas, roles o modalidades inválidos y JSON adicional después del objeto. Los límites actuales son 20 MiB por petición, 64 mensajes, 128 partes, 64 KiB por texto, 8 MiB por imagen y 1 MiB por respuesta del plugin. El plugin tiene dos minutos para responder. Su `stderr` no se reenvía al log, su salida estándar debe contener únicamente la respuesta JSON del protocolo y recibe solo las variables de entorno necesarias para los proveedores integrados.

Los plugins se ejecutan como procesos del usuario actual; esto no es un sandbox. Ejecuta únicamente plugins de confianza: pueden acceder a los archivos y recursos del sistema disponibles para ese usuario.
