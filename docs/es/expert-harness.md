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

1. Validar la petición entrante e identificar las capacidades necesarias.
2. Seleccionar uno o varios expertos con presupuestos y restricciones explícitos.
3. Ejecutar expertos como procesos aislados o trabajos acotados.
4. Recoger resultados tipados, citas y metadatos de auditoría.
5. Validar y reconciliar los resultados.
6. Devolver la respuesta final o escalar a otro experto.

## Contratos

Cada experto debe declarar:

- ID estable y versión.
- Entradas y salidas admitidas.
- Herramientas y capacidades de proveedor necesarias.
- Alcance de contexto y memoria.
- Presupuestos de tiempo, coste y tokens.
- Comportamiento ante errores y reglas de escalado.

Cada resultado de experto debe incluir:

- ID y versión del experto.
- ID de la petición.
- Resultado estructurado o error tipado.
- Confianza o incertidumbre, si está disponible.
- Evidencias, citas o registros de herramientas.
- Metadatos de auditoría y duración.

## Aislamiento y seguridad

- Los plugins y expertos se ejecutan con los mínimos permisos disponibles.
- Los secretos se pasan solamente a los componentes que declaren la capacidad de proveedor o herramienta que los requiere.
- Las llamadas a herramientas están permitidas explícitamente y se registran.
- El `stderr` del plugin no se interpreta como respuesta del protocolo.
- Las respuestas grandes, el JSON malformado, las versiones no admitidas y los IDs no coincidentes se rechazan.
- La memoria se limita por petición, sesión, usuario o proyecto según la configuración explícita.

## Estructura del repositorio

Las implementaciones ejecutables de expertos pertenecen a `go-control/plugins/`. Los tipos compartidos del protocolo pertenecen a `go-control/internal/protocol/`. Las decisiones de arquitectura y operación del repositorio pertenecen a `docs/en/` y `docs/es/`.
