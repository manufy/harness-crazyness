# Harness de expertos

## Propósito

`go-control` evolucionará de un harness neutral respecto a proveedores a un sistema de orquestación de expertos. Una pasarela de proveedores al estilo LiteLLM es solo una capa: el propio modelo de orquestación selecciona o coordina especialistas para una tarea.

## Roles

- **Orquestador:** analiza la petición, elige expertos, descompone el trabajo, combina evidencias y produce la respuesta final.
- **Experto:** tiene una responsabilidad concreta, modelo, prompt, herramientas, alcance de memoria y configuración de proveedor.
- **Proveedor:** ofrece inferencia del modelo para un experto.
- **Herramienta:** ejecuta una operación externa o local acotada, como búsqueda, acceso a archivos o ejecución de código.
- **Validador:** comprueba estructura, seguridad, calidad de las fuentes y coherencia antes de aceptar un resultado.

## Flujo de petición

1. Validar la petición entrante.
2. Seleccionar un perfil de experto con `--expert <id>`.
3. Añadir su prompt de sistema a la petición y ejecutar el plugin del proveedor configurado.
4. Validar la respuesta del plugin y devolverla mediante el protocolo existente.

La primera implementación admite un experto seleccionado por ejecución. La delegación entre expertos, la orquestación, la memoria compartida y la agregación de resultados son capas futuras, no funcionalidades implementadas.

## Interfaz web local

La app Astro en `go-control/web/` ofrece un chat bilingüe. El proceso Go expone `GET /api/experts` y `POST /api/chat`; solo escucha en loopback, limita el trabajo concurrente y el tamaño de las peticiones, y no devuelve los prompts de sistema al listar perfiles. Las credenciales de proveedores permanecen en el proceso Go y nunca se envían al navegador. El servidor empaquetado sirve la interfaz estática desde `web/dist`.

Para desarrollo, ejecuta la API Go y el servidor Astro en terminales separadas:

```sh
cd go-control
go run ./cmd/harness --serve
```

```sh
cd go-control/web
npm ci
npm run dev
```

La API Go permite el origen local del servidor Astro. El paquete de producción sirve la interfaz y la API desde el mismo origen loopback.

## Contratos

Cada perfil JSON de versión 1 en `go-control/experts/` declara:

- ID estable del experto y versión del perfil.
- Nombre visible y descripción.
- ID del proveedor y modelo.
- Etiquetas de capacidades para futuras funciones de descubrimiento y enrutamiento.
- Un prompt de sistema que define la responsabilidad del especialista.

Inspecciona los perfiles configurados con `go run ./cmd/harness --list-experts`. Ejecuta el perfil mock, que no requiere claves:

```sh
cd go-control
go run ./cmd/harness --expert mock-demo --text "Comprueba la selección del experto"
```

Los perfiles conectados a proveedores usan las listas de variables permitidas de los plugins existentes. El modelo del perfil prevalece sobre la variable de modelo heredada del proveedor.

## Aislamiento y seguridad

- Los plugins y expertos se ejecutan con los mínimos permisos disponibles.
- Los secretos se pasan solamente a los componentes que declaren la capacidad de proveedor o herramienta que los requiere.
- Las llamadas a herramientas están permitidas explícitamente y se registran.
- El `stderr` del plugin no se interpreta como respuesta del protocolo.
- Las respuestas grandes, el JSON malformado, las versiones no admitidas y los IDs no coincidentes se rechazan.
- La memoria se limita por petición, sesión, usuario o proyecto según la configuración explícita.

## Estructura del repositorio

Los perfiles de expertos pertenecen a `go-control/experts/`; los adaptadores de proveedores siguen en `go-control/plugins/`. Los tipos compartidos del protocolo pertenecen a `go-control/internal/protocol/`. Las decisiones de arquitectura y operación del repositorio pertenecen a `docs/en/` y `docs/es/`.
