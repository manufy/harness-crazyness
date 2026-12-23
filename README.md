<p align="center">
  <img src="go-control/assets/logo.svg" alt="go-control: extensible Go and Python AI harness" width="720">
</p>

# harness-crazyness

Practical experiments with agentic AI. The featured project is **go-control**, a Go harness that connects AI models through independent Python plugins.

## go-control

Send a versioned JSON request to a plugin, validate its response, and keep providers decoupled from the host.

- Plugins for **OpenRouter**, **OpenAI-compatible APIs**, **Ollama**, and a key-free **mock** provider.
- Strict text and image protocol validation with size limits.
- Independent plugin processes and lifecycle logging.
- CI on pull requests and pushes; Linux `amd64` and `arm64` releases.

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

See [`go-control/README.md`](go-control/README.md) for provider setup, the multimodal protocol, CI, and release instructions.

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
