# go-control demos

The demos below use the existing expert profiles and local Astro chat. They show profile selection and provider configuration; they do not imply that go-control already coordinates experts automatically.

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

Each expert runs as a separate request. Switching experts clears the current chat; there is no automatic debate, shared memory, or synthesis.

## Demo 2: review, then write

1. Choose **Review the case** and send the example to the code reviewer.
2. Copy the review result.
3. Choose **Explain it clearly**, replace the prefilled prompt with a request to turn the copied findings into user-facing documentation, and paste the review.

This demonstrates a human-directed handoff between two profiles. The user copies the result; go-control does not yet orchestrate this sequence.

## Demo 3: production incident walkthrough

The **Transfer incident** buttons use the same synthetic logs and Go function for the research analyst, code reviewer, and technical writer. The example shows a negative transfer amount increasing the displayed balance; whether that is invalid business behavior is deliberately left unknown.

1. Choose **Investigate the evidence** and send the prompt. Note the facts, hypotheses, and missing evidence.
2. Copy the answer, choose **Review the code**, then replace the prefilled prompt with a request that includes the analyst's findings. Paste the findings and ask for focused risks and tests.
3. Copy both results, choose **Write a postmortem**, and paste them into a request for a concise report that labels unknowns.

The demo data is synthetic, and each expert call is independent. The user manually carries the results between experts; no production systems are contacted and no automatic orchestration is implied.

## Demo 4: local, key-free request

Choose **Try without an API key**. It selects `mock-demo` and fills a prompt that verifies the request flow. The mock provider only echoes a simulated response; it does not reason like an LLM or contact an external service.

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

## Demo 5: keep the expert, swap the model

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

## Future demo: expert committee

An orchestrator that delegates to several experts, shares evidence, and synthesizes a final answer would make a compelling next demo. That workflow is not implemented yet; today, experts are selected one at a time.
