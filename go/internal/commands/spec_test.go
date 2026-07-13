// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package commands

import (
	"strings"
	"testing"
)

// --- SlashCommandSpecs ---

func TestSlashCommandSpecsNonEmpty(t *testing.T) {
	specs := SlashCommandSpecs()
	if len(specs) == 0 {
		t.Fatal("expected non-empty slash command specs")
	}
}

// TestSlashCommandSpecsHaveRequiredFields verifies the behavior covered by slash command specs
// have required fields.
func TestSlashCommandSpecsHaveRequiredFields(t *testing.T) {
	for _, spec := range SlashCommandSpecs() {
		if spec.Name == "" {
			t.Error("found spec with empty Name")
		}
		if spec.Summary == "" {
			t.Errorf("spec %q has empty Summary", spec.Name)
		}
	}
}

// --- FindSlashCommandSpec ---

func TestFindSlashCommandSpecByName(t *testing.T) {
	spec := FindSlashCommandSpec("help")
	if spec == nil {
		t.Fatal("expected to find 'help' command")
	}
	if spec.Name != "help" {
		t.Errorf("expected name 'help', got %q", spec.Name)
	}
}

// TestFindSlashCommandSpecCaseInsensitive verifies the behavior covered by find slash command
// spec case insensitive.
func TestFindSlashCommandSpecCaseInsensitive(t *testing.T) {
	spec := FindSlashCommandSpec("HELP")
	if spec == nil {
		t.Fatal("expected case-insensitive match for 'HELP'")
	}
}

// TestFindSlashCommandSpecByAlias verifies the behavior covered by find slash command spec by alias.
func TestFindSlashCommandSpecByAlias(t *testing.T) {
	// 'plugins' is a Rust-parity alias for 'plugin'.
	spec := FindSlashCommandSpec("plugins")
	if spec == nil {
		t.Fatal("expected to find 'plugins' as alias for 'plugin'")
	}
	if spec.Name != "plugin" {
		t.Errorf("expected canonical name 'plugin', got %q", spec.Name)
	}
}

// TestFindSlashCommandSpecUnknown verifies the behavior covered by find slash command spec unknown.
func TestFindSlashCommandSpecUnknown(t *testing.T) {
	spec := FindSlashCommandSpec("totally_unknown_cmd_xyz")
	if spec != nil {
		t.Fatal("expected nil for unknown command")
	}
}

// --- CommandRootName ---

func TestCommandRootName(t *testing.T) {
	cases := []struct{ in, want string }{
		{"/help", "help"},
		{"/session list", "session"},
		{"  /compact  ", "compact"},
		{"/model gpt-4", "model"},
		{"", ""},
	}
	for _, c := range cases {
		if got := CommandRootName(c.in); got != c.want {
			t.Errorf("CommandRootName(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// --- SlashCommandUsage ---

func TestSlashCommandUsageNoHint(t *testing.T) {
	spec := FindSlashCommandSpec("help")
	if spec == nil {
		t.Fatal("help not found")
	}
	usage := SlashCommandUsage(spec)
	if usage != "/help" {
		t.Errorf("expected '/help', got %q", usage)
	}
}

// TestSlashCommandUsageWithHint verifies the behavior covered by slash command usage with hint.
func TestSlashCommandUsageWithHint(t *testing.T) {
	spec := FindSlashCommandSpec("model")
	if spec == nil {
		t.Fatal("model not found")
	}
	usage := SlashCommandUsage(spec)
	if !strings.HasPrefix(usage, "/model") {
		t.Errorf("usage should start with '/model', got %q", usage)
	}
	if !strings.Contains(usage, "[model]") {
		t.Errorf("usage should contain argument hint, got %q", usage)
	}
}

// --- ResumeSupportedSlashCommands ---

func TestResumeSupportedSlashCommands(t *testing.T) {
	specs := ResumeSupportedSlashCommands()
	if len(specs) == 0 {
		t.Fatal("expected at least one resume-supported command")
	}
	for _, spec := range specs {
		if !spec.ResumeSupported {
			t.Errorf("non-resume spec in result: %s", spec.Name)
		}
	}
	// help should be resume-supported
	found := false
	for _, spec := range specs {
		if spec.Name == "help" {
			found = true
		}
	}
	if !found {
		t.Error("expected 'help' in resume-supported commands")
	}
}

// --- LevenshteinDistance ---

func TestLevenshteinDistanceSameString(t *testing.T) {
	if d := LevenshteinDistance("abc", "abc"); d != 0 {
		t.Errorf("same string should have distance 0, got %d", d)
	}
}

// TestLevenshteinDistanceEmpty verifies the behavior covered by levenshtein distance empty.
func TestLevenshteinDistanceEmpty(t *testing.T) {
	if d := LevenshteinDistance("", "abc"); d != 3 {
		t.Errorf("empty vs 'abc' should have distance 3, got %d", d)
	}
	if d := LevenshteinDistance("abc", ""); d != 3 {
		t.Errorf("'abc' vs empty should have distance 3, got %d", d)
	}
}

// TestLevenshteinDistanceOneEdit verifies the behavior covered by levenshtein distance one edit.
func TestLevenshteinDistanceOneEdit(t *testing.T) {
	if d := LevenshteinDistance("cat", "bat"); d != 1 {
		t.Errorf("cat->bat should be 1 edit, got %d", d)
	}
	if d := LevenshteinDistance("cat", "ca"); d != 1 {
		t.Errorf("cat->ca should be 1 edit, got %d", d)
	}
	if d := LevenshteinDistance("ca", "cat"); d != 1 {
		t.Errorf("ca->cat should be 1 edit, got %d", d)
	}
}

// TestLevenshteinDistanceLonger verifies the behavior covered by levenshtein distance longer.
func TestLevenshteinDistanceLonger(t *testing.T) {
	// "kitten" -> "sitting" = 3
	if d := LevenshteinDistance("kitten", "sitting"); d != 3 {
		t.Errorf("kitten->sitting should be 3, got %d", d)
	}
}

// --- SuggestSlashCommands ---

func TestSuggestSlashCommandsExact(t *testing.T) {
	suggestions := SuggestSlashCommands("help", 5)
	if len(suggestions) == 0 {
		t.Fatal("expected suggestions for 'help'")
	}
	if suggestions[0] != "/help" {
		t.Errorf("expected '/help' as first suggestion, got %q", suggestions[0])
	}
}

// TestSuggestSlashCommandsPrefix verifies the behavior covered by suggest slash commands prefix.
func TestSuggestSlashCommandsPrefix(t *testing.T) {
	suggestions := SuggestSlashCommands("hel", 5)
	found := false
	for _, s := range suggestions {
		if s == "/help" {
			found = true
		}
	}
	if !found {
		t.Errorf("expected /help in prefix suggestions for 'hel', got %v", suggestions)
	}
}

// TestSuggestSlashCommandsEmpty verifies the behavior covered by suggest slash commands empty.
func TestSuggestSlashCommandsEmpty(t *testing.T) {
	suggestions := SuggestSlashCommands("", 5)
	if len(suggestions) != 0 {
		t.Errorf("expected empty suggestions for empty query, got %v", suggestions)
	}
}

// TestSuggestSlashCommandsLimitRespected verifies the behavior covered by suggest slash
// commands limit respected.
func TestSuggestSlashCommandsLimitRespected(t *testing.T) {
	suggestions := SuggestSlashCommands("e", 2)
	if len(suggestions) > 2 {
		t.Errorf("expected at most 2 suggestions, got %d", len(suggestions))
	}
}

// TestSuggestSlashCommandsWithLeadingSlash verifies the behavior covered by suggest slash
// commands with leading slash.
func TestSuggestSlashCommandsWithLeadingSlash(t *testing.T) {
	suggestions := SuggestSlashCommands("/help", 5)
	if len(suggestions) == 0 {
		t.Fatal("expected suggestions with leading /")
	}
	if suggestions[0] != "/help" {
		t.Errorf("expected /help, got %q", suggestions[0])
	}
}

// TestSuggestSlashCommandsIncludesGSD verifies the behavior covered by suggest slash commands
// includes gsd.
func TestSuggestSlashCommandsIncludesGSD(t *testing.T) {
	suggestions := SuggestSlashCommands("/gs", 5)
	if len(suggestions) == 0 || suggestions[0] != "/gsd" {
		t.Fatalf("suggestions = %v, want /gsd first", suggestions)
	}
}

// TestSuggestSlashCommandsIncludesAutoByTaste verifies the behavior covered by suggest slash
// commands includes AutoByTaste.
func TestSuggestSlashCommandsIncludesAutoByTaste(t *testing.T) {
	suggestions := SuggestSlashCommands("/super", 5)
	if len(suggestions) == 0 || suggestions[0] != "/AutoByTaste" {
		t.Fatalf("suggestions = %v, want /AutoByTaste first", suggestions)
	}
}

// TestSuggestSlashCommandsIncludesVideo verifies the behavior covered by suggest slash
// commands includes video.
func TestSuggestSlashCommandsIncludesVideo(t *testing.T) {
	suggestions := SuggestSlashCommands("/vide", 5)
	if len(suggestions) == 0 || suggestions[0] != "/video" {
		t.Fatalf("suggestions = %v, want /video first", suggestions)
	}
}

// TestSuggestSlashCommandArgumentsGSD verifies the behavior covered by suggest slash command
// arguments gsd.
func TestSuggestSlashCommandArgumentsGSD(t *testing.T) {
	suggestions := SuggestSlashCommandArguments("/gsd ", 5)
	if len(suggestions) == 0 || suggestions[0].Command != "/gsd new" {
		t.Fatalf("suggestions = %#v, want /gsd new first", suggestions)
	}
	if len(suggestions) < 3 || suggestions[1].Command != "/gsd explore" || suggestions[2].Command != "/gsd map" {
		t.Fatalf("suggestions = %#v, want /gsd explore and /gsd map in guide suggestions", suggestions)
	}
	suggestions = SuggestSlashCommandArguments("/gsd exp", 5)
	if len(suggestions) != 1 || suggestions[0].Command != "/gsd explore" || suggestions[0].Hint != "[focus]" {
		t.Fatalf("suggestions = %#v, want /gsd explore [focus]", suggestions)
	}
	suggestions = SuggestSlashCommandArguments("/gsd com", 5)
	if len(suggestions) != 1 || suggestions[0].Command != "/gsd complete" || suggestions[0].Hint != "<phase>" {
		t.Fatalf("suggestions = %#v, want /gsd complete <phase>", suggestions)
	}
	suggestions = SuggestSlashCommandArguments("/gsd deb", 5)
	if len(suggestions) != 1 || suggestions[0].Command != "/gsd debug" || suggestions[0].Hint != "\"<issue>\"" {
		t.Fatalf("suggestions = %#v, want /gsd debug \"<issue>\"", suggestions)
	}
	suggestions = SuggestSlashCommandArguments("/gsd imp", 5)
	if len(suggestions) != 1 || suggestions[0].Command != "/gsd improve" || suggestions[0].Hint != "[objective]" {
		t.Fatalf("suggestions = %#v, want /gsd improve [objective]", suggestions)
	}
	suggestions = SuggestSlashCommandArguments("/gsd cop", 5)
	if len(suggestions) != 1 || suggestions[0].Command != "/gsd copy" || suggestions[0].Hint != "<url> [feature|style|fidelity]" {
		t.Fatalf("suggestions = %#v, want /gsd copy <url> [feature|style|fidelity]", suggestions)
	}
	suggestions = SuggestSlashCommandArguments("/gsd col", 5)
	if len(suggestions) != 1 || suggestions[0].Command != "/gsd collaborate" || suggestions[0].Hint != "[setup|status|sync|pr] [workstream]" {
		t.Fatalf("suggestions = %#v, want /gsd collaborate [setup|status|sync|pr] [workstream]", suggestions)
	}
	suggestions = SuggestSlashCommandArguments("/gsd works", 5)
	if len(suggestions) != 1 || suggestions[0].Command != "/gsd workstreams" {
		t.Fatalf("suggestions = %#v, want /gsd workstreams", suggestions)
	}
	if suggestions := SuggestSlashCommandArguments("/plugin ", 5); len(suggestions) != 0 {
		t.Fatalf("plugin argument suggestions = %#v, want none", suggestions)
	}
}

// TestSuggestSlashCommandArgumentsAutoByTaste verifies the behavior covered by suggest slash
// command arguments AutoByTaste.
func TestSuggestSlashCommandArgumentsAutoByTaste(t *testing.T) {
	suggestions := SuggestSlashCommandArguments("/AutoByTaste ", 5)
	if len(suggestions) == 0 || suggestions[0].Command != "/AutoByTaste guide" {
		t.Fatalf("suggestions = %#v, want /AutoByTaste guide first", suggestions)
	}
	suggestions = SuggestSlashCommandArguments("/AutoByTaste debug", 5)
	if len(suggestions) != 1 || suggestions[0].Hint != "systematic-debugging \"<issue>\"" {
		t.Fatalf("suggestions = %#v, want systematic-debugging suggestion", suggestions)
	}
}

// TestSuggestSlashCommandArgumentsVideo verifies the behavior covered by suggest slash command
// arguments video.
func TestSuggestSlashCommandArgumentsVideo(t *testing.T) {
	suggestions := SuggestSlashCommandArguments("/video ", 5)
	if len(suggestions) == 0 || suggestions[0].Command != "/video new" {
		t.Fatalf("suggestions = %#v, want /video new first", suggestions)
	}
	if len(suggestions) < 3 || suggestions[1].Command != "/video ugc" || suggestions[2].Command != "/video clip" {
		t.Fatalf("suggestions = %#v, want /video ugc and /video clip", suggestions)
	}
	suggestions = SuggestSlashCommandArguments("/video ren", 5)
	if len(suggestions) != 1 || suggestions[0].Command != "/video render-plan" || suggestions[0].Hint != "[objective]" {
		t.Fatalf("suggestions = %#v, want /video render-plan [objective]", suggestions)
	}
	suggestions = SuggestSlashCommandArguments("/video ref", 5)
	if len(suggestions) != 1 || suggestions[0].Command != "/video reframe" || suggestions[0].Hint != "input_path=<video> [output_path=<mp4>]" {
		t.Fatalf("suggestions = %#v, want /video reframe input_path=<video> [output_path=<mp4>]", suggestions)
	}
	suggestions = SuggestSlashCommandArguments("/video work", 5)
	if len(suggestions) != 1 || suggestions[0].Command != "/video workflow" {
		t.Fatalf("suggestions = %#v, want /video workflow", suggestions)
	}
}

// TestSuggestSlashCommandArgumentsModels verifies the behavior covered by suggest slash
// command arguments models.
func TestSuggestSlashCommandArgumentsModels(t *testing.T) {
	suggestions := SuggestSlashCommandArguments("/models ", 5)
	if len(suggestions) == 0 || suggestions[0].Command != "/models status" {
		t.Fatalf("suggestions = %#v, want /models status first", suggestions)
	}
	suggestions = SuggestSlashCommandArguments("/models rou", 5)
	if len(suggestions) != 1 || suggestions[0].Command != "/models route" || suggestions[0].Hint != "<responsibility> [task]" {
		t.Fatalf("suggestions = %#v, want /models route hint", suggestions)
	}
	if err := ValidateSlashCommandInput("/models route implement fix"); err != nil {
		t.Fatalf("/models should validate: %v", err)
	}
}

// TestSuggestSlashCommandArgumentsProvider verifies the behavior covered by suggest slash
// command arguments provider.
func TestSuggestSlashCommandArgumentsProvider(t *testing.T) {
	suggestions := SuggestSlashCommandArguments("/provider ", 5)
	if len(suggestions) == 0 || suggestions[0].Command != "/provider list" {
		t.Fatalf("suggestions = %#v, want /provider list first", suggestions)
	}
	suggestions = SuggestSlashCommandArguments("/provider use co", 5)
	if len(suggestions) != 1 || suggestions[0].Command != "/provider use codex" || suggestions[0].Hint != "[model]" {
		t.Fatalf("suggestions = %#v, want /provider use codex hint", suggestions)
	}
	if err := ValidateSlashCommandInput("/provider use local qwopus"); err != nil {
		t.Fatalf("/provider should validate: %v", err)
	}
}

// --- RenderSlashCommandHelp ---

func TestRenderSlashCommandHelpNonEmpty(t *testing.T) {
	output := RenderSlashCommandHelp()
	if output == "" {
		t.Fatal("expected non-empty help output")
	}
	if !strings.Contains(output, "Slash commands") {
		t.Error("expected 'Slash commands' header")
	}
	if !strings.Contains(output, "/help") {
		t.Error("expected /help in help output")
	}
}

// TestRenderSlashCommandHelpHasCategories verifies the behavior covered by render slash
// command help has categories.
func TestRenderSlashCommandHelpHasCategories(t *testing.T) {
	output := RenderSlashCommandHelp()
	for _, cat := range []string{"Session", "Config", "Tools"} {
		if !strings.Contains(output, cat) {
			t.Errorf("expected category %q in help output", cat)
		}
	}
}

// --- RenderSlashCommandHelpDetail ---

func TestRenderSlashCommandHelpDetailFound(t *testing.T) {
	detail := RenderSlashCommandHelpDetail("help")
	if detail == "" {
		t.Fatal("expected detail for 'help'")
	}
	if !strings.Contains(detail, "/help") {
		t.Errorf("detail should contain '/help', got: %s", detail)
	}
	if !strings.Contains(detail, "Summary") {
		t.Error("detail should contain 'Summary'")
	}
}

// TestRenderSlashCommandHelpDetailNotFound verifies the behavior covered by render slash
// command help detail not found.
func TestRenderSlashCommandHelpDetailNotFound(t *testing.T) {
	detail := RenderSlashCommandHelpDetail("nonexistent_xyz")
	if detail != "" {
		t.Errorf("expected empty string for unknown command, got %q", detail)
	}
}

// --- RenderSlashCommandHelpFiltered ---

func TestRenderSlashCommandHelpFiltered(t *testing.T) {
	output := RenderSlashCommandHelpFiltered([]string{"help", "status"})
	if strings.Contains(output, "/help ") {
		t.Error("filtered output should not contain /help")
	}
	if strings.Contains(output, "/status ") {
		t.Error("filtered output should not contain /status")
	}
	// Other commands should still be present
	if !strings.Contains(output, "/compact") && !strings.Contains(output, "/model") {
		t.Error("expected other commands still in filtered output")
	}
}

// TestDefaultSlashCommandSuggestionsIncludeWorkflowGuides verifies the behavior covered by
// default slash command suggestions include workflow guides.
func TestDefaultSlashCommandSuggestionsIncludeWorkflowGuides(t *testing.T) {
	suggestions := DefaultSlashCommandSuggestions(6)
	for _, want := range []string{"/help", "/status", "/gsd", "/video", "/economy"} {
		found := false
		for _, got := range suggestions {
			if got == want {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("default suggestions = %v, missing %s", suggestions, want)
		}
	}
}

// --- ValidateSlashCommandInput ---

func TestValidateSlashCommandInputValid(t *testing.T) {
	if err := ValidateSlashCommandInput("/help"); err != nil {
		t.Errorf("expected no error for /help, got: %v", err)
	}
	if err := ValidateSlashCommandInput("/compact"); err != nil {
		t.Errorf("expected no error for /compact, got: %v", err)
	}
}

// TestValidateSlashCommandInputNoSlash verifies the behavior covered by validate slash command
// input no slash.
func TestValidateSlashCommandInputNoSlash(t *testing.T) {
	if err := ValidateSlashCommandInput("help"); err == nil {
		t.Error("expected error for input without /")
	}
}

// TestValidateSlashCommandInputUnknown verifies the behavior covered by validate slash command
// input unknown.
func TestValidateSlashCommandInputUnknown(t *testing.T) {
	err := ValidateSlashCommandInput("/unknowncommandxyz123")
	if err == nil {
		t.Fatal("expected error for unknown command")
	}
}

// TestValidateSlashCommandInputWithArgs verifies the behavior covered by validate slash
// command input with args.
func TestValidateSlashCommandInputWithArgs(t *testing.T) {
	// Known commands with args should pass validation
	if err := ValidateSlashCommandInput("/model gpt-4"); err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

// --- ParsePermissionsMode ---

func TestParsePermissionsMode(t *testing.T) {
	cases := []struct {
		in   string
		want string
		err  bool
	}{
		{"", "", false},
		{"read-only", "read-only", false},
		{"readonly", "read-only", false},
		{"workspace-write", "workspace-write", false},
		{"workspace_write", "workspace-write", false},
		{"danger-full-access", "danger-full-access", false},
		{"invalid-mode", "", true},
	}
	for _, c := range cases {
		got, err := ParsePermissionsMode(c.in)
		if c.err {
			if err == nil {
				t.Errorf("ParsePermissionsMode(%q) expected error", c.in)
			}
		} else {
			if err != nil {
				t.Errorf("ParsePermissionsMode(%q) unexpected error: %v", c.in, err)
			}
			if got != c.want {
				t.Errorf("ParsePermissionsMode(%q) = %q, want %q", c.in, got, c.want)
			}
		}
	}
}

// --- ParseClearArgs ---

func TestParseClearArgs(t *testing.T) {
	confirmed, err := ParseClearArgs("--confirm")
	if err != nil || !confirmed {
		t.Errorf("expected confirmed=true, err=nil, got confirmed=%v err=%v", confirmed, err)
	}

	confirmed, err = ParseClearArgs("")
	if err != nil || confirmed {
		t.Errorf("expected confirmed=false, err=nil for empty, got confirmed=%v err=%v", confirmed, err)
	}

	_, err = ParseClearArgs("--unexpected-flag")
	if err == nil {
		t.Error("expected error for unknown flag")
	}
}

// --- ParseConfigSection ---

func TestParseConfigSection(t *testing.T) {
	for _, valid := range []string{"", "env", "hooks", "model", "plugins", "compaction", "mcp"} {
		_, err := ParseConfigSection(valid)
		if err != nil {
			t.Errorf("ParseConfigSection(%q) unexpected error: %v", valid, err)
		}
	}
	_, err := ParseConfigSection("unknown_section")
	if err == nil {
		t.Error("expected error for unknown section")
	}
}

// --- ParseSessionCommand ---

func TestParseSessionCommandNoArgs(t *testing.T) {
	res, err := ParseSessionCommand("")
	if err != nil || res == nil {
		t.Fatalf("expected success for empty args, got err=%v res=%v", err, res)
	}
	if res.Action != nil {
		t.Error("expected nil action for empty args")
	}
}

// TestParseSessionCommandList verifies the behavior covered by parse session command list.
func TestParseSessionCommandList(t *testing.T) {
	res, err := ParseSessionCommand("list")
	if err != nil || res == nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Action == nil || *res.Action != "list" {
		t.Errorf("expected action 'list', got %v", res.Action)
	}
}

// TestParseSessionCommandSwitch verifies the behavior covered by parse session command switch.
func TestParseSessionCommandSwitch(t *testing.T) {
	res, err := ParseSessionCommand("switch abc123")
	if err != nil || res == nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Action == nil || *res.Action != "switch" {
		t.Errorf("expected action 'switch', got %v", res.Action)
	}
	if res.Target == nil || *res.Target != "abc123" {
		t.Errorf("expected target 'abc123', got %v", res.Target)
	}
}

// TestParseSessionCommandSwitchMissingTarget verifies the behavior covered by parse session
// command switch missing target.
func TestParseSessionCommandSwitchMissingTarget(t *testing.T) {
	_, err := ParseSessionCommand("switch")
	if err == nil {
		t.Error("expected error for switch without target")
	}
}

// TestParseSessionCommandDeleteForce verifies the behavior covered by parse session command
// delete force.
func TestParseSessionCommandDeleteForce(t *testing.T) {
	res, err := ParseSessionCommand("delete abc123 --force")
	if err != nil || res == nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Action == nil || *res.Action != "delete-force" {
		t.Errorf("expected action 'delete-force', got %v", res.Action)
	}
}

// --- ParseMcpCommand ---

func TestParseMcpCommandList(t *testing.T) {
	res, err := ParseMcpCommand("list")
	if err != nil || res == nil || res.Action == nil || *res.Action != "list" {
		t.Errorf("unexpected result: res=%v err=%v", res, err)
	}
}

// TestParseMcpCommandShowMissingServer verifies the behavior covered by parse mcp command show
// missing server.
func TestParseMcpCommandShowMissingServer(t *testing.T) {
	_, err := ParseMcpCommand("show")
	if err == nil {
		t.Error("expected error for show without server")
	}
}

// TestParseMcpCommandStatusToolsResources verifies the behavior covered by parse mcp command
// status tools resources.
func TestParseMcpCommandStatusToolsResources(t *testing.T) {
	cases := []struct {
		input  string
		action string
		target string
	}{
		{"status", "status", ""},
		{"status github", "status", "github"},
		{"tools", "tools", ""},
		{"tools github", "tools", "github"},
		{"resources", "resources", ""},
		{"resources github", "resources", "github"},
	}
	for _, tc := range cases {
		res, err := ParseMcpCommand(tc.input)
		if err != nil || res == nil || res.Action == nil || *res.Action != tc.action {
			t.Fatalf("ParseMcpCommand(%q): res=%v err=%v", tc.input, res, err)
		}
		if tc.target == "" {
			if res.Target != nil {
				t.Fatalf("ParseMcpCommand(%q) target = %v, want nil", tc.input, res.Target)
			}
			continue
		}
		if res.Target == nil || *res.Target != tc.target {
			t.Fatalf("ParseMcpCommand(%q) target = %v, want %s", tc.input, res.Target, tc.target)
		}
	}
}

// TestParseMcpCommandRestart verifies the behavior covered by parse mcp command restart.
func TestParseMcpCommandRestart(t *testing.T) {
	res, err := ParseMcpCommand("restart github")
	if err != nil || res == nil || res.Action == nil || *res.Action != "restart" || res.Target == nil || *res.Target != "github" {
		t.Errorf("unexpected result: res=%v err=%v", res, err)
	}
	if _, err := ParseMcpCommand("restart"); err == nil {
		t.Error("expected error for restart without server")
	}
}

// TestParseMcpCommandHelp verifies the behavior covered by parse mcp command help.
func TestParseMcpCommandHelp(t *testing.T) {
	for _, arg := range []string{"help", "-h", "--help"} {
		res, err := ParseMcpCommand(arg)
		if err != nil || res == nil || res.Action == nil || *res.Action != "help" {
			t.Errorf("ParseMcpCommand(%q): unexpected result: res=%v err=%v", arg, res, err)
		}
	}
}

// --- ParsePluginCommand ---

func TestParsePluginCommandList(t *testing.T) {
	res, err := ParsePluginCommand("list")
	if err != nil || res == nil || res.Action == nil || *res.Action != "list" {
		t.Errorf("unexpected result: res=%v err=%v", res, err)
	}
}

// TestParsePluginCommandInstall verifies the behavior covered by parse plugin command install.
func TestParsePluginCommandInstall(t *testing.T) {
	res, err := ParsePluginCommand("install /path/to/plugin")
	if err != nil || res == nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Action == nil || *res.Action != "install" {
		t.Errorf("expected action 'install', got %v", res.Action)
	}
	if res.Target == nil || *res.Target != "/path/to/plugin" {
		t.Errorf("expected target '/path/to/plugin', got %v", res.Target)
	}
}

// TestParsePluginCommandStatus verifies the behavior covered by parse plugin command status.
func TestParsePluginCommandStatus(t *testing.T) {
	res, err := ParsePluginCommand("status")
	if err != nil || res == nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Action == nil || *res.Action != "status" {
		t.Errorf("expected action 'status', got %v", res.Action)
	}
}

// TestParsePluginCommandEnableMissingName verifies the behavior covered by parse plugin
// command enable missing name.
func TestParsePluginCommandEnableMissingName(t *testing.T) {
	_, err := ParsePluginCommand("enable")
	if err == nil {
		t.Error("expected error for enable without name")
	}
}

// TestSuggestSlashCommandsIncludesVoice verifies the behavior covered by suggest slash
// commands includes voice.
func TestSuggestSlashCommandsIncludesVoice(t *testing.T) {
	suggestions := SuggestSlashCommands("/voi", 5)
	if len(suggestions) == 0 || suggestions[0] != "/voice" {
		t.Fatalf("suggestions = %v, want /voice first", suggestions)
	}
}

// TestSuggestSlashCommandArgumentsVoice verifies the behavior covered by suggest slash command
// arguments voice.
func TestSuggestSlashCommandArgumentsVoice(t *testing.T) {
	suggestions := SuggestSlashCommandArguments("/voice ", 5)
	if len(suggestions) == 0 || suggestions[0].Command != "/voice plan" {
		t.Fatalf("suggestions = %#v, want /voice plan first", suggestions)
	}
	if len(suggestions) < 3 || suggestions[1].Command != "/voice build" || suggestions[2].Command != "/voice status" {
		t.Fatalf("suggestions = %#v, want /voice build and /voice status", suggestions)
	}
	suggestions = SuggestSlashCommandArguments("/voice bu", 5)
	if len(suggestions) != 1 || suggestions[0].Command != "/voice build" || !strings.Contains(suggestions[0].Hint, "profile=") {
		t.Fatalf("suggestions = %#v, want /voice build profile hint", suggestions)
	}
	suggestions = SuggestSlashCommandArguments("/voice wor", 5)
	if len(suggestions) != 1 || suggestions[0].Command != "/voice workflow" {
		t.Fatalf("suggestions = %#v, want /voice workflow", suggestions)
	}
}
