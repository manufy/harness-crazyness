package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"example.com/go-control/internal/protocol"
)

type incidentMissionRequest struct {
	Task string `json:"task"`
}

type incidentMissionResponse struct {
	MissionID string                    `json:"mission_id"`
	Name      string                    `json:"name"`
	Status    string                    `json:"status"`
	Stages    []incidentMissionStageRun `json:"stages"`
}

type incidentMissionStageRun struct {
	StepID     string   `json:"step_id"`
	ExpertID   string   `json:"expert_id"`
	Name       string   `json:"name"`
	Text       string   `json:"text"`
	DurationMS int64    `json:"duration_ms"`
	Checks     []string `json:"checks"`
}

func (api *expertAPI) handleIncidentMission(w http.ResponseWriter, r *http.Request) {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeAPIError(w, http.StatusUnsupportedMediaType, "content type must be application/json")
		return
	}

	request, err := decodeIncidentMissionRequest(r.Body)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, errRequestTooLarge) {
			status = http.StatusRequestEntityTooLarge
		}
		writeAPIError(w, status, err.Error())
		return
	}
	if strings.TrimSpace(request.Task) == "" || len(request.Task) > protocol.MaxTextBytes {
		writeAPIError(w, http.StatusBadRequest, fmt.Sprintf("task must contain 1-%d bytes", protocol.MaxTextBytes))
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), maxMissionDuration)
	defer cancel()
	result, err := api.runIncidentMission(ctx, request.Task)
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) {
			writeAPIError(w, http.StatusGatewayTimeout, "incident mission timed out")
			return
		}
		if errors.Is(err, errAPIServiceBusy) {
			writeAPIError(w, http.StatusTooManyRequests, errAPIServiceBusy.Error())
			return
		}
		logError("Falló la misión web de incidentes: " + safeLog(err.Error()))
		writeAPIError(w, http.StatusBadGateway, "incident mission failed")
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func decodeIncidentMissionRequest(body io.Reader) (incidentMissionRequest, error) {
	data, err := io.ReadAll(io.LimitReader(body, protocol.MaxRequestBytes+1))
	if err != nil {
		return incidentMissionRequest{}, fmt.Errorf("read request: %w", err)
	}
	if len(data) > protocol.MaxRequestBytes {
		return incidentMissionRequest{}, fmt.Errorf("%w: %d bytes", errRequestTooLarge, len(data))
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var request incidentMissionRequest
	if err := decoder.Decode(&request); err != nil {
		return incidentMissionRequest{}, fmt.Errorf("invalid JSON request: %w", err)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		if err == nil {
			return incidentMissionRequest{}, fmt.Errorf("request must contain one JSON value")
		}
		return incidentMissionRequest{}, fmt.Errorf("invalid trailing JSON: %w", err)
	}
	return request, nil
}

func (api *expertAPI) runIncidentMission(ctx context.Context, task string) (incidentMissionResponse, error) {
	mission, err := loadMission(filepath.Join(api.missionsDir, "incident-response.json"))
	if err != nil {
		return incidentMissionResponse{}, fmt.Errorf("load incident mission: %w", err)
	}
	if err := validateIncidentMission(mission); err != nil {
		return incidentMissionResponse{}, err
	}

	profiles := make([]ExpertProfile, len(mission.Steps))
	for index, step := range mission.Steps {
		profile, err := loadExpertProfile(api.expertsDir, step.ExpertID)
		if err != nil {
			return incidentMissionResponse{}, fmt.Errorf("load mission expert %q: %w", step.ExpertID, err)
		}
		profiles[index] = profile
	}

	release, reserved := api.reserveActiveRequests(2)
	if !reserved {
		return incidentMissionResponse{}, errAPIServiceBusy
	}
	defer release()

	requests := make([]protocol.Request, 2)
	for index := range requests {
		request, err := buildMissionRequest(mission, task, index, mission.Steps[index], nil)
		if err != nil {
			return incidentMissionResponse{}, err
		}
		request.ID, err = newRequestID()
		if err != nil {
			return incidentMissionResponse{}, err
		}
		requests[index] = request
	}

	results := make([]incidentMissionStageRun, 2)
	stageErrors := make(chan error, 2)
	for index := range results {
		index := index
		go func() {
			result, err := api.runIncidentMissionStage(ctx, mission.Steps[index], profiles[index], requests[index])
			results[index] = result
			stageErrors <- err
		}()
	}
	var stageErr error
	for range 2 {
		if err := <-stageErrors; err != nil && stageErr == nil {
			stageErr = err
		}
	}
	if stageErr != nil {
		return incidentMissionResponse{}, stageErr
	}

	previous := []missionStageResult{
		{StepID: mission.Steps[0].ID, ExpertID: profiles[0].ID, Text: results[0].Text},
		{StepID: mission.Steps[1].ID, ExpertID: profiles[1].ID, Text: results[1].Text},
	}
	request, err := buildMissionRequest(mission, task, 2, mission.Steps[2], previous)
	if err != nil {
		return incidentMissionResponse{}, err
	}
	request.ID, err = newRequestID()
	if err != nil {
		return incidentMissionResponse{}, err
	}
	final, err := api.runIncidentMissionStage(ctx, mission.Steps[2], profiles[2], request)
	if err != nil {
		return incidentMissionResponse{}, err
	}

	return incidentMissionResponse{
		MissionID: mission.ID,
		Name:      mission.Name,
		Status:    "completed",
		Stages:    append(results, final),
	}, nil
}

func (api *expertAPI) runIncidentMissionStage(
	ctx context.Context,
	step missionStep,
	profile ExpertProfile,
	request protocol.Request,
) (incidentMissionStageRun, error) {
	stageContext, cancel := context.WithTimeout(ctx, maxMissionStageTime)
	defer cancel()
	started := time.Now()
	response, err := api.runExpert(stageContext, profile, request)
	elapsed := time.Since(started).Round(time.Millisecond)
	if err != nil {
		if errors.Is(stageContext.Err(), context.DeadlineExceeded) {
			return incidentMissionStageRun{}, fmt.Errorf("mission step %q: %w", step.ID, context.DeadlineExceeded)
		}
		return incidentMissionStageRun{}, fmt.Errorf("mission step %q failed: %w", step.ID, err)
	}
	if err := protocol.ValidateResponse(response, request.ID); err != nil {
		return incidentMissionStageRun{}, fmt.Errorf("mission step %q returned an invalid response: %w", step.ID, err)
	}
	if response.Error != "" {
		return incidentMissionStageRun{}, fmt.Errorf("mission step %q returned a provider error", step.ID)
	}
	text := strings.TrimSpace(responseText(response))
	if text == "" {
		return incidentMissionStageRun{}, fmt.Errorf("mission step %q returned no text", step.ID)
	}
	return incidentMissionStageRun{
		StepID:     step.ID,
		ExpertID:   profile.ID,
		Name:       profile.Name,
		Text:       text,
		DurationMS: elapsed.Milliseconds(),
		Checks:     []string{"protocol-valid", "text-present"},
	}, nil
}

func (api *expertAPI) reserveActiveRequests(count int) (func(), bool) {
	reserved := 0
	for reserved < count {
		select {
		case api.active <- struct{}{}:
			reserved++
		default:
			for reserved > 0 {
				<-api.active
				reserved--
			}
			return nil, false
		}
	}
	return func() {
		for range count {
			<-api.active
		}
	}, true
}

func validateIncidentMission(mission missionDefinition) error {
	expected := []struct {
		stepID   string
		expertID string
	}{
		{stepID: "analyze-evidence", expertID: "research-analyst"},
		{stepID: "review-code", expertID: "code-reviewer"},
		{stepID: "write-postmortem", expertID: "technical-writer"},
	}
	if mission.ID != "incident-response" || len(mission.Steps) != len(expected) {
		return fmt.Errorf("incident mission must contain its three configured stages")
	}
	for index, step := range mission.Steps {
		if step.ID != expected[index].stepID || step.ExpertID != expected[index].expertID {
			return fmt.Errorf("incident mission stage %d does not match the supported workflow", index+1)
		}
	}
	return nil
}

var errAPIServiceBusy = errors.New("expert service is busy; retry shortly")
