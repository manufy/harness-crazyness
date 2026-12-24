package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"example.com/go-control/internal/protocol"
)

const (
	maxEvalSuiteBytes = 1 << 20
	maxEvalCases      = 100
)

type evalSuite struct {
	Version  string     `json:"version"`
	Name     string     `json:"name"`
	ExpertID string     `json:"expert_id"`
	Cases    []evalCase `json:"cases"`
}

type evalCase struct {
	ID          string   `json:"id"`
	Prompt      string   `json:"prompt"`
	Contains    []string `json:"contains"`
	NotContains []string `json:"not_contains,omitempty"`
}

type evalSummary struct {
	Version  string           `json:"version"`
	Suite    string           `json:"suite"`
	ExpertID string           `json:"expert_id"`
	Total    int              `json:"total"`
	Passed   int              `json:"passed"`
	Failed   int              `json:"failed"`
	Cases    []evalCaseResult `json:"cases"`
}

type evalCaseResult struct {
	ID           string `json:"id"`
	Status       string `json:"status"`
	Passed       bool   `json:"passed"`
	FailedChecks int    `json:"failed_checks"`
}

func loadEvalSuite(path string) (evalSuite, error) {
	file, err := os.Open(path)
	if err != nil {
		return evalSuite{}, fmt.Errorf("open evaluation suite: %w", err)
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, maxEvalSuiteBytes+1))
	if err != nil {
		return evalSuite{}, fmt.Errorf("read evaluation suite: %w", err)
	}
	if len(data) > maxEvalSuiteBytes {
		return evalSuite{}, fmt.Errorf("evaluation suite exceeds %d bytes", maxEvalSuiteBytes)
	}

	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var suite evalSuite
	if err := decoder.Decode(&suite); err != nil {
		return evalSuite{}, fmt.Errorf("decode evaluation suite: %w", err)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		if err == nil {
			return evalSuite{}, fmt.Errorf("evaluation suite must contain one JSON value")
		}
		return evalSuite{}, fmt.Errorf("decode trailing evaluation data: %w", err)
	}
	if err := validateEvalSuite(suite); err != nil {
		return evalSuite{}, err
	}
	return suite, nil
}

func validateEvalSuite(suite evalSuite) error {
	if suite.Version != "1" {
		return fmt.Errorf("unsupported evaluation suite version %q", suite.Version)
	}
	if strings.TrimSpace(suite.Name) == "" || len(suite.Name) > 128 || hasControlCharacters(suite.Name) {
		return fmt.Errorf("evaluation suite name must contain 1-128 printable characters")
	}
	if !expertIDPattern.MatchString(suite.ExpertID) {
		return fmt.Errorf("evaluation suite expert_id is invalid")
	}
	if len(suite.Cases) == 0 || len(suite.Cases) > maxEvalCases {
		return fmt.Errorf("evaluation suite must contain 1-%d cases", maxEvalCases)
	}
	seen := make(map[string]struct{}, len(suite.Cases))
	for index, testCase := range suite.Cases {
		if !expertIDPattern.MatchString(testCase.ID) {
			return fmt.Errorf("cases[%d].id is invalid", index)
		}
		if _, exists := seen[testCase.ID]; exists {
			return fmt.Errorf("duplicate evaluation case id %q", testCase.ID)
		}
		seen[testCase.ID] = struct{}{}
		if strings.TrimSpace(testCase.Prompt) == "" || len(testCase.Prompt) > protocol.MaxTextBytes {
			return fmt.Errorf("cases[%d].prompt must contain 1-%d bytes", index, protocol.MaxTextBytes)
		}
		if len(testCase.Contains)+len(testCase.NotContains) == 0 {
			return fmt.Errorf("cases[%d] must define at least one assertion", index)
		}
		for _, expected := range append(testCase.Contains, testCase.NotContains...) {
			if strings.TrimSpace(expected) == "" || len(expected) > protocol.MaxTextBytes || hasControlCharacters(expected) {
				return fmt.Errorf("cases[%d] contains an invalid assertion", index)
			}
		}
	}
	return nil
}

func runEvaluationFile(path, expertsDir, tracePath string) error {
	suite, err := loadEvalSuite(path)
	if err != nil {
		return err
	}
	profile, err := loadExpertProfile(expertsDir, suite.ExpertID)
	if err != nil {
		return fmt.Errorf("load evaluation expert: %w", err)
	}

	summary := evalSummary{
		Version:  "1",
		Suite:    suite.Name,
		ExpertID: profile.ID,
		Total:    len(suite.Cases),
		Cases:    make([]evalCaseResult, 0, len(suite.Cases)),
	}
	for _, testCase := range suite.Cases {
		request := protocol.Request{
			ProtocolVersion: protocol.Version,
			ID:              "eval-" + testCase.ID,
			Messages: []protocol.Message{{
				Role:    "user",
				Content: []protocol.ContentPart{{Type: "text", Text: testCase.Prompt}},
			}},
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		response, effectiveRequest, elapsed, plugin, runErr := executeExpertDetailed(ctx, profile, request)
		cancel()

		result := evalCaseResult{ID: testCase.ID, Status: "execution_error"}
		outcome := "error"
		if runErr == nil {
			result.FailedChecks = failedEvalAssertions(testCase, response)
			result.Passed = result.FailedChecks == 0
			result.Status = "passed"
			outcome = "success"
			if !result.Passed {
				result.Status = "assertion_failed"
				outcome = "assertion_failed"
			}
		} else {
			logError(fmt.Sprintf("Falló la evaluación %s: %s", testCase.ID, safeLog(runErr.Error())))
		}
		if tracePath != "" {
			if err := appendExecutionTrace(tracePath, effectiveRequest, response, elapsed, outcome, plugin, &profile, traceContext{EvalSuite: suite.Name, EvalCase: testCase.ID}); err != nil {
				return err
			}
		}
		summary.Cases = append(summary.Cases, result)
		if result.Passed {
			summary.Passed++
		} else {
			summary.Failed++
		}
	}

	if err := json.NewEncoder(os.Stdout).Encode(summary); err != nil {
		return fmt.Errorf("write evaluation summary: %w", err)
	}
	if summary.Failed > 0 {
		return fmt.Errorf("evaluation suite %q failed: %d of %d cases", summary.Suite, summary.Failed, summary.Total)
	}
	return nil
}

func failedEvalAssertions(testCase evalCase, response protocol.Response) int {
	var answer strings.Builder
	for _, part := range response.Message.Content {
		if part.Type == "text" {
			answer.WriteString(part.Text)
			answer.WriteByte('\n')
		}
	}
	text := answer.String()
	failures := 0
	for _, expected := range testCase.Contains {
		if !strings.Contains(text, expected) {
			failures++
		}
	}
	for _, forbidden := range testCase.NotContains {
		if strings.Contains(text, forbidden) {
			failures++
		}
	}
	return failures
}
