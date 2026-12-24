![go-control logo: control flow connected to a plugin](assets/logo.svg)

[English](README.md) | [Español](README.es.md)

# go-control — experimental Go + Python harness

An expert harness in Go that selects a specialist profile and runs its configured model through an independent provider plugin. Profiles define responsibilities and system instructions; the versioned JSON contract validates text and multimodal requests without coupling experts to providers.

## Advantages

- Stable expert profiles identify specialists by responsibility; providers are interchangeable inference backends.
- Provider implementations stay isolated from the Go host and can be replaced without changing the core protocol.
- Strict JSON validation, environment allowlists, bounded output, and timeout handling reduce integration failures and secret leakage.
- The mock plugin provides a key-free smoke test for local development and GitHub Actions.
- Lifecycle logs, CI checks, SHA-256 checksums, and `amd64`/`arm64` archives make releases reproducible and diagnosable.
- The protocol is versioned and plugin processes are independent, which supports a small, controlled extension surface.

## Logging and observability

The host writes lifecycle logs to `stderr` in this order: UTC timestamp, elapsed time, level, and message. Levels use colors compatible with terminals and GitHub Actions:

- `INFO` (blue): harness startup.
- `LOAD` (magenta): request loading and basic validation.
- `RUN` (blue): plugin selection and execution.
- `OK` (green): valid response and successful completion.
- `ERROR` (red): errors and failed responses.

In GitHub Actions, plugin output appears in a collapsible group and errors create an annotation. Logs do not expose keys, full payloads, or base64 data.

For a CLI run, `--trace-file path.jsonl` appends one structured execution record. It contains timestamps, the expert/provider/model identifiers, duration, outcome, and SHA-256 hashes of the effective request and response; it does not store prompts, responses, or credentials. Keep trace files in a private location because hashes can still reveal whether a guessed input matches.

Run the bundled deterministic evaluation suite without a model key:

```sh
go run ./cmd/harness --eval evals/mock-demo.json --trace-file /tmp/go-control-eval.jsonl
```

Suites use versioned JSON with an expert ID, prompts, and explicit `contains`/`not_contains` assertions. The command prints a machine-readable summary and exits nonzero if any case fails. These are reproducible contract/smoke checks, not semantic quality scores; model-backed experts can produce variable output and incur provider costs.

## Try it for free with no API key

The manual workflow offers a **mock** provider that makes no LLM calls, requires no keys, and returns a simulated response. It can verify the remote runner, Go, Python, protocol, and workflow.

The workflow is in `.github/workflows/go-control.yml`, where GitHub Actions detects it.

## Expert profiles

Profiles in `experts/` define a specialist's stable ID, role, capabilities, provider, model, and system prompt. The harness injects the profile prompt as a system message and runs the selected provider plugin through the same validated protocol.

```sh
go run ./cmd/harness --list-experts
go run ./cmd/harness --expert mock-demo --text "Check expert selection"
```

`mock-demo` checks the request flow without calling a model and returns only the latest user turn; it is not an LLM and never echoes system instructions or earlier chat turns. Model-backed profiles such as `code-reviewer`, `research-analyst`, and `technical-writer` use OpenRouter by default; set `OPENROUTER_API_KEY` before running them. Override the profile directory with `--experts-dir`.

Run a declared sequence of experts with `--mission`. Each stage receives the original task and the preceding stage outputs as untrusted evidence. The sequence is fixed in a versioned JSON file, limited to eight stages and ten minutes, and each stage is traced without storing message content:

```sh
go run ./cmd/harness --mission missions/incident-response.json \
  --text "Analyze the synthetic transfer incident" \
  --trace-file /tmp/go-control-mission.jsonl
```

The incident mission uses model-backed profiles and may incur provider costs. Try the key-free sequential handoff with:

```sh
go run ./cmd/harness --mission missions/mock-handoff.json --text "mission-handoff-marker"
```

Dynamic expert selection, parallel delegation, and tool execution are not implemented.

## Astro chat frontend

The bilingual Astro app offers a local chat UI for the expert profiles. Start the Go API from this directory:

```sh
go run ./cmd/harness --serve
```

In another terminal:

```sh
cd web
npm ci
npm run dev
```

Open `http://127.0.0.1:4321`. The Go API listens on `127.0.0.1:8080`, applies a local-origin allowlist, and keeps provider keys in the Go process. After building with `npm run build`, `go run ./cmd/harness --serve` serves the UI and API together from loopback.

## Demos

Try the same case with three specialist profiles, hand findings from review to documentation, run the key-free mock, or swap a profile's provider. See the [demo guide](../docs/en/demos.md); automatic multi-expert orchestration is a future capability.

## Continuous integration and releases

CI runs on every pull request and branch push. It tests Go packages with `go test` and `go vet`, checks Python plugin syntax, and runs the harness with the mock plugin.

To publish a version, create and push a tag using the `vX.Y.Z` format (for example, `v0.1.0`). GitHub Actions reruns the checks and publishes a GitHub Release with `.tar.gz` archives for Linux `amd64` and `arm64`, along with SHA-256 checksums. Each archive contains the binary, expert profiles, plugins, built Astro UI, and this README. Python 3 is required to run the plugins.

Los tags con un sufijo de prerelease, como `v0.0.0-test.1`, se publican como prereleases y no reemplazan la versión marcada como **Latest**.

Si falla una ejecución después de subir el tag, puedes reintentarlo desde **Actions → go-control release → Run workflow**, indicando el tag existente.

Después de descargar `checksums.txt` y los paquetes en el mismo directorio, verifica los archivos con `sha256sum -c checksums.txt`.

```sh
tar -xzf go-control_v0.1.0_linux_amd64.tar.gz
cd go-control-linux-amd64
./go-control --text "Hello" -- python3 plugins/mock/main.py
```

## Use a real model

Select `openrouter` in the workflow and configure the `OPENROUTER_API_KEY` Actions secret. Use `openrouter/free` or a model ID ending in `:free`.

For any OpenAI-compatible provider, configure the `LLM_BASE_URL` variable and `LLM_API_KEY` secret.

**Security:** never put keys in files, prompts, or logs.

## Run locally

```sh
cd go-control
go run ./cmd/harness --text "Hello" -- python3 plugins/mock/main.py
```

## Multimodality and extensions

Protocol v1 accepts `text` and `image` parts (JPEG, PNG, GIF, or WebP; images must be base64, with no remote URLs). Audio and video are not implemented yet. Plugins may support a subset of the modalities in the contract.

Requests and responses are validated strictly: unknown fields, unsupported versions, invalid roles or modalities, and trailing JSON are rejected. Current limits are 20 MiB per request, 64 messages, 128 parts, 64 KiB per text part, 8 MiB per image, and 1 MiB per plugin response. Plugins have two minutes to respond. Plugin `stderr` is not forwarded to the log, standard output must contain only the protocol JSON response, and each plugin receives only the environment variables needed by its built-in provider.

Plugins run as the current user; this is not a sandbox. Only run trusted plugins: they can access the files and system resources available to that user.
