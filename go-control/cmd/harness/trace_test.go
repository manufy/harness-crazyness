package main

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"example.com/go-control/internal/protocol"
)

func TestAppendExecutionTraceStoresMetadataAndHashesOnly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "trace.jsonl")
	request := protocol.Request{
		ProtocolVersion: protocol.Version,
		ID:              "private-request-id",
		Messages: []protocol.Message{{
			Role:    "user",
			Content: []protocol.ContentPart{{Type: "text", Text: "private prompt content"}},
		}},
	}
	response := protocol.Response{
		ProtocolVersion: protocol.Version,
		ID:              request.ID,
		Message: protocol.Message{
			Role:    "assistant",
			Content: []protocol.ContentPart{{Type: "text", Text: "private response content"}},
		},
	}
	profile := testMockExpert("mock-demo")
	profile.Model = "mock-v1"

	if err := appendExecutionTrace(path, request, response, 1250*time.Millisecond, "success", "main.py", &profile, traceContext{}); err != nil {
		t.Fatalf("appendExecutionTrace() error = %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, privateValue := range []string{"private prompt content", "private response content"} {
		if strings.Contains(string(data), privateValue) {
			t.Fatalf("trace exposed private content %q", privateValue)
		}
	}
	var record executionTrace
	if err := json.Unmarshal([]byte(strings.TrimSpace(string(data))), &record); err != nil {
		t.Fatalf("decode trace: %v", err)
	}
	if record.ExpertID != profile.ID || record.Provider != profile.Provider || record.Model != profile.Model ||
		record.Plugin != "main.py" || record.Outcome != "success" ||
		record.DurationMS != 1250 || len(record.RequestSHA256) != 64 || len(record.ResponseSHA256) != 64 {
		t.Fatalf("trace record = %#v", record)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("trace permissions = %o, want 600", info.Mode().Perm())
	}
}

func TestAppendExecutionTraceAppendsJSONLines(t *testing.T) {
	path := filepath.Join(t.TempDir(), "trace.jsonl")
	request := protocol.Request{ID: "request"}
	for range 2 {
		if err := appendExecutionTrace(path, request, protocol.Response{}, 0, "error", "", nil, traceContext{}); err != nil {
			t.Fatalf("appendExecutionTrace() error = %v", err)
		}
	}
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	lines := 0
	for scanner.Scan() {
		var record executionTrace
		if err := json.Unmarshal(scanner.Bytes(), &record); err != nil {
			t.Fatalf("invalid JSONL record: %v", err)
		}
		lines++
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	if lines != 2 {
		t.Fatalf("trace line count = %d, want 2", lines)
	}
}
