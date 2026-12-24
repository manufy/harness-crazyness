package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"example.com/go-control/internal/protocol"
)

func TestLoadExpertProfile(t *testing.T) {
	directory := t.TempDir()
	writeExpertProfile(t, directory, ExpertProfile{
		ID:           "code-reviewer",
		Version:      "1",
		Name:         "Code Reviewer",
		Description:  "Reviews changes",
		Provider:     "openrouter",
		Model:        "openrouter/free",
		Capabilities: []string{"code-review", "test-design"},
		SystemPrompt: "Review code carefully.",
	})

	profile, err := loadExpertProfile(directory, "code-reviewer")
	if err != nil {
		t.Fatalf("loadExpertProfile() error = %v", err)
	}
	if profile.Name != "Code Reviewer" || profile.Provider != "openrouter" {
		t.Fatalf("loaded profile = %#v", profile)
	}
}

func TestLoadExpertProfileRejectsInvalidIDsAndUnknownFields(t *testing.T) {
	for _, id := range []string{"../code-reviewer", "UPPER", ""} {
		t.Run("id "+id, func(t *testing.T) {
			if _, err := loadExpertProfile(t.TempDir(), id); err == nil {
				t.Fatal("loadExpertProfile() accepted an invalid ID")
			}
		})
	}

	data := `{"id":"test-expert","version":"1","name":"Test","description":"Test profile","provider":"mock","capabilities":["test"],"system_prompt":"Act as a test expert.","unexpected":true}`
	if _, err := decodeExpertProfile([]byte(data)); err == nil {
		t.Fatal("decodeExpertProfile() accepted an unknown field")
	}
}

func TestValidateExpertProfileRejectsUnsupportedProfiles(t *testing.T) {
	valid := ExpertProfile{
		ID: "test-expert", Version: "1", Name: "Test", Description: "Test profile",
		Provider: "mock", Capabilities: []string{"test"}, SystemPrompt: "Act as a test expert.",
	}
	tests := []struct {
		name   string
		change func(*ExpertProfile)
	}{
		{name: "unknown provider", change: func(profile *ExpertProfile) { profile.Provider = "shell" }},
		{name: "missing model", change: func(profile *ExpertProfile) { profile.Provider = "openrouter" }},
		{name: "duplicate capabilities", change: func(profile *ExpertProfile) { profile.Capabilities = []string{"review", "review"} }},
		{name: "blank system prompt", change: func(profile *ExpertProfile) { profile.SystemPrompt = " \n" }},
		{name: "control character in name", change: func(profile *ExpertProfile) { profile.Name = "Test\nExpert" }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			profile := valid
			test.change(&profile)
			if err := validateExpertProfile(profile); err == nil {
				t.Fatal("validateExpertProfile() accepted an invalid profile")
			}
		})
	}
}

func TestListExpertProfilesSortsByID(t *testing.T) {
	directory := t.TempDir()
	writeExpertProfile(t, directory, testMockExpert("zeta"))
	writeExpertProfile(t, directory, testMockExpert("alpha"))

	profiles, err := listExpertProfiles(directory)
	if err != nil {
		t.Fatalf("listExpertProfiles() error = %v", err)
	}
	got := []string{profiles[0].ID, profiles[1].ID}
	if !reflect.DeepEqual(got, []string{"alpha", "zeta"}) {
		t.Fatalf("profile order = %v", got)
	}
}

func TestApplyExpertProfilePrependsSystemInstructions(t *testing.T) {
	request := protocol.Request{
		ProtocolVersion: protocol.Version,
		ID:              "request-1",
		Messages: []protocol.Message{{
			Role:    "user",
			Content: []protocol.ContentPart{{Type: "text", Text: "Review this change."}},
		}},
	}
	profile := testMockExpert("code-reviewer")
	profile.SystemPrompt = "You are a code-review expert."

	got, err := applyExpertProfile(request, profile)
	if err != nil {
		t.Fatalf("applyExpertProfile() error = %v", err)
	}
	if len(got.Messages) != 2 || got.Messages[0].Role != "system" ||
		got.Messages[0].Content[0].Text != profile.SystemPrompt ||
		got.Messages[1].Role != "user" {
		t.Fatalf("expert request messages = %#v", got.Messages)
	}
}

func TestApplyExpertProfileRejectsMessageLimitOverflow(t *testing.T) {
	request := protocol.Request{
		ProtocolVersion: protocol.Version,
		ID:              "request-1",
		Messages:        make([]protocol.Message, protocol.MaxMessages),
	}
	for i := range request.Messages {
		request.Messages[i] = protocol.Message{
			Role:    "user",
			Content: []protocol.ContentPart{{Type: "text", Text: "message"}},
		}
	}
	if _, err := applyExpertProfile(request, testMockExpert("test-expert")); err == nil {
		t.Fatal("applyExpertProfile() accepted a request over the message limit")
	}
}

func TestExpertPluginEnvironmentUsesProfileModelAndAllowlist(t *testing.T) {
	t.Setenv("PATH", "/usr/bin")
	t.Setenv("OPENROUTER_API_KEY", "provider-key")
	t.Setenv("OPENROUTER_MODEL", "environment-model")
	t.Setenv("GITHUB_TOKEN", "unrelated-secret")

	profile := testMockExpert("code-reviewer")
	profile.Provider = "openrouter"
	profile.Model = "profile-model"
	environment, err := expertPluginEnvironment(profile)
	if err != nil {
		t.Fatalf("expertPluginEnvironment() error = %v", err)
	}
	if !containsEnvironment(environment, "OPENROUTER_MODEL", "profile-model") {
		t.Fatalf("profile model missing or overridden: %v", environment)
	}
	if !containsEnvironment(environment, "OPENROUTER_API_KEY", "provider-key") {
		t.Fatal("provider API key was not passed to its plugin")
	}
	if containsEnvironmentKey(environment, "GITHUB_TOKEN") {
		t.Fatal("unrelated secret was passed to the expert plugin")
	}
}

func TestMockExpertReturnsLatestTurnWithoutReflectingSystemPrompt(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 is required for the expert integration test")
	}

	_, testFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller() did not return the test file path")
	}
	projectRoot := filepath.Clean(filepath.Join(filepath.Dir(testFile), "../.."))
	harness := filepath.Join(t.TempDir(), "harness")
	build := exec.Command("go", "build", "-o", harness, ".")
	build.Dir = filepath.Join(projectRoot, "cmd", "harness")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build harness: %v\n%s", err, output)
	}

	expertsDir := t.TempDir()
	profile := testMockExpert("test-expert")
	profile.SystemPrompt = "You are a test specialist."
	writeExpertProfile(t, expertsDir, profile)

	request := protocol.Request{
		ProtocolVersion: protocol.Version,
		ID:              "integration-request",
		Messages: []protocol.Message{
			{Role: "user", Content: []protocol.ContentPart{{Type: "text", Text: "prior user turn"}}},
			{Role: "assistant", Content: []protocol.ContentPart{{Type: "text", Text: "prior assistant response"}}},
			{Role: "user", Content: []protocol.ContentPart{{Type: "text", Text: "latest user turn"}}},
		},
	}
	requestData, err := json.Marshal(request)
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	requestPath := filepath.Join(t.TempDir(), "request.json")
	if err := os.WriteFile(requestPath, requestData, 0o600); err != nil {
		t.Fatalf("write request: %v", err)
	}

	command := exec.Command(harness, "--expert", profile.ID, "--experts-dir", expertsDir, "--request", requestPath)
	command.Dir = projectRoot
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("run expert profile: %v\n%s", err, output)
	}
	text := string(output)
	if !strings.Contains(text, "latest user turn") {
		t.Fatalf("latest user turn missing from mock response: %s", output)
	}
	for _, privateOrPriorText := range []string{profile.SystemPrompt, "prior user turn", "prior assistant response"} {
		if strings.Contains(text, privateOrPriorText) {
			t.Fatalf("mock response reflected private or prior text %q: %s", privateOrPriorText, output)
		}
	}
}

func TestHarnessRunsExplicitMissionAndTracesHandoffs(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 is required for the mission integration test")
	}

	_, testFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller() did not return the test file path")
	}
	projectRoot := filepath.Clean(filepath.Join(filepath.Dir(testFile), "../.."))
	harness := filepath.Join(t.TempDir(), "harness")
	build := exec.Command("go", "build", "-o", harness, ".")
	build.Dir = filepath.Join(projectRoot, "cmd", "harness")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build harness: %v\n%s", err, output)
	}

	expertsDir := t.TempDir()
	profile := testMockExpert("test-expert")
	writeExpertProfile(t, expertsDir, profile)
	mission := missionDefinition{
		Version: "1",
		ID:      "handoff-check",
		Name:    "Handoff check",
		Steps: []missionStep{
			{ID: "first-pass", ExpertID: profile.ID, Instruction: "Include first-stage-marker in your simulated output."},
			{ID: "synthesis", ExpertID: profile.ID, Instruction: "Synthesize the prior stage and retain first-stage-marker."},
		},
	}
	missionData, err := json.Marshal(mission)
	if err != nil {
		t.Fatalf("marshal mission: %v", err)
	}
	missionPath := filepath.Join(t.TempDir(), "mission.json")
	if err := os.WriteFile(missionPath, missionData, 0o600); err != nil {
		t.Fatalf("write mission: %v", err)
	}
	tracePath := filepath.Join(t.TempDir(), "mission.jsonl")
	command := exec.Command(harness, "--mission", missionPath, "--experts-dir", expertsDir,
		"--text", "mission-goal-marker", "--trace-file", tracePath)
	command.Dir = projectRoot
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("run mission: %v\n%s", err, output)
	}
	text := string(output)
	for _, expected := range []string{"mission-goal-marker", "first-stage-marker"} {
		if !strings.Contains(text, expected) {
			t.Fatalf("mission output missing %q: %s", expected, output)
		}
	}
	if strings.Contains(text, profile.SystemPrompt) {
		t.Fatalf("mock response exposed system prompt: %s", output)
	}

	trace, err := os.ReadFile(tracePath)
	if err != nil {
		t.Fatalf("read mission trace: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(trace)), "\n")
	if len(lines) != 2 || strings.Contains(string(trace), "mission-goal-marker") {
		t.Fatalf("mission trace should have two metadata-only records: %s", trace)
	}
	for index, stepID := range []string{"first-pass", "synthesis"} {
		var record executionTrace
		if err := json.Unmarshal([]byte(lines[index]), &record); err != nil {
			t.Fatalf("decode trace line %d: %v", index, err)
		}
		if record.MissionID != mission.ID || record.MissionStep != stepID || record.Outcome != "success" {
			t.Fatalf("trace line %d = %#v", index, record)
		}
	}
}

func writeExpertProfile(t *testing.T, directory string, profile ExpertProfile) {
	t.Helper()
	data, err := json.Marshal(profile)
	if err != nil {
		t.Fatalf("marshal expert profile: %v", err)
	}
	path := filepath.Join(directory, profile.ID+".json")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("write expert profile: %v", err)
	}
}

func testMockExpert(id string) ExpertProfile {
	return ExpertProfile{
		ID: id, Version: "1", Name: "Test Expert", Description: "A test expert profile.",
		Provider: "mock", Capabilities: []string{"testing"}, SystemPrompt: "Act as a test expert.",
	}
}

func containsEnvironment(environment []string, name, value string) bool {
	for _, entry := range environment {
		if entry == name+"="+value {
			return true
		}
	}
	return false
}

func containsEnvironmentKey(environment []string, name string) bool {
	for _, entry := range environment {
		if strings.HasPrefix(entry, name+"=") {
			return true
		}
	}
	return false
}
