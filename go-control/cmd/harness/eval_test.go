package main

import (
	"os"
	"path/filepath"
	"testing"

	"example.com/go-control/internal/protocol"
)

func TestValidateEvalSuite(t *testing.T) {
	valid := evalSuite{
		Version:  "1",
		Name:     "baseline",
		ExpertID: "mock-demo",
		Cases: []evalCase{{
			ID:       "echoes",
			Prompt:   "say marker",
			Contains: []string{"marker"},
		}},
	}
	if err := validateEvalSuite(valid); err != nil {
		t.Fatalf("validateEvalSuite() error = %v", err)
	}

	tests := []struct {
		name   string
		change func(*evalSuite)
	}{
		{name: "unsupported version", change: func(suite *evalSuite) { suite.Version = "2" }},
		{name: "invalid expert", change: func(suite *evalSuite) { suite.ExpertID = "../mock-demo" }},
		{name: "duplicate case id", change: func(suite *evalSuite) { suite.Cases = append(suite.Cases, suite.Cases[0]) }},
		{name: "missing assertions", change: func(suite *evalSuite) { suite.Cases[0].Contains = nil }},
		{name: "empty prompt", change: func(suite *evalSuite) { suite.Cases[0].Prompt = "  " }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			suite := valid
			suite.Cases = append([]evalCase(nil), valid.Cases...)
			test.change(&suite)
			if err := validateEvalSuite(suite); err == nil {
				t.Fatal("validateEvalSuite() accepted invalid suite")
			}
		})
	}
}

func TestLoadEvalSuiteRejectsUnknownFieldsAndTrailingJSON(t *testing.T) {
	for _, input := range []string{
		`{"version":"1","name":"suite","expert_id":"mock-demo","cases":[],"extra":true}`,
		`{"version":"1","name":"suite","expert_id":"mock-demo","cases":[]} {}`,
	} {
		path := filepath.Join(t.TempDir(), "suite.json")
		if err := os.WriteFile(path, []byte(input), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := loadEvalSuite(path); err == nil {
			t.Fatalf("loadEvalSuite() accepted %s", input)
		}
	}
}

func TestFailedEvalAssertionsChecksLiteralText(t *testing.T) {
	testCase := evalCase{
		Contains:    []string{"found", "missing"},
		NotContains: []string{"forbidden"},
	}
	response := protocol.Response{
		Message: protocol.Message{
			Content: []protocol.ContentPart{{Type: "text", Text: "found, but forbidden"}},
		},
	}
	if got := failedEvalAssertions(testCase, response); got != 2 {
		t.Fatalf("failedEvalAssertions() = %d, want 2", got)
	}
}
