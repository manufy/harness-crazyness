package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"time"

	"example.com/go-control/internal/protocol"
)

type executionTrace struct {
	Version        string `json:"version"`
	Timestamp      string `json:"timestamp"`
	ExpertID       string `json:"expert_id,omitempty"`
	ExpertVersion  string `json:"expert_version,omitempty"`
	Provider       string `json:"provider,omitempty"`
	Model          string `json:"model,omitempty"`
	Plugin         string `json:"plugin,omitempty"`
	RequestSHA256  string `json:"request_sha256"`
	ResponseSHA256 string `json:"response_sha256,omitempty"`
	DurationMS     int64  `json:"duration_ms"`
	Outcome        string `json:"outcome"`
	EvalSuite      string `json:"eval_suite,omitempty"`
	EvalCase       string `json:"eval_case,omitempty"`
	MissionID      string `json:"mission_id,omitempty"`
	MissionStep    string `json:"mission_step,omitempty"`
}

type traceContext struct {
	EvalSuite   string
	EvalCase    string
	MissionID   string
	MissionStep string
}

func appendExecutionTrace(path string, request protocol.Request, response protocol.Response, elapsed time.Duration, outcome, plugin string, profile *ExpertProfile, context traceContext) error {
	requestHash, err := hashJSON(request)
	if err != nil {
		return fmt.Errorf("encode request trace: %w", err)
	}
	record := executionTrace{
		Version:       "1",
		Timestamp:     time.Now().UTC().Format(time.RFC3339Nano),
		Plugin:        plugin,
		RequestSHA256: requestHash,
		DurationMS:    elapsed.Milliseconds(),
		Outcome:       outcome,
		EvalSuite:     context.EvalSuite,
		EvalCase:      context.EvalCase,
		MissionID:     context.MissionID,
		MissionStep:   context.MissionStep,
	}
	if outcome != "error" {
		record.ResponseSHA256, err = hashJSON(response)
		if err != nil {
			return fmt.Errorf("encode response trace: %w", err)
		}
	}
	if profile != nil {
		record.ExpertID = profile.ID
		record.ExpertVersion = profile.Version
		record.Provider = profile.Provider
		record.Model = profile.Model
	}
	data, err := json.Marshal(record)
	if err != nil {
		return fmt.Errorf("encode execution trace: %w", err)
	}
	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("open execution trace: %w", err)
	}
	if err := file.Chmod(0o600); err != nil {
		_ = file.Close()
		return fmt.Errorf("restrict execution trace permissions: %w", err)
	}
	line := append(data, '\n')
	written, err := file.Write(line)
	if err != nil {
		_ = file.Close()
		return fmt.Errorf("write execution trace: %w", err)
	}
	if written != len(line) {
		_ = file.Close()
		return fmt.Errorf("write execution trace: %w", io.ErrShortWrite)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close execution trace: %w", err)
	}
	return nil
}

func hashJSON(value any) (string, error) {
	data, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:]), nil
}
