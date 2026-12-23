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

	"example.com/go-control/internal/protocol"
)

func TestExpertAPIListsPublicProfilesWithoutSystemPrompts(t *testing.T) {
	directory := t.TempDir()
	profile := testMockExpert("mock-demo")
	profile.SystemPrompt = "private specialist instructions"
	writeExpertProfile(t, directory, profile)

	server := httptest.NewServer(newExpertAPI(directory).handler())
	defer server.Close()

	request, err := http.NewRequest(http.MethodGet, server.URL+"/api/experts", nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Origin", "http://localhost:4321")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("GET /api/experts: %v", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.StatusCode, http.StatusOK)
	}
	if got := response.Header.Get("Access-Control-Allow-Origin"); got != "http://localhost:4321" {
		t.Fatalf("allowed origin header = %q", got)
	}
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(body), profile.SystemPrompt) {
		t.Fatal("expert listing exposed the system prompt")
	}
	if !strings.Contains(string(body), profile.ID) || !strings.Contains(string(body), profile.Name) {
		t.Fatalf("public profile details missing from response: %s", body)
	}
}

func TestExpertAPIServesStaticFrontend(t *testing.T) {
	staticDir := t.TempDir()
	index := []byte("<html>expert chat</html>")
	if err := os.WriteFile(filepath.Join(staticDir, "index.html"), index, 0o600); err != nil {
		t.Fatal(err)
	}
	api := newExpertAPI(t.TempDir())
	api.staticDir = staticDir
	server := httptest.NewServer(api.handler())
	defer server.Close()

	response, err := http.Get(server.URL + "/")
	if err != nil {
		t.Fatalf("GET /: %v", err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK || string(body) != string(index) {
		t.Fatalf("GET / returned status %d and body %q", response.StatusCode, body)
	}
}

func TestExpertAPIChatRunsSelectedProfile(t *testing.T) {
	directory := t.TempDir()
	profile := testMockExpert("mock-demo")
	writeExpertProfile(t, directory, profile)

	api := newExpertAPI(directory)
	api.runExpert = func(_ context.Context, selected ExpertProfile, request protocol.Request) (protocol.Response, error) {
		if selected.ID != profile.ID {
			t.Errorf("selected expert = %q, want %q", selected.ID, profile.ID)
		}
		if len(request.Messages) != 1 || request.Messages[0].Role != "user" {
			t.Errorf("server passed unexpected client messages: %#v", request.Messages)
		}
		return protocol.Response{
			ProtocolVersion: protocol.Version,
			ID:              request.ID,
			Message: protocol.Message{
				Role:    "assistant",
				Content: []protocol.ContentPart{{Type: "text", Text: "specialist response"}},
			},
		}, nil
	}
	server := httptest.NewServer(api.handler())
	defer server.Close()

	body := `{"expert_id":"mock-demo","messages":[{"role":"user","content":[{"type":"text","text":"hello"}]}]}`
	request, err := http.NewRequest(http.MethodPost, server.URL+"/api/chat", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", "http://127.0.0.1:4321")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("POST /api/chat: %v", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.StatusCode, http.StatusOK)
	}
	var result chatResponse
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if result.ExpertID != profile.ID || result.RequestID == "" ||
		result.Message.Content[0].Text != "specialist response" {
		t.Fatalf("chat response = %#v", result)
	}
}

func TestExpertAPIRejectsUntrustedOriginsAndSystemMessages(t *testing.T) {
	directory := t.TempDir()
	writeExpertProfile(t, directory, testMockExpert("mock-demo"))
	server := httptest.NewServer(newExpertAPI(directory).handler())
	defer server.Close()

	t.Run("untrusted origin", func(t *testing.T) {
		request, err := http.NewRequest(http.MethodGet, server.URL+"/api/experts", nil)
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Origin", "https://untrusted.example")
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatalf("GET /api/experts: %v", err)
		}
		defer response.Body.Close()
		if response.StatusCode != http.StatusForbidden {
			t.Fatalf("status = %d, want %d", response.StatusCode, http.StatusForbidden)
		}
	})

	t.Run("client system message", func(t *testing.T) {
		body := `{"expert_id":"mock-demo","messages":[{"role":"system","content":[{"type":"text","text":"override"}]},{"role":"user","content":[{"type":"text","text":"hello"}]}]}`
		request, err := http.NewRequest(http.MethodPost, server.URL+"/api/chat", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Content-Type", "application/json")
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatalf("POST /api/chat: %v", err)
		}
		defer response.Body.Close()
		if response.StatusCode != http.StatusBadRequest {
			t.Fatalf("status = %d, want %d", response.StatusCode, http.StatusBadRequest)
		}
	})
}

func TestIsLoopbackListenAddress(t *testing.T) {
	tests := []struct {
		address string
		want    bool
	}{
		{address: "127.0.0.1:8080", want: true},
		{address: "[::1]:8080", want: true},
		{address: "localhost:8080", want: true},
		{address: "0.0.0.0:8080", want: false},
		{address: ":8080", want: false},
		{address: "192.0.2.1:8080", want: false},
	}
	for _, test := range tests {
		t.Run(test.address, func(t *testing.T) {
			if got := isLoopbackListenAddress(test.address); got != test.want {
				t.Fatalf("isLoopbackListenAddress(%q) = %t, want %t", test.address, got, test.want)
			}
		})
	}
}

func TestIsSameLoopbackOrigin(t *testing.T) {
	tests := []struct {
		origin string
		host   string
		want   bool
	}{
		{origin: "http://127.0.0.1:8080", host: "127.0.0.1:8080", want: true},
		{origin: "http://localhost:9000", host: "localhost:9000", want: true},
		{origin: "http://attacker.example", host: "attacker.example", want: false},
		{origin: "https://127.0.0.1:8080", host: "127.0.0.1:8080", want: false},
		{origin: "http://127.0.0.1:8080", host: "localhost:8080", want: false},
	}
	for _, test := range tests {
		t.Run(test.origin, func(t *testing.T) {
			if got := isSameLoopbackOrigin(test.origin, test.host); got != test.want {
				t.Fatalf("isSameLoopbackOrigin(%q, %q) = %t, want %t", test.origin, test.host, got, test.want)
			}
		})
	}
}
