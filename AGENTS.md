# Agent instructions

## Project

- The Go/Python harness lives in `go-control/`.
- Use the repository's existing patterns and update directly related documentation when behavior changes.
- Never commit API keys, tokens, or other secrets. Do not include them in logs or release assets.
- Keep agent behavior and repository instructions in versioned source. Do not ignore `AGENTS.md`; do not add it to `.gitignore`.
- The project's intended architecture is an expert orchestration harness, not merely a provider gateway. Treat routing, expert contracts, memory, tools, audit trails, and result validation as first-class components.
- Executable specialist profiles live in `go-control/experts/`; provider adapters live in `go-control/plugins/`. The CLI can select one profile or run an explicitly declared sequential mission; do not describe dynamic planning, parallel delegation, or tool execution as implemented.
- The Astro frontend lives in `go-control/web/`. Browser code must never receive provider credentials; the Go API binds only to loopback by default and enforces a local-origin allowlist.
- Document architecture decisions in `docs/en/` and `docs/es/` using matching bilingual paths and English names for executable concepts.

## Change workflow

- For requested code changes, work on a feature branch, run the relevant checks, and open a pull request. Use `dev` as the default PR base unless the user specifies another branch.
- Do not push directly to `dev` or `main`.
- Do not merge a PR, promote `dev` to `main`, create a tag, or publish a release unless the user explicitly asks for that action.
- Wait for required CI checks. If GitHub requires workflow approval, share the direct run link once, then keep monitoring the run while the user approves it. When it leaves `action_required`, continue waiting for completion and resume the already-authorized task without asking the user to report back. Never attempt to approve a run or bypass GitHub's approval gate.
- Complete and verify all explicitly requested, authorized work before handing off; report the resulting PR, CI status, merge status, and release status accurately.

## Validation

For changes under `go-control/`, run the smallest relevant checks. The project's CI currently runs:

```sh
cd go-control
go test ./...
go vet ./...
python -m compileall -q plugins
go run ./cmd/harness --text "CI smoke test" -- python3 plugins/mock/main.py
```

## Releases

- Releases are created by `.github/workflows/go-control-release.yml` from tags matching `v*`.
- Stable versions use `vX.Y.Z`. Tags with a prerelease suffix, such as `v0.0.0-test.1`, must be published as prereleases and must not replace the stable `Latest` release.
- Build and publish Linux `amd64` and `arm64` archives with `checksums.txt`. Verify checksums and ensure archive names use the requested tag.
- Create releases only on the user's explicit request. If a release workflow fails, inspect the failure, fix and validate the workflow, then retry the existing tag rather than silently moving it.
