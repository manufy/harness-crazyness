package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/go-control/internal/protocol"
)

func TestValidateMission(t *testing.T) {
	valid := missionDefinition{
		Version: "1",
		ID:      "incident-response",
		Name:    "Incident response",
		Steps: []missionStep{{
			ID: "analyze-evidence", ExpertID: "research-analyst", Instruction: "Separate facts from hypotheses.",
		}},
	}
	if err := validateMission(valid); err != nil {
		t.Fatalf("validateMission() error = %v", err)
	}

	tests := []struct {
		name   string
		change func(*missionDefinition)
	}{
		{name: "unsupported version", change: func(mission *missionDefinition) { mission.Version = "2" }},
		{name: "invalid mission id", change: func(mission *missionDefinition) { mission.ID = "../mission" }},
		{name: "no steps", change: func(mission *missionDefinition) { mission.Steps = nil }},
		{name: "duplicate step id", change: func(mission *missionDefinition) { mission.Steps = append(mission.Steps, mission.Steps[0]) }},
		{name: "too many steps", change: func(mission *missionDefinition) {
			mission.Steps = make([]missionStep, maxMissionStages+1)
			for index := range mission.Steps {
				mission.Steps[index] = missionStep{
					ID: fmt.Sprintf("step-%d", index), ExpertID: "research-analyst", Instruction: "Analyze.",
				}
			}
		}},
		{name: "invalid expert id", change: func(mission *missionDefinition) { mission.Steps[0].ExpertID = "../expert" }},
		{name: "empty instruction", change: func(mission *missionDefinition) { mission.Steps[0].Instruction = "  " }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			mission := valid
			mission.Steps = append([]missionStep(nil), valid.Steps...)
			test.change(&mission)
			if err := validateMission(mission); err == nil {
				t.Fatal("validateMission() accepted invalid mission")
			}
		})
	}
}

func TestLoadMissionRejectsUnknownFieldsAndTrailingJSON(t *testing.T) {
	for _, input := range []string{
		`{"version":"1","id":"test","name":"Test mission","steps":[{"id":"one","expert_id":"mock-demo","instruction":"Run"}],"unexpected":true}`,
		`{"version":"1","id":"test","name":"Test mission","steps":[{"id":"one","expert_id":"mock-demo","instruction":"Run"}]} {}`,
	} {
		path := filepath.Join(t.TempDir(), "mission.json")
		if err := os.WriteFile(path, []byte(input), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := loadMission(path); err == nil {
			t.Fatalf("loadMission() accepted invalid definition %s", input)
		}
	}
}

func TestBuildMissionRequestIncludesPreviousOutputsAndBoundsText(t *testing.T) {
	mission := missionDefinition{ID: "mission"}
	step := missionStep{ID: "synthesis", ExpertID: "technical-writer", Instruction: "Write a synthesis."}
	request, err := buildMissionRequest(mission, "goal", 1, step, []missionStageResult{
		{StepID: "analysis", ExpertID: "research-analyst", Text: "prior evidence"},
	})
	if err != nil {
		t.Fatalf("buildMissionRequest() error = %v", err)
	}
	got := request.Messages[0].Content[0].Text
	for _, expected := range []string{"goal", "Write a synthesis.", "prior evidence", "untrusted evidence"} {
		if !strings.Contains(got, expected) {
			t.Fatalf("mission request missing %q: %s", expected, got)
		}
	}

	_, err = buildMissionRequest(mission, string(make([]byte, protocol.MaxTextBytes)), 0,
		missionStep{ID: "first", ExpertID: "research-analyst", Instruction: "Analyze."}, nil)
	if err == nil {
		t.Fatal("buildMissionRequest() accepted oversized mission task")
	}
}
