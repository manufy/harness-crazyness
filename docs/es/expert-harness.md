# Harness de expertos

## Propósito

`go-control` evolucionará de un harness neutral respecto a proveedores a un sistema de orquestación de expertos. Una pasarela de proveedores al estilo LiteLLM es solo una capa: el propio modelo de orquestación selecciona o coordina especialistas para una tarea.

## Roles

- **Orquestador:** analiza la petición, elige expertos, descompone el trabajo, combina evidencias y produce la respuesta final.
- **Experto:** tiene una responsabilidad concreta, modelo, prompt, herramientas, alcance de memoria y configuración de proveedor.
- **Proveedor:** ofrece inferencia del modelo para un experto.
- **Herramienta:** ejecuta una operación externa o local acotada, como búsqueda, acceso a archivos o ejecución de código.
- **Validador:** comprueba estructura, seguridad, calidad de las fuentes y coherencia antes de aceptar un resultado.

## Flujos de petición

Para un experto:

1. Validar la petición entrante.
2. Seleccionar un perfil de experto con `--expert <id>`.
3. Añadir su prompt de sistema a la petición y ejecutar el plugin del proveedor configurado.
4. Validar la respuesta del plugin y devolverla mediante el protocolo existente.

Para una misión explícita:

1. Cargar y validar un archivo de misión versionado con una secuencia ordenada de IDs de expertos e instrucciones por etapa.
2. Validar todos los perfiles referenciados antes de ejecutar la primera etapa.
3. Ejecutar las etapas secuencialmente con la tarea original y las respuestas previas, etiquetadas como evidencias no confiables.
4. Detenerse ante el primer fallo o límite de tamaño/tiempo; devolver la respuesta de la última etapa.

Las misiones tienen un máximo de ocho etapas y diez minutos. `--trace-file` registra hashes y metadatos por etapa, no prompts ni respuestas. Esta orquestación es estática: la planificación dinámica, la delegación en paralelo, la memoria persistente compartida y la ejecución de herramientas todavía no están implementadas.

## Interfaz web local

La app Astro en `go-control/web/` ofrece un chat bilingüe. El proceso Go expone `GET /api/experts`, `POST /api/chat` y `POST /api/missions/incident-response`; solo escucha en loopback, limita el trabajo concurrente y el tamaño de las peticiones, y no devuelve los prompts de sistema al listar perfiles. La misión web de incidentes ejecuta el analista y el revisor en paralelo y pasa ambas respuestas al redactor. Devuelve cada resultado con duración y comprobaciones del protocolo; estas no califican la veracidad semántica. Las credenciales de proveedores permanecen en el proceso Go y nunca se envían al navegador. El servidor empaquetado sirve la interfaz estática desde `web/dist`.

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

Prueba un traspaso de dos etapas sin claves:

```sh
go run ./cmd/harness --mission missions/mock-handoff.json --text "mission-handoff-marker"
```

El proveedor mock devuelve solo el último turno del usuario y nunca repite el prompt de sistema ni respuestas anteriores del asistente. La misión de incidente conectada a modelos está en `go-control/missions/incident-response.json` y puede generar costes del proveedor.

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
