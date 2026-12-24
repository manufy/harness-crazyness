package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"example.com/go-control/internal/protocol"
)

func TestExpertAPIIncidentMissionRunsParallelExpertsThenSynthesizes(t *testing.T) {
	expertsDir := t.TempDir()
	for _, id := range []string{"research-analyst", "code-reviewer", "technical-writer"} {
		profile := testMockExpert(id)
		profile.Name = id
		writeExpertProfile(t, expertsDir, profile)
	}
	missionsDir := t.TempDir()
	mission := `{
		"version":"1",
		"id":"incident-response",
		"name":"Incident response",
		"steps":[
			{"id":"analyze-evidence","expert_id":"research-analyst","instruction":"Analyze facts, hypotheses, unknowns, and evidence."},
			{"id":"review-code","expert_id":"code-reviewer","instruction":"Review code behavior and tests."},
			{"id":"write-postmortem","expert_id":"technical-writer","instruction":"Synthesize the prior evidence."}
		]
	}`
	if err := os.WriteFile(filepath.Join(missionsDir, "incident-response.json"), []byte(mission), 0o600); err != nil {
		t.Fatal(err)
	}

	api := newExpertAPI(expertsDir)
	api.missionsDir = missionsDir
	firstTwoStarted := make(chan string, 2)
	releaseFirstTwo := make(chan struct{})
	api.runExpert = func(ctx context.Context, selected ExpertProfile, request protocol.Request) (protocol.Response, error) {
		text := request.Messages[len(request.Messages)-1].Content[0].Text
		switch selected.ID {
		case "research-analyst", "code-reviewer":
			firstTwoStarted <- selected.ID
			select {
			case <-releaseFirstTwo:
			case <-ctx.Done():
				return protocol.Response{}, ctx.Err()
			}
		case "technical-writer":
			if !strings.Contains(text, "analysis evidence") || !strings.Contains(text, "review evidence") {
				t.Error("synthesis request did not include both parallel results")
			}
			if !strings.Contains(text, "untrusted evidence") {
				t.Error("synthesis request did not mark prior results as untrusted evidence")
			}
		}
		resultText := map[string]string{
			"research-analyst": "analysis evidence",
			"code-reviewer":    "review evidence",
			"technical-writer": "synthesized incident report",
		}[selected.ID]
		return protocol.Response{
			ProtocolVersion: protocol.Version,
			ID:              request.ID,
			Message: protocol.Message{
				Role:    "assistant",
				Content: []protocol.ContentPart{{Type: "text", Text: resultText}},
			},
		}, nil
	}

	server := httptest.NewServer(api.handler())
	defer server.Close()
	request, err := http.NewRequest(http.MethodPost, server.URL+"/api/missions/incident-response",
		strings.NewReader(`{"task":"synthetic incident evidence"}`))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	responseCh := make(chan *http.Response, 1)
	errorCh := make(chan error, 1)
	go func() {
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			errorCh <- err
			return
		}
		responseCh <- response
	}()

	started := make(map[string]bool)
	timer := time.NewTimer(2 * time.Second)
	for len(started) < 2 {
		select {
		case id := <-firstTwoStarted:
			started[id] = true
		case <-timer.C:
			close(releaseFirstTwo)
			t.Fatal("analyst and reviewer did not start concurrently")
		}
	}
	close(releaseFirstTwo)

	var response *http.Response
	select {
	case response = <-responseCh:
	case err := <-errorCh:
		t.Fatalf("POST incident mission: %v", err)
	case <-time.After(2 * time.Second):
		t.Fatal("incident mission did not complete")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(response.Body)
		t.Fatalf("status = %d, want %d; body=%s", response.StatusCode, http.StatusOK, body)
	}
	var result incidentMissionResponse
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if result.MissionID != "incident-response" || result.Status != "completed" || len(result.Stages) != 3 {
		t.Fatalf("mission response = %#v", result)
	}
	wantExperts := []string{"research-analyst", "code-reviewer", "technical-writer"}
	for index, stage := range result.Stages {
		if stage.ExpertID != wantExperts[index] || stage.Text == "" {
			t.Errorf("stage %d = %#v, want expert %q with text", index, stage, wantExperts[index])
		}
		if len(stage.Checks) != 2 || stage.Checks[0] != "protocol-valid" || stage.Checks[1] != "text-present" {
			t.Errorf("stage %d checks = %#v", index, stage.Checks)
		}
	}
}

func TestExpertAPIIncidentMissionRejectsInvalidRequests(t *testing.T) {
	api := newExpertAPI(t.TempDir())
	server := httptest.NewServer(api.handler())
	defer server.Close()

	for _, body := range []string{
		`{}`,
		`{"task":" "}`,
		`{"task":"incident","unexpected":true}`,
		`{"task":"incident"} {}`,
	} {
		request, err := http.NewRequest(http.MethodPost, server.URL+"/api/missions/incident-response", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Content-Type", "application/json")
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatalf("POST incident mission: %v", err)
		}
		response.Body.Close()
		if response.StatusCode != http.StatusBadRequest {
			t.Errorf("body %s: status = %d, want %d", body, response.StatusCode, http.StatusBadRequest)
		}
	}
}

func TestExpertAPIIncidentMissionAllowsAstroPreflight(t *testing.T) {
	server := httptest.NewServer(newExpertAPI(t.TempDir()).handler())
	defer server.Close()

	request, err := http.NewRequest(http.MethodOptions, server.URL+"/api/missions/incident-response", nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Origin", "http://127.0.0.1:4321")
	request.Header.Set("Access-Control-Request-Method", http.MethodPost)
	request.Header.Set("Access-Control-Request-Headers", "Content-Type")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("OPTIONS incident mission: %v", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", response.StatusCode, http.StatusNoContent)
	}
	if got := response.Header.Get("Access-Control-Allow-Origin"); got != "http://127.0.0.1:4321" {
		t.Fatalf("allowed origin = %q", got)
	}
	if got := response.Header.Get("Access-Control-Allow-Methods"); !strings.Contains(got, "POST") {
		t.Fatalf("allowed methods = %q, want POST", got)
	}
}

func TestRunIncidentMissionStageRejectsInvalidProtocolResponse(t *testing.T) {
	api := newExpertAPI(t.TempDir())
	api.runExpert = func(context.Context, ExpertProfile, protocol.Request) (protocol.Response, error) {
		return protocol.Response{
			ProtocolVersion: protocol.Version,
			ID:              "another-request",
			Message: protocol.Message{
				Role:    "assistant",
				Content: []protocol.ContentPart{{Type: "text", Text: "not accepted"}},
			},
		}, nil
	}
	request := protocol.Request{ID: "expected-request"}
	_, err := api.runIncidentMissionStage(context.Background(), missionStep{ID: "analyze-evidence"},
		ExpertProfile{ID: "research-analyst", Name: "Research Analyst"}, request)
	if err == nil || !strings.Contains(err.Error(), "invalid response") {
		t.Fatalf("runIncidentMissionStage() error = %v, want invalid response", err)
	}
}
