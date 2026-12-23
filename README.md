<p align="center">
  <img src="go-control/assets/logo.svg" alt="go-control: extensible Go and Python AI harness" width="720">
</p>

<p align="center"><a href="README.md">English</a> | <a href="README.es.md">Español</a></p>

# harness-crazyness

Practical experiments with agentic AI. The featured project is **go-control**, a Go harness for selecting specialist experts and running them through independent provider plugins.

## go-control

Choose an expert by its responsibility and capabilities; the profile supplies its specialist instructions while a provider plugin supplies model inference. The versioned JSON contract validates the request and response.

- Plugins for **OpenRouter**, **OpenAI-compatible APIs**, **Ollama**, and a key-free **mock** provider.
- Strict text and image protocol validation with size limits.
- Independent plugin processes and lifecycle logging.
- CI on pull requests and pushes; Linux `amd64` and `arm64` releases.

## Advantages

- **Specialist-first design:** select a stable expert profile by ID and responsibility instead of treating provider selection as the product.
- **Provider flexibility:** switch between OpenRouter, OpenAI-compatible APIs, Ollama, or the mock provider without rewriting the host.
- **Safer integrations:** versioned JSON, strict response validation, process isolation, environment allowlists, and output limits catch malformed plugins and limit secret exposure.
- **Local and CI parity:** the same harness and mock plugin can be exercised locally or by GitHub Actions without an API key.
- **Operability:** timestamped lifecycle logs make startup, loading, execution, success, and failure easy to diagnose.
- **Portable delivery:** validated Linux `amd64` and `arm64` archives include the binary, plugins, documentation, and SHA-256 checksums.
- **Small extension surface:** add a provider as a Python plugin while keeping protocol and host behavior centralized.

## Quick start

Requirements: Go 1.22 or later and Python 3.

```sh
cd go-control
go run ./cmd/harness --text "Hello" -- python3 plugins/mock/main.py
```

The `mock` provider does not call an external service or require an API key.

To try OpenRouter, configure an API key and model before running the plugin:

```sh
export OPENROUTER_API_KEY="your-api-key"
export OPENROUTER_MODEL="openrouter/free"
go run ./cmd/harness --text "Hello" -- python3 plugins/openrouter/main.py
```

## Choose a specialist

Expert profiles combine a role-specific system prompt with a provider and model. List the available profiles, then run one without an API key using the mock provider:

```sh
go run ./cmd/harness --list-experts
go run ./cmd/harness --expert mock-demo --text "Check the expert profile"
```

For model-backed experts such as `code-reviewer`, set `OPENROUTER_API_KEY` first. See [`go-control/README.md`](go-control/README.md) and the [expert harness architecture](docs/en/expert-harness.md).

To use the local Astro chat, run `go run ./cmd/harness --serve` from `go-control/`, then run `npm ci && npm run dev` from `go-control/web/`. The web UI keeps provider keys in the Go process.

See [`go-control/README.md`](go-control/README.md) for provider setup, the multimodal protocol, CI, and release instructions. The [Spanish go-control guide](go-control/README.es.md) is also available.

## Development

```sh
cd go-control
go test ./...
go vet ./...
python -m compileall -q plugins
go run ./cmd/harness --text "CI smoke test" -- python3 plugins/mock/main.py
```

## Security

Plugins run with the current user's permissions; **they are not sandboxed**. Only run trusted plugins. Never store API keys in source code or include them in prompts or logs.

## Documentation languages

English is the default language for GitHub's repository landing page: keep it in `README.md` and provide Spanish in `README.es.md`. Put language links near the top of each README. For larger documentation sets, use matching paths under `docs/en/` and `docs/es/`, linking each translation to its counterpart.
