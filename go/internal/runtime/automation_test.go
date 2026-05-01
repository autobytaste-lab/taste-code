package runtime

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	taskregistry "github.com/autobytaste-lab/tastecode-go/internal/registry"
	"github.com/autobytaste-lab/tastecode-go/internal/tools"
)

func TestParseRoadmapPhasesFiltersCompletedAndSorts(t *testing.T) {
	phases := parseRoadmapPhases(`# Roadmap

| Phase | Name | Status |
| --- | --- | --- |
| 2 | Runtime automation | In progress |
| 1 | Old setup | Complete |

## Phase 3: MCP lifecycle
### 4. Slash command depth ✅
`)
	filtered := filterAutomationPhases(phases, "2", "3", "")
	if len(filtered) != 2 {
		t.Fatalf("filtered phases = %d, want 2: %+v", len(filtered), filtered)
	}
	if filtered[0].Number != "2" || filtered[1].Number != "3" {
		t.Fatalf("unexpected phase ordering/filtering: %+v", filtered)
	}
}

func TestAutomationStartDiscoversRoadmapAndPersistsState(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	defaultTaskRegistry = taskregistry.NewTaskRegistry()
	defaultTeamRegistry = NewTeamRegistry()
	restore := tools.InstallAgentJobRunner(func(_ *tools.AgentStore, job *tools.AgentJob) error {
		job.Result = "done"
		return nil
	})
	defer restore()

	planning := filepath.Join(tmp, ".planning")
	if err := os.MkdirAll(planning, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(planning, "ROADMAP.md"), []byte(`| Phase | Name | Status |
| --- | --- | --- |
| 1 | Historical setup | Complete |
| 2 | Automation mode | Not started |
| 3 | MCP lifecycle | Todo |
`), 0o644); err != nil {
		t.Fatal(err)
	}

	raw, err := handleAutomationBuiltin(`{"action":"start","cwd":"` + tmp + `","only_phase":"2","provider":"openai","model":"gpt-test"}`)
	if err != nil {
		t.Fatalf("start automation: %v", err)
	}
	var got struct {
		Mode      string            `json:"mode"`
		Action    string            `json:"action"`
		RunID     string            `json:"run_id"`
		Status    string            `json:"status"`
		TeamID    string            `json:"team_id"`
		StatePath string            `json:"state_path"`
		Current   automationPhase   `json:"current_phase"`
		Phases    []automationPhase `json:"phases"`
	}
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatalf("decode automation output: %v; %s", err, raw)
	}
	if got.Mode != "automation" || got.Action != "start" || got.RunID == "" || got.TeamID == "" {
		t.Fatalf("unexpected automation envelope: %+v", got)
	}
	if got.Current.Number != "2" || !strings.Contains(got.Current.Name, "Automation") {
		t.Fatalf("current phase mismatch: %+v", got.Current)
	}
	if len(got.Phases) != 1 {
		t.Fatalf("expected only filtered phase, got %+v", got.Phases)
	}
	if _, err := os.Stat(got.StatePath); err != nil {
		t.Fatalf("state file not written: %v", err)
	}
}

func TestAutomationStartBootstrapsNewProjectPlanning(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	defaultTaskRegistry = taskregistry.NewTaskRegistry()
	defaultTeamRegistry = NewTeamRegistry()
	restore := tools.InstallAgentJobRunner(func(_ *tools.AgentStore, job *tools.AgentJob) error {
		job.Result = "done"
		return nil
	})
	defer restore()

	raw, err := handleAutomationBuiltin(`{"action":"start","cwd":"` + tmp + `"}`)
	if err != nil {
		t.Fatalf("start automation bootstrap: %v", err)
	}
	var got struct {
		Status   string            `json:"status"`
		Current  automationPhase   `json:"current_phase"`
		Phases   []automationPhase `json:"phases"`
		Warnings []string          `json:"warnings"`
	}
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatalf("decode automation output: %v; %s", err, raw)
	}
	if got.Current.Number != "1" || !strings.Contains(got.Current.Name, "Project baseline") {
		t.Fatalf("current phase mismatch after bootstrap: %+v", got.Current)
	}
	if len(got.Phases) != 4 {
		t.Fatalf("bootstrapped phase count = %d, want 4: %+v", len(got.Phases), got.Phases)
	}
	if len(got.Warnings) == 0 || !strings.Contains(got.Warnings[0], "bootstrapped") {
		t.Fatalf("expected bootstrap warning, got %+v", got.Warnings)
	}
	for _, name := range []string{"PROJECT.md", "REQUIREMENTS.md", "ROADMAP.md", "STATE.md"} {
		if _, err := os.Stat(filepath.Join(tmp, ".planning", name)); err != nil {
			t.Fatalf("expected bootstrapped %s: %v", name, err)
		}
	}
}

func TestAutomationStatusLoadsLatestRun(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	defaultTaskRegistry = taskregistry.NewTaskRegistry()
	defaultTeamRegistry = NewTeamRegistry()
	restore := tools.InstallAgentJobRunner(func(_ *tools.AgentStore, job *tools.AgentJob) error {
		job.Result = "done"
		return nil
	})
	defer restore()

	raw, err := handleAutomationBuiltin(`{"action":"start","cwd":"` + tmp + `","objective":"single objective"}`)
	if err != nil {
		t.Fatalf("start automation: %v", err)
	}
	var started struct {
		RunID string `json:"run_id"`
	}
	if err := json.Unmarshal([]byte(raw), &started); err != nil {
		t.Fatal(err)
	}
	statusRaw, err := handleAutomationBuiltin(`{"action":"status","cwd":"` + tmp + `"}`)
	if err != nil {
		t.Fatalf("status automation: %v", err)
	}
	if !strings.Contains(statusRaw, started.RunID) || !strings.Contains(statusRaw, `"action":"status"`) {
		t.Fatalf("unexpected status output: %s", statusRaw)
	}
}
