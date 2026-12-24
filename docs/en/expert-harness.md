# Expert Harness

## Purpose

`go-control` is evolving from a provider-neutral plugin harness into an expert orchestration system. A LiteLLM-style provider gateway is only one layer: the orchestration model itself selects or coordinates specialists for a task.

## Roles

- **Orchestrator:** analyzes the request, chooses experts, decomposes work, combines evidence, and produces the final answer.
- **Expert:** has a focused responsibility, model, prompt, tools, memory scope, and provider configuration.
- **Provider:** supplies model inference behind an expert.
- **Tool:** performs a bounded external or local operation such as search, file access, or code execution.
- **Validator:** checks structure, safety, source quality, and consistency before accepting a result.

## Request flows

For a single expert:

1. Validate the incoming request.
2. Select an expert profile with `--expert <id>`.
3. Add its system prompt to the request and invoke its configured provider plugin.
4. Validate the plugin response and return it through the existing protocol.

For an explicit mission:

1. Load and validate a versioned mission file containing an ordered list of expert IDs and stage instructions.
2. Validate every referenced profile before executing any stage.
3. Run stages sequentially with the original task and prior outputs, labeled as untrusted evidence.
4. Stop on the first failure or size/time limit; return the final stage response.

Missions are bounded to eight stages and ten minutes. `--trace-file` records hashes and metadata per stage, not prompts or responses. This is static orchestration: dynamic planning, parallel delegation, shared persistent memory, and tool execution are not implemented.

## Local web interface

The Astro app in `go-control/web/` provides a bilingual chat UI. The Go process exposes `GET /api/experts`, `POST /api/chat`, and `POST /api/missions/incident-response`; it binds to loopback only, bounds concurrent work and request sizes, and does not return system prompts in the profile listing. The web incident mission runs the analyst and reviewer in parallel, then passes both outputs to the writer. It returns each result with duration and protocol checks; those checks do not grade semantic accuracy. Provider credentials remain in the Go process and are never sent to the browser. The packaged Go server serves the built static UI from `web/dist`.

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

Run a key-free two-stage handoff:

```sh
go run ./cmd/harness --mission missions/mock-handoff.json --text "mission-handoff-marker"
```

The mock provider returns only the latest user turn and never echoes the system prompt or previous assistant turns. The model-backed incident mission is in `go-control/missions/incident-response.json`; it may incur provider costs.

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
