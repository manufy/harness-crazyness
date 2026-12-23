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

1. Validate the incoming request and identify the required capabilities.
2. Select one or more experts with explicit budgets and constraints.
3. Run experts as isolated processes or bounded jobs.
4. Collect typed results, citations, and audit metadata.
5. Validate and reconcile the results.
6. Return the final response or escalate to another expert.

## Contracts

Every expert should declare:

- Stable expert ID and version.
- Supported inputs and outputs.
- Required tools and provider capabilities.
- Context and memory scope.
- Time, cost, and token budgets.
- Failure behavior and escalation rules.

Every expert result should include:

- Expert ID and version.
- Request ID.
- Structured result or typed error.
- Confidence or uncertainty, when available.
- Evidence, citations, or tool records.
- Audit metadata and duration.

## Isolation and security

- Plugins and experts run with least-available permissions.
- Secrets are passed only to components that declare the provider or tool capability that requires them.
- Tool calls are allowlisted and logged.
- Plugin `stderr` is not treated as the protocol response.
- Large outputs, malformed JSON, unsupported versions, and mismatched IDs are rejected.
- Memory is scoped by request, session, user, or project as explicitly configured.

## Repository structure

Executable expert implementations belong under `go-control/plugins/`. Shared protocol types belong under `go-control/internal/protocol/`. Repository-level architecture and operating decisions belong under `docs/en/` and `docs/es/`.
