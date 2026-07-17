// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// main_test.go contains integration tests for the CLI dispatch, session loading,
// and JSONL export paths. It validates that session files can be parsed, restored,
// and exported without data loss.
package tastecodeapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	acpxpkg "github.com/autobytaste-lab/tastecode-go/internal/acpx"
	"github.com/autobytaste-lab/tastecode-go/internal/api"
	"github.com/autobytaste-lab/tastecode-go/internal/cli"
	commandspkg "github.com/autobytaste-lab/tastecode-go/internal/commands"
	"github.com/autobytaste-lab/tastecode-go/internal/config"
	gatewaypkg "github.com/autobytaste-lab/tastecode-go/internal/gateway"
	mcppkg "github.com/autobytaste-lab/tastecode-go/internal/mcp"
	"github.com/autobytaste-lab/tastecode-go/internal/mcpconnect"
	pluginpkg "github.com/autobytaste-lab/tastecode-go/internal/plugin"
	runtimepkg "github.com/autobytaste-lab/tastecode-go/internal/runtime"
	sessionpkg "github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/session/persist"
	jsonlrepo "github.com/autobytaste-lab/tastecode-go/internal/session/persist/jsonl"
	sqliterepo "github.com/autobytaste-lab/tastecode-go/internal/session/persist/sqlite"
	tailnetpkg "github.com/autobytaste-lab/tastecode-go/internal/tailnet"
	toolspkg "github.com/autobytaste-lab/tastecode-go/internal/tools"
	"github.com/autobytaste-lab/tastecode-go/internal/tui"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

func TestReplProviderChoicesKeepBuiltinsEnabledWhenProviderRegistryExists(t *testing.T) {
	cfg := &config.RuntimeConfig{}
	cfg.FeatureConfig.Providers = map[string]config.ProviderEndpointConfig{
		"deepseek": {
			Type:      "deepseek",
			BaseURL:   "https://api.deepseek.com/v1",
			OpenAIAPI: "chat_completions",
		},
	}

	choices := replProviderChoices(cfg, nil, "", "")
	byID := map[string]commandspkg.ProviderChoice{}
	for _, choice := range choices {
		byID[choice.ID] = choice
	}

	// Built-in providers stay enabled so they are still selectable from the switcher menu.
	for _, id := range []string{"local", "vmlx", "openai"} {
		choice := byID[id]
		if !choice.Enabled || !choice.Available {
			t.Fatalf("%s should remain enabled when absent from provider registry: %+v", id, choice)
		}
	}
	deepseek := byID["deepseek"]
	if !deepseek.Enabled || !deepseek.Available {
		t.Fatalf("configured provider should remain enabled: %+v", deepseek)
	}

	webChoices := webProviderChoices(cfg, nil, "", "")
	var foundWebDeepSeek bool
	for _, choice := range webChoices {
		if choice.ID == "deepseek" {
			foundWebDeepSeek = true
			if !choice.Enabled || !choice.Available {
				t.Fatalf("web deepseek should remain enabled: %+v", choice)
			}
			break
		}
	}
	if !foundWebDeepSeek {
		t.Fatalf("web deepseek provider missing: %+v", webChoices)
	}
}

// validLegacySessionJSONL returns a minimal legacy-format JSON session file
// that LoadFromPath can parse (has "session_id", "version", "messages").
func validLegacySessionJSONL() string {
	return `{"session_id":"test-sess","version":1,"created_at_ms":1000000,"updated_at_ms":1000000,"messages":[{"role":"user","blocks":[{"type":"text","text":"hello"}]}]}`
}

// setupSessionFile creates a temp dir, writes a session file into .tastecode/
// inside it, and returns the absolute path to that session file plus a cleanup func.
func setupSessionFile(t *testing.T) (sessionPath string, cleanup func()) {
	t.Helper()
	tmpDir := t.TempDir()
	sessDir := filepath.Join(tmpDir, ".tastecode")
	os.MkdirAll(sessDir, 0755)
	path := filepath.Join(sessDir, "session.jsonl")
	os.WriteFile(path, []byte(validLegacySessionJSONL()), 0644)
	return path, func() { os.RemoveAll(tmpDir) }
}

// TestMainDispatchIncludesDoctorAction verifies the behavior covered by main dispatch includes
// doctor action.
func TestMainDispatchIncludesDoctorAction(t *testing.T) {
	data, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatal(err)
	}
	source := string(data)
	if !strings.Contains(source, "case *cli.Doctor:") || !strings.Contains(source, "runDoctorWithReport(a.SessionID, a.AgentMode, a.FixMode, a.ReportMode, a.OutputFormat)") {
		t.Fatalf("main action switch must dispatch *cli.Doctor to runDoctorWithReport")
	}
}

// TestLoadDotenvForProcessAppliesNearestValues verifies .env loading for built
// binaries that are run directly instead of through server.sh.
func TestLoadDotenvForProcessAppliesNearestValues(t *testing.T) {
	root := t.TempDir()
	child := filepath.Join(root, "go")
	if err := os.MkdirAll(child, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".env"), []byte("TASTECODE_WEB_PORT=1111\nPARENT_ONLY=parent\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(child, ".env"), []byte("TASTECODE_WEB_PORT=2222\nCHILD_ONLY=child\n"), 0644); err != nil {
		t.Fatal(err)
	}
	origWd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(child); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(origWd)
	t.Setenv("TASTECODE_WEB_PORT", "")
	t.Setenv("PARENT_ONLY", "")
	t.Setenv("CHILD_ONLY", "")
	_ = os.Unsetenv("TASTECODE_WEB_PORT")
	_ = os.Unsetenv("PARENT_ONLY")
	_ = os.Unsetenv("CHILD_ONLY")

	loaded := loadDotenvForProcess()

	if len(loaded) != 2 {
		t.Fatalf("loaded = %v, want parent and child .env", loaded)
	}
	if got := os.Getenv("TASTECODE_WEB_PORT"); got != "2222" {
		t.Fatalf("TASTECODE_WEB_PORT = %q, want child value", got)
	}
	if got := os.Getenv("PARENT_ONLY"); got != "parent" {
		t.Fatalf("PARENT_ONLY = %q, want parent", got)
	}
	if got := os.Getenv("CHILD_ONLY"); got != "child" {
		t.Fatalf("CHILD_ONLY = %q, want child", got)
	}
}

// TestLoadDotenvForProcessKeepsExistingEnv verifies explicit process env wins
// over values read from .env files.
func TestLoadDotenvForProcessKeepsExistingEnv(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, ".env"), []byte("TASTECODE_WEB_HOST=0.0.0.0\n"), 0644); err != nil {
		t.Fatal(err)
	}
	origWd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(origWd)
	t.Setenv("TASTECODE_WEB_HOST", "127.0.0.1")

	_ = loadDotenvForProcess()

	if got := os.Getenv("TASTECODE_WEB_HOST"); got != "127.0.0.1" {
		t.Fatalf("TASTECODE_WEB_HOST = %q, want existing process env", got)
	}
}

// TestRunDiagnosticsPrintsGroupedIssues verifies the behavior covered by run diagnostics
// prints grouped issues.
func TestRunDiagnosticsPrintsGroupedIssues(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)
	origWd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(origWd)

	writeDiagnosticsSummaryForTest(t, tmpDir, "session-1", runtimepkg.ToolErrorDiagnosticsSummary{
		SessionID:     "session-1",
		WorkspaceRoot: tmpDir,
		UpdatedAt:     "2026-05-09T12:00:00Z",
		TotalEvents:   2,
		IssueCount:    1,
		Issues: []runtimepkg.ToolErrorDiagnosticIssue{{
			Fingerprint:         "bash:exit status <number>",
			ToolName:            "bash",
			CanonicalToolName:   "bash",
			NormalizedError:     "exit status <number>",
			FirstSeen:           "2026-05-09T11:00:00Z",
			LastSeen:            "2026-05-09T12:00:00Z",
			Count:               2,
			LatestEventSequence: 1,
			LatestError:         "exit status 1",
			LatestInput:         `{"command":"secret"}`,
			LatestOutput:        "raw secret output",
		}},
	})

	output := captureStdoutForTest(t, func() { runDoctor("session-1", "", "", cli.OutputText) })
	for _, want := range []string{"Tool Error Diagnostics", "session-1", "bash", "2", "exit status 1", "events.jsonl"} {
		if !strings.Contains(output, want) {
			t.Fatalf("missing %q in %s", want, output)
		}
	}
	if strings.Contains(output, "secret") || strings.Contains(output, "raw secret output") {
		t.Fatalf("human diagnostics output should not include raw input/output: %s", output)
	}
}

// TestRunDiagnosticsMissingSessionPrintsHelpfulMessage verifies the behavior covered by run
// diagnostics missing session prints helpful message.
func TestRunDiagnosticsMissingSessionPrintsHelpfulMessage(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)
	origWd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(origWd)

	output := captureStdoutForTest(t, func() { runDoctor("missing-session", "", "", cli.OutputText) })
	for _, want := range []string{"No diagnostics found", "missing-session", "issues.json", "tastecode doctor"} {
		if !strings.Contains(output, want) {
			t.Fatalf("missing %q in %s", want, output)
		}
	}
}

// TestRunDiagnosticsWithoutSessionListsAvailableSessions verifies the behavior covered by run
// diagnostics without session lists available sessions.
func TestRunDiagnosticsWithoutSessionListsAvailableSessions(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)
	origWd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(origWd)

	writeDiagnosticsSummaryForTest(t, tmpDir, "session-a", runtimepkg.ToolErrorDiagnosticsSummary{SessionID: "session-a"})
	writeDiagnosticsSummaryForTest(t, tmpDir, "session-b", runtimepkg.ToolErrorDiagnosticsSummary{SessionID: "session-b"})

	output := captureStdoutForTest(t, func() { runDoctor("", "", "", cli.OutputText) })
	for _, want := range []string{"Available sessions", "session-a", "session-b", "tastecode doctor <session-id>"} {
		if !strings.Contains(output, want) {
			t.Fatalf("missing %q in %s", want, output)
		}
	}
}

// TestRunDiagnosticsReportAllPrintsAllIssues verifies the behavior covered by run diagnostics
// report all prints all issues.
func TestRunDiagnosticsReportAllPrintsAllIssues(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)
	origWd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(origWd)

	writeDiagnosticsSummaryForTest(t, tmpDir, "session-a", runtimepkg.ToolErrorDiagnosticsSummary{
		SessionID:     "session-a",
		WorkspaceRoot: tmpDir,
		UpdatedAt:     "2026-05-09T12:00:00Z",
		TotalEvents:   2,
		IssueCount:    1,
		Issues: []runtimepkg.ToolErrorDiagnosticIssue{{
			Fingerprint:       "bash:exit status <number>",
			ToolName:          "bash",
			CanonicalToolName: "bash",
			NormalizedError:   "exit status <number>",
			LatestError:       "exit status 1",
			Count:             2,
		}},
	})
	writeDiagnosticsSummaryForTest(t, tmpDir, "agent-b", runtimepkg.ToolErrorDiagnosticsSummary{
		SessionID:     "agent-b",
		WorkspaceRoot: tmpDir,
		UpdatedAt:     "2026-05-09T12:01:00Z",
		TotalEvents:   1,
		IssueCount:    1,
		Issues: []runtimepkg.ToolErrorDiagnosticIssue{{
			Fingerprint:       "agent:connect: connection refused",
			ToolName:          "agent",
			CanonicalToolName: "agent",
			NormalizedError:   "connect: connection refused",
			LatestError:       "connect: connection refused",
			Count:             1,
		}},
	})
	writeWorkspaceDiagnosticsSummaryForTest(t, tmpDir, "session-a", runtimepkg.ToolErrorDiagnosticsSummary{
		SessionID:     "session-a",
		WorkspaceRoot: tmpDir,
		UpdatedAt:     "2026-05-09T12:02:00Z",
		TotalEvents:   1,
		IssueCount:    1,
		Issues: []runtimepkg.ToolErrorDiagnosticIssue{{
			Fingerprint:       "read_file:permission denied",
			ToolName:          "read_file",
			CanonicalToolName: "read_file",
			NormalizedError:   "permission denied",
			LatestError:       "permission denied",
			Count:             1,
		}},
	})

	output := captureStdoutForTest(t, func() { runDoctorWithReport("", "", "", "all", cli.OutputText) })
	for _, want := range []string{
		"Tool Error Diagnostics Report",
		"Sessions: 3",
		"Issues: 3",
		"session-a",
		"agent-b",
		"bash:exit status <number>",
		"agent:connect: connection refused",
		"read_file:permission denied",
		".tastecode/diagnostics",
		"BUG_REPORT.md",
	} {
		if !strings.Contains(output, want) {
			t.Fatalf("missing %q in report:\n%s", want, output)
		}
	}
	for _, sessionID := range []string{"session-a", "agent-b"} {
		if _, err := os.Stat(filepath.Join(tmpDir, ".tastecode", "doctor", sessionID, "BUG_REPORT.md")); err != nil {
			t.Fatalf("expected bug report for %s: %v", sessionID, err)
		}
	}
	if _, err := os.Stat(filepath.Join(tmpDir, ".tastecode", "diagnostics", "session-a", "BUG_REPORT.md")); err != nil {
		t.Fatalf("expected workspace diagnostics bug report: %v", err)
	}
}

// TestRunDiagnosticsFindsWorkspaceFlutterDiagnostics verifies the behavior covered by run
// diagnostics finds workspace flutter diagnostics.
func TestRunDiagnosticsFindsWorkspaceFlutterDiagnostics(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", filepath.Join(tmpDir, "home"))
	origWd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(origWd)

	dir := filepath.Join(tmpDir, ".tastecode", "diagnostics", "session-ui")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	summary := runtimepkg.ToolErrorDiagnosticsSummary{
		SessionID:     "session-ui",
		WorkspaceRoot: tmpDir,
		UpdatedAt:     "2026-05-09T12:30:00Z",
		TotalEvents:   1,
		IssueCount:    1,
		Issues: []runtimepkg.ToolErrorDiagnosticIssue{{
			Fingerprint:       "tastecode_ui:RenderFlex overflowed by <number> pixels",
			ToolName:          "tastecode_ui",
			CanonicalToolName: "tastecode_ui",
			NormalizedError:   "RenderFlex overflowed by <number> pixels",
			Count:             1,
			LatestError:       "RenderFlex overflowed by 42 pixels",
		}},
	}
	data, err := json.MarshalIndent(summary, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "issues.json"), data, 0644); err != nil {
		t.Fatal(err)
	}

	listOutput := captureStdoutForTest(t, func() { runDoctor("", "", "", cli.OutputText) })
	for _, want := range []string{"Available sessions", "session-ui", ".tastecode/diagnostics"} {
		if !strings.Contains(listOutput, want) {
			t.Fatalf("missing %q in list output:\n%s", want, listOutput)
		}
	}

	output := captureStdoutForTest(t, func() { runDoctor("session-ui", "", "", cli.OutputText) })
	for _, want := range []string{"Tool Error Diagnostics", "tastecode_ui", "Bug report", "BUG_REPORT.md"} {
		if !strings.Contains(output, want) {
			t.Fatalf("missing %q in output:\n%s", want, output)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "BUG_REPORT.md")); err != nil {
		t.Fatalf("expected BUG_REPORT.md: %v", err)
	}
}

// TestRunDiagnosticsJSONPrintsSummary verifies the behavior covered by run diagnostics json
// prints summary.
func TestRunDiagnosticsJSONPrintsSummary(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)
	origWd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(origWd)

	writeDiagnosticsSummaryForTest(t, tmpDir, "session-json", runtimepkg.ToolErrorDiagnosticsSummary{
		SessionID:   "session-json",
		TotalEvents: 3,
		IssueCount:  1,
	})

	output := captureStdoutForTest(t, func() { runDoctor("session-json", "", "", cli.OutputJSON) })
	var got runtimepkg.ToolErrorDiagnosticsSummary
	if err := json.Unmarshal([]byte(output), &got); err != nil {
		t.Fatalf("invalid json output %q: %v", output, err)
	}
	if got.SessionID != "session-json" || got.TotalEvents != 3 || got.IssueCount != 1 {
		t.Fatalf("unexpected summary: %#v", got)
	}
}

// TestRunDiagnosticsAgentAllowStartsPlanningAgent verifies the behavior covered by run
// diagnostics agent allow starts planning agent.
func TestRunDiagnosticsAgentAllowStartsPlanningAgent(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)
	origWd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(origWd)

	var capturedPrompt string
	done := make(chan struct{})
	restore := toolspkg.InstallAgentJobRunner(func(_ *toolspkg.AgentStore, job *toolspkg.AgentJob) error {
		capturedPrompt = job.Prompt
		job.Result = "planned"
		close(done)
		return nil
	})
	defer restore()

	writeDiagnosticsSummaryForTest(t, tmpDir, "session-plan", runtimepkg.ToolErrorDiagnosticsSummary{
		SessionID:   "session-plan",
		TotalEvents: 2,
		IssueCount:  1,
		Issues: []runtimepkg.ToolErrorDiagnosticIssue{{
			Fingerprint:     "bash:exit status <number>",
			ToolName:        "bash",
			Count:           2,
			LatestError:     "exit status 1",
			NormalizedError: "exit status <number>",
		}},
	})

	output := captureStdoutForTest(t, func() { runDoctor("session-plan", "allow", "", cli.OutputText) })
	waitForDiagnosticsAgentForTest(t, done)
	for _, want := range []string{"Diagnostics planning agent started", "Agent ID", "Plan output", "session-plan"} {
		if !strings.Contains(output, want) {
			t.Fatalf("missing %q in %s", want, output)
		}
	}
	if !strings.Contains(capturedPrompt, "write a concrete plan") || !strings.Contains(capturedPrompt, "bash:exit status") || strings.Contains(capturedPrompt, "LatestInput") {
		t.Fatalf("unexpected planning prompt:\n%s", capturedPrompt)
	}
}

// TestRunDiagnosticsFixAllowStartsAgentAndWritesStatus verifies the behavior covered by run
// diagnostics fix allow starts agent and writes status.
func TestRunDiagnosticsFixAllowStartsAgentAndWritesStatus(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)
	origWd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(origWd)

	var capturedPrompt string
	done := make(chan struct{})
	restore := toolspkg.InstallAgentJobRunner(func(_ *toolspkg.AgentStore, job *toolspkg.AgentJob) error {
		capturedPrompt = job.Prompt
		job.Result = "fixed"
		close(done)
		return nil
	})
	defer restore()

	writeDiagnosticsSummaryForTest(t, tmpDir, "session-fix", runtimepkg.ToolErrorDiagnosticsSummary{
		SessionID:   "session-fix",
		TotalEvents: 1,
		IssueCount:  1,
		Issues: []runtimepkg.ToolErrorDiagnosticIssue{{
			Fingerprint: "bash:bash command failed with exit_code:1",
			ToolName:    "bash",
			Count:       1,
			LatestError: "bash command failed with exit_code:1",
		}},
	})

	output := captureStdoutForTest(t, func() { runDoctor("session-fix", "", "allow", cli.OutputText) })
	waitForDiagnosticsAgentForTest(t, done)
	for _, want := range []string{"Doctor auto-fix", "fix_started", "Fixed issue", "bash:bash command failed", "fix_status.json"} {
		if !strings.Contains(output, want) {
			t.Fatalf("missing %q in %s", want, output)
		}
	}
	if !strings.Contains(capturedPrompt, "Auto-fix") || !strings.Contains(capturedPrompt, "Status file to update") {
		t.Fatalf("unexpected fix prompt:\n%s", capturedPrompt)
	}
	statusPath := filepath.Join(tmpDir, ".tastecode", "doctor", "session-fix", "fix_status.json")
	data, err := os.ReadFile(statusPath)
	if err != nil {
		t.Fatalf("read fix status: %v", err)
	}
	var status diagnosticsFixStatus
	if err := json.Unmarshal(data, &status); err != nil {
		t.Fatalf("unmarshal fix status: %v\n%s", err, data)
	}
	if status.SessionID != "session-fix" || status.Status != "fix_started" || !strings.Contains(status.FixedIssue, "bash") {
		t.Fatalf("unexpected fix status: %#v", status)
	}

	second := captureStdoutForTest(t, func() { runDoctor("session-fix", "", "", cli.OutputText) })
	if !strings.Contains(second, "Fix status: fix_started") || !strings.Contains(second, "Fixed issue:") {
		t.Fatalf("doctor summary should include recorded fix status, got: %s", second)
	}
}

// TestRunDiagnosticsAgentAutoUsesOnlyAvailableSession verifies the behavior covered by run
// diagnostics agent auto uses only available session.
func TestRunDiagnosticsAgentAutoUsesOnlyAvailableSession(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)
	origWd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(origWd)

	done := make(chan struct{})
	restore := toolspkg.InstallAgentJobRunner(func(_ *toolspkg.AgentStore, job *toolspkg.AgentJob) error {
		job.Result = "planned"
		close(done)
		return nil
	})
	defer restore()

	writeDiagnosticsSummaryForTest(t, tmpDir, "only-session", runtimepkg.ToolErrorDiagnosticsSummary{SessionID: "only-session"})

	output := captureStdoutForTest(t, func() { runDoctor("", "auto", "", cli.OutputText) })
	waitForDiagnosticsAgentForTest(t, done)
	if !strings.Contains(output, "only-session") || !strings.Contains(output, "Diagnostics planning agent started") {
		t.Fatalf("expected auto mode to start agent for only session, got: %s", output)
	}
}

// TestRunDiagnosticsAgentAutoWithMultipleSessionsAsksForSession verifies the behavior covered
// by run diagnostics agent auto with multiple sessions asks for session.
func TestRunDiagnosticsAgentAutoWithMultipleSessionsAsksForSession(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)
	origWd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(origWd)

	writeDiagnosticsSummaryForTest(t, tmpDir, "session-a", runtimepkg.ToolErrorDiagnosticsSummary{SessionID: "session-a"})
	writeDiagnosticsSummaryForTest(t, tmpDir, "session-b", runtimepkg.ToolErrorDiagnosticsSummary{SessionID: "session-b"})

	output := captureStdoutForTest(t, func() { runDoctor("", "auto", "", cli.OutputText) })
	if !strings.Contains(output, "Choose a session id") || strings.Contains(output, "Diagnostics planning agent started") {
		t.Fatalf("expected auto mode to ask for session, got: %s", output)
	}
}

// TestRunDiagnosticsAgentAutoSelectsWorkspaceIssueSession verifies the behavior covered by run
// diagnostics agent auto selects workspace issue session.
func TestRunDiagnosticsAgentAutoSelectsWorkspaceIssueSession(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)
	origWd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(origWd)

	done := make(chan struct{})
	restore := toolspkg.InstallAgentJobRunner(func(_ *toolspkg.AgentStore, job *toolspkg.AgentJob) error {
		if !strings.Contains(job.Prompt, "workspace-issue") {
			t.Fatalf("auto selected wrong diagnostics session prompt:\n%s", job.Prompt)
		}
		job.Result = "planned"
		close(done)
		return nil
	})
	defer restore()

	writeDiagnosticsSummaryForTest(t, tmpDir, "home-issue", runtimepkg.ToolErrorDiagnosticsSummary{
		SessionID:   "home-issue",
		IssueCount:  1,
		TotalEvents: 1,
		Issues: []runtimepkg.ToolErrorDiagnosticIssue{{
			Fingerprint: "bash:home",
			ToolName:    "bash",
			Count:       1,
		}},
	})
	writeWorkspaceDiagnosticsSummaryForTest(t, tmpDir, "workspace-issue", runtimepkg.ToolErrorDiagnosticsSummary{
		SessionID:     "workspace-issue",
		WorkspaceRoot: tmpDir,
		IssueCount:    1,
		TotalEvents:   1,
		Issues: []runtimepkg.ToolErrorDiagnosticIssue{{
			Fingerprint: "tastecode_ui:workspace",
			ToolName:    "tastecode_ui",
			Count:       1,
		}},
	})

	output := captureStdoutForTest(t, func() { runDoctor("", "auto", "", cli.OutputText) })
	waitForDiagnosticsAgentForTest(t, done)
	if !strings.Contains(output, "workspace-issue") || !strings.Contains(output, "Diagnostics planning agent started") {
		t.Fatalf("expected auto mode to select workspace issue, got: %s", output)
	}
	if strings.Contains(output, "Choose a session id") {
		t.Fatalf("auto mode should not ask when workspace issue exists: %s", output)
	}
}

// writeDiagnosticsSummaryForTest implements the write diagnostics summary for test operation.
func writeDiagnosticsSummaryForTest(t *testing.T, root, sessionID string, summary runtimepkg.ToolErrorDiagnosticsSummary) {
	t.Helper()
	dir := filepath.Join(root, ".tastecode", "doctor", sessionID)
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	data, err := json.MarshalIndent(summary, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "issues.json"), data, 0644); err != nil {
		t.Fatal(err)
	}
}

// writeWorkspaceDiagnosticsSummaryForTest implements the write workspace diagnostics summary
// for test operation.
func writeWorkspaceDiagnosticsSummaryForTest(t *testing.T, root, sessionID string, summary runtimepkg.ToolErrorDiagnosticsSummary) {
	t.Helper()
	dir := filepath.Join(root, ".tastecode", "diagnostics", sessionID)
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	data, err := json.MarshalIndent(summary, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "issues.json"), data, 0644); err != nil {
		t.Fatal(err)
	}
}

// waitForDiagnosticsAgentForTest implements the wait for diagnostics agent for test operation.
func waitForDiagnosticsAgentForTest(t *testing.T, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for diagnostics planning agent")
	}
}

// captureStdoutForTest implements the capture stdout for test operation.
func captureStdoutForTest(t *testing.T, fn func()) string {
	t.Helper()
	orig := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	fn()
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	os.Stdout = orig
	data, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// TestHandleDirectFileRequestCreatesFile verifies the behavior covered by handle direct file
// request creates file.
func TestHandleDirectFileRequestCreatesFile(t *testing.T) {
	tmpDir := t.TempDir()

	handled, message, err := handleDirectFileRequest(context.Background(), tmpDir, config.PermissionWorkspaceWrite, "create readme.txt with content hihi")
	if err != nil {
		t.Fatalf("handleDirectFileRequest: %v", err)
	}
	if !handled {
		t.Fatal("expected direct file request to be handled")
	}
	if message != "Created readme.txt" {
		t.Fatalf("message = %q; want Created readme.txt", message)
	}
	data, err := os.ReadFile(filepath.Join(tmpDir, "readme.txt"))
	if err != nil {
		t.Fatalf("read created file: %v", err)
	}
	if string(data) != "hihi" {
		t.Fatalf("content = %q; want hihi", string(data))
	}
}

// TestParseGSDDiscoveryPrompt verifies the behavior covered by parse gsd discovery prompt.
func TestParseGSDDiscoveryPrompt(t *testing.T) {
	output := `GSD new project
  Mode            interactive discovery
  Ask             Who should use this first?
  Recommended answers
    - 1. Solo developers
    - 2. Small engineering teams
  Guide
    - /gsd discovery status`

	prompt, ok := parseGSDDiscoveryPrompt(output)
	if !ok {
		t.Fatal("expected GSD discovery prompt")
	}
	if prompt.Question != "Who should use this first?" {
		t.Fatalf("question = %q", prompt.Question)
	}
	if len(prompt.Options) != 2 || prompt.Options[0] != "Solo developers" || prompt.Options[1] != "Small engineering teams" {
		t.Fatalf("options = %#v", prompt.Options)
	}
}

// TestBuildGSDQuestionAgentPromptUsesRenderedContext verifies the behavior covered by build
// gsd question agent prompt uses rendered context.
func TestBuildGSDQuestionAgentPromptUsesRenderedContext(t *testing.T) {
	rendered := `GSD new project
  Objective seed  Build a CLI notes app
  Discovery field project_vision
    captures: project purpose and product direction
  Ask             For Build a CLI notes app, what first usable version should we build?`
	prompt := buildGSDQuestionAgentPrompt(rendered, gsdDiscoveryPrompt{
		Question: "fallback question",
		Options:  []string{"Solo developers", "Small teams"},
	})
	for _, want := range []string{
		"product planning agent",
		"Build a CLI notes app",
		"Discovery field project_vision",
		"recommended_answers",
		"compact JSON",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("agent prompt missing %q:\n%s", want, prompt)
		}
	}
	for _, unwanted := range []string{
		"For Build a CLI notes app, what first usable version should we build?",
		"Fallback question",
		"fallback question",
		"Solo developers",
		"Small teams",
	} {
		if strings.Contains(prompt, unwanted) {
			t.Fatalf("agent prompt should not include static question %q:\n%s", unwanted, prompt)
		}
	}
}

// TestParseGeneratedGSDDiscoveryPrompt verifies the behavior covered by parse generated gsd
// discovery prompt.
func TestParseGeneratedGSDDiscoveryPrompt(t *testing.T) {
	got, ok := parseGeneratedGSDDiscoveryPrompt(`{"question":"Which capture workflow should v1 optimize first?","recommended_answers":["Quick terminal capture with tags","Search notes by project and keyword","Sync notes across workspaces"]}`)
	if !ok {
		t.Fatal("expected generated prompt to parse")
	}
	if got.Question != "Which capture workflow should v1 optimize first?" {
		t.Fatalf("question = %q", got.Question)
	}
	if len(got.Options) != 3 || got.Options[0] != "Quick terminal capture with tags" {
		t.Fatalf("options = %#v", got.Options)
	}
}

// TestRemoveStaticGSDDiscoveryLinesRemovesQuestionAndRecommendations verifies the behavior
// covered by remove static gsd discovery lines removes question and recommendations.
func TestRemoveStaticGSDDiscoveryLinesRemovesQuestionAndRecommendations(t *testing.T) {
	rendered := `GSD new project
  Objective seed  Build a CLI notes app
  Ask             Static question?
  Recommended answers
    - 1. Solo developers
    - 2. Small teams
  Discovery fields
    - project_vision`
	got := removeStaticGSDDiscoveryLines(rendered)
	for _, unwanted := range []string{"Static question", "Solo developers", "Small teams", "Recommended answers"} {
		if strings.Contains(got, unwanted) {
			t.Fatalf("sanitized context should not contain %q:\n%s", unwanted, got)
		}
	}
	if !strings.Contains(got, "Build a CLI notes app") || !strings.Contains(got, "Discovery fields") {
		t.Fatalf("sanitized context dropped useful context:\n%s", got)
	}
}

// TestCleanGeneratedGSDQuestion verifies the behavior covered by clean generated gsd question.
func TestCleanGeneratedGSDQuestion(t *testing.T) {
	got := cleanGeneratedGSDQuestion("`- Which users should the CLI notes app serve first?`")
	want := "Which users should the CLI notes app serve first?"
	if got != want {
		t.Fatalf("cleaned question = %q, want %q", got, want)
	}
}

// TestEmptyGeneratedGSDQuestionStaysEmptyForRetry verifies the behavior covered by empty
// generated gsd question stays empty for retry.
func TestEmptyGeneratedGSDQuestionStaysEmptyForRetry(t *testing.T) {
	if got := cleanGeneratedGSDQuestion(" \n\t "); got != "" {
		t.Fatalf("empty generated question should stay empty for retry handling, got %q", got)
	}
}

// TestSanitizeGSDDiscoveryOutputHidesStaticAsk verifies the behavior covered by sanitize gsd
// discovery output hides static ask.
func TestSanitizeGSDDiscoveryOutputHidesStaticAsk(t *testing.T) {
	output := `GSD new project
  Ask             Static fallback question?
  Recommended answers
    - 1. Solo developers`
	got := sanitizeGSDDiscoveryOutput(output)
	if strings.Contains(got, "Static fallback question") {
		t.Fatalf("sanitized output should hide static fallback question:\n%s", got)
	}
	if !strings.Contains(got, "generating with provider") {
		t.Fatalf("sanitized output should show provider generation status:\n%s", got)
	}
}

// TestGenerateGSDDiscoveryQuestionWaitsAfterEmptyProviderResponse verifies the behavior
// covered by generate gsd discovery question waits after empty provider response.
func TestGenerateGSDDiscoveryQuestionWaitsAfterEmptyProviderResponse(t *testing.T) {
	t.Setenv("OPENAI_BASE_URL", "")
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":""},"finish_reason":"stop"}],"usage":{"prompt_tokens":5,"completion_tokens":0}}`))
	}))
	defer server.Close()

	oldDelay := gsdQuestionRetryDelay
	gsdQuestionRetryDelay = time.Millisecond
	defer func() { gsdQuestionRetryDelay = oldDelay }()

	model := "gpt-4.1-mini"
	provider := config.ProviderOpenAI.String()
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			Model:           &model,
			DefaultProvider: &provider,
			BaseURL:         &server.URL,
		},
	}
	client, err := api.NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Millisecond)
	defer cancel()

	got, err := generateGSDDiscoveryQuestion(ctx, client, "GSD new project", gsdDiscoveryPrompt{
		Question: "For this project, what should the first usable version prove?",
		Options:  []string{"Option one", "Option two"},
	})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("generateGSDDiscoveryQuestion error = %v, want context deadline", err)
	}
	if got != "" {
		t.Fatalf("question = %q, want no static fallback", got)
	}
	if calls < 1 {
		t.Fatalf("provider calls = %d, want at least one retry attempt", calls)
	}
}

// TestPluginManagerDiscoversProjectPluginFromNestedCWD verifies the behavior covered by plugin
// manager discovers project plugin from nested cwd.
func TestPluginManagerDiscoversProjectPluginFromNestedCWD(t *testing.T) {
	project := t.TempDir()
	nested := filepath.Join(project, "cmd", "tastecode")
	pluginRoot := filepath.Join(project, "plugins", "demo")
	if err := os.MkdirAll(filepath.Join(pluginRoot, "tools"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(nested, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pluginRoot, "tools", "echo.sh"), []byte("#!/bin/sh\ncat\n"), 0755); err != nil {
		t.Fatal(err)
	}
	manifest := `{
  "name": "demo",
  "version": "1.0.0",
  "description": "demo",
  "defaultEnabled": true,
  "tools": [{
    "name": "demo_tool",
    "description": "demo tool",
    "inputSchema": {"type":"object"},
    "command": "./tools/echo.sh",
    "requiredPermission": "read-only"
  }]
}`
	if err := os.WriteFile(filepath.Join(pluginRoot, "plugin.json"), []byte(manifest), 0644); err != nil {
		t.Fatal(err)
	}

	manager, failures := pluginManagerFromConfig(config.RuntimePluginConfig{}, filepath.Join(project, ".tastecode"), nested)
	if len(failures) != 0 {
		t.Fatalf("unexpected plugin failures: %+v", failures)
	}
	tools := manager.EnabledTools()
	if len(tools) != 1 || tools[0].Name != "demo_tool" {
		t.Fatalf("expected project plugin tool from ancestor plugins dir, got %#v", tools)
	}
}

func TestOfficeSkillsBundledPluginUsesGoDirectToolAndMCPServer(t *testing.T) {
	root := filepath.Clean(filepath.Join("..", ".."))
	pluginRoot := filepath.Join(root, "plugins", "officeskills")
	manifestPath := filepath.Join(pluginRoot, "plugin.json")
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatalf("read officeskills manifest: %v", err)
	}
	var manifest struct {
		UI struct {
			RightSidebarTabs []struct {
				Tool string `json:"tool"`
			} `json:"rightSidebarTabs"`
		} `json:"ui"`
		Tools []struct {
			Name    string `json:"name"`
			Command string `json:"command"`
		} `json:"tools"`
		MCPServers map[string]struct {
			Transport  string `json:"transport"`
			Command    string `json:"command"`
			SmokeTests []struct {
				Tool string `json:"tool"`
			} `json:"smokeTests"`
		} `json:"mcpServers"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatalf("decode officeskills manifest: %v", err)
	}
	if len(manifest.Tools) != 1 {
		t.Fatalf("tools = %d, want 1", len(manifest.Tools))
	}
	if manifest.Tools[0].Name != "office_skill_tool" {
		t.Fatalf("tool name = %q", manifest.Tools[0].Name)
	}
	if manifest.Tools[0].Command != "./bin/office-skill-tool" {
		t.Fatalf("tool command = %q", manifest.Tools[0].Command)
	}
	if strings.Contains(manifest.Tools[0].Command, ".py") || strings.Contains(string(data), "./tools/office_skill.py") {
		t.Fatalf("manifest still declares Python direct tool: %s", data)
	}
	if len(manifest.UI.RightSidebarTabs) == 0 || manifest.UI.RightSidebarTabs[0].Tool != "office_skill_tool" {
		t.Fatalf("UI tool = %#v", manifest.UI.RightSidebarTabs)
	}
	server, ok := manifest.MCPServers["office-skills-mcp"]
	if !ok {
		t.Fatalf("missing office-skills-mcp declaration")
	}
	if server.Transport != "stdio" || server.Command != "./bin/tastecode-office-skills-mcp" {
		t.Fatalf("server = %#v", server)
	}
	if len(server.SmokeTests) == 0 {
		t.Fatalf("expected MCP smoke tests")
	}
	for _, smoke := range server.SmokeTests {
		if !strings.HasPrefix(smoke.Tool, "office_skill_") || smoke.Tool == "office_skill_tool" {
			t.Fatalf("smoke test should target MCP tool names, got %q", smoke.Tool)
		}
	}
}

// TestPluginManagerDiscoversGoSubdirPluginFromRepoRootCWD verifies the behavior covered by
// plugin manager discovers go subdir plugin from repo root cwd.
func TestPluginManagerDiscoversGoSubdirPluginFromRepoRootCWD(t *testing.T) {
	project := t.TempDir()
	pluginRoot := filepath.Join(project, "go", "plugins", "demo")
	writeTestPlugin(t, pluginRoot, "demo", "demo_tool")

	manager, failures := pluginManagerFromConfig(config.RuntimePluginConfig{}, filepath.Join(project, ".tastecode"), project)
	if len(failures) != 0 {
		t.Fatalf("unexpected plugin failures: %+v", failures)
	}
	tools := manager.EnabledTools()
	if len(tools) != 1 || tools[0].Name != "demo_tool" {
		t.Fatalf("expected plugin tool from go/plugins dir, got %#v", tools)
	}
}

// TestPluginManagerDiscoversInstalledBundledPluginFallback verifies the behavior covered by
// plugin manager discovers installed bundled plugin fallback.
func TestPluginManagerDiscoversInstalledBundledPluginFallback(t *testing.T) {
	project := t.TempDir()
	configHome := filepath.Join(project, ".tastecode")
	pluginRoot := filepath.Join(configHome, "plugins", "bundled", "demo")
	writeTestPlugin(t, pluginRoot, "demo", "demo_tool")

	manager, failures := pluginManagerFromConfig(config.RuntimePluginConfig{}, configHome, filepath.Join(project, "workspace"))
	if len(failures) != 0 {
		t.Fatalf("unexpected plugin failures: %+v", failures)
	}
	tools := manager.EnabledTools()
	if len(tools) != 1 || tools[0].Name != "demo_tool" {
		t.Fatalf("expected plugin tool from installed bundled dir, got %#v", tools)
	}
}

// writeTestPlugin implements the write test plugin operation.
func writeTestPlugin(t *testing.T, pluginRoot string, name string, toolName string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(pluginRoot, "tools"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pluginRoot, "tools", "echo.sh"), []byte("#!/bin/sh\ncat\n"), 0755); err != nil {
		t.Fatal(err)
	}
	manifest := fmt.Sprintf(`{
  "name": %q,
  "version": "1.0.0",
  "description": "demo",
  "defaultEnabled": true,
  "tools": [{
    "name": %q,
    "description": "demo tool",
    "inputSchema": {"type":"object"},
    "command": "./tools/echo.sh",
    "requiredPermission": "read-only"
  }]
}`, name, toolName)
	if err := os.WriteFile(filepath.Join(pluginRoot, "plugin.json"), []byte(manifest), 0644); err != nil {
		t.Fatal(err)
	}
}

// TestHandleDirectFileRequestRejectsReadOnly verifies the behavior covered by handle direct
// file request rejects read only.
func TestHandleDirectFileRequestRejectsReadOnly(t *testing.T) {
	handled, _, err := handleDirectFileRequest(context.Background(), t.TempDir(), config.PermissionReadOnly, "create readme.txt file with content hello")
	if !handled {
		t.Fatal("expected direct file request to be handled")
	}
	if err == nil || !strings.Contains(err.Error(), "workspace-write") {
		t.Fatalf("error = %v; want workspace-write denial", err)
	}
}

// TestResolveAskUserQuestionAnswerMapsNumericOption verifies the behavior covered by resolve
// ask user question answer maps numeric option.
func TestResolveAskUserQuestionAnswerMapsNumericOption(t *testing.T) {
	options := []string{"local", "global"}
	if got := resolveAskUserQuestionAnswer("2", options); got != "global" {
		t.Fatalf("answer = %q, want global", got)
	}
	if got := resolveAskUserQuestionAnswer("1, 2", options); got != "local; global" {
		t.Fatalf("answer = %q, want multi-option answer", got)
	}
	if got := resolveAskUserQuestionAnswer("custom", options); got != "custom" {
		t.Fatalf("answer = %q, want custom", got)
	}
	if got := resolveAskUserQuestionAnswer("1", nil); got != "1" {
		t.Fatalf("answer = %q, want raw numeric answer without options", got)
	}
}

// TestNormalizeGSDModeShortcut verifies the behavior covered by normalize gsd mode shortcut.
func TestNormalizeGSDModeShortcut(t *testing.T) {
	tests := []struct {
		input string
		want  string
		ok    bool
	}{
		{input: "mode gsd", want: "/gsd start", ok: true},
		{input: "gsd mode", want: "/gsd start", ok: true},
		{input: "  MODE   GSD  ", want: "/gsd start", ok: true},
		{input: "mode default", ok: false},
		{input: "mode gsd now", ok: false},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got, ok := normalizeGSDModeShortcut(tt.input)
			if ok != tt.ok || got != tt.want {
				t.Fatalf("normalizeGSDModeShortcut(%q) = %q, %t; want %q, %t", tt.input, got, ok, tt.want, tt.ok)
			}
		})
	}
}

// TestShouldRunGSDAutonomousLive verifies the behavior covered by should run gsd autonomous live.
func TestShouldRunGSDAutonomousLive(t *testing.T) {
	output := `GSD autonomous start
  Run             gsd-1
  Status          running
  Current         1  Project baseline, stack, and architecture  Todo
  Phase dir       /tmp/project/.planning/phases/01-project-baseline`
	if !shouldRunGSDAutonomousLive("/gsd start", output) {
		t.Fatal("expected /gsd start autonomous output to trigger live execution")
	}
	if shouldRunGSDAutonomousLive("/gsd status", output) {
		t.Fatal("status should not trigger live execution")
	}
	nextOutput := `GSD next
  Status          continue_current_phase
  Run             gsd-1
  Current         1  Project baseline, stack, and architecture  Todo
  Phase dir       /tmp/project/.planning/phases/01-project-baseline`
	if !shouldRunGSDAutonomousLive("/gsd next", nextOutput) {
		t.Fatal("expected /gsd next continuation output to trigger live execution")
	}
	if shouldRunGSDAutonomousLive("/gsd next", "GSD next\n  Status          complete") {
		t.Fatal("complete autonomous next output should not trigger live execution")
	}
}

// TestSuppressGSDStaticTUIOutputOnlyForInteractiveGSDPrompts verifies the behavior covered by
// suppress gsd static tui output only for interactive gsd prompts.
func TestSuppressGSDStaticTUIOutputOnlyForInteractiveGSDPrompts(t *testing.T) {
	interactivePrompt := `GSD new project
  Mode            interactive discovery
  Ask             Who should use this first?
  Recommended answers
    - 1. Solo developers`
	if !shouldSuppressGSDStaticTUIOutput("/gsd", interactivePrompt, true) {
		t.Fatal("interactive /gsd discovery prompt should suppress duplicate static output")
	}
	if shouldSuppressGSDStaticTUIOutput("/gsd status", "GSD status\n  Status          ready", true) {
		t.Fatal("interactive /gsd status should render static output")
	}
	if shouldSuppressGSDStaticTUIOutput("/help", interactivePrompt, true) {
		t.Fatal("non-GSD slash command should still render static output")
	}
	if shouldSuppressGSDStaticTUIOutput("/gsd", interactivePrompt, false) {
		t.Fatal("legacy repl should keep static /gsd output")
	}
}

// TestShouldRunGSDImproveLive verifies the behavior covered by should run gsd improve live.
func TestShouldRunGSDImproveLive(t *testing.T) {
	output := `GSD improve
  Mode            autonomous_improve
  Run             improve-1
  Status          ready
  Objective       Find the next best improvement
  Improve dir     /tmp/project/.planning/improvements/improve-1`
	if !shouldRunGSDImproveLive(`/gsd improve "Find the next best improvement"`, output) {
		t.Fatal("expected /gsd improve output to trigger live improvement")
	}
	if !shouldRunGSDImproveLive(`/gsd action=improve objective="Find the next best improvement"`, output) {
		t.Fatal("expected /gsd action=improve output to trigger live improvement")
	}
	if shouldRunGSDImproveLive(`/gsd status`, output) {
		t.Fatal("status should not trigger live improvement")
	}
	if shouldRunGSDImproveLive(`/gsd improve`, "GSD improve\n  Status          complete") {
		t.Fatal("complete improve output should not trigger live improvement")
	}
}

// TestShouldRunGSDWebsiteCopyLive verifies the behavior covered by should run gsd website copy live.
func TestShouldRunGSDWebsiteCopyLive(t *testing.T) {
	output := `GSD website copy
  Mode            implement
  Run             copy-1
  Status          ready
  Source URL      https://example.com
  Copy dir        /tmp/project/.planning/copy/copy-1`
	if !shouldRunGSDWebsiteCopyLive(`/gsd copy https://example.com pricing`, output) {
		t.Fatal("expected /gsd copy output to trigger live website copy")
	}
	if !shouldRunGSDWebsiteCopyLive(`/gsd action=copy_website url=https://example.com`, output) {
		t.Fatal("expected /gsd action=copy_website output to trigger live website copy")
	}
	if shouldRunGSDWebsiteCopyLive(`/gsd status`, output) {
		t.Fatal("status should not trigger live website copy")
	}
	if shouldRunGSDWebsiteCopyLive(`/gsd copy https://example.com`, "GSD improve\n  Status          ready") {
		t.Fatal("non-copy output should not trigger live website copy")
	}
}

// TestShouldRunGSDDebugLive verifies the behavior covered by should run gsd debug live.
func TestShouldRunGSDDebugLive(t *testing.T) {
	output := `GSD debug
  Mode            start
  Issue           home page return 404
  Planning        /tmp/project/.planning
  Debug dir       /tmp/project/.planning/debug`
	if !shouldRunGSDDebugLive(`/gsd debug "home page return 404"`, output) {
		t.Fatal("expected /gsd debug issue to trigger live debugging")
	}
	if !shouldRunGSDDebugLive(`/gsd debug continue home-page-return-404`, strings.Replace(output, "Mode            start", "Mode            continue", 1)) {
		t.Fatal("expected /gsd debug continue to trigger live debugging")
	}
	if shouldRunGSDDebugLive(`/gsd debug list`, strings.Replace(output, "Mode            start", "Mode            list", 1)) {
		t.Fatal("debug list should not trigger live debugging")
	}
	if shouldRunGSDDebugLive(`/gsd debug status home-page-return-404`, strings.Replace(output, "Mode            start", "Mode            status", 1)) {
		t.Fatal("debug status should not trigger live debugging")
	}
}

// TestShouldRunGSDCodebaseMapLive verifies the behavior covered by should run gsd codebase map live.
func TestShouldRunGSDCodebaseMapLive(t *testing.T) {
	output := `GSD codebase explore
  Workspace       /tmp/project
  Planning        /tmp/project/.planning
  Codebase map    /tmp/project/.planning/codebase
  Files           42`
	for _, input := range []string{
		"/gsd explore",
		"/gsd map",
		"/gsd map --focus arch",
		"/gsd action=explore_codebase refresh=true",
	} {
		if !shouldRunGSDCodebaseMapLive(input, output) {
			t.Fatalf("expected %q to trigger live codebase mapping", input)
		}
	}
	if shouldRunGSDCodebaseMapLive("/gsd status", output) {
		t.Fatal("status should not trigger live codebase mapping")
	}
	if shouldRunGSDCodebaseMapLive("/gsd map", "GSD search\n  Matches         0") {
		t.Fatal("non-codebase output should not trigger live codebase mapping")
	}
}

// TestShouldRunDoctorLive verifies the behavior covered by should run doctor live.
func TestShouldRunDoctorLive(t *testing.T) {
	output := `Doctor
  Summary          4 ok, 1 warnings, 0 failures

Session diagnostics
  Session          session-123
  Status           warning
  Workspace        /tmp/project
  Issues           1 grouped from 3 events
  Issues file      /Users/dev/.tastecode/doctor/session-123/issues.json
  Raw events       /Users/dev/.tastecode/doctor/session-123/events.jsonl

  Result           1 grouped tool-error issues from 3 events`
	if !shouldRunDoctorLive("/doctor session-123", output) {
		t.Fatal("expected /doctor session-id warning output to trigger live diagnostics repair")
	}
	if !shouldRunDoctorLive("/doctor", output) {
		t.Fatal("plain /doctor with active warning session details should trigger live diagnostics repair")
	}
	if shouldRunDoctorLive("/doctor", "Session diagnostics\n  Sessions         2\n  Status by session\n    warning  session-123 1 grouped issues from 3 events") {
		t.Fatal("plain /doctor session list without an issues file should remain static output")
	}
	if shouldRunDoctorLive("/doctor help", output) {
		t.Fatal("/doctor help should remain static output")
	}
	if shouldRunDoctorLive("/doctor missing", strings.Replace(output, "Status           warning", "Status           missing", 1)) {
		t.Fatal("missing diagnostics should remain static output")
	}
	if shouldRunDoctorLive("/doctor session-123", strings.Replace(output, "1 grouped tool-error issues from 3 events", "no grouped tool-error issues recorded", 1)) {
		t.Fatal("clean diagnostics should remain static output")
	}
}

// TestBuildDoctorLivePrompt verifies the behavior covered by build doctor live prompt.
func TestBuildDoctorLivePrompt(t *testing.T) {
	output := `Session diagnostics
  Session          session-123
  Status           warning
  Issues file      /Users/dev/.tastecode/doctor/session-123/issues.json
  Raw events       /Users/dev/.tastecode/doctor/session-123/events.jsonl`
	prompt := buildDoctorLivePrompt("/doctor session-123", output)
	for _, want := range []string{
		"Start live TasteCode doctor diagnostics repair now",
		"Move the reported ~/.tastecode/doctor session issue into the active conversation",
		"issues.json and events.jsonl",
		"fix_status.json",
		"safe, local, targeted fixes",
		"/doctor session-123",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt missing %q:\n%s", want, prompt)
		}
	}
}

// TestWebChatSlashCommandPathRunsDoctorLive verifies the behavior covered by web chat slash
// command path runs doctor live.
func TestWebChatSlashCommandPathRunsDoctorLive(t *testing.T) {
	data, err := os.ReadFile("web_chat.go")
	if err != nil {
		t.Fatal(err)
	}
	source := string(data)
	needle := "if shouldRunDoctorLive(input, output) {\n\t\t\t\treturn runAssistantTurnFor(ctx, buildDoctorLivePrompt(input, output), emit, state.runtime, state.monitor, state.session, m.AssistantTurnOptions)\n\t\t\t}"
	if !strings.Contains(source, needle) {
		t.Fatalf("web chat slash-command path must trigger live doctor repair; missing snippet:\n%s", needle)
	}
}

// TestShouldRunAutoByTasteLive verifies the behavior covered by should run AutoByTaste live.
func TestShouldRunAutoByTasteLive(t *testing.T) {
	output := `{"ok":true,"skill":{"name":"systematic-debugging","prompt":"Use systematic debugging now."}}`
	if !shouldRunAutoByTasteLive(`/AutoByTaste run systematic-debugging "login fails"`, output) {
		t.Fatal("expected /AutoByTaste run output to trigger live skill execution")
	}
	if !shouldRunAutoByTasteLive(`/AutoByTaste bootstrap "build todo app"`, output) {
		t.Fatal("expected /AutoByTaste bootstrap output to trigger live skill execution")
	}
	if !shouldRunAutoByTasteLive(`/AutoByTaste systematic-debugging "login fails"`, output) {
		t.Fatal("expected /AutoByTaste skill shortcut to trigger live skill execution")
	}
	if shouldRunAutoByTasteLive(`/AutoByTaste list`, `{"ok":true,"skills":[]}`) {
		t.Fatal("expected /AutoByTaste list to remain static output")
	}
}

// TestShouldRunAutoByTasteLiveWithRenderedPluginOutput verifies the behavior covered by should
// run AutoByTaste live with rendered plugin output.
func TestShouldRunAutoByTasteLiveWithRenderedPluginOutput(t *testing.T) {
	output := `Plugin tool: AutoByTaste
  Plugin          AutoByTaste@bundled
  Status          ok
  Input
    {
      "action": "bootstrap",
      "args": "build todo app"
    }
  Output
    {
      "ok": true,
      "skill": {
        "name": "using-AutoByTaste",
        "prompt": "Use AutoByTaste now. Task/context: build todo app"
      }
    }`
	if !shouldRunAutoByTasteLive(`/AutoByTaste bootstrap "build todo app"`, output) {
		t.Fatal("expected rendered /AutoByTaste bootstrap output to trigger live skill execution")
	}
	prompt := extractAutoByTastePrompt(output)
	if !strings.Contains(prompt, "Task/context: build todo app") {
		t.Fatalf("unexpected extracted prompt: %q", prompt)
	}
}

// TestBuildAutoByTasteLivePromptUsesSkillPrompt verifies the behavior covered by build
// AutoByTaste live prompt uses skill prompt.
func TestBuildAutoByTasteLivePromptUsesSkillPrompt(t *testing.T) {
	output := `{"ok":true,"skill":{"name":"test-driven-development","prompt":"Use TDD. Task/context: add retry logic"}}`
	prompt := buildAutoByTasteLivePrompt(`/AutoByTaste run test-driven-development "add retry logic"`, output)
	for _, want := range []string{
		"Start live AutoByTaste mode now.",
		"/AutoByTaste run test-driven-development",
		"Use TDD. Task/context: add retry logic",
		"real skill invocation",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt missing %q:\n%s", want, prompt)
		}
	}
	if strings.Contains(prompt, `"ok":true`) {
		t.Fatalf("prompt should not include raw plugin JSON:\n%s", prompt)
	}
}

// TestBuildGSDCodebaseMapLivePrompt verifies the behavior covered by build gsd codebase map
// live prompt.
func TestBuildGSDCodebaseMapLivePrompt(t *testing.T) {
	prompt := buildGSDCodebaseMapLivePrompt("/gsd map --focus arch", "GSD codebase explore\n  Codebase map    /tmp/project/.planning/codebase")
	for _, want := range []string{
		"Start live GSD codebase mapping now",
		"do not stop at the static first-pass scan",
		"codebase_explore",
		"knowledge_graph_status",
		"STACK.md, STRUCTURE.md, ARCHITECTURE.md, INTEGRATIONS.md, TESTING.md, CONVENTIONS.md, and CONCERNS.md",
		"focused lanes",
		"concrete file paths",
		"Respect the user's focus/flags",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt missing %q:\n%s", want, prompt)
		}
	}
}

// TestBuildGSDWebsiteCopyLivePrompt verifies the behavior covered by build gsd website copy
// live prompt.
func TestBuildGSDWebsiteCopyLivePrompt(t *testing.T) {
	prompt := buildGSDWebsiteCopyLivePrompt(`/gsd copy https://example.com pricing`, "GSD website copy\n  Source URL      https://example.com\n  Copy dir        /tmp/copy")
	for _, want := range []string{
		"Start live GSD website copy implementation now",
		"web_fetch",
		"public reference for UX intent",
		"as similar as possible",
		"desktop and mobile",
		"compare screenshots",
		"Do not copy proprietary source code",
		"Inspect the local codebase",
		".planning/copy/<run>/COPY.md",
		"high-fidelity vertical slice",
		"visual or responsive verification",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt missing %q:\n%s", want, prompt)
		}
	}
}

// TestBuildGSDDebugLivePrompt verifies the behavior covered by build gsd debug live prompt.
func TestBuildGSDDebugLivePrompt(t *testing.T) {
	prompt := buildGSDDebugLivePrompt(`/gsd debug "home page return 404"`, "GSD debug\n  Issue           home page return 404")
	for _, want := range []string{
		"Start live GSD debugging now",
		"Start investigating the issue immediately",
		"initial symptom report",
		".planning/debug/<slug>.md",
		"scientific debugging loop",
		"smallest fix",
		"Do not ask generic setup questions",
		"Do not reopen or mark roadmap phases incomplete",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt missing %q:\n%s", want, prompt)
		}
	}
}

// TestBuildGSDImproveLivePrompt verifies the behavior covered by build gsd improve live prompt.
func TestBuildGSDImproveLivePrompt(t *testing.T) {
	prompt := buildGSDImproveLivePrompt(`/gsd improve "Find the next best improvement"`, "GSD improve\n  Improve dir     /tmp/improve")
	for _, want := range []string{
		"Start live GSD autonomous project improvement now",
		"generate 3-5 candidate improvements",
		"knowledge_graph_status",
		"researcher",
		"business analyst",
		"system engineer",
		"software architect",
		"IDEAS.md, OBJECTIVE.md, PLAN.md, EXECUTION.md, QA.md, REVIEW.md, and SUMMARY.md",
		"too large for one session",
		"satisfied/blocked/unverified status",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt missing %q:\n%s", want, prompt)
		}
	}
}

// TestBuildGSDAutonomousLivePrompt verifies the behavior covered by build gsd autonomous live prompt.
func TestBuildGSDAutonomousLivePrompt(t *testing.T) {
	prompt := buildGSDAutonomousLivePrompt("/gsd start", "GSD autonomous start\n  Phase dir       /tmp/phase")
	for _, want := range []string{
		"Start executing the current phase",
		"tool",
		"no local token budget cap",
		"graph preflight",
		"knowledge_graph_status",
		"knowledge_graph_update",
		"knowledge_graph_architecture",
		"knowledge_graph_review_context",
		"CONTEXT.md, PLAN.md, SUMMARY.md, and VERIFICATION.md",
		"satisfied/blocked/unverified status",
		"unverified critical requirements",
		"action=complete_phase",
		"autonomous_next",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt missing %q:\n%s", want, prompt)
		}
	}
}

// TestEstimatedTUIContextWindowIncludesSlashOutput verifies the behavior covered by estimated
// tui context window includes slash output.
func TestEstimatedTUIContextWindowIncludesSlashOutput(t *testing.T) {
	got := estimatedTUIContextWindow(nil, "unknown-local-model", 40)
	if got.Used != 11 {
		t.Fatalf("used = %d, want estimated tokens for extra chars", got.Used)
	}
	if got.Max != defaultUnknownModelContextWindowTokens {
		t.Fatalf("max = %d, want default context window", got.Max)
	}
}

func TestLiveContextWindowEstimatorUsesCachedBase(t *testing.T) {
	estimator := newLiveContextWindowEstimator(200_000)
	estimator.AddGeneratedChars(400)
	want := saturatingAddUint32(200_000, uint32FromNonNegativeInt(estimateTextTokens(400)))
	if got := estimator.Current(); got != want {
		t.Fatalf("current = %d, want %d", got, want)
	}

	if !estimator.ResetAfterCompaction(64_000) {
		t.Fatalf("ResetAfterCompaction returned false")
	}
	if got := estimator.Current(); got != 64_000 {
		t.Fatalf("current after compaction = %d, want 64000", got)
	}
	estimator.AddGeneratedChars(80)
	want = saturatingAddUint32(64_000, uint32FromNonNegativeInt(estimateTextTokens(80)))
	if got := estimator.Current(); got != want {
		t.Fatalf("current after new output = %d, want %d", got, want)
	}
}

// TestParseAskUserQuestionInput verifies the behavior covered by parse ask user question input.
func TestParseAskUserQuestionInput(t *testing.T) {
	params, err := parseAskUserQuestionInput(`{"question":"Pick one","options":["a","b"]}`)
	if err != nil {
		t.Fatalf("parseAskUserQuestionInput: %v", err)
	}
	if params.Question != "Pick one" || len(params.Options) != 2 || params.Options[1] != "b" {
		t.Fatalf("params = %#v", params)
	}

	params, err = parseAskUserQuestionInput("plain question")
	if err != nil {
		t.Fatalf("parseAskUserQuestionInput plain: %v", err)
	}
	if params.Question != "plain question" {
		t.Fatalf("question = %q, want plain question", params.Question)
	}
}

// TestRuntimeMaxIterationsUsesConfigOrMaximumDefault verifies the behavior covered by runtime
// max iterations uses config or maximum default.
func TestRuntimeMaxIterationsUsesConfigOrMaximumDefault(t *testing.T) {
	cfg := &config.RuntimeFeatureConfig{MaxIterations: 12}
	if got := runtimeMaxIterations(cfg); got != 12 {
		t.Fatalf("runtimeMaxIterations = %d, want 12", got)
	}
	if got := runtimeMaxIterations(&config.RuntimeFeatureConfig{}); got != runtimepkg.DefaultMaxIterations() {
		t.Fatalf("runtimeMaxIterations default = %d, want %d", got, runtimepkg.DefaultMaxIterations())
	}
}

// TestRuntimeAutoCompactionThresholdUsesConfigOrDefault verifies the behavior covered by
// runtime auto compaction threshold uses config or default.
func TestRuntimeAutoCompactionThresholdUsesConfigOrDefault(t *testing.T) {
	cfg := &config.RuntimeFeatureConfig{
		Compaction: config.CompactionConfig{InputTokenThreshold: 42_000},
	}
	if got := runtimeAutoCompactionThreshold(cfg); got != 42_000 {
		t.Fatalf("runtimeAutoCompactionThreshold = %d, want 42000", got)
	}
	if got := runtimeAutoCompactionThreshold(&config.RuntimeFeatureConfig{}); got != runtimepkg.DefaultAutoCompactionThreshold() {
		t.Fatalf("runtimeAutoCompactionThreshold default = %d, want %d", got, runtimepkg.DefaultAutoCompactionThreshold())
	}
}

// TestRuntimeParallelismConfigUsesPerformanceConfig verifies the behavior covered by runtime
// parallelism config uses performance config.
func TestRuntimeParallelismConfigUsesPerformanceConfig(t *testing.T) {
	enabled := true
	cfg := &config.RuntimeFeatureConfig{
		Performance: config.PerformanceConfig{
			Auto:                &enabled,
			ToolReadParallelism: 4,
			SearchParallelism:   12,
		},
	}
	got := runtimeParallelismConfig(cfg)
	if !got.Enabled || got.ToolReadParallelism != 4 || got.SearchParallelism != 12 {
		t.Fatalf("runtimeParallelismConfig = %+v, want enabled read=4 search=12", got)
	}
}

// TestUnstreamedAssistantOutputKeepsShortFinalMessage verifies the behavior covered by
// unstreamed assistant output keeps short final message.
func TestUnstreamedAssistantOutputKeepsShortFinalMessage(t *testing.T) {
	got := unstreamedAssistantOutput([]string{"I will inspect the page.", "ok"}, []string{"I will inspect the page."})
	if got != "ok" {
		t.Fatalf("unstreamed output = %q, want ok", got)
	}
}

// TestUnstreamedAssistantOutputSuppressesAlreadyStreamedShortMessage verifies the behavior
// covered by unstreamed assistant output suppresses already streamed short message.
func TestUnstreamedAssistantOutputSuppressesAlreadyStreamedShortMessage(t *testing.T) {
	got := unstreamedAssistantOutput([]string{"ok"}, []string{"ok"})
	if got != "" {
		t.Fatalf("unstreamed output = %q, want empty", got)
	}
}

// TestUnstreamedAssistantOutputHandlesDuplicateShortMessagesInOrder verifies the behavior
// covered by unstreamed assistant output handles duplicate short messages in order.
func TestUnstreamedAssistantOutputHandlesDuplicateShortMessagesInOrder(t *testing.T) {
	got := unstreamedAssistantOutput([]string{"ok", "ok"}, []string{"ok"})
	if got != "ok" {
		t.Fatalf("unstreamed output = %q, want second ok", got)
	}
}

// TestUnstreamedAssistantOutputSuppressesConcatenatedStreamedMessages verifies vLLM final
// summaries that concatenate already-streamed assistant text do not render a duplicate answer.
func TestUnstreamedAssistantOutputSuppressesConcatenatedStreamedMessages(t *testing.T) {
	got := unstreamedAssistantOutput(
		[]string{"I will inspect the workspace.The workspace is /repo."},
		[]string{"I will inspect the workspace.", "The workspace is /repo."},
	)
	if got != "" {
		t.Fatalf("unstreamed output = %q, want empty", got)
	}
}

// TestUnstreamedAssistantOutputKeepsUnstreamedSuffixAfterConcatenatedMessages verifies a final
// assistant message with genuinely new text appends only the not-yet-streamed suffix.
func TestUnstreamedAssistantOutputKeepsUnstreamedSuffixAfterConcatenatedMessages(t *testing.T) {
	got := unstreamedAssistantOutput(
		[]string{"I will inspect the workspace.The workspace is /repo. Done."},
		[]string{"I will inspect the workspace.", "The workspace is /repo."},
	)
	if got != "Done." {
		t.Fatalf("unstreamed output = %q, want suffix", got)
	}
}

// TestUnstreamedAssistantOutputSuppressesRepeatedDeltaPrefix verifies a terminal summary that
// repeats streamed text deltas does not duplicate the streamed prefix in the UI.
func TestUnstreamedAssistantOutputSuppressesRepeatedDeltaPrefix(t *testing.T) {
	got := unstreamedAssistantOutput(
		[]string{"Hello world. Next sentence."},
		[]string{"Hello ", "world."},
	)
	if got != "Next sentence." {
		t.Fatalf("unstreamed output = %q, want suffix", got)
	}
}

// TestTUIPermissionPrompterAllowsEscalationViaAskPrompt verifies the behavior covered by tui
// permission prompter allows escalation via ask prompt.
func TestTUIPermissionPrompterAllowsEscalationViaAskPrompt(t *testing.T) {
	var question string
	prompter := &tuiPermissionPrompter{
		emit: func() tui.BubbleREPLEmit {
			return func(event tui.BubbleREPLStreamEvent) {
				if event.Ask == nil {
					t.Fatal("expected ask prompt event")
				}
				question = event.Ask.Question
				event.Ask.Reply <- "Allow"
			}
		},
	}
	decision := prompter.Decide(&runtimepkg.PermissionRequest{
		ToolName:     "bash",
		CurrentMode:  runtimepkg.PermissionWorkspaceWrite,
		RequiredMode: runtimepkg.PermissionDangerFull,
		Reason:       "tool 'bash' requires approval to escalate from workspace-write to danger-full-access",
	})
	if decision != runtimepkg.PromptAllow {
		t.Fatalf("decision = %v, want PromptAllow", decision)
	}
	if !strings.Contains(question, "requires approval") || !strings.Contains(question, "Tool: bash") {
		t.Fatalf("unexpected permission prompt question: %q", question)
	}
}

// TestTUIPermissionPrompterDeniesWhenPromptUnavailable verifies the behavior covered by tui
// permission prompter denies when prompt unavailable.
func TestTUIPermissionPrompterDeniesWhenPromptUnavailable(t *testing.T) {
	prompter := &tuiPermissionPrompter{}
	decision := prompter.Decide(&runtimepkg.PermissionRequest{
		ToolName:     "bash",
		CurrentMode:  runtimepkg.PermissionWorkspaceWrite,
		RequiredMode: runtimepkg.PermissionDangerFull,
		Reason:       "escalation needed",
	})
	if decision != runtimepkg.PromptDeny {
		t.Fatalf("decision = %v, want PromptDeny", decision)
	}
	if got := prompter.GetDeniedReason(); strings.Contains(strings.ToUpper(got), "ESCALATION NEEDED") || got == "" {
		t.Fatalf("denied reason should be actionable and not raw escalation text, got %q", got)
	}
}

// TestContextWindowMaxForRegisteredQwopusModel verifies the behavior covered by context window
// max for registered qwopus model.
func TestContextWindowMaxForRegisteredQwopusModel(t *testing.T) {
	if got := contextWindowMaxForModel("qwopus3.6-27B-v1-preview"); got != 256_000 {
		t.Fatalf("contextWindowMaxForModel qwopus = %d, want 256000", got)
	}
}

// TestContextWindowMaxForUnknownModelDefaultsTo256K verifies the behavior covered by context
// window max for unknown model defaults to 256 k.
func TestContextWindowMaxForUnknownModelDefaultsTo256K(t *testing.T) {
	if got := contextWindowMaxForModel("custom-openai-model"); got != 256_000 {
		t.Fatalf("contextWindowMaxForModel unknown = %d, want 256000", got)
	}
}

// TestContextWindowMaxForClientUsesConfiguredEffectiveWindow verifies configured model profile
// windows drive live context UI instead of the static model fallback.
func TestContextWindowMaxForClientUsesConfiguredEffectiveWindow(t *testing.T) {
	model := "custom-openai-model"
	provider := config.ProviderOpenAI.String()
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			Model:           &model,
			DefaultProvider: &provider,
			Models: map[string]config.ModelRegistryEntryConfig{
				model: {
					Model:         model,
					Provider:      provider,
					ContextWindow: 550_000,
				},
			},
		},
	}

	client, err := api.NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	if got := contextWindowMaxForClient(client); got != 550_000 {
		t.Fatalf("contextWindowMaxForClient = %d, want configured 550000", got)
	}
}

// TestContextWindowMaxForClientUsesCompactWindow verifies compactContextWindow remains the
// provider-facing max when configured.
func TestContextWindowMaxForClientUsesCompactWindow(t *testing.T) {
	model := "custom-openai-model"
	provider := config.ProviderOpenAI.String()
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			Model:           &model,
			DefaultProvider: &provider,
			Models: map[string]config.ModelRegistryEntryConfig{
				model: {
					Model:                model,
					Provider:             provider,
					ContextWindow:        550_000,
					CompactContextWindow: 128_000,
				},
			},
		},
	}

	client, err := api.NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	if got := contextWindowMaxForClient(client); got != 128_000 {
		t.Fatalf("contextWindowMaxForClient = %d, want compact 128000", got)
	}
}

// TestMcpServerConfigsFromConfigIncludesDefaultMCPServers verifies the behavior covered by mcp
// server configs from config includes default mcp servers.
func TestMcpServerConfigsFromConfigIncludesDefaultMCPServers(t *testing.T) {
	t.Setenv("TASTECODE_CONFIG_HOME", filepath.Join(t.TempDir(), ".tastecode"))
	cfg, err := config.LoadFromDir(t.TempDir())
	if err != nil {
		t.Fatalf("LoadFromDir: %v", err)
	}
	servers := mcpServerConfigsFromConfig(cfg.FeatureConfig.Mcp)
	wantServers := []string{
		"cloudflare-bindings",
		"cloudflare-docs",
		"cloudflare-observability",
		"firecrawl-mcp",
		"github",
		"higgsfield",
		"railway-mcp-server",
	}
	byName := map[string]mcpServerConfigSummary{}
	fullByName := map[string]mcppkg.ServerConfig{}
	for _, server := range servers {
		byName[server.Name] = mcpServerConfigSummary{
			transport:     server.Transport,
			command:       server.Command,
			args:          server.Args,
			url:           server.URL,
			headersHelper: server.HeadersHelper,
		}
		fullByName[server.Name] = server
	}
	for _, name := range wantServers {
		if _, ok := byName[name]; !ok {
			t.Fatalf("default MCP server %q missing; got %+v", name, servers)
		}
	}
	if len(byName) != len(wantServers) {
		t.Fatalf("servers len = %d, want %d: %+v", len(byName), len(wantServers), servers)
	}
	github := byName["github"]
	if github.transport != "http" || github.url != "https://api.githubcopilot.com/mcp/" {
		t.Fatalf("unexpected github MCP server config: %+v", github)
	}
	githubFull := fullByName["github"]
	if githubFull.OAuth == nil || githubFull.OAuth.XAA == nil || !*githubFull.OAuth.XAA {
		t.Fatalf("github MCP server should use XAA OAuth: %+v", githubFull.OAuth)
	}
	railway := byName["railway-mcp-server"]
	if railway.command != "npx" {
		t.Fatalf("unexpected railway MCP server config: %+v", railway)
	}
	if len(railway.args) != 2 || railway.args[0] != "-y" || railway.args[1] != "@railway/mcp-server" {
		t.Fatalf("railway MCP args = %+v, want [-y @railway/mcp-server]", railway.args)
	}
	firecrawl := byName["firecrawl-mcp"]
	if firecrawl.transport != "http" || firecrawl.url != "https://mcp.firecrawl.dev/v2/mcp" || !strings.Contains(firecrawl.headersHelper, "FIRECRAWL_API_KEY") {
		t.Fatalf("unexpected Firecrawl MCP server config: %+v", firecrawl)
	}
	cloudflareDocs := byName["cloudflare-docs"]
	if cloudflareDocs.transport != "http" || cloudflareDocs.url != "https://docs.mcp.cloudflare.com/mcp" {
		t.Fatalf("unexpected Cloudflare docs MCP server config: %+v", cloudflareDocs)
	}
	cloudflareBindings := byName["cloudflare-bindings"]
	if cloudflareBindings.transport != "http" || cloudflareBindings.url != "https://bindings.mcp.cloudflare.com/mcp" || !strings.Contains(cloudflareBindings.headersHelper, "CLOUDFLARE_API_TOKEN") {
		t.Fatalf("unexpected Cloudflare bindings MCP server config: %+v", cloudflareBindings)
	}
	cloudflareObservability := byName["cloudflare-observability"]
	if cloudflareObservability.transport != "http" || cloudflareObservability.url != "https://observability.mcp.cloudflare.com/mcp" || !strings.Contains(cloudflareObservability.headersHelper, "CLOUDFLARE_API_TOKEN") {
		t.Fatalf("unexpected Cloudflare observability MCP server config: %+v", cloudflareObservability)
	}
	higgsfield := fullByName["higgsfield"]
	if higgsfield.Transport != "http" || higgsfield.URL != "https://mcp.higgsfield.ai/mcp" {
		t.Fatalf("unexpected Higgsfield MCP server config: %+v", higgsfield)
	}
	if higgsfield.OAuth == nil || higgsfield.OAuth.AuthServerMetadataURL == nil || *higgsfield.OAuth.AuthServerMetadataURL != "https://mcp.higgsfield.ai/.well-known/oauth-authorization-server" {
		t.Fatalf("unexpected Higgsfield OAuth config: %+v", higgsfield.OAuth)
	}
}

type mcpServerConfigSummary struct {
	transport     string
	command       string
	args          []string
	url           string
	headersHelper string
}

// TestMcpServerConfigsFromConfigFallsBackToDefaultGitHub verifies the behavior covered by mcp
// server configs from config falls back to default git hub.
func TestMcpServerConfigsFromConfigFallsBackToDefaultGitHub(t *testing.T) {
	servers := mcpServerConfigsFromConfig(config.McpConfigCollection{})
	if len(servers) != 1 {
		t.Fatalf("servers len = %d, want 1: %+v", len(servers), servers)
	}
	if servers[0].Name != "github" {
		t.Fatalf("unexpected fallback github MCP server config: %+v", servers[0])
	}
	if servers[0].Transport != "http" || servers[0].URL != "https://api.githubcopilot.com/mcp/" {
		t.Fatalf("unexpected fallback github MCP server config: %+v", servers[0])
	}
	if servers[0].OAuth == nil || servers[0].OAuth.XAA == nil || !*servers[0].OAuth.XAA {
		t.Fatalf("fallback github MCP server should use XAA OAuth: %+v", servers[0].OAuth)
	}
}

// TestMcpServerConfigsFromConfigSupportsRemoteOAuth verifies the behavior covered by mcp
// server configs from config supports remote o auth.
func TestMcpServerConfigsFromConfigSupportsRemoteOAuth(t *testing.T) {
	oauthClientID := "client-id"
	collection := config.McpConfigCollection{Servers: map[string]config.ScopedMcpServerConfig{
		"github": {
			Config: config.McpStdioServerConfig{
				Command: "github-mcp-server",
				Args:    []string{"stdio"},
			},
		},
		"remote": {
			Config: config.McpRemoteServerConfig{
				URL: "https://example.test/mcp",
				OAuth: &config.McpOAuthConfig{
					ClientID: &oauthClientID,
				},
			},
		},
	}}

	configs, unsupported := mcpServerConfigsAndUnsupportedFromConfig(collection)
	if len(unsupported) != 0 {
		t.Fatalf("unsupported = %+v, want none", unsupported)
	}
	if len(configs) != 2 {
		t.Fatalf("configs len = %d, want 2: %+v", len(configs), configs)
	}
	if configs[1].Name != "remote" || configs[1].Transport != "http" || configs[1].URL != "https://example.test/mcp" {
		t.Fatalf("unexpected remote config: %+v", configs[1])
	}
	if configs[1].OAuth == nil || configs[1].OAuth.ClientID == nil || *configs[1].OAuth.ClientID != oauthClientID {
		t.Fatalf("remote OAuth not preserved: %+v", configs[1].OAuth)
	}
}

// TestMcpServerConfigsFromConfigSupportsRemoteHTTPWithoutOAuth verifies the behavior covered
// by mcp server configs from config supports remote http without o auth.
func TestMcpServerConfigsFromConfigSupportsRemoteHTTPWithoutOAuth(t *testing.T) {
	helper := "printf '{\"X-Dynamic\":\"yes\"}'"
	collection := config.McpConfigCollection{Servers: map[string]config.ScopedMcpServerConfig{
		"remote": {
			Config: config.McpRemoteServerConfig{
				URL:           "https://example.test/mcp",
				Headers:       map[string]string{"Authorization": "Bearer test"},
				HeadersHelper: &helper,
			},
		},
	}}

	configs, unsupported := mcpServerConfigsAndUnsupportedFromConfig(collection)
	if len(unsupported) != 0 {
		t.Fatalf("unsupported = %+v, want none", unsupported)
	}
	if len(configs) != 1 {
		t.Fatalf("configs len = %d, want 1: %+v", len(configs), configs)
	}
	if configs[0].Name != "remote" || configs[0].Transport != "http" || configs[0].URL != "https://example.test/mcp" {
		t.Fatalf("unexpected remote config: %+v", configs[0])
	}
	if configs[0].Headers["Authorization"] != "Bearer test" {
		t.Fatalf("remote headers not preserved: %+v", configs[0].Headers)
	}
	if configs[0].HeadersHelper != helper {
		t.Fatalf("remote headers helper not preserved: %+v", configs[0])
	}
}

// TestMcpServerConfigsFromConfigPreservesSSETransport verifies the behavior covered by mcp
// server configs from config preserves sse transport.
func TestMcpServerConfigsFromConfigPreservesSSETransport(t *testing.T) {
	collection := config.McpConfigCollection{Servers: map[string]config.ScopedMcpServerConfig{
		"remote": {
			Config: config.McpRemoteServerConfig{
				Transport: "sse",
				URL:       "https://example.test/sse",
			},
		},
	}}

	configs, unsupported := mcpServerConfigsAndUnsupportedFromConfig(collection)
	if len(unsupported) != 0 {
		t.Fatalf("unsupported = %+v, want none", unsupported)
	}
	if len(configs) != 1 {
		t.Fatalf("configs len = %d, want 1: %+v", len(configs), configs)
	}
	if configs[0].Transport != "sse" || configs[0].URL != "https://example.test/sse" {
		t.Fatalf("unexpected SSE config: %+v", configs[0])
	}
}

// TestMcpServerConfigsFromConfigSupportsWebSocket verifies the behavior covered by mcp server
// configs from config supports web socket.
func TestMcpServerConfigsFromConfigSupportsWebSocket(t *testing.T) {
	collection := config.McpConfigCollection{Servers: map[string]config.ScopedMcpServerConfig{
		"remote": {
			Config: config.McpWebSocketServerConfig{
				URL:     "wss://example.test/mcp",
				Headers: map[string]string{"Authorization": "Bearer test"},
			},
		},
	}}

	configs, unsupported := mcpServerConfigsAndUnsupportedFromConfig(collection)
	if len(unsupported) != 0 {
		t.Fatalf("unsupported = %+v, want none", unsupported)
	}
	if len(configs) != 1 {
		t.Fatalf("configs len = %d, want 1: %+v", len(configs), configs)
	}
	if configs[0].Transport != "websocket" || configs[0].URL != "wss://example.test/mcp" {
		t.Fatalf("unexpected websocket config: %+v", configs[0])
	}
	if configs[0].Headers["Authorization"] != "Bearer test" {
		t.Fatalf("websocket headers not preserved: %+v", configs[0].Headers)
	}
}

// TestMcpServerConfigsFromConfigSupportsManagedProxy verifies the behavior covered by mcp
// server configs from config supports managed proxy.
func TestMcpServerConfigsFromConfigSupportsManagedProxy(t *testing.T) {
	collection := config.McpConfigCollection{Servers: map[string]config.ScopedMcpServerConfig{
		"proxy": {
			Config: config.McpManagedProxyServerConfig{
				URL: "https://proxy.example.test/mcp",
				ID:  "server-123",
			},
		},
	}}

	configs, unsupported := mcpServerConfigsAndUnsupportedFromConfig(collection)
	if len(unsupported) != 0 {
		t.Fatalf("unsupported = %+v, want none", unsupported)
	}
	if len(configs) != 1 {
		t.Fatalf("configs len = %d, want 1: %+v", len(configs), configs)
	}
	if configs[0].Transport != "managed_proxy" || configs[0].URL != "https://proxy.example.test/mcp" {
		t.Fatalf("unexpected managed proxy config: %+v", configs[0])
	}
	if configs[0].Headers["X-TasteCode-MCP-Proxy-ID"] != "server-123" {
		t.Fatalf("managed proxy id header not preserved: %+v", configs[0].Headers)
	}
}

func pluginMCPImportsFromDescriptorImports(imports []pluginpkg.MCPDescriptorImport) []mcpconnect.PluginMCPImport {
	converted := make([]mcpconnect.PluginMCPImport, 0, len(imports))
	for _, in := range imports {
		converted = append(converted, mcpconnect.PluginMCPImport{
			PluginID:     in.PluginID,
			PluginName:   in.PluginName,
			DeclaredName: in.DeclaredName,
			ModuleRoot:   in.ModuleRoot,
			SourceURL:    in.SourceURL,
			ServerConfig: in.ServerConfig,
			AuthStatus:   in.AuthStatus,
			Active:       in.Active,
		})
	}
	return converted
}

// TestMcpServerConfigsFromRuntimeConfigAppendsOnlyEnabledPluginMCPServers verifies the
// behavior covered by mcp server configs from runtime config appends only enabled plugin mcp
// servers.
func TestMcpServerConfigsFromRuntimeConfigAppendsOnlyEnabledPluginMCPServers(t *testing.T) {
	root := t.TempDir()
	externalDir := filepath.Join(root, "external")
	pluginRoot := filepath.Join(externalDir, "demo")
	if err := os.MkdirAll(pluginRoot, 0755); err != nil {
		t.Fatal(err)
	}
	manifest := `{
  "name": "demo",
  "version": "1.0.0",
  "defaultEnabled": true,
  "mcpServers": {
    "remote": {
      "transport": "http",
      "url": "https://plugin.example.test/mcp",
      "smokeTests": [{"name":"list tools","tool":"__list_tools","expect":{"success":true}}]
    }
  }
}`
	if err := os.WriteFile(filepath.Join(pluginRoot, "plugin.json"), []byte(manifest), 0644); err != nil {
		t.Fatal(err)
	}

	mgrCfg := pluginpkg.NewManagerConfig(root)
	mgrCfg.ExternalDirs = []string{externalDir}
	mgrCfg.EnabledPlugins["demo@external"] = true
	mgr := pluginpkg.NewPluginManagerWithConfig(mgrCfg)
	_, failures := mgr.DiscoverConfigured()
	if len(failures) != 0 {
		t.Fatalf("unexpected plugin failures: %v", failures)
	}

	base := config.McpConfigCollection{Servers: map[string]config.ScopedMcpServerConfig{
		"base": {Config: config.McpRemoteServerConfig{URL: "https://base.example.test/mcp"}},
	}}
	entries, err := mcpconnect.ImportPluginMCPServers(mcpconnect.NewRegistry(filepath.Join(root, "clients.json")), pluginMCPImportsFromDescriptorImports(mgr.MCPDescriptorImports()))
	if err != nil {
		t.Fatalf("ImportPluginMCPServers: %v", err)
	}
	configs, unsupported := mcpServerConfigsFromRuntimeConfig(base, entries, config.RuntimeMCPProviderConfig{})
	if len(unsupported) != 0 {
		t.Fatalf("unsupported = %+v, want none", unsupported)
	}
	if len(configs) != 2 {
		t.Fatalf("configs len = %d, want 2: %+v", len(configs), configs)
	}
	byName := map[string]mcppkg.ServerConfig{}
	for _, cfg := range configs {
		byName[cfg.Name] = cfg
	}
	if byName["base"].URL != "https://base.example.test/mcp" {
		t.Fatalf("base MCP config missing or changed: %+v", byName)
	}
	pluginConfig, ok := byName["demo_external__remote"]
	if !ok {
		t.Fatalf("enabled plugin MCP config missing: %+v", byName)
	}
	if pluginConfig.Transport != "http" || pluginConfig.URL != "https://plugin.example.test/mcp" {
		t.Fatalf("unexpected plugin MCP config: %+v", pluginConfig)
	}

	if _, err := mgr.Disable("demo"); err != nil {
		t.Fatalf("disable plugin: %v", err)
	}
	entries, err = mcpconnect.ImportPluginMCPServers(mcpconnect.NewRegistry(filepath.Join(root, "clients-disabled.json")), pluginMCPImportsFromDescriptorImports(mgr.MCPDescriptorImports()))
	if err != nil {
		t.Fatalf("ImportPluginMCPServers after disable: %v", err)
	}
	configs, unsupported = mcpServerConfigsFromRuntimeConfig(base, entries, config.RuntimeMCPProviderConfig{})
	if len(unsupported) != 0 {
		t.Fatalf("unsupported after disable = %+v, want none", unsupported)
	}
	if len(configs) != 1 || configs[0].Name != "base" {
		t.Fatalf("disabled plugin MCP config should be filtered, got %+v", configs)
	}
}

// TestRegisterLspServersFromConfig verifies the behavior covered by register lsp servers from config.
func TestRegisterLspServersFromConfig(t *testing.T) {
	reg := runtimepkg.GetLspRegistry()
	defer reg.Disconnect("go")
	defer reg.Disconnect("typescript")

	root := t.TempDir()
	registered := registerLspServersFromConfig(config.LspConfigCollection{
		Servers: map[string]config.LspServerConfig{
			"golang": {
				Command:      "gopls",
				Args:         []string{"serve"},
				RootPath:     ".",
				Capabilities: []string{"hover"},
			},
			"ts": {
				Command: "typescript-language-server",
				Args:    []string{"--stdio"},
			},
			"python": {
				Command:  "pyright-langserver",
				Disabled: true,
			},
		},
	}, root)

	if strings.Join(registered, ",") != "go,typescript" {
		t.Fatalf("registered = %v, want [go typescript]", registered)
	}
	server := reg.Get("go")
	if server == nil {
		t.Fatal("go LSP server should be registered")
	}
	if server.CommandPath != "gopls" {
		t.Errorf("CommandPath = %q, want gopls", server.CommandPath)
	}
	if len(server.CommandArgs) != 1 || server.CommandArgs[0] != "serve" {
		t.Errorf("CommandArgs = %v, want [serve]", server.CommandArgs)
	}
	if server.RootPath == nil || *server.RootPath != root {
		t.Errorf("RootPath = %v, want %q", server.RootPath, root)
	}
	if reg.Get("python") != nil {
		t.Error("disabled python server should not be registered")
	}
	if reg.Get("typescript") == nil {
		t.Error("ts alias should register as typescript")
	}
}

// TestRegisterDefaultLspServersDiscoversInstalledCommands verifies the behavior covered by
// register default lsp servers discovers installed commands.
func TestRegisterDefaultLspServersDiscoversInstalledCommands(t *testing.T) {
	reg := runtimepkg.GetLspRegistry()
	for _, language := range []string{"go", "rust", "typescript", "javascript", "python", "lua"} {
		reg.Disconnect(language)
		defer reg.Disconnect(language)
	}

	root := t.TempDir()
	skip := map[string]bool{"python": true}
	lookup := func(command string) (string, error) {
		switch command {
		case "gopls":
			return "/usr/local/bin/gopls", nil
		case "rust-analyzer":
			return "/usr/local/bin/rust-analyzer", nil
		default:
			return "", os.ErrNotExist
		}
	}

	registered := registerDefaultLspServers(root, skip, lookup)
	if strings.Join(registered, ",") != "go,rust" {
		t.Fatalf("registered = %v, want [go rust]", registered)
	}
	goServer := reg.Get("go")
	if goServer == nil {
		t.Fatal("go default LSP server should be registered")
	}
	if goServer.CommandPath != "/usr/local/bin/gopls" {
		t.Fatalf("go CommandPath = %q, want /usr/local/bin/gopls", goServer.CommandPath)
	}
	if len(goServer.CommandArgs) != 1 || goServer.CommandArgs[0] != "serve" {
		t.Fatalf("go CommandArgs = %v, want [serve]", goServer.CommandArgs)
	}
	if goServer.RootPath == nil || *goServer.RootPath != root {
		t.Fatalf("go RootPath = %v, want %q", goServer.RootPath, root)
	}
	if reg.Get("python") != nil {
		t.Fatal("python should be skipped when explicitly configured")
	}
}

// TestRegisterDefaultLspServersDiscoversProjectLocalTypeScriptServer verifies the behavior
// covered by register default lsp servers discovers project local type script server.
func TestRegisterDefaultLspServersDiscoversProjectLocalTypeScriptServer(t *testing.T) {
	reg := runtimepkg.GetLspRegistry()
	for _, language := range []string{"go", "rust", "typescript", "javascript", "python", "lua"} {
		reg.Disconnect(language)
		defer reg.Disconnect(language)
	}

	root := t.TempDir()
	binDir := filepath.Join(root, "node_modules", ".bin")
	if err := os.MkdirAll(binDir, 0755); err != nil {
		t.Fatal(err)
	}
	tsServer := filepath.Join(binDir, "typescript-language-server")
	if err := os.WriteFile(tsServer, []byte("#!/bin/sh\n"), 0755); err != nil {
		t.Fatal(err)
	}
	lookup := func(command string) (string, error) {
		return "", os.ErrNotExist
	}

	registered := registerDefaultLspServers(root, map[string]bool{}, lookup)
	if !containsString(registered, "typescript") || !containsString(registered, "javascript") {
		t.Fatalf("registered = %v, want typescript and javascript from local server", registered)
	}
	server := reg.Get("typescript")
	if server == nil {
		t.Fatal("typescript default LSP server should be registered")
	}
	if server.CommandPath != tsServer {
		t.Fatalf("typescript CommandPath = %q, want %q", server.CommandPath, tsServer)
	}
}

// TestRegisterDefaultLspServersDiscoversGoplsFromGOBIN verifies the behavior covered by
// register default lsp servers discovers gopls from gobin.
func TestRegisterDefaultLspServersDiscoversGoplsFromGOBIN(t *testing.T) {
	reg := runtimepkg.GetLspRegistry()
	reg.Disconnect("go")
	defer reg.Disconnect("go")

	root := t.TempDir()
	goBin := filepath.Join(root, "go-bin")
	if err := os.MkdirAll(goBin, 0755); err != nil {
		t.Fatal(err)
	}
	gopls := filepath.Join(goBin, "gopls")
	if err := os.WriteFile(gopls, []byte("#!/bin/sh\n"), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOBIN", goBin)
	t.Setenv("GOPATH", "")
	lookup := func(command string) (string, error) {
		return "", os.ErrNotExist
	}

	registered := registerDefaultLspServers(root, map[string]bool{
		"rust":       true,
		"typescript": true,
		"javascript": true,
		"python":     true,
		"lua":        true,
	}, lookup)
	if strings.Join(registered, ",") != "go" {
		t.Fatalf("registered = %v, want [go]", registered)
	}
	server := reg.Get("go")
	if server == nil || server.CommandPath != gopls {
		t.Fatalf("go server = %+v, want command %q", server, gopls)
	}
}

// containsString implements the contains string operation.
func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

// ─── TestInitCommand_FreshRepo creates all expected artifacts ───────────────

func TestInitCommand_FreshRepo(t *testing.T) {
	tmpDir := t.TempDir()
	origWd, _ := os.Getwd()
	os.Chdir(tmpDir)
	defer os.Chdir(origWd)

	// Capture stdout.
	captured := &strings.Builder{}
	oldStdout := os.Stdout
	f, err := os.CreateTemp("", "stdout")
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = f
	defer func() { os.Stdout = oldStdout; f.Close() }()

	handleInitCommand()
	f.Close()
	output, _ := os.ReadFile(f.Name())
	captured.Write(output)

	out := captured.String()

	// Verify all artifacts created.
	if _, err := os.Stat(filepath.Join(tmpDir, ".tastecode")); os.IsNotExist(err) {
		t.Error(".tastecode/ not created")
	}
	assertFileExists(t, filepath.Join(tmpDir, ".tastecode", "settings.json"))
	assertFileExists(t, filepath.Join(tmpDir, ".tastecode.json"))
	assertFileExists(t, filepath.Join(tmpDir, ".gitignore"))
	assertFileExists(t, filepath.Join(tmpDir, "CLAUDE.md"))

	// Verify .tastecode.json content.
	data, err := os.ReadFile(filepath.Join(tmpDir, ".tastecode.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"defaultMode": "dontAsk"`) {
		t.Errorf(".tastecode.json missing dontAsk: %s", data)
	}

	// Verify .gitignore entries.
	gi, err := os.ReadFile(filepath.Join(tmpDir, ".gitignore"))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range []string{
		"# TasteCode local artifacts",
		".tastecode/settings.local.json",
		".tastecode/sessions/",
		".tastecodewhip/",
	} {
		if !strings.Contains(string(gi), entry) {
			t.Errorf(".gitignore missing entry %q: %s", entry, gi)
		}
	}

	// Verify output mentions created.
	if !strings.Contains(out, "Created") {
		t.Errorf("expected 'Created' in output: %s", out)
	}
}

// TestInitCommand_Idempotent — running init twice skips existing files.
func TestInitCommand_Idempotent(t *testing.T) {
	tmpDir := t.TempDir()
	origWd, _ := os.Getwd()
	os.Chdir(tmpDir)
	defer os.Chdir(origWd)

	handleInitCommand()
	handleInitCommand()

	// .tastecode.json should not be overwritten.
	data, err := os.ReadFile(filepath.Join(tmpDir, ".tastecode.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"defaultMode": "dontAsk"`) {
		t.Errorf(".tastecode.json corrupted after second init: %s", data)
	}

	// .gitignore should not have duplicate entries.
	gi, err := os.ReadFile(filepath.Join(tmpDir, ".gitignore"))
	if err != nil {
		t.Fatal(err)
	}
	count := strings.Count(string(gi), ".tastecode/settings.local.json")
	if count > 1 {
		t.Errorf(".gitignore has duplicate entries: %s", gi)
	}
}

// TestInitCommand_GitignoreAppend — appends missing entries to existing .gitignore.
func TestInitCommand_GitignoreAppend(t *testing.T) {
	tmpDir := t.TempDir()
	origWd, _ := os.Getwd()
	os.Chdir(tmpDir)
	defer os.Chdir(origWd)

	// Pre-create a .gitignore with one entry already.
	os.WriteFile(filepath.Join(tmpDir, ".gitignore"),
		[]byte("node_modules/\n.tastecode/settings.local.json\n"), 0644)

	status, err := ensureGitignoreEntries(filepath.Join(tmpDir, ".gitignore"))
	if err != nil {
		t.Fatal(err)
	}
	if status != initStatusUpdated {
		t.Errorf("expected Updated, got %d", status)
	}

	gi, _ := os.ReadFile(filepath.Join(tmpDir, ".gitignore"))
	content := string(gi)
	// Should have original entry.
	if !strings.Contains(content, "node_modules/") {
		t.Error("lost original .gitignore content")
	}
	// Should not duplicate existing entry.
	count := strings.Count(content, ".tastecode/settings.local.json")
	if count > 1 {
		t.Errorf("duplicated entry: %s", gi)
	}
	// Should have added missing entries.
	if !strings.Contains(content, ".tastecode/sessions/") {
		t.Error("missing .tastecode/sessions/ entry")
	}
	if !strings.Contains(content, "# TasteCode local artifacts") {
		t.Error("missing comment header")
	}
}

// TestInitCommand_StackDetection — verify Rust workspace detection.
func TestInitCommand_StackDetection(t *testing.T) {
	tmpDir := t.TempDir()

	// Set up a Rust workspace.
	os.MkdirAll(filepath.Join(tmpDir, "rust"), 0755)
	os.WriteFile(filepath.Join(tmpDir, "rust", "Cargo.toml"), []byte("[workspace]\n"), 0644)

	d := detectStack(tmpDir)
	if !d.rustWs {
		t.Error("expected rust workspace detected")
	}
	if d.languages == "" || !strings.Contains(d.languages, "Rust") {
		t.Errorf("expected Rust in languages: %s", d.languages)
	}
}

// TestInitCommand_StackDetection_Node — verify Node.js + Next.js detection.
func TestInitCommand_StackDetection_Node(t *testing.T) {
	tmpDir := t.TempDir()
	pkgJSON := `{"dependencies":{"next":"14.0.0","react":"18.0.0"},"devDependencies":{"typescript":"5.0.0"}}`
	os.WriteFile(filepath.Join(tmpDir, "package.json"), []byte(pkgJSON), 0644)

	d := detectStack(tmpDir)
	if d.languages == "" || !strings.Contains(d.languages, "TypeScript") {
		t.Errorf("expected TypeScript in languages: %s", d.languages)
	}
	if !d.nextjs {
		t.Error("expected Next.js detected")
	}
	if !d.react {
		t.Error("expected React detected")
	}

	// Verify frameworks list.
	if !strings.Contains(d.frameworks, "Next.js") {
		t.Errorf("expected Next.js in frameworks: %s", d.frameworks)
	}
}

// TestInitCommand_ClauMdContent — verify CLAUDE.md includes detected stack info.
func TestInitCommand_ClauMdContent(t *testing.T) {
	tmpDir := t.TempDir()
	os.MkdirAll(filepath.Join(tmpDir, "rust"), 0755)
	os.WriteFile(filepath.Join(tmpDir, "rust", "Cargo.toml"), []byte("[workspace]\n"), 0644)

	d := detectStack(tmpDir)
	md := renderInitClaudeMd(tmpDir, &d)

	if !strings.Contains(md, "Languages: Rust.") {
		t.Errorf("CLAUDE.md missing language detection: %s", md)
	}
	if !strings.Contains(md, `cargo clippy --workspace`) {
		t.Error("CLAUDE.md missing Rust verification command")
	}
	if !strings.Contains(md, "Working agreement") {
		t.Error("CLAUDE.md missing working agreement section")
	}
}

// assertFileExists implements the assert file exists operation.
func assertFileExists(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); os.IsNotExist(err) {
		t.Errorf("file does not exist: %s", path)
	}
}

// ─── printVersion ──────────────────────────────────────────────────────────────

func TestPrintVersion_Text(t *testing.T) {
	defer func() { recover() }()
	printVersion(0) // OutputText = 0 via cli.OutputFormat
}

// TestPrintVersion_JSON verifies the behavior covered by print version json.
func TestPrintVersion_JSON(t *testing.T) {
	output := captureStdout(func() {
		printVersion(1)
	}, t)
	if !strings.Contains(output, `"kind":"version"`) {
		t.Errorf("expected JSON kind in output, got: %s", output)
	}
	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(strings.TrimSpace(output)), &parsed); err != nil {
		t.Fatalf("output is not valid JSON: %v\n%s", err, output)
	}
}

// ─── printStatus ──────────────────────────────────────────────────────────────

func TestPrintStatus_Text(t *testing.T) {
	output := captureStdout(func() {
		printStatus("claude-sonnet", 0, 0) // read-only, text format
	}, t)
	if !strings.Contains(output, "Status") {
		t.Errorf("expected 'Status' in output, got: %s", output)
	}
	if !strings.Contains(output, "claude-sonnet") {
		t.Errorf("expected model name in output, got: %s", output)
	}
	if !strings.Contains(output, "read-only") {
		t.Errorf("expected permission mode in output, got: %s", output)
	}
}

// TestPrintStatus_JSON verifies the behavior covered by print status json.
func TestPrintStatus_JSON(t *testing.T) {
	output := captureStdout(func() {
		printStatus("claude-opus-4-6", 1, 1) // workspace-write, json format
	}, t)
	if !strings.Contains(output, `"kind":"status"`) {
		t.Errorf("expected JSON kind in output, got: %s", output)
	}
	if !strings.Contains(output, `"claude-opus-4-6"`) {
		t.Errorf("expected model name in JSON output, got: %s", output)
	}
	if !strings.Contains(output, `"workspace-write"`) {
		t.Errorf("expected permission mode in JSON output, got: %s", output)
	}
	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(strings.TrimSpace(output)), &parsed); err != nil {
		t.Fatalf("output is not valid JSON: %v\n%s", err, output)
	}
}

// ─── printSandboxStatus ──────────────────────────────────────────────────────

func TestPrintSandboxStatus_Text(t *testing.T) {
	output := captureStdout(func() {
		printSandboxStatus(0)
	}, t)
	if !strings.Contains(output, "Sandbox") {
		t.Errorf("expected 'Sandbox' in output, got: %s", output)
	}
	if !strings.Contains(output, "Enabled") || !strings.Contains(output, "Filesystem") {
		t.Errorf("expected resolved sandbox fields, got: %s", output)
	}
}

// TestPrintSandboxStatus_JSON verifies the behavior covered by print sandbox status json.
func TestPrintSandboxStatus_JSON(t *testing.T) {
	output := captureStdout(func() {
		printSandboxStatus(1)
	}, t)
	if !strings.Contains(output, `"kind":"sandbox"`) {
		t.Errorf("expected JSON kind in output, got: %s", output)
	}
	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(strings.TrimSpace(output)), &parsed); err != nil {
		t.Fatalf("output is not valid JSON: %v\n%s", err, output)
	}
	if parsed["filesystem_mode"] == "" {
		t.Fatalf("expected filesystem_mode in sandbox JSON: %#v", parsed)
	}
}

// TestPrintSandboxStatusUsesProjectConfig verifies the behavior covered by print sandbox
// status uses project config.
func TestPrintSandboxStatusUsesProjectConfig(t *testing.T) {
	tmpDir := t.TempDir()
	origWd, _ := os.Getwd()
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatalf("chdir: %v", err)
	}
	defer os.Chdir(origWd)
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatalf("get cwd: %v", err)
	}

	configJSON := `{
  "sandbox": {
    "enabled": true,
    "namespaceRestrictions": false,
    "networkIsolation": false,
    "filesystemMode": "allow-list",
    "allowedMounts": ["logs", "/tmp/cache"]
  }
}`
	if err := os.WriteFile(filepath.Join(tmpDir, ".tastecode.json"), []byte(configJSON), 0644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	output := captureStdout(func() {
		printSandboxStatus(cli.OutputJSON)
	}, t)
	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(strings.TrimSpace(output)), &parsed); err != nil {
		t.Fatalf("output is not valid JSON: %v\n%s", err, output)
	}
	if parsed["enabled"] != true {
		t.Fatalf("enabled = %#v, want true; output=%s", parsed["enabled"], output)
	}
	if parsed["filesystem_mode"] != "allow-list" {
		t.Fatalf("filesystem_mode = %#v, want allow-list; output=%s", parsed["filesystem_mode"], output)
	}
	mounts, ok := parsed["allowed_mounts"].([]interface{})
	if !ok || len(mounts) != 2 {
		t.Fatalf("allowed_mounts = %#v, want two mounts; output=%s", parsed["allowed_mounts"], output)
	}
	if mounts[0] != filepath.Join(cwd, "logs") || mounts[1] != "/tmp/cache" {
		t.Fatalf("allowed_mounts = %#v, want normalized mounts", mounts)
	}
}

// ─── runDoctor ──────────────────────────────────────────────────────────────

func TestRunDoctor_Text(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("TASTECODE_CONFIG_HOME", filepath.Join(t.TempDir(), ".tastecode"))
	t.Setenv("ANTHROPIC_API_KEY", "test-key")
	origWd, _ := os.Getwd()
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatalf("chdir: %v", err)
	}
	defer os.Chdir(origWd)

	output := captureStdout(func() {
		runLocalDoctor(cli.OutputText)
	}, t)
	if !strings.Contains(output, "Doctor") {
		t.Errorf("expected 'Doctor' in output, got: %s", output)
	}
	if strings.Contains(output, "placeholder") {
		t.Errorf("doctor output should not be placeholder, got: %s", output)
	}
	for _, want := range []string{"Summary", "cwd", "config", "sessions", "provider"} {
		if !strings.Contains(output, want) {
			t.Errorf("expected %q in doctor output, got: %s", want, output)
		}
	}
}

// TestRunDoctor_JSON verifies the behavior covered by run doctor json.
func TestRunDoctor_JSON(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("TASTECODE_CONFIG_HOME", filepath.Join(t.TempDir(), ".tastecode"))
	t.Setenv("ANTHROPIC_API_KEY", "test-key")
	origWd, _ := os.Getwd()
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatalf("chdir: %v", err)
	}
	defer os.Chdir(origWd)

	output := captureStdout(func() {
		runLocalDoctor(cli.OutputJSON)
	}, t)
	if !strings.Contains(output, `"kind":"doctor"`) {
		t.Errorf("expected JSON kind in output, got: %s", output)
	}
	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(strings.TrimSpace(output)), &parsed); err != nil {
		t.Fatalf("output is not valid JSON: %v\n%s", err, output)
	}
	checks, ok := parsed["checks"].([]interface{})
	if !ok || len(checks) == 0 {
		t.Fatalf("expected non-empty checks in JSON output: %s", output)
	}
	summary, ok := parsed["summary"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected summary object in JSON output: %s", output)
	}
	if summary["total"].(float64) != float64(len(checks)) {
		t.Fatalf("summary total = %v, checks len = %d", summary["total"], len(checks))
	}
}

// ─── printAcpStatus ──────────────────────────────────────────────────────

func TestPrintAcpStatus_Text(t *testing.T) {
	output := captureStdout(func() {
		printAcpStatus(0)
	}, t)
	if !strings.Contains(output, "ACP") || !strings.Contains(output, "Zed") {
		t.Errorf("expected 'ACP / Zed' in output, got: %s", output)
	}
	if !strings.Contains(output, "tastecode acpx") {
		t.Errorf("expected acpx guidance, got: %s", output)
	}
}

// TestPrintAcpStatus_JSON verifies the behavior covered by print acp status json.
func TestPrintAcpStatus_JSON(t *testing.T) {
	output := captureStdout(func() {
		printAcpStatus(1)
	}, t)
	if !strings.Contains(output, `"kind":"acp"`) {
		t.Errorf("expected JSON kind in output, got: %s", output)
	}
	if !strings.Contains(output, `"supported":true`) {
		t.Errorf("expected supported ACP client status, got: %s", output)
	}
	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(strings.TrimSpace(output)), &parsed); err != nil {
		t.Fatalf("output is not valid JSON: %v\n%s", err, output)
	}
}

// TestRunAcpxCommandHelp_Text verifies the behavior covered by run acpx command help text.
func TestRunAcpxCommandHelp_Text(t *testing.T) {
	output := captureStdout(func() {
		if err := runAcpxCommand([]string{"help"}, 0); err != nil {
			t.Fatalf("runAcpxCommand help error: %v", err)
		}
	}, t)
	if !strings.Contains(output, "ACPX") || !strings.Contains(output, "tastecode acpx codex sessions new") {
		t.Fatalf("expected acpx help, got:\n%s", output)
	}
}

// TestRunAcpxCommandHelp_JSON verifies the behavior covered by run acpx command help json.
func TestRunAcpxCommandHelp_JSON(t *testing.T) {
	output := captureStdout(func() {
		if err := runAcpxCommand(nil, 1); err != nil {
			t.Fatalf("runAcpxCommand help json error: %v", err)
		}
	}, t)
	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(strings.TrimSpace(output)), &parsed); err != nil {
		t.Fatalf("output is not valid JSON: %v\n%s", err, output)
	}
	if parsed["kind"] != "acpx" {
		t.Fatalf("kind = %#v", parsed["kind"])
	}
}

// TestAcpxReplSlashArgs verifies the behavior covered by acpx repl slash args.
func TestAcpxReplSlashArgs(t *testing.T) {
	plan, err := acpxpkg.BuildReplPlan([]string{"codex", "-s", "debug"})
	if err != nil {
		t.Fatalf("BuildReplPlan error: %v", err)
	}
	for _, tc := range []struct {
		input string
		want  string
		ok    bool
	}{
		{input: "/status", want: "codex status -s debug", ok: true},
		{input: "/cancel", want: "codex cancel -s debug", ok: true},
		{input: "/sessions", want: "codex sessions list", ok: true},
		{input: "/unknown", want: "", ok: false},
	} {
		args, ok := acpxReplSlashArgs(plan, tc.input)
		if ok != tc.ok {
			t.Fatalf("ok for %q = %v want %v", tc.input, ok, tc.ok)
		}
		if strings.Join(args, " ") != tc.want {
			t.Fatalf("args for %q = %q want %q", tc.input, strings.Join(args, " "), tc.want)
		}
	}
}

// TestRunAcpxReplHelpDoesNotRequireTTY verifies the behavior covered by run acpx repl help
// does not require tty.
func TestRunAcpxReplHelpDoesNotRequireTTY(t *testing.T) {
	output := captureStdout(func() {
		if err := runAcpxRepl([]string{"--help"}, 0); err != nil {
			t.Fatalf("runAcpxRepl help error: %v", err)
		}
	}, t)
	if !strings.Contains(output, "ACPX REPL") || !strings.Contains(output, "/status") {
		t.Fatalf("expected acpx repl help, got:\n%s", output)
	}
}

// ─── runWorkerState ──────────────────────────────────────────────────────

func TestRunWorkerState_NotFound(t *testing.T) {
	tmpDir := t.TempDir()
	origWd, _ := os.Getwd()
	os.Chdir(tmpDir)
	defer os.Chdir(origWd)

	// runWorkerState returns an error string instead of calling os.Exit.
	errMsg := runWorkerState(0)
	if errMsg == "" {
		t.Error("expected non-empty error message when worker state is not found")
	}
	if !strings.Contains(errMsg, "no worker state file found at") {
		t.Errorf("expected 'no worker state file found' in error, got: %s", errMsg)
	}
}

// TestRunWorkerState_Text verifies the behavior covered by run worker state text.
func TestRunWorkerState_Text(t *testing.T) {
	tmpDir := t.TempDir()
	origWd, _ := os.Getwd()
	os.Chdir(tmpDir)
	defer os.Chdir(origWd)

	// Create .tastecode/worker-state.json
	tcDir := filepath.Join(tmpDir, ".tastecode")
	os.MkdirAll(tcDir, 0755)
	stateData := `{"lane":"feature-x","status":"running"}`
	os.WriteFile(filepath.Join(tcDir, "worker-state.json"), []byte(stateData), 0644)

	output := captureStdout(func() {
		runWorkerState(0)
	}, t)
	if !strings.Contains(output, `"lane":"feature-x"`) {
		t.Errorf("expected state content in output, got: %s", output)
	}
}

// TestRunWorkerState_JSON verifies the behavior covered by run worker state json.
func TestRunWorkerState_JSON(t *testing.T) {
	tmpDir := t.TempDir()
	origWd, _ := os.Getwd()
	os.Chdir(tmpDir)
	defer os.Chdir(origWd)

	tcDir := filepath.Join(tmpDir, ".tastecode")
	os.MkdirAll(tcDir, 0755)
	stateData := `{"lane":"feature-y","status":"idle"}`
	os.WriteFile(filepath.Join(tcDir, "worker-state.json"), []byte(stateData), 0644)

	output := captureStdout(func() {
		runWorkerState(1) // JSON format validates the file before re-emitting
	}, t)
	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(output), &parsed); err != nil {
		t.Fatalf("output is not valid JSON: %v\n%s", err, output)
	}
}

// TestRunWorkerState_InvalidJSON verifies the behavior covered by run worker state invalid json.
func TestRunWorkerState_InvalidJSON(t *testing.T) {
	tmpDir := t.TempDir()
	origWd, _ := os.Getwd()
	os.Chdir(tmpDir)
	defer os.Chdir(origWd)

	tcDir := filepath.Join(tmpDir, ".tastecode")
	os.MkdirAll(tcDir, 0755)
	os.WriteFile(filepath.Join(tcDir, "worker-state.json"), []byte("not json at all {{{"), 0644)

	// Text format should print the raw content regardless.
	output := captureStdout(func() {
		runWorkerState(0) // text format
	}, t)
	if !strings.Contains(output, "not json") {
		t.Errorf("text mode should print raw content, got: %s", output)
	}
}

// ─── jsonString ──────────────────────────────────────────────────────

func TestJsonString(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"hello", `"hello"`},
		{``, `""`},
	}
	for _, tt := range tests {
		got := jsonString(tt.input)
		if got != tt.want {
			t.Errorf("jsonString(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

// TestJsonString_EscapesQuotes verifies the behavior covered by json string escapes quotes.
func TestJsonString_EscapesQuotes(t *testing.T) {
	sayHi := `say "hi"`
	got := jsonString(sayHi)
	if !strings.Contains(got, `\"`) {
		t.Errorf("jsonString should escape quotes, got: %s", got)
	}
}

// ─── findConfigDir ──────────────────────────────────────────────

func TestFindConfigDir_WithTastecodeDir(t *testing.T) {
	tmpDir := t.TempDir()
	origWd, _ := os.Getwd()
	os.Chdir(tmpDir)
	defer os.Chdir(origWd)

	// Create .tastecode directory in cwd.
	os.MkdirAll(filepath.Join(tmpDir, ".tastecode"), 0755)

	dir := findConfigDir()
	expected, err := filepath.EvalSymlinks(filepath.Join(tmpDir, ".tastecode"))
	if err != nil {
		t.Fatalf("eval expected config dir: %v", err)
	}
	got, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatalf("eval config dir: %v", err)
	}
	if got != expected {
		t.Errorf("expected %q, got %q", expected, got)
	}
}

// TestFindConfigDir_FallsBackToHome verifies the behavior covered by find config dir falls
// back to home.
func TestFindConfigDir_FallsBackToHome(t *testing.T) {
	tmpDir := t.TempDir()
	origWd, _ := os.Getwd()
	os.Chdir(tmpDir)
	defer os.Chdir(origWd)

	// No .tastecode in cwd — should fall back to home.
	dir := findConfigDir()
	home, _ := os.UserHomeDir()
	if dir != home {
		t.Errorf("expected home dir %q, got %q", home, dir)
	}
}

// ─── detectGitRepo ──────────────────────────────

func TestDetectGitRepo_InGitRepo(t *testing.T) {
	tmpDir := t.TempDir()
	os.MkdirAll(filepath.Join(tmpDir, ".git"), 0755)

	root, found := detectGitRepo(tmpDir)
	if !found {
		t.Error("expected to find git repo")
	}
	if root != tmpDir {
		t.Errorf("expected %q, got %q", tmpDir, root)
	}
}

// TestDetectGitRepo_InSubdirectory verifies the behavior covered by detect git repo in subdirectory.
func TestDetectGitRepo_InSubdirectory(t *testing.T) {
	tmpDir := t.TempDir()
	os.MkdirAll(filepath.Join(tmpDir, ".git"), 0755)
	subdir := filepath.Join(tmpDir, "src", "deep")
	os.MkdirAll(subdir, 0755)

	root, found := detectGitRepo(subdir)
	if !found {
		t.Error("expected to find git repo from subdirectory")
	}
	if root != tmpDir {
		t.Errorf("expected %q, got %q", tmpDir, root)
	}
}

// TestDetectGitRepo_NotInGitRepo verifies the behavior covered by detect git repo not in git repo.
func TestDetectGitRepo_NotInGitRepo(t *testing.T) {
	tmpDir := t.TempDir()
	// No .git directory.
	_, found := detectGitRepo(tmpDir)
	if found {
		t.Error("expected NOT to find git repo")
	}
}

// TestDetectGitRepo_GitFallback verifies the behavior covered by detect git repo git fallback.
func TestDetectGitRepo_GitFallback(t *testing.T) {
	// This test uses the current workspace which IS a git repo.
	cwd, _ := os.Getwd()
	root, found := detectGitRepo(cwd)
	if !found {
		t.Error("expected to find git repo in taste-code")
	}
	if root == "" {
		t.Error("expected non-empty git root")
	}
}

// ─── detectProjectType ──────────────────────

func TestDetectProjectType_Rust(t *testing.T) {
	tmpDir := t.TempDir()
	os.WriteFile(filepath.Join(tmpDir, "Cargo.toml"), []byte("[package]\nname = \"test\""), 0644)
	got := detectProjectType(tmpDir)
	if got != "Rust" {
		t.Errorf("expected 'Rust', got %q", got)
	}
}

// TestDetectProjectType_Go verifies the behavior covered by detect project type go.
func TestDetectProjectType_Go(t *testing.T) {
	tmpDir := t.TempDir()
	os.WriteFile(filepath.Join(tmpDir, "go.mod"), []byte("module test\n"), 0644)
	got := detectProjectType(tmpDir)
	if got != "Go" {
		t.Errorf("expected 'Go', got %q", got)
	}
}

// TestDetectProjectType_Node verifies the behavior covered by detect project type node.
func TestDetectProjectType_Node(t *testing.T) {
	tmpDir := t.TempDir()
	os.WriteFile(filepath.Join(tmpDir, "package.json"), []byte(`{}`), 0644)
	got := detectProjectType(tmpDir)
	if got != "Node.js/JavaScript" {
		t.Errorf("expected 'Node.js/JavaScript', got %q", got)
	}
}

// TestDetectProjectType_Python verifies the behavior covered by detect project type python.
func TestDetectProjectType_Python(t *testing.T) {
	tmpDir := t.TempDir()
	os.WriteFile(filepath.Join(tmpDir, "pyproject.toml"), []byte("[project]\nname = \"test\""), 0644)
	got := detectProjectType(tmpDir)
	if got != "Python" {
		t.Errorf("expected 'Python', got %q", got)
	}
}

// TestDetectProjectType_PythonSetupPy verifies the behavior covered by detect project type
// python setup py.
func TestDetectProjectType_PythonSetupPy(t *testing.T) {
	tmpDir := t.TempDir()
	os.WriteFile(filepath.Join(tmpDir, "setup.py"), []byte("from setuptools import setup\n"), 0644)
	got := detectProjectType(tmpDir)
	if got != "Python" {
		t.Errorf("expected 'Python', got %q", got)
	}
}

// TestDetectProjectType_JavaMaven verifies the behavior covered by detect project type java maven.
func TestDetectProjectType_JavaMaven(t *testing.T) {
	tmpDir := t.TempDir()
	os.WriteFile(filepath.Join(tmpDir, "pom.xml"), []byte(`<project></project>`), 0644)
	got := detectProjectType(tmpDir)
	if got != "Java (Maven)" {
		t.Errorf("expected 'Java (Maven)', got %q", got)
	}
}

// TestDetectProjectType_JavaGradle verifies the behavior covered by detect project type java gradle.
func TestDetectProjectType_JavaGradle(t *testing.T) {
	tmpDir := t.TempDir()
	os.WriteFile(filepath.Join(tmpDir, "build.gradle"), []byte(`plugins {}`), 0644)
	got := detectProjectType(tmpDir)
	if got != "Java (Gradle)" {
		t.Errorf("expected 'Java (Gradle)', got %q", got)
	}
}

// TestDetectProjectType_Ruby verifies the behavior covered by detect project type ruby.
func TestDetectProjectType_Ruby(t *testing.T) {
	tmpDir := t.TempDir()
	os.WriteFile(filepath.Join(tmpDir, "Gemfile"), []byte(`source 'https://rubygems.org'`), 0644)
	got := detectProjectType(tmpDir)
	if got != "Ruby" {
		t.Errorf("expected 'Ruby', got %q", got)
	}
}

// TestDetectProjectType_Unknown verifies the behavior covered by detect project type unknown.
func TestDetectProjectType_Unknown(t *testing.T) {
	tmpDir := t.TempDir()
	// No project files.
	got := detectProjectType(tmpDir)
	if got != "Unknown" {
		t.Errorf("expected 'Unknown', got %q", got)
	}
}

// TestDetectProjectType_Priority verifies the behavior covered by detect project type priority.
func TestDetectProjectType_Priority(t *testing.T) {
	// Rust takes priority over Go when both exist.
	tmpDir := t.TempDir()
	os.WriteFile(filepath.Join(tmpDir, "Cargo.toml"), []byte("[package]"), 0644)
	os.WriteFile(filepath.Join(tmpDir, "go.mod"), []byte("module test\n"), 0644)
	got := detectProjectType(tmpDir)
	if got != "Rust" {
		t.Errorf("expected 'Rust' (priority over Go), got %q", got)
	}
}

// ─── fileExists ──────────────────────

func TestFileExists_True(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "file.txt")
	os.WriteFile(path, []byte("hello"), 0644)
	if !fileExists(path) {
		t.Error("expected file to exist")
	}
}

// TestFileExists_False verifies the behavior covered by file exists false.
func TestFileExists_False(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "nope.txt")
	if fileExists(path) {
		t.Error("expected file NOT to exist")
	}
}

// ─── listSessions ──────────────────────

func TestListSessions_NoSessions(t *testing.T) {
	tmpDir := t.TempDir()
	os.MkdirAll(filepath.Join(tmpDir, ".tastecode"), 0755)

	output := captureStdout(func() {
		listSessions(tmpDir)
	}, t)
	if !strings.Contains(output, "No sessions found") {
		t.Errorf("expected 'No sessions found', got: %s", output)
	}
}

// TestListSessions_WithSession verifies the behavior covered by list sessions with session.
func TestListSessions_WithSession(t *testing.T) {
	tmpDir := t.TempDir()
	sessDir := filepath.Join(tmpDir, ".tastecode")
	os.MkdirAll(sessDir, 0755)

	// Write a valid legacy-format session file.
	os.WriteFile(filepath.Join(sessDir, "session-abc123.jsonl"), []byte(validLegacySessionJSONL()), 0644)

	output := captureStdout(func() {
		listSessions(tmpDir)
	}, t)
	if !strings.Contains(output, "test-sess") {
		t.Errorf("expected session ID in output, got: %s", output)
	}
	if !strings.Contains(output, "total") {
		t.Errorf("expected 'total' in output, got: %s", output)
	}
}

// TestListSessions_ParseError verifies the behavior covered by list sessions parse error.
func TestListSessions_ParseError(t *testing.T) {
	tmpDir := t.TempDir()
	sessDir := filepath.Join(tmpDir, ".tastecode")
	os.MkdirAll(sessDir, 0755)

	// Write an invalid session file.
	os.WriteFile(filepath.Join(sessDir, "bad.jsonl"), []byte("not valid json"), 0644)

	output := captureStdout(func() {
		listSessions(tmpDir)
	}, t)
	if !strings.Contains(output, "parse error") {
		t.Errorf("expected 'parse error' in output, got: %s", output)
	}
}

// ─── handleInitCommand ──────────────────────

func TestHandleInitCommand_NewDir(t *testing.T) {
	tmpDir := t.TempDir()
	origWd, _ := os.Getwd()
	os.Chdir(tmpDir)
	defer os.Chdir(origWd)

	output := captureStdout(func() {
		handleInitCommand()
	}, t)

	// Check output contains expected sections.
	if !strings.Contains(output, "tastecode-go init") {
		t.Errorf("expected 'tastecode-go init' in output, got: %s", output)
	}
	if !strings.Contains(output, tmpDir) {
		t.Errorf("expected directory path in output, got: %s", output)
	}

	// Not a git repo.
	if !strings.Contains(output, "not a git repository") {
		t.Errorf("expected 'not a git repository' message, got: %s", output)
	}

	// No specific language detected — no "Project:" line anymore.

	// Should create .tastecode directory and settings.json.
	settingsPath := filepath.Join(tmpDir, ".tastecode", "settings.json")
	if !fileExists(settingsPath) {
		t.Error("expected .tastecode/settings.json to be created")
	} else {
		data, _ := os.ReadFile(settingsPath)
		if !strings.Contains(string(data), "defaultProvider") {
			t.Error("settings.json should contain defaultProvider")
		}
		if !strings.Contains(string(data), "\"vllm\"") || !strings.Contains(string(data), "\"zai\"") {
			t.Error("settings.json should register default vllm and zai providers")
		}
	}

	// Should create CLAUDE.md.
	claudeMDPath := filepath.Join(tmpDir, "CLAUDE.md")
	if !fileExists(claudeMDPath) {
		t.Error("expected CLAUDE.md to be created")
	} else {
		data, _ := os.ReadFile(claudeMDPath)
		if !strings.Contains(string(data), "CLAUDE.md") {
			t.Error("CLAUDE.md should contain its own name as header")
		}
		// New template has detected stack section instead of TODO placeholders.
		if !strings.Contains(string(data), "Detected stack") {
			t.Errorf("CLAUDE.md should have 'Detected stack' section, got: %s", string(data))
		}
	}

	// Should create .claude/skills directory.
	skillsDir := filepath.Join(tmpDir, ".claude", "skills")
	if _, err := os.Stat(skillsDir); os.IsNotExist(err) {
		t.Error("expected .claude/skills/ to be created")
	}

	// Should print completion message.
	if !strings.Contains(output, "Initialization complete") {
		t.Errorf("expected 'Initialization complete' in output, got: %s", output)
	}
}

// TestRunSkillsCommandListsAndShowsProjectSkills verifies the behavior covered by run skills
// command lists and shows project skills.
func TestRunSkillsCommandListsAndShowsProjectSkills(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", filepath.Join(tmpDir, "home"))
	t.Setenv("TASTECODE_CONFIG_HOME", filepath.Join(tmpDir, "config"))
	t.Setenv("CODEX_HOME", filepath.Join(tmpDir, "codex"))
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(tmpDir, "claude-config"))
	skillPath := filepath.Join(tmpDir, ".claude", "skills", "reviewer", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(skillPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(skillPath, []byte("---\nname: Reviewer\ndescription: Reviews code\n---\n\nReview instructions.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	origWd, _ := os.Getwd()
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(origWd)

	list := captureStdout(func() {
		if err := runSkillsCommand("list", cli.OutputText); err != nil {
			t.Fatalf("run skills list: %v", err)
		}
	}, t)
	if !strings.Contains(list, "Skills") || !strings.Contains(list, "Reviewer") {
		t.Fatalf("unexpected skills list:\n%s", list)
	}

	show := captureStdout(func() {
		if err := runSkillsCommand("show reviewer", cli.OutputText); err != nil {
			t.Fatalf("run skills show: %v", err)
		}
	}, t)
	if !strings.Contains(show, "Skill") || !strings.Contains(show, "Reviews code") {
		t.Fatalf("unexpected skills show:\n%s", show)
	}
}

// TestHandleInitCommand_InGitRepo verifies the behavior covered by handle init command in git repo.
func TestHandleInitCommand_InGitRepo(t *testing.T) {
	tmpDir := t.TempDir()
	origWd, _ := os.Getwd()
	os.Chdir(tmpDir)
	defer os.Chdir(origWd)

	// Create .git directory.
	os.MkdirAll(filepath.Join(tmpDir, ".git"), 0755)

	output := captureStdout(func() {
		handleInitCommand()
	}, t)

	if !strings.Contains(output, "Git root:") {
		t.Errorf("expected 'Git root:' in output for git repo, got: %s", output)
	}
	if strings.Contains(output, "not a git repository") {
		t.Errorf("should NOT contain 'not a git repository' when in git repo, got: %s", output)
	}
}

// TestHandleInitCommand_Idempotent verifies the behavior covered by handle init command idempotent.
func TestHandleInitCommand_Idempotent(t *testing.T) {
	tmpDir := t.TempDir()
	origWd, _ := os.Getwd()
	os.Chdir(tmpDir)
	defer os.Chdir(origWd)

	// First init.
	captureStdout(func() {
		handleInitCommand()
	}, t)

	settingsBefore, _ := os.ReadFile(filepath.Join(tmpDir, ".tastecode", "settings.json"))
	claudeMDBefore, _ := os.ReadFile(filepath.Join(tmpDir, "CLAUDE.md"))

	// Second init should skip existing files.
	output2 := captureStdout(func() {
		handleInitCommand()
	}, t)

	if !strings.Contains(output2, "Skipped") {
		t.Errorf("expected 'Skipped' on second init, got: %s", output2)
	}

	// Files should be unchanged.
	settingsAfter, _ := os.ReadFile(filepath.Join(tmpDir, ".tastecode", "settings.json"))
	if string(settingsBefore) != string(settingsAfter) {
		t.Error("settings.json should not change on second init")
	}

	claudeMDAfter, _ := os.ReadFile(filepath.Join(tmpDir, "CLAUDE.md"))
	if string(claudeMDBefore) != string(claudeMDAfter) {
		t.Error("CLAUDE.md should not change on second init")
	}
}

// TestHandleInitCommand_GoProject verifies the behavior covered by handle init command go project.
func TestHandleInitCommand_GoProject(t *testing.T) {
	tmpDir := t.TempDir()
	origWd, _ := os.Getwd()
	os.Chdir(tmpDir)
	defer os.Chdir(origWd)

	// Create go.mod to simulate a Go project.
	os.WriteFile(filepath.Join(tmpDir, "go.mod"), []byte("module myproject\ngo 1.22\n"), 0644)

	output := captureStdout(func() {
		handleInitCommand()
	}, t)

	if !strings.Contains(output, "Go") {
		t.Errorf("expected project type 'Go' in output, got: %s", output)
	}
}

// ─── runRepl ────────────────────────────

func writeReplConfig(t *testing.T, dir string, baseURL string) {
	t.Helper()
	t.Setenv("TASTECODE_CONFIG_HOME", filepath.Join(dir, "user", ".tastecode"))
	t.Setenv("TASTECODE_SESSION_PERSISTENCE_BACKEND", "jsonl")
	t.Setenv("TASTECODE_SESSION_PERSISTENCE_BADGER_PATH", "")
	t.Setenv("TASTECODE_SESSION_PERSISTENCE_SQLITE_PATH", filepath.Join(dir, ".tastecode", "sessions.sqlite"))
	tasteDir := filepath.Join(dir, ".tastecode")
	if err := os.MkdirAll(tasteDir, 0755); err != nil {
		t.Fatal(err)
	}
	settings := fmt.Sprintf(`{"model":"claude-sonnet-4-20250514","defaultProvider":"anthropic","auth":"api","oauthProvider":"","baseURL":%q,"providers":{"anthropic":{"type":"anthropic","baseURL":%q,"auth":"api","enabled":true}}}`, baseURL, baseURL)
	if err := os.WriteFile(filepath.Join(tasteDir, "settings.json"), []byte(settings), 0644); err != nil {
		t.Fatal(err)
	}
}

// withStdin implements the with stdin operation.
func withStdin(t *testing.T, input string, fn func()) {
	t.Helper()
	oldStdin := os.Stdin
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.WriteString(input); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	os.Stdin = r
	defer func() {
		os.Stdin = oldStdin
		r.Close()
	}()
	fn()
}

// replSessionFiles implements the repl session files operation.
func replSessionFiles(t *testing.T, dir string) []string {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(dir, ".tastecode", "sessions", "*", "*.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	return matches
}

// TestRunRepl_ExitPersistsManagedSession verifies the behavior covered by run repl exit
// persists managed session.
func TestRunRepl_ExitPersistsManagedSession(t *testing.T) {
	tmpDir := t.TempDir()
	origWd, _ := os.Getwd()
	os.Chdir(tmpDir)
	defer os.Chdir(origWd)

	writeReplConfig(t, tmpDir, "http://127.0.0.1:1")

	output := captureStdout(func() {
		withStdin(t, "/exit\n", func() {
			runRepl("", nil, config.PermissionWorkspaceWrite, "", "", false, "")
		})
	}, t)

	if !strings.Contains(output, "Connected: claude-sonnet-4-20250514 via anthropic") {
		t.Fatalf("expected connected line, got: %s", output)
	}
	if !strings.Contains(output, "Autosave:") {
		t.Fatalf("expected autosave path, got: %s", output)
	}
	files := replSessionFiles(t, tmpDir)
	if len(files) != 1 {
		t.Fatalf("expected one managed session file, got %d: %v", len(files), files)
	}
}

// TestRunRepl_HelpSlashCommandDoesNotCallProvider verifies the behavior covered by run repl
// help slash command does not call provider.
func TestRunRepl_HelpSlashCommandDoesNotCallProvider(t *testing.T) {
	tmpDir := t.TempDir()
	origWd, _ := os.Getwd()
	os.Chdir(tmpDir)
	defer os.Chdir(origWd)

	var calls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		t.Fatalf("provider should not be called for /help")
	}))
	defer server.Close()
	writeReplConfig(t, tmpDir, server.URL)

	output := captureStdout(func() {
		withStdin(t, "/help\n/exit\n", func() {
			runRepl("", nil, config.PermissionWorkspaceWrite, "", "", false, "")
		})
	}, t)

	if calls != 0 {
		t.Fatalf("provider calls = %d; want 0", calls)
	}
	if !strings.Contains(output, "Available commands:") {
		t.Fatalf("expected help output, got: %s", output)
	}
}

// TestRunRepl_UserPromptRunsConversationAndPersists verifies the behavior covered by run repl
// user prompt runs conversation and persists.
func TestRunRepl_UserPromptRunsConversationAndPersists(t *testing.T) {
	tmpDir := t.TempDir()
	origWd, _ := os.Getwd()
	os.Chdir(tmpDir)
	defer os.Chdir(origWd)

	var requestBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		requestBody = string(data)
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"type\":\"message_start\",\"message\":{\"id\":\"msg_1\",\"role\":\"assistant\",\"content\":[],\"model\":\"claude-sonnet-4-20250514\",\"usage\":{\"input_tokens\":5,\"output_tokens\":0}}}\n\n")
		fmt.Fprint(w, "data: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"assistant reply\"}}\n\n")
		fmt.Fprint(w, "data: {\"type\":\"message_stop\"}\n\n")
	}))
	defer server.Close()
	writeReplConfig(t, tmpDir, server.URL)

	output := captureStdout(func() {
		withStdin(t, "hello world from repl\n/exit\n", func() {
			runRepl("", nil, config.PermissionWorkspaceWrite, "", "", false, "")
		})
	}, t)

	if !strings.Contains(requestBody, "hello world from repl") {
		t.Fatalf("provider request did not preserve full prompt: %s", requestBody)
	}
	if !strings.Contains(output, "assistant reply") {
		t.Fatalf("expected assistant reply in output, got: %s", output)
	}
	files := replSessionFiles(t, tmpDir)
	if len(files) != 1 {
		t.Fatalf("expected one managed session file, got %d: %v", len(files), files)
	}
	data, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "hello world from repl") || !strings.Contains(string(data), "assistant reply") {
		t.Fatalf("session did not persist prompt and reply:\n%s", string(data))
	}
}

// TestLoadPromptRepositorySessionImportsLegacyIntoSQLite verifies the behavior covered by load
// prompt repository session imports legacy into sq lite.
func TestLoadPromptRepositorySessionImportsLegacyIntoSQLite(t *testing.T) {
	cwd := t.TempDir()
	configDir := filepath.Join(cwd, ".tastecode")
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		t.Fatalf("mkdir config dir: %v", err)
	}
	legacyPath := filepath.Join(configDir, "session.jsonl")
	if err := os.WriteFile(legacyPath, []byte(validLegacySessionJSONL()), 0o644); err != nil {
		t.Fatalf("write legacy prompt session: %v", err)
	}
	cfg := &config.RuntimeConfig{
		FeatureConfig: config.RuntimeFeatureConfig{
			SessionPersistence: config.SessionPersistenceConfig{
				Backend:    "sqlite",
				SQLitePath: ".tastecode/prompt.sqlite",
			},
		},
	}

	resolver, repo, loaded, source, err := loadPromptRepositorySession(context.Background(), cwd, configDir, cfg, "test-model")
	if err != nil {
		t.Fatalf("loadPromptRepositorySession: %v", err)
	}
	defer resolver.Close()
	if source != legacyPath {
		t.Fatalf("source = %q, want legacy path %q", source, legacyPath)
	}
	if loaded.Handle.Backend != persist.BackendSQLite {
		t.Fatalf("backend = %q, want sqlite", loaded.Handle.Backend)
	}
	if loaded.Session.SessionID != promptSessionID {
		t.Fatalf("session id = %q, want %q", loaded.Session.SessionID, promptSessionID)
	}
	if len(loaded.Session.Messages) != 1 || loaded.Session.Messages[0].TextContent() != "hello" {
		t.Fatalf("imported messages = %+v", loaded.Session.Messages)
	}
	reloaded, err := repo.Load(context.Background(), persist.SessionRef{ID: promptSessionID})
	if err != nil {
		t.Fatalf("Load prompt from repository: %v", err)
	}
	if got := reloaded.Session.Messages[0].TextContent(); got != "hello" {
		t.Fatalf("reloaded prompt text = %q, want hello", got)
	}
}

// ─── resumeSession ──────────────────────

func TestResumeSession_Text(t *testing.T) {
	tmpDir := t.TempDir()
	origWd, _ := os.Getwd()
	os.Chdir(tmpDir)
	defer os.Chdir(origWd)

	sessDir := filepath.Join(tmpDir, ".tastecode")
	os.MkdirAll(sessDir, 0755)
	aPath := filepath.Join(sessDir, "session-abc.jsonl")
	os.WriteFile(aPath, []byte(validLegacySessionJSONL()), 0644)

	output := captureStdout(func() {
		resumeSession(aPath, nil, 0) // absolute path
	}, t)

	if !strings.Contains(output, "Restored session from") {
		t.Errorf("expected 'Restored session from' in output, got: %s", output)
	}
}

// TestResumeSession_JSON verifies the behavior covered by resume session json.
func TestResumeSession_JSON(t *testing.T) {
	tmpDir := t.TempDir()
	origWd, _ := os.Getwd()
	os.Chdir(tmpDir)
	defer os.Chdir(origWd)

	sessDir := filepath.Join(tmpDir, ".tastecode")
	os.MkdirAll(sessDir, 0755)
	aPath := filepath.Join(sessDir, "session-xyz.jsonl")
	os.WriteFile(aPath, []byte(validLegacySessionJSONL()), 0644)

	output := captureStdout(func() {
		resumeSession(aPath, nil, 1) // JSON format
	}, t)

	if !strings.Contains(output, `"kind":"restored"`) {
		t.Errorf("expected 'kind:restored' in JSON output, got: %s", output)
	}
	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(strings.TrimSpace(output)), &parsed); err != nil {
		t.Fatalf("output is not valid JSON: %v\n%s", err, output)
	}
}

// TestResumeSession_Latest verifies the behavior covered by resume session latest.
func TestResumeSession_Latest(t *testing.T) {
	tmpDir := t.TempDir()
	origWd, _ := os.Getwd()
	os.Chdir(tmpDir)
	defer os.Chdir(origWd)

	sessDir := filepath.Join(tmpDir, ".tastecode")
	os.MkdirAll(sessDir, 0755)
	os.WriteFile(filepath.Join(sessDir, "session-latest.jsonl"), []byte(validLegacySessionJSONL()), 0644)

	output := captureStdout(func() {
		resumeSession("latest", nil, 0)
	}, t)

	if !strings.Contains(output, "Restored session from") {
		t.Errorf("expected 'Restored session from' in output, got: %s", output)
	}
}

// TestResumeSession_Last verifies the behavior covered by resume session last.
func TestResumeSession_Last(t *testing.T) {
	tmpDir := t.TempDir()
	origWd, _ := os.Getwd()
	os.Chdir(tmpDir)
	defer os.Chdir(origWd)

	sessDir := filepath.Join(tmpDir, ".tastecode")
	os.MkdirAll(sessDir, 0755)
	os.WriteFile(filepath.Join(sessDir, "session-last.jsonl"), []byte(validLegacySessionJSONL()), 0644)

	output := captureStdout(func() {
		resumeSession("last", nil, 0)
	}, t)

	if !strings.Contains(output, "Restored session from") {
		t.Errorf("expected 'Restored session from' in output, got: %s", output)
	}
}

// TestResumeSession_WithCommands verifies the behavior covered by resume session with commands.
func TestResumeSession_WithCommands(t *testing.T) {
	tmpDir := t.TempDir()
	origWd, _ := os.Getwd()
	os.Chdir(tmpDir)
	defer os.Chdir(origWd)

	sessDir := filepath.Join(tmpDir, ".tastecode")
	os.MkdirAll(sessDir, 0755)
	aPath := filepath.Join(sessDir, "session.jsonl")
	os.WriteFile(aPath, []byte(validLegacySessionJSONL()), 0644)

	output := captureStdout(func() {
		resumeSession(aPath, []string{"/status", "/diff"}, 0)
	}, t)

	if !strings.Contains(output, "Would execute: /status") {
		t.Errorf("expected 'Would execute: /status' in output, got: %s", output)
	}
	if !strings.Contains(output, "Would execute: /diff") {
		t.Errorf("expected 'Would execute: /diff' in output, got: %s", output)
	}
}

// TestResumeSession_LoadsSQLiteConfiguredSessionByID verifies the behavior covered by resume
// session loads sq lite configured session by id.
func TestResumeSession_LoadsSQLiteConfiguredSessionByID(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("TASTECODE_CONFIG_HOME", filepath.Join(t.TempDir(), ".tastecode"))
	t.Setenv("TASTECODE_SESSION_PERSISTENCE_BACKEND", "")
	t.Setenv("TASTECODE_SESSION_PERSISTENCE_BADGER_PATH", "")
	t.Setenv("TASTECODE_SESSION_PERSISTENCE_SQLITE_PATH", "")
	origWd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(origWd)
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(cwd, ".tastecode"), 0o755); err != nil {
		t.Fatalf("mkdir .tastecode: %v", err)
	}
	settings := `{"sessionPersistence":{"backend":"sqlite","sqlitePath":".tastecode/sessions.sqlite"}}`
	if err := os.WriteFile(filepath.Join(cwd, ".tastecode", "settings.json"), []byte(settings), 0o644); err != nil {
		t.Fatalf("write settings: %v", err)
	}
	repo, err := sqliterepo.Open(filepath.Join(cwd, ".tastecode", "sessions.sqlite"), cwd)
	if err != nil {
		t.Fatalf("sqlite Open: %v", err)
	}
	created, err := repo.Create(context.Background(), persist.CreateSessionRequest{WorkspaceRoot: cwd, SessionID: "sqlite-resume"})
	if err != nil {
		t.Fatalf("Create SQLite: %v", err)
	}
	if err := repo.AppendMessage(context.Background(), created.Handle, types.NewUserText("resume from sqlite")); err != nil {
		t.Fatalf("AppendMessage: %v", err)
	}
	if err := repo.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	output := captureStdout(func() {
		resumeSession("sqlite-resume", nil, cli.OutputJSON)
	}, t)
	if !strings.Contains(output, `"kind":"restored"`) || !strings.Contains(output, `"backend":"sqlite"`) || !strings.Contains(output, `"session_id":"sqlite-resume"`) {
		t.Fatalf("unexpected resume output: %s", output)
	}
}

// ─── exportSession ──────────────────────

func TestExportSession_TextToStdout(t *testing.T) {
	tmpDir := t.TempDir()
	origWd, _ := os.Getwd()
	os.Chdir(tmpDir)
	defer os.Chdir(origWd)

	sessDir := filepath.Join(tmpDir, ".tastecode")
	os.MkdirAll(sessDir, 0755)
	sessionData := validLegacySessionJSONL()
	os.WriteFile(filepath.Join(sessDir, "session-export.jsonl"), []byte(sessionData), 0644)

	output := captureStdout(func() {
		exportSession("session-export.jsonl", "", 0) // text to stdout
	}, t)

	if !strings.Contains(output, "# Conversation Export") {
		t.Errorf("expected markdown header in output, got: %s", output)
	}
	if !strings.Contains(output, "1. User") {
		t.Errorf("expected '1. User' in export, got: %s", output)
	}
	if !strings.Contains(output, "hello") {
		t.Errorf("expected message text in export, got: %s", output)
	}
}

// TestExportSession_ToFile verifies the behavior covered by export session to file.
func TestExportSession_ToFile(t *testing.T) {
	tmpDir := t.TempDir()
	origWd, _ := os.Getwd()
	os.Chdir(tmpDir)
	defer os.Chdir(origWd)

	sessDir := filepath.Join(tmpDir, ".tastecode")
	os.MkdirAll(sessDir, 0755)
	sessionData := validLegacySessionJSONL()
	os.WriteFile(filepath.Join(sessDir, "session-file.jsonl"), []byte(sessionData), 0644)

	outputPath := filepath.Join(tmpDir, "export.md")
	output := captureStdout(func() {
		exportSession("session-file.jsonl", outputPath, 0) // text to file
	}, t)

	if !strings.Contains(output, "Export") {
		t.Errorf("expected 'Export' header in output, got: %s", output)
	}
	if !strings.Contains(output, "wrote markdown transcript") {
		t.Errorf("expected 'wrote markdown transcript', got: %s", output)
	}

	// Verify the file was written.
	data, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatalf("export file not found: %v", err)
	}
	if !strings.Contains(string(data), "# Conversation Export") {
		t.Errorf("expected markdown header in exported file, got: %s", string(data))
	}
	if !strings.Contains(string(data), "hello") {
		t.Errorf("expected message text in exported file, got: %s", string(data))
	}
}

// TestExportSession_JSONToFile verifies the behavior covered by export session json to file.
func TestExportSession_JSONToFile(t *testing.T) {
	tmpDir := t.TempDir()
	origWd, _ := os.Getwd()
	os.Chdir(tmpDir)
	defer os.Chdir(origWd)

	sessDir := filepath.Join(tmpDir, ".tastecode")
	os.MkdirAll(sessDir, 0755)
	sessionData := validLegacySessionJSONL()
	os.WriteFile(filepath.Join(sessDir, "session-json.jsonl"), []byte(sessionData), 0644)

	outputPath := filepath.Join(tmpDir, "export-json.md")
	output := captureStdout(func() {
		exportSession("session-json.jsonl", outputPath, 1) // JSON to file
	}, t)

	if !strings.Contains(output, `"kind":"export"`) {
		t.Errorf("expected 'kind:export' in JSON output, got: %s", output)
	}
	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(strings.TrimSpace(output)), &parsed); err != nil {
		t.Fatalf("output is not valid JSON: %v\n%s", err, output)
	}
}

// TestExportSession_JSONToStdout verifies the behavior covered by export session json to stdout.
func TestExportSession_JSONToStdout(t *testing.T) {
	tmpDir := t.TempDir()
	origWd, _ := os.Getwd()
	os.Chdir(tmpDir)
	defer os.Chdir(origWd)

	sessDir := filepath.Join(tmpDir, ".tastecode")
	os.MkdirAll(sessDir, 0755)
	sessionData := validLegacySessionJSONL()
	os.WriteFile(filepath.Join(sessDir, "session-stdout.jsonl"), []byte(sessionData), 0644)

	output := captureStdout(func() {
		exportSession("session-stdout.jsonl", "", 1) // JSON to stdout
	}, t)

	if !strings.Contains(output, `"kind":"export"`) {
		t.Errorf("expected 'kind:export' in JSON output, got: %s", output)
	}
	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(strings.TrimSpace(output)), &parsed); err != nil {
		t.Fatalf("output is not valid JSON: %v\n%s", err, output)
	}
	// Should include markdown field when stdout.
	if _, ok := parsed["markdown"]; !ok {
		t.Error("expected 'markdown' field in JSON stdout export")
	}
}

// TestExportSession_ToolUseInExport verifies the behavior covered by export session tool use
// in export.
func TestExportSession_ToolUseInExport(t *testing.T) {
	tmpDir := t.TempDir()
	origWd, _ := os.Getwd()
	os.Chdir(tmpDir)
	defer os.Chdir(origWd)

	sessDir := filepath.Join(tmpDir, ".tastecode")
	os.MkdirAll(sessDir, 0755)
	// Create a session with tool_use and tool_result blocks.
	sessionData := strings.Join([]string{
		`{"session_id":"tool-sess","version":1,"created_at_ms":1000,"updated_at_ms":2000,"messages":[{"role":"assistant","blocks":[{"type":"tool_use","text":"","tool_name":"bash","tool_use_id":"tu-123"}]},{"role":"user","blocks":[{"type":"tool_result","text":"ok","tool_name":"bash","tool_use_id":"tu-123"}]}]}`, "\n",
	}, "")
	os.WriteFile(filepath.Join(sessDir, "session-tool.jsonl"), []byte(sessionData), 0644)

	output := captureStdout(func() {
		exportSession("session-tool.jsonl", "", 0)
	}, t)

	if !strings.Contains(output, "**Tool call**") {
		t.Errorf("expected 'Tool call' in export for tool_use block, got: %s", output)
	}
	if !strings.Contains(output, "bash") {
		t.Errorf("expected 'bash' in export for tool name, got: %s", output)
	}
	if !strings.Contains(output, "**Tool result**") {
		t.Errorf("expected 'Tool result' in export for tool_result block, got: %s", output)
	}
}

// TestExportSession_ToolResultError verifies the behavior covered by export session tool result error.
func TestExportSession_ToolResultError(t *testing.T) {
	tmpDir := t.TempDir()
	origWd, _ := os.Getwd()
	os.Chdir(tmpDir)
	defer os.Chdir(origWd)

	sessDir := filepath.Join(tmpDir, ".tastecode")
	os.MkdirAll(sessDir, 0755)
	// Create a session with an error tool_result.
	sessionData := `{"session_id":"error-sess","version":1,"created_at_ms":1000,"updated_at_ms":2000,"messages":[{"role":"user","blocks":[{"type":"tool_result","text":"error msg","is_error":true,"tool_name":"read_file","tool_use_id":"tu-456"}]}]}`
	os.WriteFile(filepath.Join(sessDir, "session-error.jsonl"), []byte(sessionData), 0644)

	output := captureStdout(func() {
		exportSession("session-error.jsonl", "", 0)
	}, t)

	if !strings.Contains(output, "error") || strings.Contains(output, "ok") {
		t.Errorf("expected 'error' status for error tool_result, got: %s", output)
	}
}

// TestExportSession_ExportLatest verifies the behavior covered by export session export latest.
func TestExportSession_ExportLatest(t *testing.T) {
	tmpDir := t.TempDir()
	origWd, _ := os.Getwd()
	os.Chdir(tmpDir)
	defer os.Chdir(origWd)

	sessDir := filepath.Join(tmpDir, ".tastecode")
	os.MkdirAll(sessDir, 0755)
	sessionData := validLegacySessionJSONL()
	os.WriteFile(filepath.Join(sessDir, "session-latest.jsonl"), []byte(sessionData), 0644)

	output := captureStdout(func() {
		exportSession("latest", "", 0)
	}, t)

	if !strings.Contains(output, "# Conversation Export") {
		t.Errorf("expected markdown header when exporting 'latest', got: %s", output)
	}
	if !strings.Contains(output, "hello") {
		t.Errorf("expected message text in latest export, got: %s", output)
	}
}

// TestExportSession_ExportLast verifies the behavior covered by export session export last.
func TestExportSession_ExportLast(t *testing.T) {
	tmpDir := t.TempDir()
	origWd, _ := os.Getwd()
	os.Chdir(tmpDir)
	defer os.Chdir(origWd)

	sessDir := filepath.Join(tmpDir, ".tastecode")
	os.MkdirAll(sessDir, 0755)
	sessionData := validLegacySessionJSONL()
	os.WriteFile(filepath.Join(sessDir, "session-last.jsonl"), []byte(sessionData), 0644)

	output := captureStdout(func() {
		exportSession("last", "", 0)
	}, t)

	if !strings.Contains(output, "# Conversation Export") {
		t.Errorf("expected markdown header when exporting 'last', got: %s", output)
	}
}

// TestExportSession_ExportsSQLiteSessionAsJSONL verifies the behavior covered by export
// session exports sq lite session as jsonl.
func TestExportSession_ExportsSQLiteSessionAsJSONL(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("TASTECODE_CONFIG_HOME", filepath.Join(t.TempDir(), ".tastecode"))
	t.Setenv("TASTECODE_SESSION_PERSISTENCE_BACKEND", "")
	t.Setenv("TASTECODE_SESSION_PERSISTENCE_BADGER_PATH", "")
	t.Setenv("TASTECODE_SESSION_PERSISTENCE_SQLITE_PATH", "")
	origWd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(origWd)
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(cwd, ".tastecode"), 0o755); err != nil {
		t.Fatalf("mkdir .tastecode: %v", err)
	}
	settings := `{"sessionPersistence":{"backend":"sqlite","sqlitePath":".tastecode/sessions.sqlite"}}`
	if err := os.WriteFile(filepath.Join(cwd, ".tastecode", "settings.json"), []byte(settings), 0o644); err != nil {
		t.Fatalf("write settings: %v", err)
	}
	repo, err := sqliterepo.Open(filepath.Join(cwd, ".tastecode", "sessions.sqlite"), cwd)
	if err != nil {
		t.Fatalf("sqlite Open: %v", err)
	}
	created, err := repo.Create(context.Background(), persist.CreateSessionRequest{WorkspaceRoot: cwd, SessionID: "sqlite-export"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := repo.AppendMessage(context.Background(), created.Handle, types.NewUserText("from sqlite export")); err != nil {
		t.Fatalf("AppendMessage: %v", err)
	}
	if err := repo.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	outputPath := filepath.Join(cwd, "sqlite-export.jsonl")
	output := captureStdout(func() {
		exportSession("sqlite-export", outputPath, cli.OutputText)
	}, t)
	if !strings.Contains(output, "wrote jsonl transcript") {
		t.Fatalf("output = %s", output)
	}
	data, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatalf("read export: %v", err)
	}
	if !strings.Contains(string(data), `"type":"session_meta"`) || !strings.Contains(string(data), "from sqlite export") {
		t.Fatalf("unexpected jsonl export:\n%s", data)
	}
}

// TestSessionPersistenceCommandMigratesJSONLToSQLite verifies the behavior covered by session
// persistence command migrates jsonl to sq lite.
func TestSessionPersistenceCommandMigratesJSONLToSQLite(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("TASTECODE_CONFIG_HOME", filepath.Join(t.TempDir(), ".tastecode"))
	origWd, _ := os.Getwd()
	os.Chdir(tmpDir)
	defer os.Chdir(origWd)
	cwd, _ := os.Getwd()
	jsonlRepo, err := jsonlrepo.FromCwd(cwd)
	if err != nil {
		t.Fatalf("jsonl FromCwd: %v", err)
	}
	created, err := jsonlRepo.Create(context.Background(), persist.CreateSessionRequest{WorkspaceRoot: cwd, SessionID: "migrate-me"})
	if err != nil {
		t.Fatalf("Create JSONL: %v", err)
	}
	if err := jsonlRepo.AppendMessage(context.Background(), created.Handle, types.NewUserText("migrate this")); err != nil {
		t.Fatalf("Append JSONL: %v", err)
	}
	sqlitePath := filepath.Join(cwd, ".tastecode", "migrated.sqlite")
	output := captureStdout(func() {
		if err := runSessionPersistenceCommand([]string{"migrate", "--sqlite-path", sqlitePath}, cli.OutputJSON); err != nil {
			t.Fatalf("runSessionPersistenceCommand: %v", err)
		}
	}, t)
	if !strings.Contains(output, `"kind":"session_migration"`) || !strings.Contains(output, `"imported":1`) {
		t.Fatalf("unexpected migrate output: %s", output)
	}
	sqliteRepo, err := sqliterepo.Open(sqlitePath, cwd)
	if err != nil {
		t.Fatalf("sqlite Open: %v", err)
	}
	defer sqliteRepo.Close()
	loaded, err := sqliteRepo.Load(context.Background(), persist.SessionRef{ID: "migrate-me"})
	if err != nil {
		t.Fatalf("Load migrated: %v", err)
	}
	if got := loaded.Session.Messages[0].TextContent(); got != "migrate this" {
		t.Fatalf("migrated text = %q", got)
	}
}

// TestSessionPersistenceCommandRestoresSQLiteToJSONL verifies the behavior covered by session
// persistence command restores sq lite to jsonl.
func TestSessionPersistenceCommandRestoresSQLiteToJSONL(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("TASTECODE_CONFIG_HOME", filepath.Join(t.TempDir(), ".tastecode"))
	origWd, _ := os.Getwd()
	os.Chdir(tmpDir)
	defer os.Chdir(origWd)
	cwd, _ := os.Getwd()
	sqlitePath := filepath.Join(cwd, ".tastecode", "sessions.sqlite")
	sqliteRepo, err := sqliterepo.Open(sqlitePath, cwd)
	if err != nil {
		t.Fatalf("sqlite Open: %v", err)
	}
	created, err := sqliteRepo.Create(context.Background(), persist.CreateSessionRequest{WorkspaceRoot: cwd, SessionID: "restore-me"})
	if err != nil {
		t.Fatalf("Create SQLite: %v", err)
	}
	if err := sqliteRepo.AppendMessage(context.Background(), created.Handle, types.NewUserText("restore this")); err != nil {
		t.Fatalf("AppendMessage: %v", err)
	}
	if err := sqliteRepo.AppendPrompt(context.Background(), created.Handle, sessionpkg.SessionPromptEntry{TimestampMS: 1234, Text: "restore prompt"}); err != nil {
		t.Fatalf("AppendPrompt: %v", err)
	}
	if err := sqliteRepo.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	output := captureStdout(func() {
		if err := runSessionPersistenceCommand([]string{"restore-jsonl", "--sqlite-path", sqlitePath}, cli.OutputJSON); err != nil {
			t.Fatalf("runSessionPersistenceCommand: %v", err)
		}
	}, t)
	if !strings.Contains(output, `"kind":"session_restore_jsonl"`) || !strings.Contains(output, `"imported":1`) {
		t.Fatalf("unexpected restore output: %s", output)
	}
	jsonlRepo, err := jsonlrepo.FromCwd(cwd)
	if err != nil {
		t.Fatalf("jsonl FromCwd: %v", err)
	}
	loaded, err := jsonlRepo.Load(context.Background(), persist.SessionRef{ID: "restore-me"})
	if err != nil {
		t.Fatalf("Load restored JSONL: %v", err)
	}
	if got := loaded.Session.Messages[0].TextContent(); got != "restore this" {
		t.Fatalf("restored text = %q", got)
	}
	if len(loaded.Session.PromptHistory) != 1 || loaded.Session.PromptHistory[0].Text != "restore prompt" {
		t.Fatalf("restored prompt history = %+v", loaded.Session.PromptHistory)
	}
}

// ─── handleSessionCommand ──────────────────────

func TestHandleSessionCommand_NoArgs(t *testing.T) {
	origWd, _ := os.Getwd()
	tmpDir := t.TempDir()
	os.Chdir(tmpDir)
	defer os.Chdir(origWd)

	// Create .tastecode so findConfigDir() returns it.
	os.MkdirAll(filepath.Join(tmpDir, ".tastecode"), 0755)

	savedArgs := os.Args
	os.Args = []string{"tastecode-go", "session"}
	defer func() { os.Args = savedArgs }()

	output := captureStdout(func() {
		handleSessionCommand()
	}, t)

	if !strings.Contains(output, "Usage:") || !strings.Contains(output, "list|load") {
		t.Errorf("expected usage message, got: %s", output)
	}
}

// TestHandleSessionCommand_UnknownSubcommand verifies the behavior covered by handle session
// command unknown subcommand.
func TestHandleSessionCommand_UnknownSubcommand(t *testing.T) {
	savedArgs := os.Args
	os.Args = []string{"tastecode-go", "session", "delete"}
	defer func() { os.Args = savedArgs }()

	output := captureStdout(func() {
		handleSessionCommand()
	}, t)

	if !strings.Contains(output, "Unknown session command") || !strings.Contains(output, "'list'") {
		t.Errorf("expected unknown-session-command message, got: %s", output)
	}
}

// TestHandleSessionCommand_List_NoSessions verifies the behavior covered by handle session
// command list no sessions.
func TestHandleSessionCommand_List_NoSessions(t *testing.T) {
	origWd, _ := os.Getwd()
	tmpDir := t.TempDir()
	os.Chdir(tmpDir)
	defer os.Chdir(origWd)

	// Create .tastecode — findConfigDir returns it.
	sessDir := filepath.Join(tmpDir, ".tastecode")
	os.MkdirAll(sessDir, 0755)
	// listSessions looks in configDir/.tastecode which = tmpDir/.tastecode/.tastecode — doesn't exist.

	savedArgs := os.Args
	os.Args = []string{"tastecode-go", "session", "list"}
	defer func() { os.Args = savedArgs }()

	output := captureStdout(func() {
		handleSessionCommand()
	}, t)

	if !strings.Contains(output, "No sessions found") {
		t.Errorf("expected 'No sessions found', got: %s", output)
	}
}

// TestHandleSessionCommand_Load_AbsolutePath verifies the behavior covered by handle session
// command load absolute path.
func TestHandleSessionCommand_Load_AbsolutePath(t *testing.T) {
	savedArgs := os.Args
	tmpDir := t.TempDir()
	aPath := filepath.Join(tmpDir, "my-session.jsonl")
	os.WriteFile(aPath, []byte(validLegacySessionJSONL()), 0644)

	os.Args = []string{"tastecode-go", "session", "load", aPath}
	defer func() { os.Args = savedArgs }()

	output := captureStdout(func() {
		handleSessionCommand()
	}, t)

	if !strings.Contains(output, "Session: test-sess") {
		t.Errorf("expected session info in output, got: %s", output)
	}
}

// TestHandleSessionCommand_List_WithSessions verifies the behavior covered by handle session
// command list with sessions.
func TestHandleSessionCommand_List_WithSessions(t *testing.T) {
	origWd, _ := os.Getwd()
	tmpDir := t.TempDir()
	os.Chdir(tmpDir)
	defer os.Chdir(origWd)

	// Create .tastecode and then a nested .tastecode directory for sessions.
	sessDir := filepath.Join(tmpDir, ".tastecode", ".tastecode")
	os.MkdirAll(sessDir, 0755)
	os.WriteFile(filepath.Join(sessDir, "session-abc.jsonl"), []byte(validLegacySessionJSONL()), 0644)

	savedArgs := os.Args
	os.Args = []string{"tastecode-go", "session", "list"}
	defer func() { os.Args = savedArgs }()

	output := captureStdout(func() {
		handleSessionCommand()
	}, t)

	if !strings.Contains(output, "test-sess") {
		t.Errorf("expected session ID in list output, got: %s", output)
	}
}

// ─── handleConfigCommand ──────────────────────

func TestHandleConfigCommand_Default(t *testing.T) {
	origWd, _ := os.Getwd()
	tmpDir := t.TempDir()
	t.Setenv("TASTECODE_CONFIG_HOME", filepath.Join(t.TempDir(), ".tastecode"))
	t.Setenv("OPENAI_BASE_URL", "")
	os.Chdir(tmpDir)
	defer os.Chdir(origWd)

	settingsDir := filepath.Join(tmpDir, ".tastecode")
	os.MkdirAll(settingsDir, 0755)
	settingsData := `{"defaultProvider":"anthropic","model":"claude-sonnet-4-6"}`
	os.WriteFile(filepath.Join(settingsDir, "settings.json"), []byte(settingsData), 0644)

	output := captureStdout(func() {
		handleConfigCommand()
	}, t)

	if !strings.Contains(output, "Provider:") || !strings.Contains(output, "anthropic") {
		t.Errorf("expected provider in config output, got: %s", output)
	}
	if !strings.Contains(output, "Model:") || !strings.Contains(output, "claude-sonnet-4-6") {
		t.Errorf("expected model in config output, got: %s", output)
	}
	if !strings.Contains(output, "Configuration is valid") {
		t.Errorf("expected validation success message, got: %s", output)
	}
}

// TestHandleConfigCommand_NoSettings verifies the behavior covered by handle config command no
// settings.
func TestHandleConfigCommand_NoSettings(t *testing.T) {
	origWd, _ := os.Getwd()
	tmpDir := t.TempDir()
	t.Setenv("TASTECODE_CONFIG_HOME", filepath.Join(t.TempDir(), ".tastecode"))
	os.Chdir(tmpDir)
	defer os.Chdir(origWd)

	// Create .tastecode without settings.json — LoadFromDir should use defaults.
	sessDir := filepath.Join(tmpDir, ".tastecode")
	os.MkdirAll(sessDir, 0755)

	output := captureStdout(func() {
		handleConfigCommand()
	}, t)

	if !strings.Contains(output, "Provider:") {
		t.Errorf("expected provider section in config output, got: %s", output)
	}
	if !strings.Contains(output, "Threshold:") || !strings.Contains(output, "tokens") {
		t.Errorf("expected threshold in config output, got: %s", output)
	}
	if !strings.Contains(output, "Configuration is valid") {
		t.Errorf("expected validation success message, got: %s", output)
	}
}

// TestHandleConfigCommand_WithBaseURL verifies the behavior covered by handle config command
// with base url.
func TestHandleConfigCommand_WithBaseURL(t *testing.T) {
	origWd, _ := os.Getwd()
	tmpDir := t.TempDir()
	t.Setenv("TASTECODE_CONFIG_HOME", filepath.Join(t.TempDir(), ".tastecode"))
	t.Setenv("OPENAI_BASE_URL", "")
	os.Chdir(tmpDir)
	defer os.Chdir(origWd)

	settingsDir := filepath.Join(tmpDir, ".tastecode")
	os.MkdirAll(settingsDir, 0755)
	settingsData := `{"defaultProvider":"openai","baseURL":"https://api.example.com/v1"}`
	os.WriteFile(filepath.Join(settingsDir, "settings.json"), []byte(settingsData), 0644)

	output := captureStdout(func() {
		handleConfigCommand()
	}, t)

	if !strings.Contains(output, "openai") {
		t.Errorf("expected 'openai' provider in output, got: %s", output)
	}
	if !strings.Contains(output, "Base URL:") || !strings.Contains(output, "https://api.example.com/v1") {
		t.Errorf("expected base URL in config output, got: %s", output)
	}
}

// ─── handleInitCommand JSON format ──────────────

func TestHandleInitCommand_JSONFormat(t *testing.T) {
	tmpDir := t.TempDir()
	origWd, _ := os.Getwd()
	os.Chdir(tmpDir)
	defer os.Chdir(origWd)

	output := captureStdout(func() {
		handleInitCommand()
	}, t)

	// Text format (default) — verify it's NOT JSON.
	if strings.Contains(output, `"kind":"init"`) {
		t.Errorf("text mode should not produce JSON output, got: %s", output)
	}
	if !strings.Contains(output, "tastecode-go init") {
		t.Errorf("expected 'tastecode-go init' in text output, got: %s", output)
	}
}

// ─── captureStdout helper ──────────────────────

func captureStdout(fn func(), t *testing.T) string {
	t.Helper()

	tmpFile, err := os.CreateTemp("", "stdout-*.txt")
	if err != nil {
		t.Fatalf("failed to create temp file: %v", err)
	}
	defer os.Remove(tmpFile.Name())

	origStdout := os.Stdout
	os.Stdout = tmpFile
	fn()
	os.Stdout = origStdout

	tmpFile.Close()
	data, err := os.ReadFile(tmpFile.Name())
	if err != nil {
		t.Fatalf("failed to read captured output: %v", err)
	}
	return string(data)
}

// TestDoctorMCPCommandChecksTreatsCloudflareHTTPAsRemoteEndpoint verifies the behavior covered
// by doctor mcp command checks treats cloudflare http as remote endpoint.
func TestDoctorMCPCommandChecksTreatsCloudflareHTTPAsRemoteEndpoint(t *testing.T) {
	t.Setenv("CLOUDFLARE_API_TOKEN", "")
	helpers := `printf '{"Authorization":"Bearer %s"}' "$CLOUDFLARE_API_TOKEN"`
	collection := config.McpConfigCollection{Servers: map[string]config.ScopedMcpServerConfig{
		"cloudflare-docs": {
			Scope: config.ConfigSourceUser,
			Config: config.McpRemoteServerConfig{
				Transport: "http",
				URL:       "https://docs.mcp.cloudflare.com/mcp",
			},
		},
		"cloudflare-bindings": {
			Scope: config.ConfigSourceUser,
			Config: config.McpRemoteServerConfig{
				Transport:     "http",
				URL:           "https://bindings.mcp.cloudflare.com/mcp",
				HeadersHelper: &helpers,
			},
		},
	}}

	checks := doctorMCPCommandChecks(collection)
	if len(checks) != 2 {
		t.Fatalf("checks len = %d, want 2: %+v", len(checks), checks)
	}
	for _, check := range checks {
		if check.Status != "ok" {
			t.Fatalf("%s status = %q, want ok (%s)", check.Name, check.Status, check.Message)
		}
		if !strings.Contains(check.Message, "remote http endpoint https://") {
			t.Fatalf("%s message = %q, want remote http endpoint", check.Name, check.Message)
		}
		if strings.Contains(check.Message, "stdio command is empty") || strings.Contains(check.Message, "command \"\" not found") {
			t.Fatalf("%s should not be treated as stdio: %q", check.Name, check.Message)
		}
	}
	var sawTokenHint bool
	for _, check := range checks {
		if check.Name == "mcp:cloudflare-bindings" && strings.Contains(check.Message, "CLOUDFLARE_API_TOKEN") {
			sawTokenHint = true
		}
	}
	if !sawTokenHint {
		t.Fatalf("expected authenticated Cloudflare server to include CLOUDFLARE_API_TOKEN hint: %+v", checks)
	}
}

// TestGatewayCommandRecognized verifies the behavior covered by gateway command recognized.
func TestGatewayCommandRecognized(t *testing.T) {
	args := []string{"tastecode", "gateway", "--addr", "127.0.0.1:0"}
	mode, addr := classifyGatewayCommandForTest(args)
	if mode != "gateway" {
		t.Fatalf("mode = %q", mode)
	}
	if addr != "127.0.0.1:0" {
		t.Fatalf("addr = %q", addr)
	}
}

// TestNewGatewayAutoByTasteervice verifies the behavior covered by new gateway AutoByTaste service.
func TestNewGatewayAutoByTasteervice(t *testing.T) {
	repo := gatewaypkg.NewMemoryRepository()
	now := time.Unix(1700000000, 0).UTC()
	audit := gatewaypkg.NewAuditService(repo, func() time.Time { return now }, 0)
	service := newGatewayAutoByTasteervice(repo, audit, func() time.Time { return now })
	if service == nil {
		t.Fatalf("expected AutoByTaste service")
	}
}

// TestMonitorAgentConfigFromFeatureConfig verifies the behavior covered by monitor agent
// config from feature config.
func TestMonitorAgentConfigFromFeatureConfig(t *testing.T) {
	feature := config.RuntimeFeatureConfig{
		Monitor: config.MonitorConfig{
			Enabled:            true,
			CoordinatorURL:     "ws://127.0.0.1:8775/admin/monitor/v1/runtime-stream",
			Token:              "secret",
			RuntimeID:          "runtime-1",
			Name:               "Runtime One",
			Labels:             map[string]string{"team": "ops"},
			SnapshotIntervalMS: 2500,
		},
	}
	agentCfg, ok := monitorAgentConfigFromFeature(feature, "/tmp/work", "anthropic", "claude")
	if !ok {
		t.Fatal("ok = false")
	}
	if agentCfg.CoordinatorURL == "" || agentCfg.Token != "secret" || agentCfg.RuntimeID != "runtime-1" || agentCfg.Name != "Runtime One" || agentCfg.Workspace != "/tmp/work" || agentCfg.Provider != "anthropic" || agentCfg.Model != "claude" || agentCfg.SnapshotInterval != 2500*time.Millisecond || agentCfg.Labels["team"] != "ops" {
		t.Fatalf("agentCfg = %+v", agentCfg)
	}
}

// TestMonitorAgentConfigDisabledWhenIncomplete verifies the behavior covered by monitor agent
// config disabled when incomplete.
func TestMonitorAgentConfigDisabledWhenIncomplete(t *testing.T) {
	feature := config.RuntimeFeatureConfig{Monitor: config.MonitorConfig{Enabled: true, Token: "secret"}}
	_, ok := monitorAgentConfigFromFeature(feature, "/tmp/work", "anthropic", "claude")
	if ok {
		t.Fatal("ok = true, want false without coordinator URL")
	}
}

// TestStartTailnetMonitorServerServesCoordinatorHandler verifies the behavior covered by start
// tailnet monitor server serves coordinator handler.
func TestStartTailnetMonitorServerServesCoordinatorHandler(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	addrCh := make(chan string, 1)
	called := make(chan struct{})
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/admin/monitor" {
			t.Fatalf("path = %q", r.URL.Path)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	shutdown := startTailnetMonitorServer(ctx, handler, func() tailnetpkg.Status {
		return tailnetpkg.Status{RemoteURL: "http://tastecode-dev.example.ts.net:8775"}
	}, func(context.Context) (net.Listener, error) {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return nil, err
		}
		addrCh <- ln.Addr().String()
		close(called)
		return ln, nil
	}, io.Discard)
	if shutdown == nil {
		t.Fatal("shutdown is nil")
	}
	select {
	case <-called:
	case <-time.After(2 * time.Second):
		t.Fatal("tailnet monitor listener was not started")
	}
	addr := <-addrCh
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+addr+"/admin/monitor", nil)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET monitor: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", resp.StatusCode)
	}
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer shutdownCancel()
	if err := shutdown(shutdownCtx); err != nil {
		t.Fatalf("shutdown: %v", err)
	}
}

// TestTailnetRuntimeConfigFromFeature verifies the behavior covered by tailnet runtime config
// from feature.
func TestTailnetRuntimeConfigFromFeature(t *testing.T) {
	cfg, ok := tailnetRuntimeConfigFromFeature(config.TailscaleConfig{
		Enabled:         true,
		Hostname:        "tastecode-dev",
		StateDir:        ".tastecode/tailscale/tastecode-dev",
		AuthKey:         "secret",
		Ephemeral:       true,
		Tags:            []string{"tag:tastecode-runtime"},
		ServeRuntimeAPI: true,
		ListenPort:      8765,
		AllowFunnel:     true,
	}, "/tmp/work")
	if !ok {
		t.Fatal("ok = false")
	}
	if !cfg.Enabled || cfg.Hostname != "tastecode-dev" || cfg.StateDir != ".tastecode/tailscale/tastecode-dev" || cfg.AuthKey != "secret" {
		t.Fatalf("cfg = %+v", cfg)
	}
	if !cfg.Ephemeral || !cfg.ServeRuntimeAPI || cfg.ListenPort != 443 || len(cfg.Tags) != 1 || !cfg.AllowFunnel {
		t.Fatalf("cfg = %+v", cfg)
	}
}

// TestTailnetRuntimeConfigPreservesExplicitFunnelPort verifies the behavior covered by tailnet
// runtime config preserves explicit funnel port.
func TestTailnetRuntimeConfigPreservesExplicitFunnelPort(t *testing.T) {
	cfg, ok := tailnetRuntimeConfigFromFeature(config.TailscaleConfig{
		Enabled:         true,
		AllowFunnel:     true,
		ServeRuntimeAPI: true,
		ListenPort:      8443,
	}, "/tmp/work")
	if !ok {
		t.Fatal("ok = false")
	}
	if cfg.ListenPort != 8443 || !cfg.AllowFunnel {
		t.Fatalf("cfg = %+v", cfg)
	}
}

// TestTailnetRuntimeConfigDefaultsHostnameAndStateDir verifies the behavior covered by tailnet
// runtime config defaults hostname and state dir.
func TestTailnetRuntimeConfigDefaultsHostnameAndStateDir(t *testing.T) {
	cfg, ok := tailnetRuntimeConfigFromFeature(config.TailscaleConfig{Enabled: true, ListenPort: 8765}, "/tmp/work")
	if !ok {
		t.Fatal("ok = false")
	}
	if !strings.HasPrefix(cfg.Hostname, "tastecode-") {
		t.Fatalf("hostname = %q", cfg.Hostname)
	}
	if cfg.StateDir != filepath.Join("/tmp/work", ".tastecode", "tailscale", cfg.Hostname) {
		t.Fatalf("stateDir = %q", cfg.StateDir)
	}
}

// TestTailnetAdminConfigFromFeature verifies the behavior covered by tailnet admin config from
// feature.
func TestTailnetAdminConfigFromFeature(t *testing.T) {
	adminCfg, ok := tailnetAdminConfigFromFeature(config.TailscaleConfig{
		AdminAPI: config.TailscaleAdminAPIConfig{
			Enabled:           true,
			Tailnet:           "example.com",
			OAuthClientID:     "client",
			OAuthClientSecret: "secret",
			Scopes:            []string{"devices:core"},
		},
	})
	if !ok {
		t.Fatal("ok = false")
	}
	if !adminCfg.Enabled || adminCfg.Tailnet != "example.com" || adminCfg.OAuthClientID != "client" || adminCfg.OAuthClientSecret != "secret" || len(adminCfg.Scopes) != 1 {
		t.Fatalf("adminCfg = %+v", adminCfg)
	}
	_, ok = tailnetAdminConfigFromFeature(config.TailscaleConfig{})
	if ok {
		t.Fatal("ok = true, want false when admin API disabled")
	}
}

// TestRuntimePprofTokenFromFeature verifies the behavior covered by runtime pprof token from feature.
func TestRuntimePprofTokenFromFeature(t *testing.T) {
	feature := config.RuntimeFeatureConfig{Monitor: config.MonitorConfig{Enabled: true, Token: " secret "}}
	if got := runtimePprofTokenFromFeature(feature); got != "secret" {
		t.Fatalf("token = %q, want secret", got)
	}
	feature.Monitor.Enabled = false
	if got := runtimePprofTokenFromFeature(feature); got != "" {
		t.Fatalf("disabled token = %q, want empty", got)
	}
}
