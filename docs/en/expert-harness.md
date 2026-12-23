# Expert Harness

## Purpose

`go-control` is evolving from a provider-neutral plugin harness into an expert orchestration system. A LiteLLM-style provider gateway is only one layer: the orchestration model itself selects or coordinates specialists for a task.

## Roles

- **Orchestrator:** analyzes the request, chooses experts, decomposes work, combines evidence, and produces the final answer.
- **Expert:** has a focused responsibility, model, prompt, tools, memory scope, and provider configuration.
- **Provider:** supplies model inference behind an expert.
- **Tool:** performs a bounded external or local operation such as search, file access, or code execution.
- **Validator:** checks structure, safety, source quality, and consistency before accepting a result.

## Request flow

1. Validate the incoming request.
2. Select an expert profile with `--expert <id>`.
3. Add its system prompt to the request and invoke its configured provider plugin.
4. Validate the plugin response and return it through the existing protocol.

The current vertical slice supports one selected expert per invocation. Multi-expert delegation, orchestration, shared memory, and result aggregation are planned layers, not implemented behavior.

## Local web interface

The Astro app in `go-control/web/` provides a bilingual chat UI. The Go process exposes `GET /api/experts` and `POST /api/chat`; it binds to loopback only, bounds concurrent work and request sizes, and does not return system prompts in the profile listing. Provider credentials remain in the Go process and are never sent to the browser. The packaged Go server serves the built static UI from `web/dist`.

For development, run the Go API and Astro dev server in separate terminals:

```sh
cd go-control
go run ./cmd/harness --serve
```

```sh
cd go-control/web
npm ci
npm run dev
```

The Go API allows the Astro dev origin on loopback. A production package serves both the static UI and API on the same loopback origin.

## Contracts

Each version-1 JSON profile in `go-control/experts/` declares:

- Stable expert ID and profile version.
- Display name and description.
- Provider ID and model.
- Capability tags for future discovery and routing.
- A system prompt defining the specialist's responsibility.

Inspect the configured profiles with `go run ./cmd/harness --list-experts`. Run the key-free mock profile with:

```sh
cd go-control
go run ./cmd/harness --expert mock-demo --text "Check expert selection"
```

Provider-backed profiles use the existing plugin environment allowlists. The profile's model value takes precedence over the inherited provider model variable.

## Isolation and security

- Plugins and experts run with least-available permissions.
- Secrets are passed only to components that declare the provider or tool capability that requires them.
- Tool calls are allowlisted and logged.
- Plugin `stderr` is not treated as the protocol response.
- Large outputs, malformed JSON, unsupported versions, and mismatched IDs are rejected.
- Memory is scoped by request, session, user, or project as explicitly configured.

## Repository structure

Expert profiles belong under `go-control/experts/`; provider adapters remain under `go-control/plugins/`. Shared protocol types belong under `go-control/internal/protocol/`. Repository-level architecture and operating decisions belong under `docs/en/` and `docs/es/`.
