# go-control demos

The demos below use the existing expert profiles and local Astro chat. They show profile selection, provider configuration, and bounded static missions; they do not imply dynamic planning or autonomous tool use.

## Start the local demo

From the repository root, start the Go API:

```sh
cd go-control
go run ./cmd/harness --serve
```

In another terminal:

```sh
cd go-control/web
npm ci
npm run dev
```

Open `http://127.0.0.1:4321`. The Go API serves the expert catalog on loopback. `mock-demo` needs no provider key; the other bundled profiles use OpenRouter by default and need `OPENROUTER_API_KEY` in the Go process environment.

## Demo 1: same case, three specialists

In the **Try a demo** panel, choose **Review the case**, **Analyze the risks**, or **Explain it clearly**. Each choice fills the same Go money-transfer example and selects a different expert. Send the prompt and compare how the profile's specialty shapes its answer.

Each expert runs as a separate request. Switching experts clears the current chat; the UI still has no automatic debate or synthesis.

## Demo 2: review, then write

1. Choose **Review the case** and send the example to the code reviewer.
2. Copy the review result.
3. Choose **Explain it clearly**, replace the prefilled prompt with a request to turn the copied findings into user-facing documentation, and paste the review.

This demonstrates a human-directed handoff between two profiles in the UI.

## Demo 3: production incident walkthrough

The **Transfer incident** buttons use the same synthetic logs and Go function for the research analyst, code reviewer, and technical writer. The example shows a negative transfer amount increasing the displayed balance; whether that is invalid business behavior is deliberately left unknown. Individual results remain available for comparing specialists.

The **Run the full mission** button starts the analyst and reviewer in parallel; once both finish, the writer synthesizes their results. The UI shows every stage's output, duration, and protocol checks. These checks confirm a valid, non-empty response but do not grade factual accuracy or semantic quality. Model calls use the configured providers and may incur costs.

You can also run the stages individually:

1. Choose **Investigate the evidence** and send the prompt. Note the facts, hypotheses, and missing evidence.
2. Copy the answer, choose **Review the code**, then replace the prefilled prompt with a request that includes the analyst's findings. Paste the findings and ask for focused risks and tests.
3. Copy both results, choose **Write a postmortem**, and paste them into a request for a concise report that labels unknowns.

The browser demo data is synthetic; no production systems are contacted. The full mission follows a fixed declared workflow, not a dynamic planner.

## Demo 4: local, key-free request

Choose **Try without an API key**. It selects `mock-demo` and fills a prompt that verifies the request flow. The mock provider echoes only the latest user turn in a simulated response; it does not expose system instructions, include earlier turns, reason like an LLM, or contact an external service.

The same check is available from the terminal:

```sh
cd go-control
go run ./cmd/harness --expert mock-demo --text "Check expert selection"
```

For a repeatable, key-free baseline with a machine-readable summary and metadata-only JSONL traces, run:

```sh
go run ./cmd/harness --eval evals/mock-demo.json --trace-file /tmp/go-control-eval.jsonl
```

Evaluation assertions are literal text checks, not semantic grading. Trace records contain hashes and execution metadata, never prompt/response bodies or credentials.

## Demo 5: explicit sequential mission

Run the bounded, key-free mission to see a fixed two-stage workflow carry the first stage's output into the next stage:

```sh
cd go-control
go run ./cmd/harness --mission missions/mock-handoff.json \
  --text "mission-handoff-marker" --trace-file /tmp/go-control-mission.jsonl
```

For the model-backed incident workflow, use `missions/incident-response.json` with `OPENROUTER_API_KEY` set in the Go process environment. It runs the research analyst, code reviewer, and technical writer in that fixed order. The workflow stops on a stage failure; it is not an autonomous planner, and model calls may incur provider costs.

## Demo 6: keep the expert, swap the model

From the `go-control` directory, copy `experts/code-reviewer.json` into a temporary profile directory, give the copy a new matching `id` and filename, then change only `provider` and `model`. Keep the capabilities and `system_prompt` unchanged.

```sh
mkdir -p /tmp/go-control-demo-experts
cp experts/code-reviewer.json /tmp/go-control-demo-experts/local-reviewer.json
```

Edit the copied file's `id` to `local-reviewer`, and set the provider and model as described below.

For example, point the copied profile at a model already installed in Ollama, set the profile's `provider` to `ollama`, and set `model` to that exact Ollama model ID. Start Ollama and run:

```sh
cd go-control
go run ./cmd/harness --experts-dir /tmp/go-control-demo-experts \
  --expert local-reviewer --text "Review the same transfer function"
```

Alternatively, use an OpenRouter profile and configure `OPENROUTER_API_KEY` in the Go process environment. Never put credentials in the profile, browser, prompt, or demo output.

## Future demo: dynamically planned expert committee

The current mission runner follows a declared, sequential plan. A future planner could select specialists dynamically, branch work in parallel, and validate conflicting findings; that behavior is not implemented.
