# Demos de go-control

Estos demos usan los perfiles de expertos y el chat local de Astro. Muestran selección de perfiles, configuración de proveedores y misiones estáticas y acotadas; no implican planificación dinámica ni uso autónomo de herramientas.

## Iniciar el demo local

Desde la raíz del repositorio, inicia la API Go:

```sh
cd go-control
go run ./cmd/harness --serve
```

En otra terminal:

```sh
cd go-control/web
npm ci
npm run dev
```

Abre `http://127.0.0.1:4321`. La API Go sirve el catálogo de expertos en loopback. `mock-demo` no necesita una clave de proveedor; los demás perfiles incluidos usan OpenRouter por defecto y necesitan `OPENROUTER_API_KEY` en el entorno del proceso Go.

## Demo 1: el mismo caso, tres especialistas

En el panel **Prueba un demo**, elige **Revisar el caso**, **Analizar riesgos** o **Explicarlo claramente**. Cada opción carga el mismo ejemplo de una función Go para transferir dinero y selecciona un experto distinto. Envía el prompt y compara cómo la especialidad del perfil moldea la respuesta.

Cada experto se ejecuta en una petición independiente. Al cambiar de experto se limpia el chat; la interfaz todavía no ofrece debate automático ni síntesis.

## Demo 2: revisar y después redactar

1. Elige **Revisar el caso** y envía el ejemplo al revisor de código.
2. Copia el resultado de la revisión.
3. Elige **Explicarlo claramente**, reemplaza el prompt precargado por una petición para convertir los hallazgos copiados en documentación para usuarios y pega la revisión.

Esto demuestra un traspaso entre perfiles dirigido por una persona dentro de la interfaz.

## Demo 3: recorrido de un incidente

Los botones del **Incidente de transferencias** usan los mismos logs y la misma función Go sintéticos para el analista, el revisor de código y el redactor técnico. El ejemplo muestra que una cantidad negativa aumenta el saldo presentado; se deja intencionadamente sin resolver si eso infringe una regla de negocio. Los resultados individuales siguen disponibles para comparar especialistas.

El botón **Ejecutar misión completa** inicia el analista y el revisor en paralelo; cuando ambos terminan, el redactor sintetiza sus resultados. La interfaz muestra la salida de cada etapa, su duración y las comprobaciones del contrato. Estas comprobaciones confirman una respuesta válida y no vacía, pero no califican la veracidad ni la calidad semántica. Las llamadas usan los modelos configurados y pueden generar costes.

También puedes ejecutar las etapas individualmente:

1. Elige **Investigar evidencias** y envía el prompt. Anota los hechos, las hipótesis y las evidencias que faltan.
2. Copia la respuesta, elige **Revisar el código** y reemplaza el prompt precargado por una petición que incluya los hallazgos del analista. Pega los hallazgos y pide riesgos y pruebas concretas.
3. Copia ambos resultados, elige **Redactar postmortem** y pégalos en una petición para redactar un informe breve que indique lo que se desconoce.

Los datos del demo del navegador son sintéticos; no se contactan sistemas de producción. La misión completa sigue un flujo fijo declarado, no un planificador dinámico.

## Demo 4: petición local sin claves

Elige **Probar sin API key**. Selecciona `mock-demo` y carga un prompt que comprueba el recorrido de la petición. El proveedor mock solo repite el último turno del usuario en una respuesta simulada; no expone instrucciones de sistema, no incluye turnos anteriores, no razona como un LLM ni contacta servicios externos.

La misma comprobación se puede hacer desde la terminal:

```sh
cd go-control
go run ./cmd/harness --expert mock-demo --text "Comprueba la selección del experto"
```

Para ejecutar una evaluación base repetible y sin claves, con resumen legible por máquina y trazas JSONL que solo guardan metadatos:

```sh
go run ./cmd/harness --eval evals/mock-demo.json --trace-file /tmp/go-control-eval.jsonl
```

Las aserciones de evaluación comparan texto literal; no califican la semántica. Las trazas contienen hashes y metadatos de ejecución, nunca el contenido de prompts/respuestas ni credenciales.

## Demo 5: misión secuencial explícita

Ejecuta la misión sin claves para ver un flujo fijo de dos etapas que transfiere el resultado de la primera etapa a la siguiente:

```sh
cd go-control
go run ./cmd/harness --mission missions/mock-handoff.json \
  --text "mission-handoff-marker" --trace-file /tmp/go-control-mission.jsonl
```

Para el flujo de incidente conectado a modelos, usa `missions/incident-response.json` y configura `OPENROUTER_API_KEY` en el entorno del proceso Go. Ejecuta analista de investigación, revisor de código y redactor técnico en ese orden fijo. El flujo se detiene si falla una etapa; no es un planificador autónomo y las llamadas pueden generar costes del proveedor.

## Demo 6: conservar el experto y cambiar el modelo

Desde el directorio `go-control`, copia `experts/code-reviewer.json` a un directorio temporal de perfiles, asigna a la copia un `id` y un nombre de archivo que coincidan, y cambia solamente `provider` y `model`. Conserva las capacidades y `system_prompt`.

```sh
mkdir -p /tmp/go-control-demo-experts
cp experts/code-reviewer.json /tmp/go-control-demo-experts/local-reviewer.json
```

Edita el campo `id` de la copia para que sea `local-reviewer` y configura el proveedor y el modelo como se describe a continuación.

Por ejemplo, configura la copia para un modelo ya instalado en Ollama: establece `provider` en `ollama` y `model` en el ID exacto del modelo local. Inicia Ollama y ejecuta:

```sh
cd go-control
go run ./cmd/harness --experts-dir /tmp/go-control-demo-experts \
  --expert local-reviewer --text "Revisa la misma función de transferencia"
```

Como alternativa, usa un perfil de OpenRouter y configura `OPENROUTER_API_KEY` en el entorno del proceso Go. Nunca pongas credenciales en el perfil, navegador, prompt ni salida del demo.

## Demo futuro: comité de expertos con planificación dinámica

El ejecutor actual sigue un plan secuencial declarado. En el futuro, un planificador podría seleccionar especialistas dinámicamente, dividir el trabajo en paralelo y validar hallazgos contradictorios; esa capacidad todavía no está implementada.
