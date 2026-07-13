// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"context"
	"strings"
	"testing"
)

// --- GlobalToolRegistry ---

func TestGlobalToolRegistryBuiltinNames(t *testing.T) {
	reg := NewGlobalToolRegistry()
	defs := reg.Definitions(nil)
	if len(defs) == 0 {
		t.Fatal("expected at least one tool definition")
	}
	nameSet := make(map[string]struct{}, len(defs))
	for _, d := range defs {
		nameSet[d.Name] = struct{}{}
	}
	for _, expected := range []string{"bash", "read_file", "write_file", "edit_file", "glob_search", "grep_search", "rg", "video", "codebase_explore", "cmd", "windows_status"} {
		if _, ok := nameSet[expected]; !ok {
			t.Errorf("missing expected tool: %s", expected)
		}
	}
}

// TestAPIToolDefinitionsIncludeAllBuiltins verifies the behavior covered by api tool
// definitions include all builtins.
func TestAPIToolDefinitionsIncludeAllBuiltins(t *testing.T) {
	reg := NewGlobalToolRegistry()
	defs := reg.Definitions(nil)
	apiDefs := apiToolDefinitions(defs)

	if len(apiDefs) != len(mvpToolSpecs()) {
		t.Fatalf("API tool definition count = %d; want all %d built-ins", len(apiDefs), len(mvpToolSpecs()))
	}

	apiNames := make(map[string]struct{}, len(apiDefs))
	for _, def := range apiDefs {
		apiNames[def.Name] = struct{}{}
		if len(def.InputSchema) == 0 {
			t.Fatalf("API tool %q has empty input schema", def.Name)
		}
	}

	for _, spec := range mvpToolSpecs() {
		if _, ok := apiNames[spec.Name]; !ok {
			t.Fatalf("built-in tool %q is missing from API tool definitions", spec.Name)
		}
	}
}

// TestGlobalToolRegistryWithPluginToolsConflict verifies the behavior covered by global tool
// registry with plugin tools conflict.
func TestGlobalToolRegistryWithPluginToolsConflict(t *testing.T) {
	reg := NewGlobalToolRegistry()
	// Adding a plugin tool with a builtin name should fail
	conflicting := []PluginTool{&fakePluginTool{name: "bash"}}
	_, err := reg.WithPluginTools(conflicting)
	if err == nil {
		t.Fatal("expected error for conflicting plugin tool name")
	}
	if !strings.Contains(err.Error(), "bash") {
		t.Errorf("error should mention conflicting name, got: %v", err)
	}
}

// TestGlobalToolRegistryWithPluginToolsDuplicate verifies the behavior covered by global tool
// registry with plugin tools duplicate.
func TestGlobalToolRegistryWithPluginToolsDuplicate(t *testing.T) {
	reg := NewGlobalToolRegistry()
	dups := []PluginTool{
		&fakePluginTool{name: "my_tool"},
		&fakePluginTool{name: "my_tool"},
	}
	_, err := reg.WithPluginTools(dups)
	if err == nil {
		t.Fatal("expected error for duplicate plugin tool name")
	}
}

// TestGlobalToolRegistryWithPluginToolsSuccess verifies the behavior covered by global tool
// registry with plugin tools success.
func TestGlobalToolRegistryWithPluginToolsSuccess(t *testing.T) {
	reg := NewGlobalToolRegistry()
	plugins := []PluginTool{&fakePluginTool{name: "my_custom_tool"}}
	reg2, err := reg.WithPluginTools(plugins)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defs := reg2.Definitions(nil)
	var found bool
	for _, d := range defs {
		if d.Name == "my_custom_tool" {
			found = true
		}
	}
	if !found {
		t.Error("expected my_custom_tool in definitions")
	}
}

// TestGlobalToolRegistryWithRuntimeToolsConflict verifies the behavior covered by global tool
// registry with runtime tools conflict.
func TestGlobalToolRegistryWithRuntimeToolsConflict(t *testing.T) {
	reg := NewGlobalToolRegistry()
	rt := []RuntimeToolDefinition{{Name: "bash", RequiredPermission: PermissionReadOnly}}
	_, err := reg.WithRuntimeTools(rt)
	if err == nil {
		t.Fatal("expected conflict error for runtime tool named 'bash'")
	}
}

// TestGlobalToolRegistryNormalizeAllowedToolsEmpty verifies the behavior covered by global
// tool registry normalize allowed tools empty.
func TestGlobalToolRegistryNormalizeAllowedToolsEmpty(t *testing.T) {
	reg := NewGlobalToolRegistry()
	result, err := reg.NormalizeAllowedTools(nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result != nil {
		t.Error("expected nil for empty allowed tools")
	}
}

// TestGlobalToolRegistryNormalizeAllowedToolsAliases verifies the behavior covered by global
// tool registry normalize allowed tools aliases.
func TestGlobalToolRegistryNormalizeAllowedToolsAliases(t *testing.T) {
	reg := NewGlobalToolRegistry()
	result, err := reg.NormalizeAllowedTools([]string{"read", "write", "grep", "ripgrep"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil allowed set")
	}
	for _, expected := range []string{"read_file", "write_file", "grep_search", "rg"} {
		if !hasKey(*result, expected) {
			t.Errorf("expected %s in allowed tools", expected)
		}
	}
}

// TestGlobalToolRegistryNormalizeAllowedToolsUnknown verifies the behavior covered by global
// tool registry normalize allowed tools unknown.
func TestGlobalToolRegistryNormalizeAllowedToolsUnknown(t *testing.T) {
	reg := NewGlobalToolRegistry()
	_, err := reg.NormalizeAllowedTools([]string{"nonexistent_tool_xyz"})
	if err == nil {
		t.Fatal("expected error for unknown tool name")
	}
}

// TestGlobalToolRegistryDefinitionsFilter verifies the behavior covered by global tool
// registry definitions filter.
func TestGlobalToolRegistryDefinitionsFilter(t *testing.T) {
	reg := NewGlobalToolRegistry()
	allowed := map[string]struct{}{"bash": {}, "read_file": {}}
	defs := reg.Definitions(&allowed)
	if len(defs) != 2 {
		t.Errorf("expected 2 definitions, got %d", len(defs))
	}
	for _, d := range defs {
		if _, ok := allowed[d.Name]; !ok {
			t.Errorf("unexpected tool %s in filtered definitions", d.Name)
		}
	}
}

// TestGlobalToolRegistryHasRuntimeTool verifies the behavior covered by global tool registry
// has runtime tool.
func TestGlobalToolRegistryHasRuntimeTool(t *testing.T) {
	reg := NewGlobalToolRegistry()
	if reg.HasRuntimeTool("bash") {
		t.Error("bash is a builtin, not a runtime tool")
	}
	rt := []RuntimeToolDefinition{{Name: "custom_rt", RequiredPermission: PermissionReadOnly}}
	reg2, err := reg.WithRuntimeTools(rt)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !reg2.HasRuntimeTool("custom_rt") {
		t.Error("expected custom_rt to be a runtime tool")
	}
}

// TestGlobalToolRegistrySearch verifies the behavior covered by global tool registry search.
func TestGlobalToolRegistrySearch(t *testing.T) {
	reg := NewGlobalToolRegistry()
	// Search for a deferred tool (base tools like bash are excluded from search)
	out := reg.Search("web_search", 5)
	if out.Query != "web_search" {
		t.Errorf("expected query 'web_search', got %q", out.Query)
	}
	if len(out.Matches) == 0 {
		t.Error("expected at least one search match for 'web_search'")
	}
	// Verify total deferred tools count is sane
	if out.TotalDeferredTools == 0 {
		t.Error("expected non-zero TotalDeferredTools")
	}
}

// TestGlobalToolRegistrySearchNoMatches verifies the behavior covered by global tool registry
// search no matches.
func TestGlobalToolRegistrySearchNoMatches(t *testing.T) {
	reg := NewGlobalToolRegistry()
	out := reg.Search("zzzznotarealtools", 5)
	if len(out.Matches) > 0 {
		t.Errorf("expected no matches for nonsense query, got %d", len(out.Matches))
	}
}

// --- NormalizeToolName ---

func TestNormalizeToolName(t *testing.T) {
	cases := []struct{ in, want string }{
		{"bash", "bash"},
		{"Read-File", "read_file"},
		{"  BASH  ", "bash"},
		{"grep_search", "grep_search"},
	}
	for _, c := range cases {
		if got := NormalizeToolName(c.in); got != c.want {
			t.Errorf("NormalizeToolName(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// --- NormalizeToolSearchQuery ---

func TestNormalizeToolSearchQuery(t *testing.T) {
	if got := NormalizeToolSearchQuery("  BASH  "); got != "bash" {
		t.Errorf("expected 'bash', got %q", got)
	}
	if got := NormalizeToolSearchQuery("Read-File"); got != "read_file" {
		t.Errorf("expected 'read_file', got %q", got)
	}
}

// --- searchToolSpecs ---

func TestSearchToolSpecsExactMatch(t *testing.T) {
	specs := []SearchableToolSpec{
		{Name: "bash", Description: "Execute a shell command"},
		{Name: "read_file", Description: "Read a file"},
	}
	matches := searchToolSpecs("bash", 5, specs)
	if len(matches) == 0 {
		t.Fatal("expected match for 'bash'")
	}
	if matches[0].Name != "bash" {
		t.Errorf("expected first match 'bash', got %q", matches[0].Name)
	}
}

// TestSearchToolSpecsPrefixMatch verifies the behavior covered by search tool specs prefix match.
func TestSearchToolSpecsPrefixMatch(t *testing.T) {
	specs := []SearchableToolSpec{
		{Name: "web_fetch", Description: "Fetch a URL"},
		{Name: "web_search", Description: "Search the web"},
	}
	matches := searchToolSpecs("web", 5, specs)
	if len(matches) < 2 {
		t.Errorf("expected 2 prefix matches for 'web', got %d", len(matches))
	}
}

// TestSearchToolSpecsDescriptionMatch verifies the behavior covered by search tool specs
// description match.
func TestSearchToolSpecsDescriptionMatch(t *testing.T) {
	specs := []SearchableToolSpec{
		{Name: "my_tool", Description: "searches through files"},
	}
	matches := searchToolSpecs("searches", 5, specs)
	if len(matches) == 0 {
		t.Fatal("expected description match for 'searches'")
	}
}

// TestSearchToolSpecsDoesNotMatchInsideDescriptionWord verifies the behavior covered by search
// tool specs does not match inside description word.
func TestSearchToolSpecsDoesNotMatchInsideDescriptionWord(t *testing.T) {
	specs := []SearchableToolSpec{
		{Name: "browser_press", Description: "Send a keyboard key press to the active browser page."},
		{Name: "board_search", Description: "Search issue boards."},
	}
	matches := searchToolSpecs("board", 5, specs)
	if len(matches) != 1 || matches[0].Name != "board_search" {
		t.Fatalf("expected only board_search for board query, got %#v", matches)
	}
}

// TestSearchToolSpecsMultiTermQueryRequiresAllTerms verifies the behavior covered by search
// tool specs multi term query requires all terms.
func TestSearchToolSpecsMultiTermQueryRequiresAllTerms(t *testing.T) {
	specs := []SearchableToolSpec{
		{Name: "issue_board_search", Description: "Search issue boards."},
		{Name: "issue_tracker", Description: "Search issues."},
		{Name: "storyboard", Description: "Create storyboards."},
	}
	matches := searchToolSpecs("issue board", 5, specs)
	if len(matches) != 1 || matches[0].Name != "issue_board_search" {
		t.Fatalf("expected only issue_board_search for issue board query, got %#v", matches)
	}
}

// TestSearchToolSpecsSortsHigherScoresFirst verifies the behavior covered by search tool specs
// sorts higher scores first.
func TestSearchToolSpecsSortsHigherScoresFirst(t *testing.T) {
	specs := []SearchableToolSpec{
		{Name: "helper", Description: "Alpha support helper."},
		{Name: "alpha", Description: "Alpha support helper."},
	}
	matches := searchToolSpecs("alpha", 5, specs)
	if len(matches) < 2 {
		t.Fatalf("expected both alpha matches, got %#v", matches)
	}
	if matches[0].Name != "alpha" {
		t.Fatalf("expected exact name match first, got %#v", matches)
	}
}

// TestSearchToolSpecsMaxResults verifies the behavior covered by search tool specs max results.
func TestSearchToolSpecsMaxResults(t *testing.T) {
	specs := make([]SearchableToolSpec, 20)
	for i := range specs {
		specs[i] = SearchableToolSpec{Name: "tool", Description: "a tool"}
	}
	matches := searchToolSpecs("tool", 3, specs)
	if len(matches) > 3 {
		t.Errorf("expected at most 3 results, got %d", len(matches))
	}
}

// --- AllowedToolsForSubagent ---

func TestAllowedToolsForSubagentExplore(t *testing.T) {
	tools := AllowedToolsForSubagent("Explore")
	for _, expected := range []string{"read_file", "glob_search", "grep_search", "codebase_explore"} {
		found := false
		for _, t := range tools {
			if t == expected {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("Explore subagent missing expected tool: %s", expected)
		}
	}
	// Explore should not have bash
	for _, toolName := range tools {
		if toolName == "bash" {
			t.Errorf("Explore subagent should not have bash")
		}
	}
}

// TestAllowedToolsForSubagentGeneralPurpose verifies the behavior covered by allowed tools for
// subagent general purpose.
func TestAllowedToolsForSubagentGeneralPurpose(t *testing.T) {
	toolList := AllowedToolsForSubagent("general-purpose")
	if len(toolList) < 5 {
		t.Errorf("general-purpose should have many tools, got %d", len(toolList))
	}
	found := false
	for _, tool := range toolList {
		if tool == "bash" {
			found = true
			break
		}
	}
	if !found {
		t.Error("general-purpose should have bash")
	}
}

// --- SubagentToolExecutor ---

func TestSubagentToolExecutorBlocksUnlisted(t *testing.T) {
	exec := NewSubagentToolExecutor([]string{"read_file"})
	_, err := exec.Execute(context.Background(), "bash", `{"command":"echo hi"}`)
	if err == nil {
		t.Fatal("expected error for tool not in allowlist")
	}
	if !strings.Contains(err.Error(), "bash") {
		t.Errorf("error should mention blocked tool, got: %v", err)
	}
}

// TestSubagentToolExecutorForWorkspaceUsesWorkspaceBoundDelegate verifies the behavior covered
// by subagent tool executor for workspace uses workspace bound delegate.
func TestSubagentToolExecutorForWorkspaceUsesWorkspaceBoundDelegate(t *testing.T) {
	baseDir := t.TempDir()
	exec := NewSubagentToolExecutorForWorkspace(baseDir, []string{"write_file", "read_file"})
	if _, err := exec.Execute(context.Background(), "write_file", `{"path":"lane.txt","content":"isolated"}`); err != nil {
		t.Fatalf("write_file failed: %v", err)
	}
	got, err := exec.Execute(context.Background(), "ReadFile", `{"path":"lane.txt"}`)
	if err != nil {
		t.Fatalf("ReadFile alias failed: %v", err)
	}
	if !strings.Contains(got, "isolated") {
		t.Fatalf("workspace-bound read should see written file, got %s", got)
	}
}

// --- fake PluginTool for testing ---

type fakePluginTool struct {
	name string
}

// fakePluginTool.Definition implements the definition operation for the fakePluginTool receiver.
func (f *fakePluginTool) Definition() ToolDefinition {
	return ToolDefinition{Name: f.name, InputSchema: map[string]interface{}{"type": "object"}}
}

// fakePluginTool.Execute implements the execute operation for the fakePluginTool receiver.
func (f *fakePluginTool) Execute(_ string) (string, error) { return "", nil }

// fakePluginTool.RequiredPermission implements the required permission operation for the
// fakePluginTool receiver.
func (f *fakePluginTool) RequiredPermission() string { return "read-only" }

func TestHostCompatibleToolNameForGOOSSelectsShellTools(t *testing.T) {
	cases := []struct {
		goos       string
		name       string
		compatible bool
	}{
		{goos: "windows", name: "powershell", compatible: true},
		{goos: "windows", name: "cmd", compatible: true},
		{goos: "windows", name: "bash", compatible: false},
		{goos: "darwin", name: "bash", compatible: true},
		{goos: "darwin", name: "powershell", compatible: false},
		{goos: "darwin", name: "cmd", compatible: false},
		{goos: "linux", name: "bash", compatible: true},
		{goos: "linux", name: "powershell", compatible: false},
		{goos: "linux", name: "cmd", compatible: false},
		{goos: "darwin", name: "macos_open", compatible: true},
		{goos: "linux", name: "macos_open", compatible: false},
		{goos: "windows", name: "read_file", compatible: true},
	}
	for _, tc := range cases {
		if got := isHostCompatibleToolNameForGOOS(tc.name, tc.goos); got != tc.compatible {
			t.Fatalf("isHostCompatibleToolNameForGOOS(%q, %q) = %v; want %v", tc.name, tc.goos, got, tc.compatible)
		}
	}
}

func TestHostToolSelectionGuidanceMentionsPlatformShell(t *testing.T) {
	if got := hostToolSelectionGuidance("windows"); !strings.Contains(got, "powershell") || strings.Contains(got, "use bash/shell tools") {
		t.Fatalf("windows guidance = %q; want powershell-specific guidance", got)
	}
	if got := hostToolSelectionGuidance("linux"); !strings.Contains(got, "bash/shell") || !strings.Contains(got, "do not use powershell") {
		t.Fatalf("linux guidance = %q; want bash-specific guidance", got)
	}
	if got := hostToolSelectionGuidance("darwin"); !strings.Contains(got, "macOS") || !strings.Contains(got, "bash/shell") {
		t.Fatalf("darwin guidance = %q; want macOS bash guidance", got)
	}
}

func TestWindowsTerminalToolsAreBuiltinSpecs(t *testing.T) {
	reg := NewGlobalToolRegistry()
	defs := reg.Definitions(nil)
	nameSet := make(map[string]struct{}, len(defs))
	for _, def := range defs {
		nameSet[def.Name] = struct{}{}
	}
	for _, expected := range []string{
		"windows_terminal.open",
		"windows_terminal.focus",
		"windows_terminal.snapshot",
		"windows_terminal.send_text",
		"windows_terminal.send_command",
		"windows_terminal.shortcut",
		"windows_terminal.close",
	} {
		if _, ok := nameSet[expected]; !ok {
			t.Fatalf("missing expected Windows terminal tool spec %q", expected)
		}
	}
}

func TestWindowsTerminalHostCompatibility(t *testing.T) {
	if !isHostCompatibleToolNameForGOOS("windows_terminal.snapshot", "windows") {
		t.Fatal("windows terminal tools should be compatible on Windows")
	}
	if isHostCompatibleToolNameForGOOS("windows_terminal.snapshot", "darwin") {
		t.Fatal("windows terminal tools should not be host-compatible on macOS without provider override")
	}
	if isHostCompatibleToolNameForGOOS("windows_terminal.snapshot", "linux") {
		t.Fatal("windows terminal tools should not be host-compatible on Linux without provider override")
	}
}

func TestWindowsTerminalPermissionRequirements(t *testing.T) {
	policy := NewPermissionPolicy(PermissionReadOnly, nil, nil, nil)
	if got := policy.RequiredModeFor("windows_terminal.snapshot"); got != PermissionReadOnly {
		t.Fatalf("snapshot permission = %s; want readonly", got)
	}
	for _, name := range []string{"windows_terminal.send_text", "windows_terminal.send_command", "windows_terminal.shortcut", "windows_terminal.close"} {
		if got := policy.RequiredModeFor(name); got != PermissionDangerFull {
			t.Fatalf("%s permission = %s; want danger_full_access", name, got)
		}
	}
	if got := policy.RequiredModeFor("windows_status"); got != PermissionReadOnly {
		t.Fatalf("windows_status permission = %s; want readonly", got)
	}
}

func TestMcpToolSpecAllowsArbitraryArguments(t *testing.T) {
	specs := mvpToolSpecsByName()
	spec, ok := specs["mcp"]
	if !ok {
		t.Fatal("mcp tool spec not found")
	}
	props, ok := spec.InputSchema["properties"].(map[string]interface{})
	if !ok {
		t.Fatalf("mcp properties missing or wrong type: %#v", spec.InputSchema["properties"])
	}
	arguments, ok := props["arguments"].(map[string]interface{})
	if !ok {
		t.Fatalf("mcp arguments schema missing or wrong type: %#v", props["arguments"])
	}
	if arguments["additionalProperties"] != true {
		t.Fatalf("mcp arguments.additionalProperties = %#v, want true", arguments["additionalProperties"])
	}
}
