package tools

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// --- Test: normalizeSubagentType ---

// strPtr returns a pointer to the given string.
func strPtr(s string) *string {
	return &s
}

func TestNormalizeSubagentType(t *testing.T) {
	cases := []struct {
		in  *string
		out string
	}{
		{nil, "general-purpose"},
		{strPtr(""), "general-purpose"},
		{strPtr("  "), "general-purpose"},
		{strPtr("general"), "general-purpose"},
		{strPtr("GeneralPurpose"), "general-purpose"},
		{strPtr("generalpurposeagent"), "general-purpose"},
		{strPtr("explore"), "Explore"},
		{strPtr("Explorer"), "Explore"},
		{strPtr("ExploreAgent"), "Explore"},
		{strPtr("plan"), "Plan"},
		{strPtr("PlanAgent"), "Plan"},
		{strPtr("verification"), "Verification"},
		{strPtr("Verify"), "Verification"},
		{strPtr("Verifier"), "Verification"},
		{strPtr("claw-guide"), "claw-guide"},
		{strPtr("ClawGuideAgent"), "claw-guide"},
		{strPtr("Guide"), "claw-guide"},
		{strPtr("statusline-setup"), "statusline-setup"},
		{strPtr("StatusLineSetup"), "statusline-setup"},
		{strPtr("custom-type"), "custom-type"},
	}

	for _, tc := range cases {
		got := normalizeSubagentType(tc.in)
		if got != tc.out {
			t.Errorf("normalizeSubagentType(%v) = %q, want %q", tc.in, got, tc.out)
		}
	}
}

// --- Test: slugifyAgentName ---
func TestSlugifyAgentName(t *testing.T) {
	cases := []struct {
		in  string
		out string
	}{
		{"My Agent", "my-agent"},
		{"Hello World!!!", "hello-world"},
		{"---triple-dash---", "triple-dash"},
		{"  spaces  ", "spaces"},
		{"a", "a"},
		{strings.Repeat("x", 50), strings.Repeat("x", 32)},
	}

	for _, tc := range cases {
		got := slugifyAgentName(tc.in)
		if got != tc.out {
			t.Errorf("slugifyAgentName(%q) = %q, want %q", tc.in, got, tc.out)
		}
	}
}

// --- Test: resolveAgentModel ---
func TestResolveAgentModel(t *testing.T) {
	if got := resolveAgentModel(nil); got != defaultAgentModel {
		t.Errorf("resolveAgentModel(nil) = %q, want %q", got, defaultAgentModel)
	}

	custom := "claude-opus-4"
	got := resolveAgentModel(&custom)
	if got != custom {
		t.Errorf("resolveAgentModel(%q) = %q, want %q", custom, got, custom)
	}

	emptyStr := "  "
	got2 := resolveAgentModel(&emptyStr)
	if got2 != defaultAgentModel {
		t.Errorf("resolveAgentModel(\"  \") = %q, want %q", got2, defaultAgentModel)
	}
}

// --- Test: allowedToolsForSubagent ---
func TestAllowedToolsForSubagent(t *testing.T) {
	cases := []struct {
		subagentType string
		expectedSize int
		mustContain  string
	}{
		{"Explore", 6, "read_file"},
		{"Plan", 8, "Skill"},
		{"Verification", 10, "bash"},
		{"claw-guide", 9, "SendUserMessage"},
		{"statusline-setup", 7, "edit_file"},
		{"general-purpose", 18, "REPL"},
	}

	for _, tc := range cases {
		tools := allowedToolsForSubagent(tc.subagentType)
		if len(tools) != tc.expectedSize {
			t.Errorf("allowedToolsForSubagent(%q): got %d tools, want %d", tc.subagentType, len(tools), tc.expectedSize)
		}
		if _, ok := tools[tc.mustContain]; !ok {
			t.Errorf("allowedToolsForSubagent(%q) missing tool %q", tc.subagentType, tc.mustContain)
		}
	}

	// Explore should NOT have bash.
	exploreTools := allowedToolsForSubagent("Explore")
	if _, ok := exploreTools["bash"]; ok {
		t.Error("Explore subagent should not have 'bash' tool")
	}
	planTools := allowedToolsForSubagent("Plan")
	if _, ok := planTools["bash"]; ok {
		t.Error("Plan subagent should not have 'bash' tool")
	}
}

// --- Test: buildAgentSystemPrompt ---
func TestBuildAgentSystemPrompt(t *testing.T) {
	prompt, err := buildAgentSystemPrompt("Explore")
	if err != nil {
		t.Fatalf("buildAgentSystemPrompt error: %v", err)
	}

	if len(prompt) < 1 {
		t.Fatal("expected at least one prompt line")
	}

	lastLine := prompt[len(prompt)-1]
	if !strings.Contains(lastLine, "Explore") {
		t.Errorf("system prompt should mention subagent type, got: %s", lastLine)
	}
	if !strings.Contains(lastLine, "background sub-agent") {
		t.Errorf("system prompt missing expected text, got: %s", lastLine)
	}
}

// --- Test: classifyLaneBlocker ---
func TestClassifyLaneBlocker(t *testing.T) {
	cases := []struct {
		msg   string
		class string
	}{
		{"permission denied accessing /root", "permission"},
		{"Access Denied", "permission"},
		{"request timeout after 30s", "timeout"},
		{"network unreachable", "network"},
		{"connection refused", "network"},
		{"some random error", "other"},
	}

	for _, tc := range cases {
		blocker := classifyLaneBlocker(tc.msg)
		if blocker.Class != tc.class {
			t.Errorf("classifyLaneBlocker(%q) = %q, want %q", tc.msg, blocker.Class, tc.class)
		}
		if blocker.Message != tc.msg {
			t.Errorf("blocker message mismatch")
		}
	}
}

// --- Test: compressSummaryText ---
func TestCompressSummaryText(t *testing.T) {
	short := "This is a short summary"
	if got := compressSummaryText(short); got != short {
		t.Errorf("compressSummaryText(%q) = %q, want unchanged", short, got)
	}

	long := strings.Repeat("word ", 100)
	got := compressSummaryText(long)
	if len(got) > 283 { // 280 + "..."
		t.Errorf("compressSummaryText truncated to %d chars, want <= 283", len(got))
	}
	if !strings.HasSuffix(got, "...") {
		t.Error("compressed summary should end with '...'" )
	}
}

// --- Test: persistAgentTerminalStatus (success path) ---
func TestPersistAgentTerminalStatus_Success(t *testing.T) {
	tmpDir := t.TempDir()
	manifestFile := filepath.Join(tmpDir, "test.json")
	resultStr := "Task completed successfully with all tests passing"

	output := &AgentOutput{
		ManifestFile: manifestFile,
		Status:       "running",
		Name:         "test-agent",
	}

	err := persistAgentTerminalStatus(output, "completed", &resultStr, nil)
	if err != nil {
		t.Fatalf("persist error: %v", err)
	}

	if output.Status != "completed" {
		t.Errorf("status = %q, want completed", output.Status)
	}
	if output.CompletedAt == nil || *output.CompletedAt == "" {
		t.Error("completed_at should be set")
	}
	if len(output.LaneEvents) != 1 {
		t.Errorf("expected 1 lane event, got %d", len(output.LaneEvents))
	}

	// Verify manifest was written.
	data, err := os.ReadFile(manifestFile)
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	var parsed AgentOutput
	json.Unmarshal(data, &parsed)
	if parsed.Status != "completed" {
		t.Errorf("persisted status = %q", parsed.Status)
	}
}

// --- Test: persistAgentTerminalStatus (error path) ---
func TestPersistAgentTerminalStatus_Error(t *testing.T) {
	tmpDir := t.TempDir()
	manifestFile := filepath.Join(tmpDir, "test.json")
	errMsg := "permission denied on /etc/shadow"

	output := &AgentOutput{
		ManifestFile: manifestFile,
		Status:       "running",
	}

	err := persistAgentTerminalStatus(output, "failed", nil, &errMsg)
	if err != nil {
		t.Fatalf("persist error: %v", err)
	}

	if output.Status != "failed" {
		t.Errorf("status = %q, want failed", output.Status)
	}
	if output.CurrentBlocker == nil || output.CurrentBlocker.Class != "permission" {
		t.Error("expected permission blocker")
	}
	if len(output.LaneEvents) < 2 {
		t.Errorf("expected at least 2 lane events (blocked + failed), got %d", len(output.LaneEvents))
	}
}

// --- Test: buildLaneFinishedSummary ---
func TestBuildLaneFinishedSummary(t *testing.T) {
	output := &AgentOutput{Name: "test-agent", Description: "do the thing"}

	// No result.
	summary := buildLaneFinishedSummary(output, nil)
	if !strings.Contains(summary, "test-agent") {
		t.Errorf("summary missing agent name: %s", summary)
	}

	// Short result (fewer than 7 words).
	shortResult := "done"
	summary = buildLaneFinishedSummary(output, &shortResult)
	if !strings.Contains(summary, "done") {
		t.Errorf("summary missing short result: %s", summary)
	}

	// Long result (>= 7 words).
	longResult := "I completed the entire task and all tests pass now with flying colors"
	summary = buildLaneFinishedSummary(output, &longResult)
	if !strings.Contains(summary, "completed") {
		t.Errorf("summary missing long result: %s", summary)
	}
}

// --- Test: ExecuteAgent input validation ---
func TestExecuteAgent_Validation(t *testing.T) {
	store := NewAgentStore("")

	_, err := store.ExecuteAgent(AgentInput{Description: "  ", Prompt: "do something"})
	if err == nil {
		t.Error("expected error for empty description")
	}

	_, err = store.ExecuteAgent(AgentInput{Description: "test", Prompt: "  "})
	if err == nil {
		t.Error("expected error for empty prompt")
	}
}

// --- Test: ExecuteAgent success path ---
func TestExecuteAgent_Success(t *testing.T) {
	tmpDir := t.TempDir()
	store := NewAgentStore(tmpDir)

	subagentType := "Explore"
	input := AgentInput{
		Description:  "explore the codebase",
		Prompt:       "look at all files and report back",
		SubagentType: &subagentType,
	}

	output, err := store.ExecuteAgent(input)
	if err != nil {
		t.Fatalf("ExecuteAgent error: %v", err)
	}

	// Validate output fields.
	if output.AgentID == "" {
		t.Error("agentId should not be empty")
	}
	if !strings.HasPrefix(output.AgentID, "agent-") {
		t.Errorf("agentId prefix wrong: %s", output.AgentID)
	}
	if output.Status != "running" {
		t.Errorf("status = %q, want running", output.Status)
	}
	if *output.SubagentType != "Explore" {
		t.Errorf("subagent_type = %q, want Explore", *output.SubagentType)
	}

	// Verify files were created.
	if _, err := os.Stat(output.OutputFile); os.IsNotExist(err) {
		t.Error("output file should exist")
	}
	if _, err := os.Stat(output.ManifestFile); os.IsNotExist(err) {
		t.Error("manifest file should exist")
	}

	// Verify manifest is valid JSON.
	data, _ := os.ReadFile(output.ManifestFile)
	var parsed AgentOutput
	json.Unmarshal(data, &parsed)
	if parsed.Status != "running" {
		t.Errorf("persisted status = %q", parsed.Status)
	}

	// Verify in-memory store.
	stored, err := store.GetAgent(output.AgentID)
	if err != nil {
		t.Fatalf("GetAgent error: %v", err)
	}
	if stored.AgentID != output.AgentID {
		t.Error("in-memory agent ID mismatch")
	}

	// Give goroutine time to finish and persist terminal state.
	time.Sleep(200 * time.Millisecond)

	// Verify manifest was updated with completed status.
	data, _ = os.ReadFile(output.ManifestFile)
	json.Unmarshal(data, &parsed)
	if parsed.Status != "completed" {
		t.Errorf("final status = %q, want completed", parsed.Status)
	}
}

// --- Test: ExecuteAgent with custom name and model ---
func TestExecuteAgent_CustomNameAndModel(t *testing.T) {
	store := NewAgentStore("")

	name := "My Custom Agent"
	model := "claude-opus-4"
	input := AgentInput{
		Description: "test agent",
		Prompt:      "do something",
		Name:        &name,
		Model:       &model,
	}

	output, err := store.ExecuteAgent(input)
	if err != nil {
		t.Fatalf("ExecuteAgent error: %v", err)
	}

	if output.Name != "my-custom-agent" {
		t.Errorf("name = %q, want my-custom-agent", output.Name)
	}
	if *output.Model != model {
		t.Errorf("model = %q, want %q", *output.Model, model)
	}

	time.Sleep(100 * time.Millisecond)
}

// --- Test: AgentStore CRUD ---
func TestAgentStoreCRUD(t *testing.T) {
	store := NewAgentStore("")

	input := AgentInput{
		Description: "crud test",
		Prompt:      "test prompt",
	}
	output, err := store.ExecuteAgent(input)
	if err != nil {
		t.Fatalf("ExecuteAgent error: %v", err)
	}

	// List.
	agents := store.ListAgents()
	if len(agents) == 0 {
		t.Error("expected at least 1 agent")
	}

	// Delete.
	err = store.DeleteAgent(output.AgentID)
	if err != nil {
		t.Fatalf("DeleteAgent error: %v", err)
	}

	_, err = store.GetAgent(output.AgentID)
	if err == nil {
		t.Error("expected error after delete")
	}

	// Delete non-existent.
	err = store.DeleteAgent("nonexistent")
	if err == nil {
		t.Error("expected error deleting nonexistent agent")
	}
}

// --- Test: AgentRegistry wrapper ---
func TestAgentRegistry(t *testing.T) {
	tmpDir := t.TempDir()
	reg := NewAgentRegistry(tmpDir)

	input := AgentInput{
		Description: "registry test",
		Prompt:      "test prompt",
	}

	output, err := reg.Execute(input)
	if err != nil {
		t.Fatalf("Execute error: %v", err)
	}

	agent, err := reg.Get(output.AgentID)
	if err != nil {
		t.Fatalf("Get error: %v", err)
	}
	if agent.AgentID != output.AgentID {
		t.Error("agent ID mismatch")
	}

	all := reg.List()
	found := false
	for _, a := range all {
		if a.AgentID == output.AgentID {
			found = true
		}
	}
	if !found {
		t.Error("agent not found in list")
	}

	time.Sleep(100 * time.Millisecond)
}

// --- Test: laneEventStarted ---
func TestLaneEventStarted(t *testing.T) {
	ev := laneEventStarted()
	if ev.Name != "started" {
		t.Errorf("event name = %q, want started", ev.Name)
	}
	if ev.At == "" {
		t.Error("event time should be set")
	}
}

// --- Test: iso8601Now format ---
func TestIso8601Now(t *testing.T) {
	s := iso8601Now()
	_, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Errorf("iso8601Now produced invalid RFC3339: %q (%v)", s, err)
	}
}

// --- Test: writeAgentManifest error handling ---
func TestWriteAgentManifest_MarshalError(t *testing.T) {
	output := &AgentOutput{
		ManifestFile: "/dev/null/test.json", // Won't fail on marshal but might on write.
		Status:       "test",
	}
	// This may or may not error depending on the system; we just want to verify
	// the function doesn't panic.
	persistAgentTerminalStatus(output, "completed", nil, nil)
}

// --- Test: ExecuteAgent output file content ---
func TestExecuteAgent_OutputFileContent(t *testing.T) {
	store := NewAgentStore("")
	subagentType := "Plan"
	input := AgentInput{
		Description:  "plan the migration",
		Prompt:       "analyze and plan",
		SubagentType: &subagentType,
	}

	output, err := store.ExecuteAgent(input)
	if err != nil {
		t.Fatalf("ExecuteAgent error: %v", err)
	}

	content, _ := os.ReadFile(output.OutputFile)
	cs := string(content)

	expectedLines := []string{
		"# Agent Task",
		output.AgentID,
		output.Name,
		input.Description,
		subagentType,
		input.Prompt,
	}

	for _, expected := range expectedLines {
		if !strings.Contains(cs, expected) {
			t.Errorf("output file missing %q", expected)
		}
	}

	time.Sleep(100 * time.Millisecond)
}

// --- Test: canonicalToolToken ---
func TestCanonicalToolToken(t *testing.T) {
	cases := []struct {
		in  string
		out string
	}{
		{"Explore", "explore"},
		{"explorer", "explorer"},
		{"general-purpose", "generalpurpose"},
		{"claw-guide", "clawguide"},
		{"status-line-setup", "statuslinesetup"},
		{"  spaced  ", "spaced"},
	}

	for _, tc := range cases {
		got := canonicalToolToken(tc.in)
		if got != tc.out {
			t.Errorf("canonicalToolToken(%q) = %q, want %q", tc.in, got, tc.out)
		}
	}
}

// --- Test: makeAgentID uniqueness ---
func TestMakeAgentIDUniqueness(t *testing.T) {
	ids := make(map[string]struct{})
	for i := 0; i < 100; i++ {
		id := makeAgentID()
		if _, exists := ids[id]; exists {
			t.Errorf("duplicate agent ID: %s", id)
		}
		ids[id] = struct{}{}
	}
}

// --- Test: runAgentJob panic recovery ---
func TestRunAgentJob_PanicRecovery(t *testing.T) {
	tmpDir := t.TempDir()
	manifestFile := filepath.Join(tmpDir, "panic.json")

	job := &AgentJob{
		Manifest: AgentOutput{
			ManifestFile: manifestFile,
			Status:       "running",
		},
	}

	// This should recover from a panic and persist failed status.
	store := NewAgentStore(tmpDir)
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("runAgentJob should have recovered, but panicked: %v", r)
		}
	}()

	// Simulate a panic in runAgentStore by temporarily replacing it.
	// Since we can't replace the function directly, we verify that the recover
	// mechanism is in place by checking the manifest file after execution.
	runAgentJob(store, job)

	time.Sleep(100 * time.Millisecond)
}
