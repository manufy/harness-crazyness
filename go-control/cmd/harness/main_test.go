package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLimitedBufferCapsOutput(t *testing.T) {
	var output limitedBuffer
	output.limit = 4
	if _, err := output.Write([]byte("abcd")); err != nil {
		t.Fatalf("Write() error = %v", err)
	}
	if _, err := output.Write([]byte("ef")); err != nil {
		t.Fatalf("Write() error = %v", err)
	}
	if got := output.data.String(); got != "abcd" {
		t.Fatalf("buffer = %q, want %q", got, "abcd")
	}
	if !output.overflow {
		t.Fatal("overflow was not recorded")
	}
}

func TestEscapeWorkflowCommand(t *testing.T) {
	got := escapeWorkflowCommand("line one\n::warning::unsafe %")
	want := "line one%0A%3A%3Awarning%3A%3Aunsafe %25"
	if got != want {
		t.Fatalf("escapeWorkflowCommand() = %q, want %q", got, want)
	}
	if strings.ContainsAny(got, "\r\n") {
		t.Fatalf("escaped value contains a line break: %q", got)
	}
}

func TestPluginEnvironmentAllowlist(t *testing.T) {
	t.Setenv("PATH", "/usr/bin")
	t.Setenv("OPENROUTER_API_KEY", "provider-key")
	t.Setenv("LLM_API_KEY", "other-provider-key")
	t.Setenv("GITHUB_TOKEN", "unrelated-secret")

	got := strings.Join(pluginEnvironment([]string{"plugins/openrouter/main.py"}), "\n")
	if !strings.Contains(got, "OPENROUTER_API_KEY=provider-key") {
		t.Fatal("provider key was not passed to plugin")
	}
	if strings.Contains(got, "LLM_API_KEY") || strings.Contains(got, "GITHUB_TOKEN") {
		t.Fatal("secrets for unrelated providers were passed to plugin")
	}

	got = strings.Join(pluginEnvironment([]string{"plugins/mock/main.py"}), "\n")
	if strings.Contains(got, "API_KEY") {
		t.Fatal("provider secrets were passed to the mock plugin")
	}
}

func TestRunPluginHonorsContextCancellation(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 is required for the plugin process test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	_, err = runPlugin(ctx, python, []string{"-c", "import time; time.sleep(5)"}, nil)
	if err == nil {
		t.Fatal("runPlugin() succeeded after its context expired")
	}
	if !errors.Is(ctx.Err(), context.DeadlineExceeded) {
		t.Fatalf("context error = %v, want %v", ctx.Err(), context.DeadlineExceeded)
	}
}

func TestHarnessPluginIntegration(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 is required for the plugin integration test")
	}

	directory := t.TempDir()
	harness := filepath.Join(directory, "harness")
	build := exec.Command("go", "build", "-o", harness, ".")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build harness: %v\n%s", err, output)
	}

	plugin := filepath.Join(directory, "plugin.py")
	script := `import json
import os
import sys

mode = sys.argv[1]
if mode == "exit":
    print("PLUGIN_STDERR_MARKER", file=sys.stderr)
    raise SystemExit(7)
if mode == "malformed":
    print("{")
    raise SystemExit(0)
if mode == "oversized":
    sys.stdout.write("x" * ((1 << 20) + 1))
    raise SystemExit(0)

request = json.loads(sys.stdin.readline())
text = "integration ok"
if mode == "environment":
    text = os.environ.get("GITHUB_TOKEN", "missing")
response = {
    "protocol_version": "1",
    "id": request["id"],
    "message": {
        "role": "assistant",
        "content": [{"type": "text", "text": text}],
    },
}
if mode == "wrong-id":
    response["id"] = "different-id"
if mode == "wrong-version":
    response["protocol_version"] = "unsupported"
if mode == "reported-error":
    response.pop("message")
    response["error"] = "provider failed"
print(json.dumps(response))
`
	if err := os.WriteFile(plugin, []byte(script), 0o600); err != nil {
		t.Fatalf("write test plugin: %v", err)
	}

	t.Setenv("GITHUB_TOKEN", "test-token-must-not-reach-plugin")

	tests := []struct {
		name       string
		mode       string
		wantOutput string
		wantError  string
	}{
		{name: "valid response", mode: "valid", wantOutput: "integration ok\n"},
		{name: "environment is restricted", mode: "environment", wantOutput: "missing\n"},
		{name: "malformed response", mode: "malformed", wantError: "respuesta JSON inválida"},
		{name: "mismatched id", mode: "wrong-id", wantError: "response id does not match request"},
		{name: "unsupported version", mode: "wrong-version", wantError: "unsupported response protocol version"},
		{name: "provider error", mode: "reported-error", wantError: "provider failed"},
		{name: "oversized output", mode: "oversized", wantError: "la salida del plugin supera el límite"},
		{name: "plugin exits unsuccessfully", mode: "exit", wantError: "ejecutar plugin"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			command := exec.Command(harness, "--text", "test", "--", python, plugin, test.mode)
			stdout, stderr := new(strings.Builder), new(strings.Builder)
			command.Stdout = stdout
			command.Stderr = stderr
			err := command.Run()

			if test.wantError == "" && err != nil {
				t.Fatalf("harness failed: %v\n%s", err, stderr)
			}
			if test.wantError != "" && err == nil {
				t.Fatalf("harness succeeded; wanted error containing %q", test.wantError)
			}
			if test.wantError != "" && !strings.Contains(stderr.String(), test.wantError) {
				t.Fatalf("stderr = %q, want substring %q", stderr.String(), test.wantError)
			}
			if test.wantOutput != "" && stdout.String() != test.wantOutput {
				t.Fatalf("stdout = %q, want %q", stdout.String(), test.wantOutput)
			}
			if strings.Contains(stderr.String(), "PLUGIN_STDERR_MARKER") {
				t.Fatal("plugin stderr was forwarded to harness logs")
			}
		})
	}
}
