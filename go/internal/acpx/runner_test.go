package acpx

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func fakeLookPath(paths map[string]string) LookPathFunc {
	return func(name string) (string, error) {
		if path := paths[name]; path != "" {
			return path, nil
		}
		return "", errors.New("not found")
	}
}

func TestResolveInvocationPrefersEnvOverride(t *testing.T) {
	t.Setenv("ACPX_BIN", "")
	t.Setenv("TASTECODE_ACPX_BIN", "")
	invocation, err := ResolveInvocation(
		[]string{`TASTECODE_ACPX_BIN=/opt/bin/acpx --verbose`},
		fakeLookPath(map[string]string{"acpx": "/usr/bin/acpx", "npx": "/usr/bin/npx"}),
	)
	if err != nil {
		t.Fatalf("ResolveInvocation error: %v", err)
	}
	if invocation.Name != "/opt/bin/acpx" || invocation.Source != "env" || len(invocation.Args) != 1 || invocation.Args[0] != "--verbose" {
		t.Fatalf("invocation = %#v", invocation)
	}
}

func TestResolveInvocationUsesPathAcpxBeforeNpx(t *testing.T) {
	t.Setenv("ACPX_BIN", "")
	t.Setenv("TASTECODE_ACPX_BIN", "")
	invocation, err := ResolveInvocation(nil, fakeLookPath(map[string]string{
		"acpx": "/usr/local/bin/acpx",
		"npx":  "/usr/local/bin/npx",
	}))
	if err != nil {
		t.Fatalf("ResolveInvocation error: %v", err)
	}
	if invocation.Name != "/usr/local/bin/acpx" || invocation.Source != "path" || len(invocation.Args) != 0 {
		t.Fatalf("invocation = %#v", invocation)
	}
}

func TestResolveInvocationFallsBackToNpxLatest(t *testing.T) {
	t.Setenv("ACPX_BIN", "")
	t.Setenv("TASTECODE_ACPX_BIN", "")
	invocation, err := ResolveInvocation(nil, fakeLookPath(map[string]string{"npx": "/usr/local/bin/npx"}))
	if err != nil {
		t.Fatalf("ResolveInvocation error: %v", err)
	}
	if invocation.Name != "/usr/local/bin/npx" || invocation.Source != "npx" {
		t.Fatalf("invocation = %#v", invocation)
	}
	got := strings.Join(invocation.Args, " ")
	if got != "-y acpx@latest" {
		t.Fatalf("npx args = %q", got)
	}
}

func TestSplitCommandLineHandlesQuotes(t *testing.T) {
	args, err := SplitCommandLine(`npx -y "acpx@latest" --agent './bin/acp server'`)
	if err != nil {
		t.Fatalf("SplitCommandLine error: %v", err)
	}
	want := []string{"npx", "-y", "acpx@latest", "--agent", "./bin/acp server"}
	if strings.Join(args, "\x00") != strings.Join(want, "\x00") {
		t.Fatalf("args = %#v want %#v", args, want)
	}
}

func TestBuildDoctorReportWarnsOnOldNode(t *testing.T) {
	t.Setenv("ACPX_BIN", "")
	t.Setenv("TASTECODE_ACPX_BIN", "")
	report := BuildDoctorReport(context.Background(), DoctorOptions{
		LookPath: fakeLookPath(map[string]string{
			"npx":  "/usr/bin/npx",
			"node": "/usr/bin/node",
		}),
		Version: func(ctx context.Context, name string, args []string) (string, error) {
			return "v20.0.0", nil
		},
	})
	if report.Status != "warning" {
		t.Fatalf("status = %q want warning: %#v", report.Status, report)
	}
	if report.Invocation.Source != "npx" {
		t.Fatalf("expected npx fallback, got %#v", report.Invocation)
	}
	text := RenderText(report)
	if !strings.Contains(text, "Node.js >= 22.12") || !strings.Contains(text, "npx") {
		t.Fatalf("doctor text missing details:\n%s", text)
	}
	jsonText, err := RenderJSON(report)
	if err != nil {
		t.Fatalf("RenderJSON error: %v", err)
	}
	if !strings.Contains(jsonText, `"kind":"acpx"`) {
		t.Fatalf("json output = %s", jsonText)
	}
}

func TestBuildReplPlanDefaultCodex(t *testing.T) {
	plan, err := BuildReplPlan(nil)
	if err != nil {
		t.Fatalf("BuildReplPlan error: %v", err)
	}
	if plan.AgentLabel != "codex" || plan.DisplaySessionID() != "acpx:codex:default" {
		t.Fatalf("plan = %#v", plan)
	}
	if got := strings.Join(plan.EnsureArgs(), " "); got != "codex sessions ensure" {
		t.Fatalf("ensure args = %q", got)
	}
	if got := strings.Join(plan.PromptArgs("fix tests"), " "); got != "codex prompt fix tests" {
		t.Fatalf("prompt args = %q", got)
	}
}

func TestBuildReplPlanNamedSession(t *testing.T) {
	plan, err := BuildReplPlan([]string{"claude", "-s", "frontend", "--timeout", "120"})
	if err != nil {
		t.Fatalf("BuildReplPlan error: %v", err)
	}
	if plan.AgentLabel != "claude" || plan.SessionName != "frontend" {
		t.Fatalf("plan = %#v", plan)
	}
	if got := strings.Join(plan.EnsureArgs(), " "); got != "--timeout 120 claude sessions ensure --name frontend" {
		t.Fatalf("ensure args = %q", got)
	}
	if got := strings.Join(plan.PromptArgs("ship it"), " "); got != "--timeout 120 claude prompt -s frontend ship it" {
		t.Fatalf("prompt args = %q", got)
	}
}

func TestBuildReplPlanRawAgentOverride(t *testing.T) {
	plan, err := BuildReplPlan([]string{"--agent", "./bin/acp-server --stdio", "--approve-all", "--session=debug"})
	if err != nil {
		t.Fatalf("BuildReplPlan error: %v", err)
	}
	if plan.AgentLabel != "custom-agent" || plan.SessionName != "debug" {
		t.Fatalf("plan = %#v", plan)
	}
	if got := strings.Join(plan.EnsureArgs(), " "); got != "--agent ./bin/acp-server --stdio --approve-all sessions ensure --name debug" {
		t.Fatalf("ensure args = %q", got)
	}
}

func TestBuildReplPlanRejectsUnexpectedExtraPositional(t *testing.T) {
	if _, err := BuildReplPlan([]string{"codex", "extra"}); err == nil {
		t.Fatal("expected unexpected positional argument error")
	}
}
