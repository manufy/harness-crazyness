<p align="center">
  <img src="go-control/assets/logo.svg" alt="go-control: harness extensible de IA para Go y Python" width="720">
</p>

<p align="center"><a href="README.md">English</a> | <a href="README.es.md">Español</a></p>

# harness-crazyness

Experimentos prácticos con IA agéntica. El proyecto destacado es **go-control**, un harness en Go para seleccionar expertos especializados y ejecutarlos mediante plugins independientes de proveedores.

## go-control

Elige un experto por su responsabilidad y capacidades; el perfil aporta sus instrucciones especializadas y un plugin de proveedor aporta la inferencia del modelo. El contrato JSON versionado valida la petición y la respuesta.

- Plugins para **OpenRouter**, **APIs compatibles con OpenAI**, **Ollama** y un proveedor **mock** sin claves.
- Validación estricta del protocolo de texto e imágenes, con límites de tamaño.
- Procesos de plugin independientes y logs de ciclo de vida.
- CI en pull requests y pushes; releases para Linux `amd64` y `arm64`.

## Ventajas

- **Diseño centrado en especialistas:** selecciona un perfil de experto por ID y responsabilidad, en vez de tratar la selección del proveedor como el producto.
- **Flexibilidad de proveedores:** cambia entre OpenRouter, APIs compatibles con OpenAI, Ollama o el proveedor mock sin modificar el host.
- **Integraciones más seguras:** el JSON versionado, la validación estricta de respuestas, el aislamiento por proceso, las variables de entorno permitidas y los límites de salida detectan plugins malformados y reducen la exposición de secretos.
- **Paridad entre local y CI:** el mismo harness y plugin mock se pueden ejecutar localmente o en GitHub Actions sin una API key.
- **Operabilidad:** los logs de ciclo de vida con marcas de tiempo facilitan diagnosticar el inicio, la carga, la ejecución, el éxito y los errores.
- **Distribución portable:** los archivos Linux `amd64` y `arm64` validados incluyen el binario, los plugins, la documentación y checksums SHA-256.
- **Superficie de extensión pequeña:** añade un proveedor como plugin de Python mientras el protocolo y el comportamiento del host siguen centralizados.

## Inicio rápido

Requisitos: Go 1.22 o posterior y Python 3.

```sh
cd go-control
go run ./cmd/harness --text "Hola" -- python3 plugins/mock/main.py
```

El proveedor `mock` no llama a servicios externos ni requiere una API key.

Para probar OpenRouter, configura una clave de API y un modelo antes de ejecutar el plugin:

```sh
export OPENROUTER_API_KEY="tu-clave"
export OPENROUTER_MODEL="openrouter/free"
go run ./cmd/harness --text "Hola" -- python3 plugins/openrouter/main.py
```

## Elegir un especialista

Los perfiles de experto combinan una instrucción especializada con un proveedor y un modelo. Lista los perfiles disponibles y ejecuta uno sin API key mediante el proveedor mock:

```sh
go run ./cmd/harness --list-experts
go run ./cmd/harness --expert mock-demo --text "Comprueba el perfil experto"
```

Para expertos conectados a un modelo, como `code-reviewer`, configura antes `OPENROUTER_API_KEY`. Consulta [`go-control/README.es.md`](go-control/README.es.md) y la [arquitectura del harness de expertos](docs/es/expert-harness.md).

Para usar el chat local en Astro, ejecuta `go run ./cmd/harness --serve` desde `go-control/` y luego `npm ci && npm run dev` desde `go-control/web/`. La interfaz mantiene las claves de proveedores dentro del proceso Go.

Consulta [`go-control/README.es.md`](go-control/README.es.md) para configurar proveedores, entender el protocolo multimodal, CI y releases. También está disponible la [guía en inglés](go-control/README.md).

## Desarrollo

```sh
cd go-control
go test ./...
go vet ./...
python -m compileall -q plugins
go run ./cmd/harness --text "CI smoke test" -- python3 plugins/mock/main.py
```

## Seguridad

Los plugins se ejecutan con los permisos del usuario actual; **no están aislados en un sandbox**. Ejecuta solo plugins de confianza. No guardes claves de API en el código ni las incluyas en prompts o logs.

## Idiomas de la documentación

El idioma predeterminado para la portada del repositorio en GitHub es el inglés: usa `README.md` y ofrece la versión española en `README.es.md`. Coloca los enlaces a ambos idiomas cerca del inicio de cada README. Para conjuntos de documentación más extensos, usa rutas equivalentes en `docs/en/` y `docs/es/`, y enlaza cada traducción con su documento paralelo.
