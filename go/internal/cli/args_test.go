package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
)

// ─── Help & Version ───────────────────────────────────────────────────────────

func TestParseArgs_HelpFlag(t *testing.T) {
	for _, args := range [][]string{
		{"--help"},
		{"-h"},
		{"help"},
	} {
		action, err := ParseArgs(args)
		if err != nil {
			t.Fatalf("ParseArgs(%v) error: %v", args, err)
		}
		if _, ok := action.(*Help); !ok {
			t.Errorf("expected *Help for args %v, got %T", args, action)
		}
	}
}

func TestParseArgs_VersionFlag(t *testing.T) {
	for _, args := range [][]string{
		{"--version"},
		{"-V"},
		{"version"},
	} {
		action, err := ParseArgs(args)
		if err != nil {
			t.Fatalf("ParseArgs(%v) error: %v", args, err)
		}
		if _, ok := action.(*Version); !ok {
			t.Errorf("expected *Version for args %v, got %T", args, action)
		}
	}
}

func TestParseArgs_HelpWithOutputFormat(t *testing.T) {
	action, err := ParseArgs([]string{"--help", "--output-format", "json"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	h, ok := action.(*Help)
	if !ok {
		t.Fatal("expected *Help")
	}
	if h.OutputFormat != OutputJSON {
		t.Errorf("expected JSON output format, got %v", h.OutputFormat)
	}
}

func TestParseArgs_VersionWithOutputFormat(t *testing.T) {
	action, err := ParseArgs([]string{"--version", "--output-format", "json"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	v, ok := action.(*Version)
	if !ok {
		t.Fatal("expected *Version")
	}
	if v.OutputFormat != OutputJSON {
		t.Errorf("expected JSON output format, got %v", v.OutputFormat)
	}
}

func TestRenderHelp(t *testing.T) {
	help := RenderHelp()
	if help == "" {
		t.Fatal("RenderHelp should not return empty string")
	}
	expectedKeywords := []string{
		"tastecode",
		"Usage:",
		"Flags:",
		"--model",
		"--output-format",
		"--permission-mode",
		"--dangerously-skip-permissions",
		"Interactive slash commands:",
		"/help",
		"/status",
		"/sandbox",
		"/compact",
		"/clear",
		"/cost",
		"/resume",
		"/config",
		"/mcp",
		"/init",
		"/diff",
		"/version",
		"/export",
		"/session",
		"/plugin",
		"/agents",
		"/skills",
		"/thinking",
		"/expand",
		"/history",
		"/doctor",
		"/doctor [session-id]",
		"/doctor --fix [session-id|all]",
		"stored tool-error sessions",
		"Session shortcuts:",
		"Examples:",
	}
	for _, kw := range expectedKeywords {
		if !strings.Contains(help, kw) {
			t.Errorf("help text should contain %q", kw)
		}
	}
}

func TestRenderHelpTopic(t *testing.T) {
	topics := []string{"status", "sandbox", "doctor", "acp", "acpx", "auth", "skills"}
	for _, topic := range topics {
		help := RenderHelpTopic(topic)
		if help == "" {
			t.Errorf("RenderHelpTopic(%q) should not be empty", topic)
		}
		if help == "Unknown help topic: "+topic {
			t.Errorf("RenderHelpTopic(%q) returned unknown", topic)
		}
	}

	// Unknown topic
	unknown := RenderHelpTopic("nonexistent")
	if !strings.Contains(unknown, "Unknown help topic") {
		t.Errorf("expected unknown topic message, got %q", unknown)
	}
}

func TestRenderHelpTopic_ContainsUsage(t *testing.T) {
	for _, topic := range []string{"status", "sandbox", "doctor", "acp", "acpx", "auth", "skills"} {
		help := RenderHelpTopic(topic)
		if !strings.Contains(help, "Usage") {
			t.Errorf("help topic %q should contain 'Usage'", topic)
		}
	}
}

// ─── Diagnostics ──────────────────────────────────────────────────────────────

func TestParseArgsDoctor(t *testing.T) {
	action, err := ParseArgs([]string{"doctor"})
	if err != nil {
		t.Fatalf("ParseArgs: %v", err)
	}
	d, ok := action.(*Doctor)
	if !ok {
		t.Fatalf("action = %T, want *Doctor", action)
	}
	if d.SessionID != "" {
		t.Fatalf("SessionID = %q, want empty", d.SessionID)
	}
	if d.OutputFormat != OutputText {
		t.Fatalf("OutputFormat = %v, want text", d.OutputFormat)
	}
}

func TestParseArgsDoctorSessionPositional(t *testing.T) {
	action, err := ParseArgs([]string{"doctor", "session-123"})
	if err != nil {
		t.Fatalf("ParseArgs: %v", err)
	}
	d, ok := action.(*Doctor)
	if !ok {
		t.Fatalf("action = %T, want *Doctor", action)
	}
	if d.SessionID != "session-123" {
		t.Fatalf("SessionID = %q", d.SessionID)
	}
}

func TestParseArgsDoctorSessionFlag(t *testing.T) {
	action, err := ParseArgs([]string{"doctor", "--session", "session-123"})
	if err != nil {
		t.Fatalf("ParseArgs: %v", err)
	}
	d, ok := action.(*Doctor)
	if !ok {
		t.Fatalf("action = %T, want *Doctor", action)
	}
	if d.SessionID != "session-123" {
		t.Fatalf("SessionID = %q", d.SessionID)
	}
}

func TestParseArgsDoctorSessionEqualsFlag(t *testing.T) {
	action, err := ParseArgs([]string{"doctor", "--session=session-123", "--json"})
	if err != nil {
		t.Fatalf("ParseArgs: %v", err)
	}
	d, ok := action.(*Doctor)
	if !ok {
		t.Fatalf("action = %T, want *Doctor", action)
	}
	if d.SessionID != "session-123" {
		t.Fatalf("SessionID = %q", d.SessionID)
	}
	if d.OutputFormat != OutputJSON {
		t.Fatalf("OutputFormat = %v, want json", d.OutputFormat)
	}
}

func TestParseArgsDoctorAgentAllow(t *testing.T) {
	action, err := ParseArgs([]string{"doctor", "session-123", "--agent", "allow"})
	if err != nil {
		t.Fatalf("ParseArgs: %v", err)
	}
	d, ok := action.(*Doctor)
	if !ok {
		t.Fatalf("action = %T, want *Doctor", action)
	}
	if d.SessionID != "session-123" || d.AgentMode != "allow" {
		t.Fatalf("Doctor = %#v", d)
	}
}

func TestParseArgsDoctorAgentAutoEquals(t *testing.T) {
	action, err := ParseArgs([]string{"doctor", "--agent=auto"})
	if err != nil {
		t.Fatalf("ParseArgs: %v", err)
	}
	d, ok := action.(*Doctor)
	if !ok {
		t.Fatalf("action = %T, want *Doctor", action)
	}
	if d.AgentMode != "auto" {
		t.Fatalf("AgentMode = %q, want auto", d.AgentMode)
	}
}

func TestParseArgsDoctorBareAutoIsAgentMode(t *testing.T) {
	action, err := ParseArgs([]string{"doctor", "auto"})
	if err != nil {
		t.Fatalf("ParseArgs: %v", err)
	}
	d, ok := action.(*Doctor)
	if !ok {
		t.Fatalf("action = %T, want *Doctor", action)
	}
	if d.SessionID != "" || d.AgentMode != "auto" {
		t.Fatalf("Doctor = %#v, want no session and AgentMode auto", d)
	}
}

func TestParseArgsDoctorCurrentIsNotSessionID(t *testing.T) {
	action, err := ParseArgs([]string{"doctor", "current"})
	if err != nil {
		t.Fatalf("ParseArgs: %v", err)
	}
	d, ok := action.(*Doctor)
	if !ok {
		t.Fatalf("action = %T, want *Doctor", action)
	}
	if d.SessionID != "" {
		t.Fatalf("SessionID = %q, want empty", d.SessionID)
	}
}

func TestParseArgsDoctorFixAutoEquals(t *testing.T) {
	action, err := ParseArgs([]string{"doctor", "--fix=auto"})
	if err != nil {
		t.Fatalf("ParseArgs: %v", err)
	}
	d, ok := action.(*Doctor)
	if !ok {
		t.Fatalf("action = %T, want *Doctor", action)
	}
	if d.FixMode != "auto" {
		t.Fatalf("FixMode = %q, want auto", d.FixMode)
	}
}

func TestParseArgsDoctorFixAllow(t *testing.T) {
	action, err := ParseArgs([]string{"doctor", "session-123", "--fix", "allow"})
	if err != nil {
		t.Fatalf("ParseArgs: %v", err)
	}
	d, ok := action.(*Doctor)
	if !ok {
		t.Fatalf("action = %T, want *Doctor", action)
	}
	if d.SessionID != "session-123" || d.FixMode != "allow" {
		t.Fatalf("Doctor = %#v", d)
	}
}

func TestParseArgsDoctorReportAll(t *testing.T) {
	for _, args := range [][]string{
		{"doctor", "--report"},
		{"doctor", "--report=all"},
		{"doctor", "--report", "all"},
		{"doctor", "report"},
	} {
		action, err := ParseArgs(args)
		if err != nil {
			t.Fatalf("ParseArgs(%v): %v", args, err)
		}
		d, ok := action.(*Doctor)
		if !ok {
			t.Fatalf("action = %T, want *Doctor", action)
		}
		if d.ReportMode != "all" || d.SessionID != "" || d.AgentMode != "" || d.FixMode != "" {
			t.Fatalf("Doctor = %#v, want report all only", d)
		}
	}
}

func TestParseArgsDoctorReportRejectsSession(t *testing.T) {
	_, err := ParseArgs([]string{"doctor", "session-123", "--report"})
	if err == nil || !strings.Contains(err.Error(), "cannot be combined") {
		t.Fatalf("expected report/session conflict error, got %v", err)
	}
}

func TestParseArgsDoctorInvalidFixMode(t *testing.T) {
	_, err := ParseArgs([]string{"doctor", "--fix", "deny"})
	if err == nil || !strings.Contains(err.Error(), "expected allow or auto") {
		t.Fatalf("expected invalid --fix value error, got %v", err)
	}
}

func TestParseArgsDoctorInvalidAgentMode(t *testing.T) {
	_, err := ParseArgs([]string{"doctor", "--agent", "deny"})
	if err == nil || !strings.Contains(err.Error(), "expected allow or auto") {
		t.Fatalf("expected invalid --agent value error, got %v", err)
	}
}

func TestParseArgsDoctorMissingSessionFlagValue(t *testing.T) {
	_, err := ParseArgs([]string{"doctor", "--session"})
	if err == nil || !strings.Contains(err.Error(), "missing value for --session") {
		t.Fatalf("expected missing --session value error, got %v", err)
	}
}

func TestParseArgsDoctorTooManySessionIDs(t *testing.T) {
	_, err := ParseArgs([]string{"doctor", "session-1", "session-2"})
	if err == nil || !strings.Contains(err.Error(), "at most one session id") {
		t.Fatalf("expected too many session ids error, got %v", err)
	}
}

func TestParseArgsDiagnosticsCommandRemoved(t *testing.T) {
	action, err := ParseArgs([]string{"diagnostics"})
	if err != nil {
		t.Fatalf("ParseArgs diagnostics shorthand should fall through to prompt, got error: %v", err)
	}
	if _, ok := action.(*Prompt); !ok {
		t.Fatalf("diagnostics command should be removed and parsed as prompt, got %T", action)
	}
}

// ─── Argument Parsing — Model ─────────────────────────────────────────────────

func TestParseArgs_Model(t *testing.T) {
	action, err := ParseArgs([]string{"--model", "claude-opus-4-6", "hello"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	p, ok := action.(*Prompt)
	if !ok {
		t.Fatal("expected *Prompt")
	}
	if p.Model != "claude-opus-4-6" {
		t.Errorf("model = %q, want %q", p.Model, "claude-opus-4-6")
	}
}

func TestParseArgs_ModelEquals(t *testing.T) {
	action, err := ParseArgs([]string{"--model=claude-sonnet-4-6", "hello"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	p, ok := action.(*Prompt)
	if !ok {
		t.Fatal("expected *Prompt")
	}
	if p.Model != "claude-sonnet-4-6" {
		t.Errorf("model = %q, want %q", p.Model, "claude-sonnet-4-6")
	}
}

func TestParseArgs_ModelAlias_Opus(t *testing.T) {
	action, err := ParseArgs([]string{"--model", "opus", "hello"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	p, ok := action.(*Prompt)
	if !ok {
		t.Fatal("expected *Prompt")
	}
	if p.Model != "claude-opus-4-6" {
		t.Errorf("opus alias should resolve to claude-opus-4-6, got %q", p.Model)
	}
}

func TestParseArgs_ModelAlias_Sonnet(t *testing.T) {
	action, err := ParseArgs([]string{"--model", "sonnet", "hello"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	p, ok := action.(*Prompt)
	if !ok {
		t.Fatal("expected *Prompt")
	}
	if p.Model != "claude-sonnet-4-6" {
		t.Errorf("sonnet alias should resolve to claude-sonnet-4-6, got %q", p.Model)
	}
}

func TestParseArgs_ModelAlias_Haiku(t *testing.T) {
	action, err := ParseArgs([]string{"--model", "haiku", "hello"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	p, ok := action.(*Prompt)
	if !ok {
		t.Fatal("expected *Prompt")
	}
	if p.Model != "claude-haiku-4-5-20251213" {
		t.Errorf("haiku alias should resolve to claude-haiku-4-5-20251213, got %q", p.Model)
	}
}

func TestParseArgs_ModelAliasCaseInsensitive(t *testing.T) {
	for _, alias := range []string{"OPUS", "Opus", "SONNET", "Haiku"} {
		action, err := ParseArgs([]string{"--model", alias, "hello"})
		if err != nil {
			t.Fatalf("ParseArgs(%q) error: %v", alias, err)
		}
		p, ok := action.(*Prompt)
		if !ok {
			t.Fatalf("expected *Prompt for alias %q, got %T", alias, action)
		}
		if p.Model == "" {
			t.Errorf("alias %q should resolve to a model", alias)
		}
	}
}

func TestParseArgs_ModelMissingValue(t *testing.T) {
	_, err := ParseArgs([]string{"--model"})
	if err == nil {
		t.Error("expected error for --model without value")
	}
}

// ─── Argument Parsing — Output Format ─────────────────────────────────────────

func TestParseArgs_OutputFormatJSON(t *testing.T) {
	action, err := ParseArgs([]string{"--output-format", "json", "hello"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	p, ok := action.(*Prompt)
	if !ok {
		t.Fatal("expected *Prompt")
	}
	if p.OutputFormat != OutputJSON {
		t.Errorf("expected JSON output format, got %v", p.OutputFormat)
	}
}

func TestParseArgs_OutputFormatText(t *testing.T) {
	action, err := ParseArgs([]string{"--output-format", "text", "hello"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	p, ok := action.(*Prompt)
	if !ok {
		t.Fatal("expected *Prompt")
	}
	if p.OutputFormat != OutputText {
		t.Errorf("expected text output format, got %v", p.OutputFormat)
	}
}

func TestParseArgs_OutputFormatEquals(t *testing.T) {
	action, err := ParseArgs([]string{"--output-format=json", "hello"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	p, ok := action.(*Prompt)
	if !ok {
		t.Fatal("expected *Prompt")
	}
	if p.OutputFormat != OutputJSON {
		t.Errorf("expected JSON output format, got %v", p.OutputFormat)
	}
}

func TestParseArgs_OutputFormatInvalid(t *testing.T) {
	_, err := ParseArgs([]string{"--output-format", "xml"})
	if err == nil {
		t.Error("expected error for invalid output format")
	}
}

func TestParseOutputFormat(t *testing.T) {
	tests := []struct {
		input string
		want  OutputFormat
	}{
		{"text", OutputText},
		{"Text", OutputText},
		{"TEXT", OutputText},
		{"json", OutputJSON},
		{"JSON", OutputJSON},
	}
	for _, tt := range tests {
		got, err := ParseOutputFormat(tt.input)
		if err != nil {
			t.Errorf("ParseOutputFormat(%q) error: %v", tt.input, err)
			continue
		}
		if got != tt.want {
			t.Errorf("ParseOutputFormat(%q) = %v, want %v", tt.input, got, tt.want)
		}
	}

	_, err := ParseOutputFormat("invalid")
	if err == nil {
		t.Error("expected error for invalid output format")
	}
}

func TestOutputFormatString(t *testing.T) {
	tests := []struct {
		f    OutputFormat
		want string
	}{
		{OutputText, "text"},
		{OutputJSON, "json"},
		{OutputFormat(99), "unknown"},
	}
	for _, tt := range tests {
		if tt.f.String() != tt.want {
			t.Errorf("OutputFormat(%d).String() = %q, want %q", tt.f, tt.f.String(), tt.want)
		}
	}
}

// ─── Argument Parsing — Permission Mode ───────────────────────────────────────

func TestParseArgs_PermissionMode(t *testing.T) {
	action, err := ParseArgs([]string{"--permission-mode", "read-only", "hello"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	p, ok := action.(*Prompt)
	if !ok {
		t.Fatal("expected *Prompt")
	}
	if p.PermissionMode != config.PermissionReadOnly {
		t.Errorf("expected read-only mode, got %v", p.PermissionMode)
	}
}

func TestParseArgs_PermissionModeEquals(t *testing.T) {
	action, err := ParseArgs([]string{"--permission-mode=workspace-write", "hello"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	p, ok := action.(*Prompt)
	if !ok {
		t.Fatal("expected *Prompt")
	}
	if p.PermissionMode != config.PermissionWorkspaceWrite {
		t.Errorf("expected workspace-write mode, got %v", p.PermissionMode)
	}
}

func TestParseArgs_DangerouslySkipPermissions(t *testing.T) {
	action, err := ParseArgs([]string{"--dangerously-skip-permissions", "hello"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	p, ok := action.(*Prompt)
	if !ok {
		t.Fatal("expected *Prompt")
	}
	if p.PermissionMode != config.PermissionDangerFullAccess {
		t.Errorf("expected danger-full-access mode, got %v", p.PermissionMode)
	}
}

func TestParseArgs_PermissionModeInvalid(t *testing.T) {
	_, err := ParseArgs([]string{"--permission-mode", "invalid"})
	if err == nil {
		t.Error("expected error for invalid permission mode")
	}
}

func TestParseArgs_PermissionModeMissingValue(t *testing.T) {
	_, err := ParseArgs([]string{"--permission-mode"})
	if err == nil {
		t.Error("expected error for --permission-mode without value")
	}
}

// ─── Argument Parsing — Prompt Subcommand ─────────────────────────────────────

func TestParseArgs_PromptSubcommand(t *testing.T) {
	action, err := ParseArgs([]string{"prompt", "hello world"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	p, ok := action.(*Prompt)
	if !ok {
		t.Fatal("expected *Prompt")
	}
	if p.Prompt != "hello world" {
		t.Errorf("prompt = %q, want %q", p.Prompt, "hello world")
	}
}

func TestParseArgs_PromptSubcommandWithModel(t *testing.T) {
	action, err := ParseArgs([]string{"--model", "sonnet", "prompt", "explain this"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	p, ok := action.(*Prompt)
	if !ok {
		t.Fatal("expected *Prompt")
	}
	if p.Model != "claude-sonnet-4-6" {
		t.Errorf("model = %q, want %q", p.Model, "claude-sonnet-4-6")
	}
	if p.Prompt != "explain this" {
		t.Errorf("prompt = %q, want %q", p.Prompt, "explain this")
	}
}

func TestParseArgs_PromptSubcommandMissing(t *testing.T) {
	_, err := ParseArgs([]string{"prompt"})
	if err == nil {
		t.Error("expected error for prompt subcommand without text")
	}
}

func TestParseArgs_PromptSubcommandWithFlags(t *testing.T) {
	action, err := ParseArgs([]string{
		"prompt", "test prompt",
		"--output-format", "json",
		"--compact",
		"--permission-mode", "read-only",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	p, ok := action.(*Prompt)
	if !ok {
		t.Fatal("expected *Prompt")
	}
	if p.OutputFormat != OutputJSON {
		t.Error("expected JSON output format")
	}
	if !p.Compact {
		t.Error("expected compact=true")
	}
	if p.PermissionMode != config.PermissionReadOnly {
		t.Error("expected read-only permission mode")
	}
}

// ─── Argument Parsing — Bare Prompt Shorthand ─────────────────────────────────

func TestParseArgs_BarePrompt(t *testing.T) {
	action, err := ParseArgs([]string{"summarize this file"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	p, ok := action.(*Prompt)
	if !ok {
		t.Fatal("expected *Prompt for bare prompt")
	}
	if p.Prompt != "summarize this file" {
		t.Errorf("prompt = %q, want %q", p.Prompt, "summarize this file")
	}
}

func TestParseArgs_BarePromptWithModel(t *testing.T) {
	action, err := ParseArgs([]string{"--model", "haiku", "hello world"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	p, ok := action.(*Prompt)
	if !ok {
		t.Fatal("expected *Prompt")
	}
	if p.Model != "claude-haiku-4-5-20251213" {
		t.Errorf("model = %q, want %q", p.Model, "claude-haiku-4-5-20251213")
	}
	if p.Prompt != "hello world" {
		t.Errorf("prompt = %q, want %q", p.Prompt, "hello world")
	}
}

// ─── Argument Parsing — REPL Default ──────────────────────────────────────────

func TestParseArgs_ReplDefault(t *testing.T) {
	action, err := ParseArgs([]string{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	r, ok := action.(*Repl)
	if !ok {
		t.Fatalf("expected *Repl for empty args, got %T", action)
	}
	if r.PermissionMode != config.PermissionDangerFullAccess {
		t.Errorf("expected danger-full-access default, got %v", r.PermissionMode)
	}
}

func TestParseArgs_ReplWithTheme(t *testing.T) {
	action, err := ParseArgs([]string{"--theme", "dark"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	r, ok := action.(*Repl)
	if !ok {
		t.Fatal("expected *Repl")
	}
	if r.Theme != "dark" {
		t.Errorf("theme = %q, want %q", r.Theme, "dark")
	}
}

func TestParseArgs_ReplWithReasoningEffort(t *testing.T) {
	action, err := ParseArgs([]string{"--reasoning-effort", "high"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	r, ok := action.(*Repl)
	if !ok {
		t.Fatal("expected *Repl")
	}
	if r.ReasoningEffort != "high" {
		t.Errorf("reasoning effort = %q, want %q", r.ReasoningEffort, "high")
	}
}

func TestParseArgs_ReplWithAllowedTools(t *testing.T) {
	action, err := ParseArgs([]string{"--allowedTools", "bash,glob", "--allowed-tools", "read_file"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	r, ok := action.(*Repl)
	if !ok {
		t.Fatal("expected *Repl")
	}
	if len(r.AllowedTools) != 2 {
		t.Errorf("expected 2 allowed tools, got %d: %v", len(r.AllowedTools), r.AllowedTools)
	}
}

func TestParseArgs_WebDefault(t *testing.T) {
	action, err := ParseArgs([]string{"web"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	w, ok := action.(*Web)
	if !ok {
		t.Fatalf("expected *Web, got %T", action)
	}
	if w.Host != "0.0.0.0" || w.Port != 8765 {
		t.Fatalf("host/port = %s/%d, want 0.0.0.0/8765", w.Host, w.Port)
	}
	if !w.AutoTunnel || w.CloudflareTunnel || w.NoTunnel {
		t.Fatalf("tunnel defaults = auto:%t cloudflare:%t no:%t, want auto only", w.AutoTunnel, w.CloudflareTunnel, w.NoTunnel)
	}
	if w.PermissionMode != config.PermissionDangerFullAccess {
		t.Fatalf("permission mode = %v", w.PermissionMode)
	}
}

func TestParseArgs_WebWithOptions(t *testing.T) {
	action, err := ParseArgs([]string{
		"--model", "sonnet",
		"--allowed-tools", "read_file",
		"web",
		"--host", "0.0.0.0",
		"--port", "9000",
		"--open",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	w, ok := action.(*Web)
	if !ok {
		t.Fatalf("expected *Web, got %T", action)
	}
	if w.Model != "claude-sonnet-4-6" {
		t.Fatalf("model = %q", w.Model)
	}
	if w.Host != "0.0.0.0" || w.Port != 9000 || !w.Open {
		t.Fatalf("unexpected web options: %+v", w)
	}
	if len(w.AllowedTools) != 1 || w.AllowedTools[0] != "read_file" {
		t.Fatalf("allowed tools = %#v", w.AllowedTools)
	}
}

func TestParseArgs_WebRejectsInvalidPort(t *testing.T) {
	_, err := ParseArgs([]string{"web", "--port", "70000"})
	if err == nil {
		t.Fatal("expected invalid port error")
	}
}

func TestParseArgs_GatewayAndDesktopAliasesMapToWeb(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want func(*Web) bool
	}{
		{
			name: "gateway opens with public url",
			args: []string{"gateway", "--open", "--public-url", "https://tastecode.example.com"},
			want: func(w *Web) bool {
				return w.Open && w.PublicURL == "https://tastecode.example.com" && w.AutoTunnel && !w.CloudflareTunnel
			},
		},
		{
			name: "desktop starts cloudflare tunnel",
			args: []string{"desktop", "--cloudflare-tunnel", "--host", "0.0.0.0"},
			want: func(w *Web) bool { return w.CloudflareTunnel && !w.AutoTunnel && !w.NoTunnel && w.Host == "0.0.0.0" },
		},
		{
			name: "web disables tunnel",
			args: []string{"web", "--no-tunnel"},
			want: func(w *Web) bool { return w.NoTunnel && !w.AutoTunnel && !w.CloudflareTunnel },
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			action, err := ParseArgs(tc.args)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			w, ok := action.(*Web)
			if !ok {
				t.Fatalf("expected *Web, got %T", action)
			}
			if !tc.want(w) {
				t.Fatalf("unexpected web action: %+v", w)
			}
		})
	}
}

func TestParseArgs_GatewayAndDesktopHelpUseWebTopic(t *testing.T) {
	for _, alias := range []string{"gateway", "desktop"} {
		t.Run(alias, func(t *testing.T) {
			action, err := ParseArgs([]string{alias, "--help"})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			help, ok := action.(*HelpTopic)
			if !ok {
				t.Fatalf("expected *HelpTopic, got %T", action)
			}
			if help.Topic != "web" {
				t.Fatalf("help topic = %q, want web", help.Topic)
			}
		})
	}
}

// ─── Argument Parsing — Status, Sandbox, Doctor, ACP, State ───────────────────

func TestParseArgs_Status(t *testing.T) {
	action, err := ParseArgs([]string{"status"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	_, ok := action.(*Status)
	if !ok {
		t.Fatal("expected *Status")
	}
}

func TestParseArgs_StatusWithModel(t *testing.T) {
	action, err := ParseArgs([]string{"status", "--model", "opus"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	s, ok := action.(*Status)
	if !ok {
		t.Fatal("expected *Status")
	}
	if s.Model != "claude-opus-4-6" {
		t.Errorf("status model = %q, want %q", s.Model, "claude-opus-4-6")
	}
}

func TestParseArgs_Sandbox(t *testing.T) {
	action, err := ParseArgs([]string{"sandbox"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, ok := action.(*Sandbox); !ok {
		t.Fatal("expected *Sandbox")
	}
}

func TestParseArgs_Doctor(t *testing.T) {
	action, err := ParseArgs([]string{"doctor"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, ok := action.(*Doctor); !ok {
		t.Fatal("expected *Doctor")
	}
}

func TestParseArgs_Auth(t *testing.T) {
	action, err := ParseArgs([]string{"auth", "login", "--manual", "--token-path", "/tmp/auth.json"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	auth, ok := action.(*Auth)
	if !ok {
		t.Fatalf("expected *Auth, got %T", action)
	}
	if auth.Args != "login --manual --token-path /tmp/auth.json" {
		t.Fatalf("auth args = %q", auth.Args)
	}
}

func TestParseArgs_Acp(t *testing.T) {
	for _, args := range [][]string{
		{"acp"},
		{"--acp"},
		{"-acp"},
		{"acp", "serve"},
	} {
		action, err := ParseArgs(args)
		if err != nil {
			t.Fatalf("ParseArgs(%v) error: %v", args, err)
		}
		if _, ok := action.(*Acp); !ok {
			t.Errorf("expected *Acp for args %v, got %T", args, action)
		}
	}
}

func TestParseArgs_Acpx(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want []string
	}{
		{args: []string{"acpx"}, want: nil},
		{args: []string{"--acpx"}, want: nil},
		{args: []string{"acpx", "doctor"}, want: []string{"doctor"}},
		{args: []string{"acpx", "repl", "claude", "-s", "frontend"}, want: []string{"repl", "claude", "-s", "frontend"}},
		{args: []string{"acpx", "repl", "--help"}, want: []string{"repl", "--help"}},
		{args: []string{"acpx", "codex", "-s", "backend", "fix tests"}, want: []string{"codex", "-s", "backend", "fix tests"}},
		{args: []string{"acpx", "--format", "json", "codex", "exec", "review"}, want: []string{"--format", "json", "codex", "exec", "review"}},
		{args: []string{"acpx", "--version"}, want: []string{"--version"}},
	} {
		action, err := ParseArgs(tc.args)
		if err != nil {
			t.Fatalf("ParseArgs(%v) error: %v", tc.args, err)
		}
		acpx, ok := action.(*Acpx)
		if !ok {
			t.Fatalf("expected *Acpx for args %v, got %T", tc.args, action)
		}
		if strings.Join(acpx.Args, "\x00") != strings.Join(tc.want, "\x00") {
			t.Fatalf("acpx args = %#v want %#v", acpx.Args, tc.want)
		}
	}
}

func TestParseArgs_State(t *testing.T) {
	action, err := ParseArgs([]string{"state"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, ok := action.(*State); !ok {
		t.Fatal("expected *State")
	}
}

// ─── Argument Parsing — Init ──────────────────────────────────────────────────

func TestParseArgs_Init(t *testing.T) {
	action, err := ParseArgs([]string{"init"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, ok := action.(*Init); !ok {
		t.Fatal("expected *Init")
	}
}

// ─── Argument Parsing — Export ────────────────────────────────────────────────

func TestParseArgs_Export(t *testing.T) {
	action, err := ParseArgs([]string{"export"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	e, ok := action.(*Export)
	if !ok {
		t.Fatal("expected *Export")
	}
	if e.SessionReference != "latest" {
		t.Errorf("session reference = %q, want %q", e.SessionReference, "latest")
	}
}

func TestParseArgs_ExportWithSession(t *testing.T) {
	action, err := ParseArgs([]string{"export", "--session", "my-session.jsonl"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	e, ok := action.(*Export)
	if !ok {
		t.Fatal("expected *Export")
	}
	if e.SessionReference != "my-session.jsonl" {
		t.Errorf("session reference = %q, want %q", e.SessionReference, "my-session.jsonl")
	}
}

func TestParseArgs_ExportWithSessionEquals(t *testing.T) {
	action, err := ParseArgs([]string{"export", "--session=my-session.jsonl"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	e, ok := action.(*Export)
	if !ok {
		t.Fatal("expected *Export")
	}
	if e.SessionReference != "my-session.jsonl" {
		t.Errorf("session reference = %q, want %q", e.SessionReference, "my-session.jsonl")
	}
}

func TestParseArgs_ExportWithOutput(t *testing.T) {
	action, err := ParseArgs([]string{"export", "--output", "/tmp/export.md"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	e, ok := action.(*Export)
	if !ok {
		t.Fatal("expected *Export")
	}
	if e.OutputPath != "/tmp/export.md" {
		t.Errorf("output path = %q, want %q", e.OutputPath, "/tmp/export.md")
	}
}

func TestParseArgs_ExportWithOutputShort(t *testing.T) {
	action, err := ParseArgs([]string{"export", "-o", "/tmp/export.md"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	e, ok := action.(*Export)
	if !ok {
		t.Fatal("expected *Export")
	}
	if e.OutputPath != "/tmp/export.md" {
		t.Errorf("output path = %q, want %q", e.OutputPath, "/tmp/export.md")
	}
}

func TestParseArgs_ExportWithOutputEquals(t *testing.T) {
	action, err := ParseArgs([]string{"export", "--output=/tmp/export.md"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	e, ok := action.(*Export)
	if !ok {
		t.Fatal("expected *Export")
	}
	if e.OutputPath != "/tmp/export.md" {
		t.Errorf("output path = %q, want %q", e.OutputPath, "/tmp/export.md")
	}
}

func TestParseArgs_ExportWithBarePath(t *testing.T) {
	action, err := ParseArgs([]string{"export", "notes.txt"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	e, ok := action.(*Export)
	if !ok {
		t.Fatal("expected *Export")
	}
	if e.OutputPath != "notes.txt" {
		t.Errorf("output path = %q, want %q", e.OutputPath, "notes.txt")
	}
}

func TestParseArgs_ExportMissingSessionValue(t *testing.T) {
	_, err := ParseArgs([]string{"export", "--session"})
	if err == nil {
		t.Error("expected error for --session without value")
	}
}

func TestParseArgs_ExportUnknownOption(t *testing.T) {
	_, err := ParseArgs([]string{"export", "--unknown"})
	if err == nil {
		t.Error("expected error for unknown export option")
	}
}

func TestParseArgs_SessionPersistenceCommand(t *testing.T) {
	action, err := ParseArgs([]string{"session", "migrate", "--sqlite-path", ".tastecode/sessions.sqlite"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	cmd, ok := action.(*SessionPersistenceCommand)
	if !ok {
		t.Fatal("expected *SessionPersistenceCommand")
	}
	if strings.Join(cmd.Args, " ") != "migrate --sqlite-path .tastecode/sessions.sqlite" {
		t.Fatalf("args = %#v", cmd.Args)
	}
}

// ─── Argument Parsing — Resume ────────────────────────────────────────────────

func TestParseArgs_Resume(t *testing.T) {
	action, err := ParseArgs([]string{"--resume"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	r, ok := action.(*ResumeSession)
	if !ok {
		t.Fatal("expected *ResumeSession")
	}
	if r.SessionPath != "latest" {
		t.Errorf("session path = %q, want %q", r.SessionPath, "latest")
	}
}

func TestParseArgs_ResumeWithSessionPath(t *testing.T) {
	action, err := ParseArgs([]string{"--resume", "my-session.jsonl"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	r, ok := action.(*ResumeSession)
	if !ok {
		t.Fatal("expected *ResumeSession")
	}
	if r.SessionPath != "my-session.jsonl" {
		t.Errorf("session path = %q, want %q", r.SessionPath, "my-session.jsonl")
	}
}

func TestParseArgs_ResumeWithSlashCommand(t *testing.T) {
	action, err := ParseArgs([]string{"--resume", "latest", "/status"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	r, ok := action.(*ResumeSession)
	if !ok {
		t.Fatal("expected *ResumeSession")
	}
	if len(r.Commands) != 1 || r.Commands[0] != "/status" {
		t.Errorf("commands = %v, want ['/status']", r.Commands)
	}
}

func TestParseArgs_ResumeWithMultipleSlashCommands(t *testing.T) {
	action, err := ParseArgs([]string{"--resume", "latest", "/status", "/diff", "/export notes.txt"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	r, ok := action.(*ResumeSession)
	if !ok {
		t.Fatal("expected *ResumeSession")
	}
	if len(r.Commands) != 3 {
		t.Errorf("expected 3 commands, got %d: %v", len(r.Commands), r.Commands)
	}
	if r.Commands[2] != "/export notes.txt" {
		t.Errorf("third command = %q, want %q", r.Commands[2], "/export notes.txt")
	}
}

func TestParseArgs_ResumeWithEquals(t *testing.T) {
	action, err := ParseArgs([]string{"--resume=my-session.jsonl"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	r, ok := action.(*ResumeSession)
	if !ok {
		t.Fatal("expected *ResumeSession")
	}
	if r.SessionPath != "my-session.jsonl" {
		t.Errorf("session path = %q, want %q", r.SessionPath, "my-session.jsonl")
	}
}

func TestParseArgs_ResumeTrailingNonSlashCommand(t *testing.T) {
	_, err := ParseArgs([]string{"--resume", "latest", "not-a-slash-command"})
	if err == nil {
		t.Error("expected error for trailing non-slash command in --resume")
	}
}

// ─── Argument Parsing — Slash Commands ────────────────────────────────────────

func TestParseArgs_SlashHelp(t *testing.T) {
	action, err := ParseArgs([]string{"/help"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, ok := action.(*Help); !ok {
		t.Fatal("expected *Help for /help")
	}
}

func TestParseArgs_SlashAgentsEmpty(t *testing.T) {
	action, err := ParseArgs([]string{"/agents"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	a, ok := action.(*Agents)
	if !ok {
		t.Fatal("expected *Agents")
	}
	if a.Args != "" {
		t.Errorf("agents args = %q, want empty", a.Args)
	}
}

func TestParseArgs_SlashMcpEmpty(t *testing.T) {
	action, err := ParseArgs([]string{"/mcp"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	m, ok := action.(*Mcp)
	if !ok {
		t.Fatal("expected *Mcp")
	}
	if m.Args != "" {
		t.Errorf("mcp args = %q, want empty", m.Args)
	}
}

func TestParseArgs_SlashInteractiveOnly(t *testing.T) {
	_, err := ParseArgs([]string{"/clear"})
	if err == nil {
		t.Error("expected error for interactive-only slash command /clear")
	}
}

func TestParseArgs_SlashClearErrorContainsCommandName(t *testing.T) {
	_, err := ParseArgs([]string{"/clear"})
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "interactive-only") {
		t.Errorf("error should mention 'interactive-only', got: %s", err.Error())
	}
}

// ─── Argument Parsing — Agents, Mcp, Skills Subcommands ───────────────────────

func TestParseArgs_AgentsSubcommand(t *testing.T) {
	action, err := ParseArgs([]string{"agents"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	_, ok := action.(*Agents)
	if !ok {
		t.Fatal("expected *Agents")
	}
}

func TestParseArgs_AgentsSubcommandWithArgs(t *testing.T) {
	action, err := ParseArgs([]string{"agents", "list"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	a, ok := action.(*Agents)
	if !ok {
		t.Fatal("expected *Agents")
	}
	if a.Args != "list" {
		t.Errorf("agents args = %q, want %q", a.Args, "list")
	}
}

func TestParseArgs_McpSubcommand(t *testing.T) {
	action, err := ParseArgs([]string{"mcp", "show", "my-server"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	m, ok := action.(*Mcp)
	if !ok {
		t.Fatal("expected *Mcp")
	}
	if m.Args != "show my-server" {
		t.Errorf("mcp args = %q, want %q", m.Args, "show my-server")
	}
}

func TestParseArgs_SkillsSubcommand(t *testing.T) {
	action, err := ParseArgs([]string{"skills"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	_, ok := action.(*Skills)
	if !ok {
		t.Fatal("expected *Skills")
	}
}

func TestParseArgs_SkillsSubcommandWithDollarPrefix(t *testing.T) {
	action, err := ParseArgs([]string{"skills", "$write_file"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Skills with $ prefix should be treated as Prompt
	if _, ok := action.(*Prompt); !ok {
		t.Fatal("expected *Prompt for skills with $ prefix")
	}
}

// ─── Argument Parsing — Dump Manifests ────────────────────────────────────────

func TestParseArgs_DumpManifests(t *testing.T) {
	action, err := ParseArgs([]string{"dump-manifests"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	_, ok := action.(*DumpManifests)
	if !ok {
		t.Fatal("expected *DumpManifests")
	}
}

func TestParseArgs_DumpManifestsWithDir(t *testing.T) {
	action, err := ParseArgs([]string{"dump-manifests", "--manifests-dir", "/tmp/manifests"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	d, ok := action.(*DumpManifests)
	if !ok {
		t.Fatal("expected *DumpManifests")
	}
	if d.ManifestsDir != "/tmp/manifests" {
		t.Errorf("manifests dir = %q, want %q", d.ManifestsDir, "/tmp/manifests")
	}
}

func TestParseArgs_DumpManifestsWithDirEquals(t *testing.T) {
	action, err := ParseArgs([]string{"dump-manifests", "--manifests-dir=/tmp/manifests"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	d, ok := action.(*DumpManifests)
	if !ok {
		t.Fatal("expected *DumpManifests")
	}
	if d.ManifestsDir != "/tmp/manifests" {
		t.Errorf("manifests dir = %q, want %q", d.ManifestsDir, "/tmp/manifests")
	}
}

func TestParseArgs_DumpManifestsUnknownOption(t *testing.T) {
	_, err := ParseArgs([]string{"dump-manifests", "--unknown"})
	if err == nil {
		t.Error("expected error for unknown dump-manifests option")
	}
}

func TestParseArgs_DumpManifestsMissingDirValue(t *testing.T) {
	_, err := ParseArgs([]string{"dump-manifests", "--manifests-dir"})
	if err == nil {
		t.Error("expected error for --manifests-dir without value")
	}
}

// ─── Argument Parsing — System Prompt ─────────────────────────────────────────

func TestParseArgs_SystemPrompt(t *testing.T) {
	action, err := ParseArgs([]string{"system-prompt"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	_, ok := action.(*PrintSystemPrompt)
	if !ok {
		t.Fatal("expected *PrintSystemPrompt")
	}
}

func TestParseArgs_SystemPromptWithCwd(t *testing.T) {
	action, err := ParseArgs([]string{"system-prompt", "--cwd", "/tmp/project"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	s, ok := action.(*PrintSystemPrompt)
	if !ok {
		t.Fatal("expected *PrintSystemPrompt")
	}
	if s.Cwd != "/tmp/project" {
		t.Errorf("cwd = %q, want %q", s.Cwd, "/tmp/project")
	}
}

func TestParseArgs_SystemPromptWithDate(t *testing.T) {
	action, err := ParseArgs([]string{"system-prompt", "--date", "2026-04-22"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	s, ok := action.(*PrintSystemPrompt)
	if !ok {
		t.Fatal("expected *PrintSystemPrompt")
	}
	if s.Date != "2026-04-22" {
		t.Errorf("date = %q, want %q", s.Date, "2026-04-22")
	}
}

func TestParseArgs_SystemPromptUnknownOption(t *testing.T) {
	_, err := ParseArgs([]string{"system-prompt", "--unknown"})
	if err == nil {
		t.Error("expected error for unknown system-prompt option")
	}
}

func TestParseArgs_SystemPromptMissingCwdValue(t *testing.T) {
	_, err := ParseArgs([]string{"system-prompt", "--cwd"})
	if err == nil {
		t.Error("expected error for --cwd without value")
	}
}

// ─── Argument Parsing — Bootstrap Plan ────────────────────────────────────────

func TestParseArgs_BootstrapPlan(t *testing.T) {
	action, err := ParseArgs([]string{"bootstrap-plan"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, ok := action.(*BootstrapPlan); !ok {
		t.Fatal("expected *BootstrapPlan")
	}
}

// ─── Argument Parsing — Chat ──────────────────────────────────────────────────

func TestParseArgs_Chat(t *testing.T) {
	action, err := ParseArgs([]string{"chat"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, ok := action.(*ChatAction); !ok {
		t.Fatal("expected *ChatAction")
	}
}

// ─── Argument Parsing — Short Flags ───────────────────────────────────────────

func TestParseArgs_ShortPromptFlag(t *testing.T) {
	action, err := ParseArgs([]string{"-p", "hello world"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	p, ok := action.(*Prompt)
	if !ok {
		t.Fatal("expected *Prompt for -p")
	}
	if p.Prompt != "hello world" {
		t.Errorf("prompt = %q, want %q", p.Prompt, "hello world")
	}
}

func TestParseArgs_ShortPromptFlagMissing(t *testing.T) {
	_, err := ParseArgs([]string{"-p"})
	if err == nil {
		t.Error("expected error for -p without value")
	}
}

func TestParseArgs_PrintFlag(t *testing.T) {
	action, err := ParseArgs([]string{"--print", "hello"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	p, ok := action.(*Prompt)
	if !ok {
		t.Fatal("expected *Prompt")
	}
	if p.OutputFormat != OutputText {
		t.Error("expected text output format after --print")
	}
}

// ─── Argument Parsing — Compact, Base Commit, Reasoning Effort ────────────────

func TestParseArgs_Compact(t *testing.T) {
	action, err := ParseArgs([]string{"--compact", "hello"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	p, ok := action.(*Prompt)
	if !ok {
		t.Fatal("expected *Prompt")
	}
	if !p.Compact {
		t.Error("expected compact=true")
	}
}

func TestParseArgs_BaseCommit(t *testing.T) {
	action, err := ParseArgs([]string{"--base-commit", "abc123", "hello"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	p, ok := action.(*Prompt)
	if !ok {
		t.Fatal("expected *Prompt")
	}
	if p.BaseCommit != "abc123" {
		t.Errorf("base commit = %q, want %q", p.BaseCommit, "abc123")
	}
}

func TestParseArgs_BaseCommitEquals(t *testing.T) {
	action, err := ParseArgs([]string{"--base-commit=abc123", "hello"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	p, ok := action.(*Prompt)
	if !ok {
		t.Fatal("expected *Prompt")
	}
	if p.BaseCommit != "abc123" {
		t.Errorf("base commit = %q, want %q", p.BaseCommit, "abc123")
	}
}

func TestParseArgs_BaseCommitMissingValue(t *testing.T) {
	_, err := ParseArgs([]string{"--base-commit"})
	if err == nil {
		t.Error("expected error for --base-commit without value")
	}
}

func TestParseArgs_ReasoningEffort(t *testing.T) {
	action, err := ParseArgs([]string{"--reasoning-effort", "medium", "hello"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	p, ok := action.(*Prompt)
	if !ok {
		t.Fatal("expected *Prompt")
	}
	if p.ReasoningEffort != "medium" {
		t.Errorf("reasoning effort = %q, want %q", p.ReasoningEffort, "medium")
	}
}

func TestParseArgs_ReasoningEffortEquals(t *testing.T) {
	action, err := ParseArgs([]string{"--reasoning-effort=low", "hello"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	p, ok := action.(*Prompt)
	if !ok {
		t.Fatal("expected *Prompt")
	}
	if p.ReasoningEffort != "low" {
		t.Errorf("reasoning effort = %q, want %q", p.ReasoningEffort, "low")
	}
}

func TestParseArgs_ReasoningEffortInvalid(t *testing.T) {
	_, err := ParseArgs([]string{"--reasoning-effort", "extreme"})
	if err == nil {
		t.Error("expected error for invalid reasoning effort")
	}
}

func TestParseArgs_AllowBroadCwd(t *testing.T) {
	action, err := ParseArgs([]string{"--allow-broad-cwd", "hello"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	p, ok := action.(*Prompt)
	if !ok {
		t.Fatal("expected *Prompt")
	}
	if !p.AllowBroadCwd {
		t.Error("expected allow-broad-cwd=true")
	}
}

// ─── Argument Parsing — Allowed Tools ─────────────────────────────────────────

func TestParseArgs_AllowedToolsLong(t *testing.T) {
	action, err := ParseArgs([]string{"--allowedTools", "bash", "--allowedTools", "read_file"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	r, ok := action.(*Repl)
	if !ok {
		t.Fatal("expected *Repl")
	}
	if len(r.AllowedTools) != 2 {
		t.Errorf("expected 2 allowed tools, got %d", len(r.AllowedTools))
	}
}

func TestParseArgs_AllowedToolsHyphen(t *testing.T) {
	action, err := ParseArgs([]string{"--allowed-tools", "bash"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	r, ok := action.(*Repl)
	if !ok {
		t.Fatal("expected *Repl")
	}
	if len(r.AllowedTools) != 1 || r.AllowedTools[0] != "bash" {
		t.Errorf("expected [bash], got %v", r.AllowedTools)
	}
}

func TestParseArgs_AllowedToolsEquals(t *testing.T) {
	action, err := ParseArgs([]string{"--allowed-tools=bash,glob"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	r, ok := action.(*Repl)
	if !ok {
		t.Fatal("expected *Repl")
	}
	if len(r.AllowedTools) != 1 || r.AllowedTools[0] != "bash,glob" {
		t.Errorf("expected [bash,glob], got %v", r.AllowedTools)
	}
}

func TestParseArgs_AllowedToolsMissingValue(t *testing.T) {
	_, err := ParseArgs([]string{"--allowedTools"})
	if err == nil {
		t.Error("expected error for --allowedTools without value")
	}
}

// ─── Argument Parsing — Theme ─────────────────────────────────────────────────

func TestParseArgs_Theme(t *testing.T) {
	action, err := ParseArgs([]string{"--theme", "light"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	r, ok := action.(*Repl)
	if !ok {
		t.Fatal("expected *Repl")
	}
	if r.Theme != "light" {
		t.Errorf("theme = %q, want %q", r.Theme, "light")
	}
}

func TestParseArgs_ThemeEquals(t *testing.T) {
	action, err := ParseArgs([]string{"--theme=dark"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	r, ok := action.(*Repl)
	if !ok {
		t.Fatal("expected *Repl")
	}
	if r.Theme != "dark" {
		t.Errorf("theme = %q, want %q", r.Theme, "dark")
	}
}

func TestParseArgs_ThemeMissingValue(t *testing.T) {
	_, err := ParseArgs([]string{"--theme"})
	if err == nil {
		t.Error("expected error for --theme without value")
	}
}

// ─── Argument Parsing — Unknown Options ───────────────────────────────────────

func TestParseArgs_UnknownOption(t *testing.T) {
	_, err := ParseArgs([]string{"--unknown-flag"})
	if err == nil {
		t.Error("expected error for unknown option")
	}
}

func TestParseArgs_UnknownOptionSuggestsHelp(t *testing.T) {
	_, err := ParseArgs([]string{"--unknwn"})
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "help") {
		t.Errorf("error should suggest --help, got: %s", err.Error())
	}
}

func TestParseArgs_UnknownOptionSuggestsCloseMatch(t *testing.T) {
	_, err := ParseArgs([]string{"--helo"})
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "Did you mean") {
		t.Errorf("error should suggest closest match, got: %s", err.Error())
	}
}

func TestParseArgs_UnknownOptionNoSuggestionForFar(t *testing.T) {
	_, err := ParseArgs([]string{"--zzzzzzzzzzzzzzz"})
	if err == nil {
		t.Fatal("expected error")
	}
	// Very different string — no suggestion expected
	if strings.Contains(err.Error(), "Did you mean") {
		t.Error("should not suggest for very different string")
	}
}

// ─── Argument Parsing — Combined Flags ────────────────────────────────────────

func TestParseArgs_CombinedFlags(t *testing.T) {
	action, err := ParseArgs([]string{
		"--model", "opus",
		"--output-format", "json",
		"--permission-mode", "read-only",
		"--compact",
		"--base-commit", "abc123",
		"--reasoning-effort", "high",
		"--allowedTools", "bash",
		"--theme", "dark",
		"explain this code",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	p, ok := action.(*Prompt)
	if !ok {
		t.Fatal("expected *Prompt")
	}
	if p.Model != "claude-opus-4-6" {
		t.Errorf("model = %q", p.Model)
	}
	if p.OutputFormat != OutputJSON {
		t.Error("expected JSON output")
	}
	if p.PermissionMode != config.PermissionReadOnly {
		t.Error("expected read-only permission")
	}
	if !p.Compact {
		t.Error("expected compact")
	}
	if p.BaseCommit != "abc123" {
		t.Errorf("base commit = %q", p.BaseCommit)
	}
	if p.ReasoningEffort != "high" {
		t.Errorf("reasoning effort = %q", p.ReasoningEffort)
	}
	if len(p.AllowedTools) != 1 {
		t.Errorf("allowed tools = %v", p.AllowedTools)
	}
}

// ─── Argument Parsing — Slash Commands with Subcommand Help ───────────────────

func TestParseArgs_LocalHelpStatus(t *testing.T) {
	action, err := ParseArgs([]string{"status", "--help"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, ok := action.(*HelpTopic); !ok {
		t.Fatal("expected *HelpTopic for status --help")
	}
}

func TestParseArgs_LocalHelpSandbox(t *testing.T) {
	action, err := ParseArgs([]string{"sandbox", "--help"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, ok := action.(*HelpTopic); !ok {
		t.Fatal("expected *HelpTopic for sandbox --help")
	}
}

func TestParseArgs_LocalHelpDoctor(t *testing.T) {
	action, err := ParseArgs([]string{"doctor", "--help"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, ok := action.(*HelpTopic); !ok {
		t.Fatal("expected *HelpTopic for doctor --help")
	}
}

func TestParseArgs_LocalHelpAcp(t *testing.T) {
	action, err := ParseArgs([]string{"acp", "--help"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, ok := action.(*HelpTopic); !ok {
		t.Fatal("expected *HelpTopic for acp --help")
	}
}

func TestParseArgs_LocalHelpInvalidTopic(t *testing.T) {
	// For an unrecognized subcommand, --help is passed through and the
	// whole thing becomes a bare prompt (no error is produced).
	action, err := ParseArgs([]string{"nonexistent", "--help"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, ok := action.(*Prompt); !ok {
		t.Fatalf("expected *Prompt for unrecognized subcommand, got %T", action)
	}
}

func TestParseArgs_LocalHelpWithShortFlag(t *testing.T) {
	action, err := ParseArgs([]string{"status", "-h"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, ok := action.(*HelpTopic); !ok {
		t.Fatal("expected *HelpTopic for status -h")
	}
}

// ─── Argument Parsing — Environment Variable Permission Mode ──────────────────

func TestParseArgs_EnvPermissionMode(t *testing.T) {
	os.Setenv("TASTECODE_PERMISSION_MODE", "read-only")
	defer os.Unsetenv("TASTECODE_PERMISSION_MODE")

	action, err := ParseArgs([]string{"hello"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	p, ok := action.(*Prompt)
	if !ok {
		t.Fatal("expected *Prompt")
	}
	if p.PermissionMode != config.PermissionReadOnly {
		t.Errorf("expected read-only from env, got %v", p.PermissionMode)
	}
}

func TestParseArgs_EnvPermissionModeInvalid(t *testing.T) {
	os.Setenv("TASTECODE_PERMISSION_MODE", "invalid-mode")
	defer os.Unsetenv("TASTECODE_PERMISSION_MODE")

	action, err := ParseArgs([]string{"hello"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	p, ok := action.(*Prompt)
	if !ok {
		t.Fatal("expected *Prompt")
	}
	// Invalid env should fall back to default (danger-full-access)
	if p.PermissionMode != config.PermissionDangerFullAccess {
		t.Errorf("expected danger-full-access fallback, got %v", p.PermissionMode)
	}
}

func TestParseArgs_ExplicitModeOverridesEnv(t *testing.T) {
	os.Setenv("TASTECODE_PERMISSION_MODE", "read-only")
	defer os.Unsetenv("TASTECODE_PERMISSION_MODE")

	action, err := ParseArgs([]string{"--permission-mode", "workspace-write", "hello"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	p, ok := action.(*Prompt)
	if !ok {
		t.Fatal("expected *Prompt")
	}
	if p.PermissionMode != config.PermissionWorkspaceWrite {
		t.Errorf("expected workspace-write (explicit overrides env), got %v", p.PermissionMode)
	}
}

// ─── Argument Parsing — CliAction Interface ───────────────────────────────────

func TestCliAction_Interface(t *testing.T) {
	var _ CliAction = (*Help)(nil)
	var _ CliAction = (*Version)(nil)
	var _ CliAction = (*Status)(nil)
	var _ CliAction = (*Sandbox)(nil)
	var _ CliAction = (*Doctor)(nil)
	var _ CliAction = (*Acp)(nil)
	var _ CliAction = (*Acpx)(nil)
	var _ CliAction = (*State)(nil)
	var _ CliAction = (*Init)(nil)
	var _ CliAction = (*Repl)(nil)
	var _ CliAction = (*Prompt)(nil)
	var _ CliAction = (*ResumeSession)(nil)
	var _ CliAction = (*Export)(nil)
	var _ CliAction = (*HelpTopic)(nil)
	var _ CliAction = (*ChatAction)(nil)
	var _ CliAction = (*DumpManifests)(nil)
	var _ CliAction = (*BootstrapPlan)(nil)
	var _ CliAction = (*Agents)(nil)
	var _ CliAction = (*Mcp)(nil)
	var _ CliAction = (*Skills)(nil)
	var _ CliAction = (*PrintSystemPrompt)(nil)
}

// ─── Argument Parsing — Edge Cases ────────────────────────────────────────────

func TestParseArgs_EmptyArgs(t *testing.T) {
	action, err := ParseArgs([]string{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, ok := action.(*Repl); !ok {
		t.Fatal("expected *Repl for empty args")
	}
}

func TestParseArgs_OnlyHelpFlag(t *testing.T) {
	action, err := ParseArgs([]string{"--help"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, ok := action.(*Help); !ok {
		t.Fatal("expected *Help")
	}
}

func TestParseArgs_MultipleUnknownOptions(t *testing.T) {
	_, err := ParseArgs([]string{"--foo", "--bar"})
	if err == nil {
		t.Error("expected error for multiple unknown options")
	}
}

func TestParseArgs_DashOnly(t *testing.T) {
	_, err := ParseArgs([]string{"-"})
	if err == nil {
		t.Error("expected error for bare dash")
	}
}

func TestParseArgs_DoubleDash(t *testing.T) {
	_, err := ParseArgs([]string{"--"})
	if err == nil {
		t.Error("expected error for --")
	}
}

// ─── Argument Parsing — Resolve Model Alias ───────────────────────────────────

func TestResolveModel(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"opus", "claude-opus-4-6"},
		{"sonnet", "claude-sonnet-4-6"},
		{"haiku", "claude-haiku-4-5-20251213"},
		{"claude-3-opus", "claude-3-opus"},
		{"", ""},
		{"custom-model", "custom-model"},
	}
	for _, tt := range tests {
		if got := resolveModel(tt.input); got != tt.want {
			t.Errorf("resolveModel(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

func TestResolveModel_AliasCaseInsensitive(t *testing.T) {
	if got := resolveModel("OPUS"); got != "claude-opus-4-6" {
		t.Errorf("resolveModel('OPUS') = %q, want 'claude-opus-4-6'", got)
	}
	if got := resolveModel("Sonnet"); got != "claude-sonnet-4-6" {
		t.Errorf("resolveModel('Sonnet') = %q, want 'claude-sonnet-4-6'", got)
	}
}

func TestGetDefaultModel(t *testing.T) {
	if got := getDefaultModel(); got != "claude-opus-4-6" {
		t.Errorf("getDefaultModel() = %q, want 'claude-opus-4-6'", got)
	}
}

// ─── Argument Parsing — Levenshtein Distance ──────────────────────────────────

func TestLevenshteinDistance(t *testing.T) {
	tests := []struct {
		a, b string
		want int
	}{
		{"", "", 0},
		{"abc", "", 3},
		{"", "abc", 3},
		{"abc", "abc", 0},
		{"abc", "abd", 1},
		{"abc", "xbcd", 2},
		{"kitten", "sitting", 3},
	}
	for _, tt := range tests {
		if got := levenshteinDistance(tt.a, tt.b); got != tt.want {
			t.Errorf("levenshteinDistance(%q, %q) = %d, want %d", tt.a, tt.b, got, tt.want)
		}
	}
}

// ─── Argument Parsing — Permission Mode Override Default ──────────────────────

func TestPermissionModeOverrideOrDefault(t *testing.T) {
	mode := config.PermissionReadOnly
	if got := permissionModeOverrideOrDefault(&mode); got != config.PermissionReadOnly {
		t.Errorf("expected read-only, got %v", got)
	}

	// nil override returns default (danger-full-access)
	if got := permissionModeOverrideOrDefault(nil); got != config.PermissionDangerFullAccess {
		t.Errorf("expected danger-full-access for nil override, got %v", got)
	}
}

// ─── Argument Parsing — Join Optional Args ────────────────────────────────────

func TestJoinOptionalArgs(t *testing.T) {
	if got := joinOptionalArgs([]string{"list"}); got != "list" {
		t.Errorf("got %q, want 'list'", got)
	}
	if got := joinOptionalArgs([]string{"show", "my-server"}); got != "show my-server" {
		t.Errorf("got %q, want 'show my-server'", got)
	}
	if got := joinOptionalArgs([]string{}); got != "" {
		t.Errorf("got %q, want empty", got)
	}
	if got := joinOptionalArgs([]string{"  "}); got != "" {
		t.Errorf("got %q, want empty for whitespace", got)
	}
}

// ─── Argument Parsing — Default Config Home ───────────────────────────────────

func TestDefaultConfigHome(t *testing.T) {
	os.Setenv("TASTECODE_CONFIG_HOME", "/custom/tastecode")
	defer os.Unsetenv("TASTECODE_CONFIG_HOME")

	if got := defaultConfigHome(); got != "/custom/tastecode" {
		t.Errorf("got %q, want '/custom/tastecode'", got)
	}
}

func TestDefaultConfigHome_UsesHomeDir(t *testing.T) {
	os.Unsetenv("TASTECODE_CONFIG_HOME")
	got := defaultConfigHome()
	if got == "" {
		t.Error("expected non-empty config home")
	}
	if !strings.HasSuffix(got, ".tastecode") {
		t.Errorf("expected path ending in '.tastecode', got %q", got)
	}
}

// ─── Integration: Help + Version round-trip via RenderHelp ────────────────────

func TestRenderHelp_ContainsAllSlashCommands(t *testing.T) {
	help := RenderHelp()
	commands := []string{
		"/help", "/status", "/sandbox", "/compact", "/clear",
		"/cost", "/resume", "/config", "/mcp", "/memory",
		"/init", "/diff", "/version", "/export", "/session",
		"/plugin", "/agents", "/skills", "/thinking", "/expand",
		"/history", "/doctor",
	}
	for _, cmd := range commands {
		if !strings.Contains(help, cmd) {
			t.Errorf("help should mention %q", cmd)
		}
	}
}

func TestRenderHelp_ContainsExamples(t *testing.T) {
	help := RenderHelp()
	examples := []string{
		"tastecode --model claude-opus",
		"tastecode --output-format json",
		"tastecode --compact",
		"tastecode --allowedTools",
		"tastecode --resume latest",
		"tastecode agents",
		"tastecode mcp show",
		"tastecode doctor",
	}
	for _, ex := range examples {
		if !strings.Contains(help, ex) {
			t.Errorf("help should contain example %q", ex)
		}
	}
}

func TestRenderHelp_ContainsSessionShortcuts(t *testing.T) {
	help := RenderHelp()
	if !strings.Contains(help, "Session shortcuts:") {
		t.Error("help should contain 'Session shortcuts:' section")
	}
	if !strings.Contains(help, "latest") {
		t.Error("help should mention 'latest' in session shortcuts")
	}
	if !strings.Contains(help, "/session list") {
		t.Error("help should mention /session list")
	}
}

// ─── Integration: ParseArgs → CliAction type dispatch in main ─────────────────

func TestAllCliActionTypesAreDistinct(t *testing.T) {
	// Verify that each action type is uniquely identifiable via type assertion
	actions := []CliAction{
		&Help{},
		&Version{},
		&Status{},
		&Sandbox{},
		&Doctor{},
		&Acp{},
		&State{},
		&Init{},
		&Repl{},
		&Prompt{},
		&ResumeSession{},
		&Export{},
		&HelpTopic{},
		&ChatAction{},
		&DumpManifests{},
		&BootstrapPlan{},
		&Agents{},
		&Mcp{},
		&Skills{},
		&PrintSystemPrompt{},
	}

	seen := make(map[string]bool)
	for _, a := range actions {
		name := fmt.Sprintf("%T", a)
		if seen[name] {
			t.Errorf("duplicate action type: %s", name)
		}
		seen[name] = true
	}
}

// ─── Integration: OutputFormat consistency ────────────────────────────────────

func TestOutputFormatJSON_MatchesOutputFormatText(t *testing.T) {
	if OutputJSON == OutputText {
		t.Error("OutputJSON and OutputText should be distinct")
	}
	if OutputJSON.String() == OutputText.String() {
		t.Error("OutputJSON and OutputText String() should differ")
	}
}

// ─── Integration: Model resolution consistency ────────────────────────────────

func TestAllModelAliasesResolve(t *testing.T) {
	aliases := []string{"opus", "sonnet", "haiku"}
	for _, alias := range aliases {
		resolved := resolveModel(alias)
		if resolved == "" {
			t.Errorf("alias %q should resolve to a non-empty model", alias)
		}
		if !strings.HasPrefix(resolved, "claude-") {
			t.Errorf("alias %q should resolve to a claude-* model, got %q", alias, resolved)
		}
	}
}

// ─── Integration: Reasoning effort validation ─────────────────────────────────

func TestIsValidReasoningEffort(t *testing.T) {
	valid := []string{"none", "minimal", "low", "medium", "high", "xhigh"}
	for _, v := range valid {
		if !isValidReasoningEffort(v) {
			t.Errorf("'%s' should be valid", v)
		}
	}
	invalid := []string{"extreme", "max", "low-medium", "", "HIGH"}
	for _, v := range invalid {
		if isValidReasoningEffort(v) {
			t.Errorf("'%s' should be invalid", v)
		}
	}
}

// ─── Integration: Local help subcommand detection ─────────────────────────────

func TestIsLocalHelpSubcommand(t *testing.T) {
	local := []string{"prompt", "version", "state", "init", "export", "commit", "pr", "issue", "agents", "skills"}
	for _, cmd := range local {
		if !isLocalHelpSubcommand(cmd) {
			t.Errorf("'%s' should be a local help subcommand", cmd)
		}
	}
	nonLocal := []string{"status", "sandbox", "doctor", "mcp"}
	for _, cmd := range nonLocal {
		if isLocalHelpSubcommand(cmd) {
			t.Errorf("'%s' should NOT be a local help subcommand", cmd)
		}
	}
}

func TestIsHelpFlag(t *testing.T) {
	if !isHelpFlag("--help") {
		t.Error("--help should be a help flag")
	}
	if !isHelpFlag("-h") {
		t.Error("-h should be a help flag")
	}
	if isHelpFlag("--version") {
		t.Error("--version should NOT be a help flag")
	}
}

// ─── Integration: parseSingleWordCommandAlias completeness ────────────────────

func TestParseSingleWordCommandAlias_AllAliases(t *testing.T) {
	aliases := map[string]func() CliAction{
		"help":    func() CliAction { return &Help{} },
		"version": func() CliAction { return &Version{} },
		"status":  func() CliAction { return &Status{} },
		"sandbox": func() CliAction { return &Sandbox{} },
		"doctor":  func() CliAction { return &Doctor{} },
		"state":   func() CliAction { return &State{} },
	}

	for alias, expected := range aliases {
		action := parseSingleWordCommandAlias(alias, "", nil, OutputText)
		if action == nil {
			t.Errorf("'%s' should produce a non-nil action", alias)
			continue
		}
		// Compare type names since we can't compare function pointers
		if fmt.Sprintf("%T", action) != fmt.Sprintf("%T", expected()) {
			t.Errorf("'%s' produced %T, expected %T", alias, action, expected())
		}
	}
}

func TestParseSingleWordCommandAlias_Unknown(t *testing.T) {
	action := parseSingleWordCommandAlias("nonexistent", "", nil, OutputText)
	if action != nil {
		t.Error("unknown command should return nil action")
	}
}

// ─── Integration: parseDirectSlashCLIAction completeness ──────────────────────

func TestParseDirectSlashCLIAction_Help(t *testing.T) {
	action, err := parseDirectSlashCLIAction(
		[]string{"/help"}, "claude-sonnet", OutputText, nil,
		config.PermissionReadOnly, false, "", "", false,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, ok := action.(*Help); !ok {
		t.Fatal("expected *Help")
	}
}

func TestParseDirectSlashCLIAction_Agents(t *testing.T) {
	action, err := parseDirectSlashCLIAction(
		[]string{"/agents"}, "", OutputText, nil,
		config.PermissionReadOnly, false, "", "", false,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, ok := action.(*Agents); !ok {
		t.Fatal("expected *Agents")
	}
}

func TestParseDirectSlashCLIAction_Mcp(t *testing.T) {
	action, err := parseDirectSlashCLIAction(
		[]string{"/mcp"}, "", OutputText, nil,
		config.PermissionReadOnly, false, "", "", false,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, ok := action.(*Mcp); !ok {
		t.Fatal("expected *Mcp")
	}
}

func TestParseDirectSlashCLIAction_InteractiveOnly(t *testing.T) {
	_, err := parseDirectSlashCLIAction(
		[]string{"/clear"}, "", OutputText, nil,
		config.PermissionReadOnly, false, "", "", false,
	)
	if err == nil {
		t.Error("expected error for interactive-only command")
	}
}

// ─── Integration: parseResumeArgs completeness ────────────────────────────────

func TestParseResumeArgs(t *testing.T) {
	action, err := parseResumeArgs([]string{"latest"}, OutputText)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	r, ok := action.(*ResumeSession)
	if !ok {
		t.Fatal("expected *ResumeSession")
	}
	if r.SessionPath != "latest" {
		t.Errorf("session path = %q, want %q", r.SessionPath, "latest")
	}
}

func TestParseResumeArgs_WithCommands(t *testing.T) {
	action, err := parseResumeArgs([]string{"latest", "/status", "/diff"}, OutputJSON)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	r, ok := action.(*ResumeSession)
	if !ok {
		t.Fatal("expected *ResumeSession")
	}
	if r.SessionPath != "latest" {
		t.Errorf("session path = %q", r.SessionPath)
	}
	if r.OutputFormat != OutputJSON {
		t.Error("expected JSON output format")
	}
	if len(r.Commands) != 2 {
		t.Errorf("expected 2 commands, got %d: %v", len(r.Commands), r.Commands)
	}
}

func TestParseResumeArgs_NoSlashCommandAfterPath(t *testing.T) {
	_, err := parseResumeArgs([]string{"latest", "not-slash"}, OutputText)
	if err == nil {
		t.Error("expected error for non-slash trailing arg")
	}
}

// ─── Integration: parseExportArgs completeness ────────────────────────────────

func TestParseExportArgs_Defaults(t *testing.T) {
	action, err := parseExportArgs([]string{}, OutputText)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	e, ok := action.(*Export)
	if !ok {
		t.Fatal("expected *Export")
	}
	if e.SessionReference != "latest" {
		t.Errorf("session reference = %q, want %q", e.SessionReference, "latest")
	}
}

func TestParseExportArgs_AllOptions(t *testing.T) {
	action, err := parseExportArgs(
		[]string{"--session", "my-session", "--output", "export.md"},
		OutputJSON,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	e, ok := action.(*Export)
	if !ok {
		t.Fatal("expected *Export")
	}
	if e.SessionReference != "my-session" {
		t.Errorf("session = %q", e.SessionReference)
	}
	if e.OutputPath != "export.md" {
		t.Errorf("output = %q", e.OutputPath)
	}
	if e.OutputFormat != OutputJSON {
		t.Error("expected JSON output format")
	}
}

// ─── Integration: parseSystemPromptArgs completeness ──────────────────────────

func TestParseSystemPromptArgs_Defaults(t *testing.T) {
	action, err := parseSystemPromptArgs([]string{}, OutputText)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	s, ok := action.(*PrintSystemPrompt)
	if !ok {
		t.Fatal("expected *PrintSystemPrompt")
	}
	// date defaults to "unknown" when not provided
	if s.Date != "unknown" {
		t.Errorf("date should default to 'unknown', got %q", s.Date)
	}
}

func TestParseSystemPromptArgs_AllOptions(t *testing.T) {
	action, err := parseSystemPromptArgs(
		[]string{"--cwd", "/tmp/project", "--date", "2026-04-22"},
		OutputJSON,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	s, ok := action.(*PrintSystemPrompt)
	if !ok {
		t.Fatal("expected *PrintSystemPrompt")
	}
	if s.Cwd != "/tmp/project" {
		t.Errorf("cwd = %q", s.Cwd)
	}
	if s.Date != "2026-04-22" {
		t.Errorf("date = %q", s.Date)
	}
}

// ─── Integration: dump-manifests args parsing ─────────────────────────────────

func TestParseDumpManifestsArgs_Defaults(t *testing.T) {
	action, err := parseDumpManifestsArgs([]string{}, OutputText)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	d, ok := action.(*DumpManifests)
	if !ok {
		t.Fatal("expected *DumpManifests")
	}
	if d.ManifestsDir != "" {
		t.Errorf("expected empty manifests dir, got %q", d.ManifestsDir)
	}
}

// ─── Integration: BootstrapPlan ───────────────────────────────────────────────

func TestParseArgs_BootstrapPlanJSON(t *testing.T) {
	action, err := ParseArgs([]string{"bootstrap-plan", "--output-format", "json"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	b, ok := action.(*BootstrapPlan)
	if !ok {
		t.Fatal("expected *BootstrapPlan")
	}
	if b.OutputFormat != OutputJSON {
		t.Error("expected JSON output format")
	}
}

// ─── Integration: Slash command subcommand help ───────────────────────────────

func TestParseArgs_AgentsHelp(t *testing.T) {
	action, err := ParseArgs([]string{"agents", "--help"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, ok := action.(*HelpTopic); !ok {
		t.Fatal("expected *HelpTopic for agents --help")
	}
}

func TestParseArgs_McpHelp(t *testing.T) {
	action, err := ParseArgs([]string{"mcp", "--help"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, ok := action.(*HelpTopic); !ok {
		t.Fatal("expected *HelpTopic for mcp --help")
	}
}

// ─── Integration: Config-based model resolution ───────────────────────────────

func TestResolveModelAliasWithConfig_EmptyModel(t *testing.T) {
	// When model is empty, should fall back to default model
	resolved := resolveModelAliasWithConfig("")
	if resolved == "" {
		t.Error("empty model should resolve to default model")
	}
}

func TestResolveModelAliasWithConfig_BuiltinAlias(t *testing.T) {
	resolved := resolveModelAliasWithConfig("opus")
	if resolved != "claude-opus-4-6" {
		t.Errorf("opus should resolve to claude-opus-4-6, got %q", resolved)
	}
}

func TestResolveModelAliasWithConfig_CustomModel(t *testing.T) {
	resolved := resolveModelAliasWithConfig("custom-model-v1")
	if resolved != "custom-model-v1" {
		t.Errorf("custom model should pass through unchanged, got %q", resolved)
	}
}

// ─── Integration: Slash command registry (slash_commands.go) ──────────────────

func TestCommandRegistry_RegisterAndHandle(t *testing.T) {
	reg := NewCommandRegistry()
	reg.Register(&SlashHandler{
		Name:        "test-cmd",
		Description: "Test command",
		Handler:     func(args string) string { return "handled: " + args },
	})

	result, ok := reg.Handle("/test-cmd hello")
	if !ok {
		t.Fatal("expected command to be handled")
	}
	if result != "handled: hello" {
		t.Errorf("result = %q, want %q", result, "handled: hello")
	}
}

func TestCommandRegistry_UnknownCommand(t *testing.T) {
	reg := NewCommandRegistry()
	result, ok := reg.Handle("/nonexistent")
	if !ok {
		t.Fatal("expected unknown command to still return ok=true")
	}
	if !strings.Contains(result, "Unknown command") {
		t.Errorf("expected unknown command message, got %q", result)
	}
}

func TestCommandRegistry_NonSlashInput(t *testing.T) {
	reg := NewCommandRegistry()
	_, ok := reg.Handle("hello world")
	if ok {
		t.Error("non-slash input should return ok=false")
	}
}

func TestCommandRegistry_Help(t *testing.T) {
	reg := NewCommandRegistry()
	reg.Register(&SlashHandler{
		Name:        "cmd-a",
		Description: "Command A",
	})
	reg.Register(&SlashHandler{
		Name:        "cmd-b",
		Description: "Command B",
	})

	help := reg.Help()
	if !strings.Contains(help, "=== Available Commands ===") {
		t.Error("help should contain header")
	}
	if !strings.Contains(help, "/cmd-a") || !strings.Contains(help, "Command A") {
		t.Error("help should contain cmd-a")
	}
	if !strings.Contains(help, "/cmd-b") || !strings.Contains(help, "Command B") {
		t.Error("help should contain cmd-b")
	}
}

func TestCommandRegistry_CaseInsensitive(t *testing.T) {
	reg := NewCommandRegistry()
	reg.Register(&SlashHandler{
		Name:    "MYCMD",
		Handler: func(args string) string { return "ok" },
	})

	_, ok := reg.Handle("/mycmd")
	if !ok {
		t.Error("command lookup should be case-insensitive")
	}
}

func TestCommandRegistry_BuiltinCommands(t *testing.T) {
	reg := NewCommandRegistry()
	registerBuiltinCommands(reg)

	// Test a few built-in commands
	tests := []struct {
		input    string
		expected string
	}{
		{"/help", "=== Available Commands ==="},
		{"/status", "active"},
		{"/clear", "Conversation cleared"},
		{"/quit", "Exiting"},
		{"/tools", "Available tools"},
	}
	for _, tt := range tests {
		result, ok := reg.Handle(tt.input)
		if !ok {
			t.Errorf("handle(%q) should succeed", tt.input)
			continue
		}
		if !strings.Contains(result, tt.expected) {
			t.Errorf("handle(%q) result = %q, expected to contain %q", tt.input, result, tt.expected)
		}
	}
}

func TestCommandRegistry_ModelCommand(t *testing.T) {
	reg := NewCommandRegistry()
	reg.Register(&SlashHandler{
		Name:        "model",
		Description: "Switch model",
		Handler: func(args string) string {
			if args == "" {
				return "Usage: /model <model-name>"
			}
			return "Switched to: " + strings.TrimSpace(args)
		},
	})

	result, _ := reg.Handle("/model claude-opus")
	if result != "Switched to: claude-opus" {
		t.Errorf("result = %q, want %q", result, "Switched to: claude-opus")
	}

	result, _ = reg.Handle("/model")
	if result != "Usage: /model <model-name>" {
		t.Errorf("result = %q, want %q", result, "Usage: /model <model-name>")
	}
}

func TestCommandRegistry_LaneCommand(t *testing.T) {
	reg := NewCommandRegistry()
	reg.Register(&SlashHandler{
		Name:        "lane",
		Description: "Manage lanes",
		Handler: func(args string) string {
			parts := strings.Fields(args)
			if len(parts) == 0 {
				return "Usage: /lane <create|list|switch> [name]"
			}
			switch parts[0] {
			case "create":
				return "Lane created: " + parts[1]
			case "list":
				return "Active lanes:\n- main"
			case "switch":
				return "Switched to: " + parts[1]
			default:
				return "Unknown action"
			}
		},
	})

	tests := []struct {
		input    string
		expected string
	}{
		{"/lane create feature-x", "Lane created: feature-x"},
		{"/lane list", "Active lanes:\n- main"},
		{"/lane switch main", "Switched to: main"},
		{"/lane", "Usage: /lane <create|list|switch> [name]"},
	}
	for _, tt := range tests {
		result, ok := reg.Handle(tt.input)
		if !ok {
			t.Errorf("handle(%q) should succeed", tt.input)
			continue
		}
		if result != tt.expected {
			t.Errorf("handle(%q) = %q, want %q", tt.input, result, tt.expected)
		}
	}
}

func TestCommandRegistry_ConfigCommand(t *testing.T) {
	reg := NewCommandRegistry()
	reg.Register(&SlashHandler{
		Name:        "config",
		Description: "View config",
		Handler: func(args string) string {
			parts := strings.Fields(args)
			if len(parts) == 0 {
				return "Usage: /config <key> [value]"
			}
			if len(parts) > 1 {
				return "Set " + parts[0] + " = " + parts[1]
			}
			return parts[0] + " = (current value)"
		},
	})

	result, _ := reg.Handle("/config model claude-opus")
	if result != "Set model = claude-opus" {
		t.Errorf("result = %q, want %q", result, "Set model = claude-opus")
	}

	result, _ = reg.Handle("/config model")
	if result != "model = (current value)" {
		t.Errorf("result = %q, want %q", result, "model = (current value)")
	}
}

// ─── Integration: OutputFormat JSON output format ─────────────────────────────

func TestOutputFormatJSON_String(t *testing.T) {
	if OutputJSON.String() != "json" {
		t.Errorf("OutputJSON.String() = %q, want %q", OutputJSON.String(), "json")
	}
}

func TestOutputFormatText_String(t *testing.T) {
	if OutputText.String() != "text" {
		t.Errorf("OutputText.String() = %q, want %q", OutputText.String(), "text")
	}
}

// ─── Integration: Config type consistency with Rust ───────────────────────────

func TestPermissionModeConsistency(t *testing.T) {
	// Verify all permission modes have consistent String() representations
	modes := []config.PermissionMode{
		config.PermissionReadOnly,
		config.PermissionWorkspaceWrite,
		config.PermissionDangerFullAccess,
	}
	expected := []string{"read-only", "workspace-write", "danger-full-access"}
	for i, m := range modes {
		if m.String() != expected[i] {
			t.Errorf("PermissionMode %d String() = %q, want %q", m, m.String(), expected[i])
		}
	}
}

func TestProviderConsistency(t *testing.T) {
	providers := []config.Provider{
		config.ProviderAnthropic,
		config.ProviderOpenAI,
		config.ProviderXAI,
		config.ProviderDashScope,
	}
	expected := []string{"anthropic", "openai", "xai", "dashscope"}
	for i, p := range providers {
		if p.String() != expected[i] {
			t.Errorf("Provider %d String() = %q, want %q", p, p.String(), expected[i])
		}
	}
}

// ─── Integration: ConfigLoader path discovery ─────────────────────────────────

func TestConfigLoaderDiscover_StandardPaths(t *testing.T) {
	tmpDir := t.TempDir()
	l := config.NewConfigLoader(tmpDir, filepath.Join(tmpDir, ".tastecode"))

	// Create project-level config
	os.WriteFile(filepath.Join(tmpDir, ".tastecode.json"), []byte(`{}`), 0644)

	entries := l.Discover()
	if len(entries) == 0 {
		t.Error("expected at least one config entry")
	}

	// Verify precedence order (user before project)
	for i := 0; i < len(entries)-1; i++ {
		if entries[i].Source >= entries[i+1].Source {
			t.Errorf("entries not in correct precedence order at index %d", i)
		}
	}
}

func TestParseMonitorCommand(t *testing.T) {
	action, err := ParseArgs([]string{"monitor", "--host", "127.0.0.1", "--port", "9999", "--token", "secret", "--retention-days", "14", "--pprof"})
	if err != nil {
		t.Fatalf("ParseArgs: %v", err)
	}
	monitor, ok := action.(*Monitor)
	if !ok {
		t.Fatalf("action = %T, want *Monitor", action)
	}
	if monitor.Host != "127.0.0.1" || monitor.Port != 9999 || monitor.Token != "secret" || monitor.RetentionDays != 14 || !monitor.Pprof {
		t.Fatalf("monitor = %+v", monitor)
	}
}

func TestParseMonitorCommandRejectsMissingToken(t *testing.T) {
	_, err := ParseArgs([]string{"monitor", "--host", "127.0.0.1"})
	if err == nil || !strings.Contains(err.Error(), "--token is required") {
		t.Fatalf("err = %v, want token required", err)
	}
}
