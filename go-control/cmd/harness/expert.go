package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"

	"example.com/go-control/internal/protocol"
)

const maxExpertProfileBytes = 64 << 10

var expertIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)

type ExpertProfile struct {
	ID           string   `json:"id"`
	Version      string   `json:"version"`
	Name         string   `json:"name"`
	Description  string   `json:"description"`
	Provider     string   `json:"provider"`
	Model        string   `json:"model,omitempty"`
	Capabilities []string `json:"capabilities"`
	SystemPrompt string   `json:"system_prompt"`
}

func loadExpertProfile(directory, id string) (ExpertProfile, error) {
	if !expertIDPattern.MatchString(id) {
		return ExpertProfile{}, fmt.Errorf("expert id %q must use lowercase letters, digits, and hyphens", id)
	}
	path := filepath.Join(directory, id+".json")
	file, err := os.Open(path)
	if err != nil {
		return ExpertProfile{}, fmt.Errorf("open expert profile %q: %w", id, err)
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, maxExpertProfileBytes+1))
	if err != nil {
		return ExpertProfile{}, fmt.Errorf("read expert profile %q: %w", id, err)
	}
	if len(data) > maxExpertProfileBytes {
		return ExpertProfile{}, fmt.Errorf("expert profile %q exceeds %d bytes", id, maxExpertProfileBytes)
	}

	profile, err := decodeExpertProfile(data)
	if err != nil {
		return ExpertProfile{}, fmt.Errorf("invalid expert profile %q: %w", id, err)
	}
	if profile.ID != id {
		return ExpertProfile{}, fmt.Errorf("expert profile id %q does not match requested id %q", profile.ID, id)
	}
	return profile, nil
}

func listExpertProfiles(directory string) ([]ExpertProfile, error) {
	entries, err := os.ReadDir(directory)
	if err != nil {
		return nil, fmt.Errorf("read expert profiles: %w", err)
	}
	profiles := make([]ExpertProfile, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		id := strings.TrimSuffix(entry.Name(), ".json")
		profile, err := loadExpertProfile(directory, id)
		if err != nil {
			return nil, err
		}
		profiles = append(profiles, profile)
	}
	sort.Slice(profiles, func(i, j int) bool { return profiles[i].ID < profiles[j].ID })
	return profiles, nil
}

func decodeExpertProfile(data []byte) (ExpertProfile, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var profile ExpertProfile
	if err := decoder.Decode(&profile); err != nil {
		return ExpertProfile{}, err
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		if err == nil {
			return ExpertProfile{}, fmt.Errorf("multiple JSON values")
		}
		return ExpertProfile{}, err
	}
	if err := validateExpertProfile(profile); err != nil {
		return ExpertProfile{}, err
	}
	return profile, nil
}

func validateExpertProfile(profile ExpertProfile) error {
	if !expertIDPattern.MatchString(profile.ID) {
		return fmt.Errorf("id must use lowercase letters, digits, and hyphens")
	}
	if profile.Version != "1" {
		return fmt.Errorf("unsupported expert profile version %q", profile.Version)
	}
	if strings.TrimSpace(profile.Name) == "" || len(profile.Name) > 128 || hasControlCharacters(profile.Name) {
		return fmt.Errorf("name must contain 1-128 printable characters")
	}
	if strings.TrimSpace(profile.Description) == "" || len(profile.Description) > 1024 || hasControlCharacters(profile.Description) {
		return fmt.Errorf("description must contain 1-1024 printable characters")
	}
	if profile.Provider != "mock" && profile.Provider != "openrouter" &&
		profile.Provider != "openai-compatible" && profile.Provider != "ollama" {
		return fmt.Errorf("unsupported provider %q", profile.Provider)
	}
	if profile.Provider != "mock" && (strings.TrimSpace(profile.Model) == "" || len(profile.Model) > 128 || hasControlCharacters(profile.Model)) {
		return fmt.Errorf("model must contain 1-128 printable characters for provider %q", profile.Provider)
	}
	if len(profile.Capabilities) == 0 || len(profile.Capabilities) > 32 {
		return fmt.Errorf("capabilities must contain 1-32 entries")
	}
	seenCapabilities := make(map[string]struct{}, len(profile.Capabilities))
	for _, capability := range profile.Capabilities {
		if !expertIDPattern.MatchString(capability) {
			return fmt.Errorf("capability %q must use lowercase letters, digits, and hyphens", capability)
		}
		if _, exists := seenCapabilities[capability]; exists {
			return fmt.Errorf("duplicate capability %q", capability)
		}
		seenCapabilities[capability] = struct{}{}
	}
	if strings.TrimSpace(profile.SystemPrompt) == "" || len(profile.SystemPrompt) > protocol.MaxTextBytes {
		return fmt.Errorf("system_prompt must contain 1-%d bytes", protocol.MaxTextBytes)
	}
	return nil
}

func hasControlCharacters(value string) bool {
	for _, character := range value {
		if unicode.IsControl(character) {
			return true
		}
	}
	return false
}

func applyExpertProfile(request protocol.Request, profile ExpertProfile) (protocol.Request, error) {
	request.Messages = append([]protocol.Message{{
		Role:    "system",
		Content: []protocol.ContentPart{{Type: "text", Text: profile.SystemPrompt}},
	}}, request.Messages...)
	if err := protocol.ValidateRequest(request); err != nil {
		return protocol.Request{}, fmt.Errorf("expert %q makes the request invalid: %w", profile.ID, err)
	}
	encoded, err := json.Marshal(request)
	if err != nil {
		return protocol.Request{}, fmt.Errorf("encode expert request: %w", err)
	}
	if len(encoded) > protocol.MaxRequestBytes {
		return protocol.Request{}, fmt.Errorf("%w after applying expert %q: %d bytes", errRequestTooLarge, profile.ID, len(encoded))
	}
	return request, nil
}

func executeExpert(ctx context.Context, profile ExpertProfile, request protocol.Request) (protocol.Response, error) {
	response, _, _, _, err := executeExpertDetailed(ctx, profile, request)
	return response, err
}

func executeExpertDetailed(ctx context.Context, profile ExpertProfile, request protocol.Request) (protocol.Response, protocol.Request, time.Duration, string, error) {
	request, err := applyExpertProfile(request, profile)
	if err != nil {
		return protocol.Response{}, request, 0, "", err
	}
	command, args, err := expertPlugin(profile)
	if err != nil {
		return protocol.Response{}, request, 0, "", err
	}
	environment, err := expertPluginEnvironment(profile)
	if err != nil {
		return protocol.Response{}, request, 0, "", err
	}
	response, elapsed, err := executePluginRequest(ctx, command, args, environment, request)
	return response, request, elapsed, filepath.Base(args[0]), err
}

func expertPlugin(profile ExpertProfile) (string, []string, error) {
	python := os.Getenv("PYTHON")
	if python == "" {
		python = "python3"
	}
	plugin, _, err := expertProviderConfig(profile.Provider)
	if err != nil {
		return "", nil, err
	}
	return python, []string{plugin}, nil
}

func expertProviderConfig(provider string) (plugin, modelVariable string, err error) {
	switch provider {
	case "mock":
		return "plugins/mock/main.py", "", nil
	case "openrouter":
		return "plugins/openrouter/main.py", "OPENROUTER_MODEL", nil
	case "openai-compatible":
		return "plugins/openai-compatible/main.py", "LLM_MODEL", nil
	case "ollama":
		return "plugins/ollama/main.py", "OLLAMA_MODEL", nil
	default:
		return "", "", fmt.Errorf("unsupported provider %q", provider)
	}
}

func expertPluginEnvironment(profile ExpertProfile) ([]string, error) {
	plugin, modelVariable, err := expertProviderConfig(profile.Provider)
	if err != nil {
		return nil, err
	}
	environment := pluginEnvironment([]string{plugin})
	if modelVariable != "" && profile.Model != "" {
		filtered := environment[:0]
		for _, entry := range environment {
			if !strings.HasPrefix(entry, modelVariable+"=") {
				filtered = append(filtered, entry)
			}
		}
		environment = append(filtered, modelVariable+"="+profile.Model)
	}
	return environment, nil
}
