package main

import (
	"strings"
	"testing"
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
	t.Setenv("GITHUB_TOKEN", "unrelated-secret")

	got := strings.Join(pluginEnvironment(), "\n")
	if !strings.Contains(got, "OPENROUTER_API_KEY=provider-key") {
		t.Fatal("provider key was not passed to plugin")
	}
	if strings.Contains(got, "GITHUB_TOKEN") {
		t.Fatal("unrelated secret was passed to plugin")
	}
}
