// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package session

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// TestNewSession verifies the behavior covered by new session.
func TestNewSession(t *testing.T) {
	sess := New()

	if sess.Version != 1 {
		t.Errorf("version = %d, want 1", sess.Version)
	}

	if sess.SessionID == "" {
		t.Error("session ID should not be empty")
	}

	if sess.CreatedAtMS == 0 {
		t.Error("created_at_ms should not be zero")
	}

	if len(sess.Messages) != 0 {
		t.Errorf("expected empty messages, got %d", len(sess.Messages))
	}
}

// TestSessionIDUniqueness verifies the behavior covered by session id uniqueness.
func TestSessionIDUniqueness(t *testing.T) {
	s1 := New()
	s2 := New()

	if s1.SessionID == s2.SessionID {
		t.Error("two sessions should have different IDs")
	}
}

// TestPushMessage verifies the behavior covered by push message.
func TestPushMessage(t *testing.T) {
	sess := New()

	msg := types.NewUserText("Hello, world!")
	err := sess.PushMessage(msg)
	if err != nil {
		t.Fatalf("PushMessage error: %v", err)
	}

	if len(sess.Messages) != 1 {
		t.Errorf("expected 1 message, got %d", len(sess.Messages))
	}

	last := sess.LastMessage()
	if last == nil || last.TextContent() != "Hello, world!" {
		t.Error("last message should be the one we just pushed")
	}
}

// TestPushUserText verifies the behavior covered by push user text.
func TestPushUserText(t *testing.T) {
	sess := New()

	err := sess.PushUserText("Test prompt")
	if err != nil {
		t.Fatalf("PushUserText error: %v", err)
	}

	msg := sess.LastMessage()
	if msg == nil || !msg.IsUser() {
		t.Error("last message should be a user message")
	}
}

// TestRecordCompaction verifies the behavior covered by record compaction.
func TestRecordCompaction(t *testing.T) {
	sess := New()

	sess.RecordCompaction("Summarized 5 messages", 5)

	if sess.Compaction == nil {
		t.Fatal("compaction metadata should be set")
	}

	if sess.Compaction.Count != 1 {
		t.Errorf("count = %d, want 1", sess.Compaction.Count)
	}

	if sess.Compaction.RemovedMessageCount != 5 {
		t.Errorf("removed count = %d, want 5", sess.Compaction.RemovedMessageCount)
	}

	if !strings.Contains(sess.Compaction.Summary, "Summarized") {
		t.Errorf("summary = %q, expected to contain 'Summarized'", sess.Compaction.Summary)
	}

	// Second compaction should increment count
	sess.RecordCompaction("Second summary", 3)
	if sess.Compaction.Count != 2 {
		t.Errorf("count after second compaction = %d, want 2", sess.Compaction.Count)
	}
}

// TestFork verifies the behavior covered by fork.
func TestFork(t *testing.T) {
	sess := New()
	sess.Messages = append(sess.Messages, types.NewUserText("original"))
	sess.Messages = append(sess.Messages, types.NewAssistant([]types.ContentBlock{{Type: "text", Text: "response"}}))

	forked := sess.Fork("feature/new-ui")

	if forked.SessionID == sess.SessionID {
		t.Error("fork should have a new session ID")
	}

	if len(forked.Messages) != 2 {
		t.Errorf("fork should copy messages, got %d", len(forked.Messages))
	}

	if forked.ForkInfo == nil {
		t.Fatal("fork info should be set")
	}

	if forked.ForkInfo.ParentSessionID != sess.SessionID {
		t.Errorf("parent session ID = %q, want %q", forked.ForkInfo.ParentSessionID, sess.SessionID)
	}

	if forked.ForkInfo.BranchName == nil || *forked.ForkInfo.BranchName != "feature/new-ui" {
		t.Errorf("branch name = %v, want 'feature/new-ui'", forked.ForkInfo.BranchName)
	}

	// Modifying fork should not affect original
	forked.Messages = append(forked.Messages, types.NewUserText("forked message"))
	if len(sess.Messages) != 2 {
		t.Error("modifying fork should not affect original")
	}
}

// TestForkEmptyBranch verifies the behavior covered by fork empty branch.
func TestForkEmptyBranch(t *testing.T) {
	sess := New()
	forked := sess.Fork("")

	if forked.ForkInfo.BranchName != nil {
		t.Error("empty branch name should result in nil BranchName")
	}
}

// TestPushPromptEntry verifies the behavior covered by push prompt entry.
func TestPushPromptEntry(t *testing.T) {
	sess := New()

	err := sess.PushPromptEntry("First prompt")
	if err != nil {
		t.Fatalf("PushPromptEntry error: %v", err)
	}

	if len(sess.PromptHistory) != 1 {
		t.Errorf("expected 1 prompt entry, got %d", len(sess.PromptHistory))
	}

	entry := sess.PromptHistory[0]
	if entry.Text != "First prompt" {
		t.Errorf("prompt text = %q, want 'First prompt'", entry.Text)
	}

	if entry.TimestampMS == 0 {
		t.Error("timestamp should not be zero")
	}
}

// TestRenamePersistsInJSONLMeta verifies the behavior covered by rename persists in jsonl meta.
func TestRenamePersistsInJSONLMeta(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "renamed.jsonl")

	sess := New()
	if err := sess.Rename("Sprint planning"); err != nil {
		t.Fatalf("Rename error: %v", err)
	}
	if sess.Title != "Sprint planning" {
		t.Fatalf("Title = %q, want Sprint planning", sess.Title)
	}
	if err := sess.SaveToPath(path); err != nil {
		t.Fatalf("SaveToPath error: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read saved file: %v", err)
	}
	if !strings.Contains(string(data), `"title":"Sprint planning"`) {
		t.Fatalf("saved session missing title:\n%s", string(data))
	}

	loaded, err := LoadFromPath(path)
	if err != nil {
		t.Fatalf("LoadFromPath error: %v", err)
	}
	if loaded.Title != "Sprint planning" {
		t.Errorf("loaded title = %q, want Sprint planning", loaded.Title)
	}
}

// TestRenameRejectsEmptyTitle verifies the behavior covered by rename rejects empty title.
func TestRenameRejectsEmptyTitle(t *testing.T) {
	sess := New()
	if err := sess.Rename("  "); err == nil {
		t.Fatal("expected error for empty title")
	}
}

// TestMessageCount verifies the behavior covered by message count.
func TestMessageCount(t *testing.T) {
	sess := New()

	if sess.MessageCount() != 0 {
		t.Errorf("empty session count = %d, want 0", sess.MessageCount())
	}

	sess.Messages = append(sess.Messages, types.NewUserText("msg1"))
	sess.Messages = append(sess.Messages, types.NewAssistant([]types.ContentBlock{{Type: "text", Text: "resp"}}))

	if sess.MessageCount() != 2 {
		t.Errorf("count after 2 messages = %d, want 2", sess.MessageCount())
	}
}

// TestLastMessageEmpty verifies the behavior covered by last message empty.
func TestLastMessageEmpty(t *testing.T) {
	sess := New()
	if sess.LastMessage() != nil {
		t.Error("last message of empty session should be nil")
	}
}

// JSONL round-trip persistence tests
func TestSaveAndLoadJSONL(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "session.jsonl")

	sess := New()
	sess.WithPersistencePath(path)
	sess.Messages = append(sess.Messages, types.NewUserText("Hello"))
	sess.Messages = append(sess.Messages, types.NewAssistant([]types.ContentBlock{{Type: "text", Text: "Hi there!"}}))
	sess.RecordCompaction("Test compaction", 2)

	err := sess.SaveToPath(path)
	if err != nil {
		t.Fatalf("SaveToPath error: %v", err)
	}

	// Verify file exists and has content
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read saved file: %v", err)
	}

	if len(data) == 0 {
		t.Error("saved file should not be empty")
	}

	// Load it back
	loaded, err := LoadFromPath(path)
	if err != nil {
		t.Fatalf("LoadFromPath error: %v", err)
	}

	if loaded.SessionID != sess.SessionID {
		t.Errorf("session ID = %q, want %q", loaded.SessionID, sess.SessionID)
	}

	if len(loaded.Messages) != 2 {
		t.Errorf("message count = %d, want 2", len(loaded.Messages))
	}

	if loaded.Compaction == nil {
		t.Error("compaction should be preserved")
	} else if loaded.Compaction.Summary != "Test compaction" {
		t.Errorf("compaction summary = %q, want 'Test compaction'", loaded.Compaction.Summary)
	}
}

// TestLoadRepairsMalformedToolFragments verifies the behavior covered by load repairs
// malformed tool fragments.
func TestLoadRepairsMalformedToolFragments(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "malformed-tool-fragments.jsonl")

	sess := New()
	sess.Messages = append(sess.Messages, types.NewUserText("create readme.md"))
	sess.Messages = append(sess.Messages, types.NewAssistant([]types.ContentBlock{
		{Type: "text", Text: "\n\n"},
		types.NewToolUseBlock("call_ok", "bash", ""),
		{Type: "tool_use", ToolInput: `{"`},
		{Type: "tool_use", ToolInput: `command`},
		{Type: "tool_use", ToolInput: `": "ls -la"}`},
	}))
	sess.Messages = append(sess.Messages, types.NewToolResult("call_ok", "bash", "Error: bash requires a command", true))
	sess.Messages = append(sess.Messages, types.NewToolResult("call_missing", "bash", "orphan", true))
	sess.Messages = append(sess.Messages, types.NewAssistant([]types.ContentBlock{
		{Type: "tool_use", ToolInput: `{"path":"readme.md"}`},
	}))
	sess.Messages = append(sess.Messages, types.NewAssistant([]types.ContentBlock{
		{Type: "text", Text: "done"},
	}))

	if err := sess.SaveToPath(path); err != nil {
		t.Fatalf("SaveToPath error: %v", err)
	}

	loaded, err := LoadFromPath(path)
	if err != nil {
		t.Fatalf("LoadFromPath error: %v", err)
	}

	if len(loaded.Messages) != 4 {
		t.Fatalf("message count = %d, want 4: %#v", len(loaded.Messages), loaded.Messages)
	}
	if loaded.Messages[1].Role != types.MessageRoleAssistant {
		t.Fatalf("message 1 role = %s, want assistant", loaded.Messages[1].Role)
	}
	toolUses := loaded.Messages[1].ToolUses()
	if len(toolUses) != 1 {
		t.Fatalf("tool use count = %d, want 1: %#v", len(toolUses), toolUses)
	}
	if toolUses[0].ToolUseID != "call_ok" || toolUses[0].ToolName != "bash" {
		t.Fatalf("tool use = %#v, want call_ok/bash", toolUses[0])
	}
	toolResults := loaded.Messages[2].ToolResults()
	if len(toolResults) != 1 {
		t.Fatalf("tool result count = %d, want 1: %#v", len(toolResults), toolResults)
	}
	if toolResults[0].ToolUseID != "call_ok" {
		t.Fatalf("tool result ID = %q, want call_ok", toolResults[0].ToolUseID)
	}
	if got := loaded.Messages[3].TextContent(); got != "done" {
		t.Fatalf("final assistant text = %q, want done", got)
	}
}

// TestRepairMalformedMessagesDropsUnpairedToolResultBlocks verifies the behavior covered by
// repair malformed messages drops unpaired tool result blocks.
func TestRepairMalformedMessagesDropsUnpairedToolResultBlocks(t *testing.T) {
	messages := []types.ConversationMessage{
		types.NewUserText("hello"),
		types.NewAssistant([]types.ContentBlock{
			types.NewToolUseBlock("call_a", "read_file", `{"path":"README.md"}`),
			{Type: "tool_use", ToolUseID: "", ToolName: "", ToolInput: "fragment"},
			{Type: "tool_use", ToolUseID: "missing_name", ToolInput: "{}"},
		}),
		{
			Role: types.MessageRoleTool,
			Blocks: []types.ContentBlock{
				types.NewToolResultBlock("call_a", "read_file", "ok", false),
				types.NewToolResultBlock("call_b", "bash", "orphan", true),
				{Type: "tool_result", ToolName: "bash", Output: "missing id"},
			},
		},
		types.NewToolResult("call_c", "bash", "not preceded by assistant", true),
	}

	repaired := RepairMalformedMessages(messages)
	if len(repaired) != 3 {
		t.Fatalf("message count = %d, want 3: %#v", len(repaired), repaired)
	}
	if uses := repaired[1].ToolUses(); len(uses) != 1 || uses[0].ToolUseID != "call_a" {
		t.Fatalf("tool uses = %#v, want only call_a", uses)
	}
	results := repaired[2].ToolResults()
	if len(results) != 1 || results[0].ToolUseID != "call_a" {
		t.Fatalf("tool results = %#v, want only call_a", results)
	}
}

// TestRepairMalformedMessagesDropsToolUsesWithoutResults verifies the behavior covered by
// repair malformed messages drops tool uses without results.
func TestRepairMalformedMessagesDropsToolUsesWithoutResults(t *testing.T) {
	messages := []types.ConversationMessage{
		types.NewUserText("hello"),
		types.NewAssistant([]types.ContentBlock{
			types.NewTextBlock("I will inspect that."),
			types.NewToolUseBlock("call_missing", "bash", `{"command":"rg bug"}`),
		}),
		types.NewUserText("new prompt"),
		types.NewAssistant([]types.ContentBlock{
			types.NewToolUseBlock("call_only", "read_file", `{"path":"README.md"}`),
		}),
	}

	repaired := RepairMalformedMessages(messages)
	if len(repaired) != 3 {
		t.Fatalf("message count = %d, want 3: %#v", len(repaired), repaired)
	}
	if got := repaired[1].TextContent(); got != "I will inspect that." {
		t.Fatalf("assistant text = %q, want preserved text", got)
	}
	if uses := repaired[1].ToolUses(); len(uses) != 0 {
		t.Fatalf("assistant tool uses = %#v, want none", uses)
	}
	if got := repaired[2].TextContent(); got != "new prompt" {
		t.Fatalf("final message text = %q, want new prompt", got)
	}
}

// TestSaveAndLoadWithForkInfo verifies the behavior covered by save and load with fork info.
func TestSaveAndLoadWithForkInfo(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "forked.jsonl")

	sess := New()
	sess.WithPersistencePath(path)
	sess.Messages = append(sess.Messages, types.NewUserText("original"))
	forked := sess.Fork("feature/test")
	forked.WithPersistencePath(path)

	err := forked.SaveToPath(path)
	if err != nil {
		t.Fatalf("SaveToPath error: %v", err)
	}

	loaded, err := LoadFromPath(path)
	if err != nil {
		t.Fatalf("LoadFromPath error: %v", err)
	}

	if loaded.ForkInfo == nil {
		t.Fatal("fork info should be preserved")
	}

	if loaded.ForkInfo.ParentSessionID != sess.SessionID {
		t.Errorf("parent session ID = %q, want %q", loaded.ForkInfo.ParentSessionID, sess.SessionID)
	}
}

// TestSaveAndLoadWithWorkspaceRoot verifies the behavior covered by save and load with workspace root.
func TestSaveAndLoadWithWorkspaceRoot(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "workspace.jsonl")

	sess := New()
	sess.WithPersistencePath(path)
	sess.WithWorkspaceRoot("/home/user/project")
	sess.Messages = append(sess.Messages, types.NewUserText("test"))

	err := sess.SaveToPath(path)
	if err != nil {
		t.Fatalf("SaveToPath error: %v", err)
	}

	loaded, err := LoadFromPath(path)
	if err != nil {
		t.Fatalf("LoadFromPath error: %v", err)
	}

	if loaded.WorkspaceRoot() != "/home/user/project" {
		t.Errorf("workspace root = %q, want '/home/user/project'", loaded.WorkspaceRoot())
	}
}

// TestPushUserTextDoesNotPersistDirectly verifies the behavior covered by push user text does
// not persist directly.
func TestPushUserTextDoesNotPersistDirectly(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "domain-only.jsonl")

	sess := New()
	sess.WithPersistencePath(path)

	err := sess.PushUserText("First prompt")
	if err != nil {
		t.Fatalf("PushUserText error: %v", err)
	}

	if _, statErr := os.Stat(path); !os.IsNotExist(statErr) {
		t.Fatalf("PushUserText should not write persistence path, stat error = %v", statErr)
	}
}

// TestLoadFromNonexistentFile verifies the behavior covered by load from nonexistent file.
func TestLoadFromNonexistentFile(t *testing.T) {
	_, err := LoadFromPath("/nonexistent/path/session.jsonl")
	if err == nil {
		t.Error("expected error for nonexistent file")
	}
}

// TestPersistencePath verifies the behavior covered by persistence path.
func TestPersistencePath(t *testing.T) {
	sess := New()

	if sess.PersistencePath() != "" {
		t.Errorf("new session path should be empty, got %q", sess.PersistencePath())
	}

	sess.WithPersistencePath("/tmp/test.jsonl")
	if sess.PersistencePath() != "/tmp/test.jsonl" {
		t.Errorf("path = %q, want '/tmp/test.jsonl'", sess.PersistencePath())
	}
}

// TestWithWorkspaceRoot verifies the behavior covered by with workspace root.
func TestWithWorkspaceRoot(t *testing.T) {
	sess := New()

	if sess.WorkspaceRoot() != "" {
		t.Error("new session workspace root should be empty")
	}

	sess.WithWorkspaceRoot("/my/project")
	if sess.WorkspaceRoot() != "/my/project" {
		t.Errorf("workspace root = %q, want '/my/project'", sess.WorkspaceRoot())
	}
}

// TestSessionError verifies the behavior covered by session error.
func TestSessionError(t *testing.T) {
	err := &SessionError{Kind: SessionErrorIO, Msg: "read failed"}
	if err.Error() != "read failed" {
		t.Errorf("error string = %q, want 'read failed'", err.Error())
	}

	wrappedErr := &SessionError{Kind: SessionErrorJSON, Msg: "decode", Wrap: os.ErrInvalid}
	errStr := wrappedErr.Error()
	if !strings.Contains(errStr, "decode") || !strings.Contains(errStr, "invalid argument") {
		t.Errorf("wrapped error string = %q, expected to contain 'decode' and 'invalid'", errStr)
	}
}

// TestSessionErrorKind verifies the behavior covered by session error kind.
func TestSessionErrorKind(t *testing.T) {
	if SessionErrorIO != 1 {
		t.Errorf("SessionErrorIO = %d, want 1", SessionErrorIO)
	}
	if SessionErrorJSON != 2 {
		t.Errorf("SessionErrorJSON = %d, want 2", SessionErrorJSON)
	}
	if SessionErrorFormat != 3 {
		t.Errorf("SessionErrorFormat = %d, want 3", SessionErrorFormat)
	}
}

// TestAtomicWrite verifies the behavior covered by atomic write.
func TestAtomicWrite(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "atomic.txt")

	err := atomicWrite(path, []byte("test content"))
	if err != nil {
		t.Fatalf("atomicWrite error: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read written file: %v", err)
	}

	if string(data) != "test content" {
		t.Errorf("content = %q, want 'test content'", data)
	}

	// Verify no .tmp files left behind
	entries, _ := os.ReadDir(tmpDir)
	for _, e := range entries {
		if strings.Contains(e.Name(), ".tmp-") {
			t.Errorf("leftover tmp file: %s", e.Name())
		}
	}
}

// TestFileHelpers verifies the behavior covered by file helpers.
func TestFileHelpers(t *testing.T) {
	tmpDir := t.TempDir()
	testPath := filepath.Join(tmpDir, "exists.txt")

	if fileExists(testPath) {
		t.Error("file should not exist yet")
	}

	os.WriteFile(testPath, []byte("hello"), 0644)
	if !fileExists(testPath) {
		t.Error("file should exist after creation")
	}

	size := fileSize(testPath)
	if size != 5 {
		t.Errorf("file size = %d, want 5", size)
	}

	nonExistentSize := fileSize(filepath.Join(tmpDir, "nope.txt"))
	if nonExistentSize != 0 {
		t.Errorf("non-existent file size = %d, want 0", nonExistentSize)
	}
}

// TestCopyMessages verifies the behavior covered by copy messages.
func TestCopyMessages(t *testing.T) {
	original := []types.ConversationMessage{
		types.NewUserText("msg1"),
		types.NewAssistant([]types.ContentBlock{{Type: "text", Text: "resp"}}),
	}

	copied := copyMessages(original)
	if len(copied) != 2 {
		t.Errorf("copy length = %d, want 2", len(copied))
	}

	// Modifying copy should not affect original
	copied[0] = types.NewUserText("modified")
	if original[0].TextContent() == "modified" {
		t.Error("modifying copy should not affect original")
	}

	// Nil input returns empty slice
	nilCopy := copyMessages(nil)
	if nilCopy == nil {
		t.Error("nil copy should be non-nil empty slice")
	}
}

// TestCopySlice verifies the behavior covered by copy slice.
func TestCopySlice(t *testing.T) {
	src := []int{1, 2, 3}
	dst := copySlice(src)

	if len(dst) != 3 {
		t.Errorf("copy length = %d, want 3", len(dst))
	}

	dst[0] = 99
	if src[0] == 99 {
		t.Error("modifying copy should not affect original")
	}

	nilCopy := copySlice[int](nil)
	if nilCopy != nil {
		t.Error("nil input should return nil output")
	}
}

// TestTouch verifies the behavior covered by touch.
func TestTouch(t *testing.T) {
	sess := New()
	originalTime := sess.UpdatedAtMS

	// Give time a chance to advance
	sess.Messages = append(sess.Messages, types.NewUserText("test"))
	touch(sess)

	if sess.UpdatedAtMS <= originalTime {
		t.Error("touch should update the timestamp")
	}
}

// TestGenerateSessionID verifies the behavior covered by generate session id.
func TestGenerateSessionID(t *testing.T) {
	id1 := generateSessionID()
	id2 := generateSessionID()

	if id1 == id2 {
		t.Error("consecutive session IDs should be different")
	}

	if !strings.HasPrefix(id1, "session-") {
		t.Errorf("session ID prefix = %q, want 'session-'", id1[:8])
	}
}

// TestCurrentTimestampMonotonic verifies the behavior covered by current timestamp monotonic.
func TestCurrentTimestampMonotonic(t *testing.T) {
	ts1 := currentTimestampMS()
	ts2 := currentTimestampMS()

	if ts2 <= ts1 {
		t.Errorf("timestamps should be monotonic: %d -> %d", ts1, ts2)
	}
}

// TestSessionPersistsAutoByTastetate verifies the behavior covered by session persists
// AutoByTaste state.
func TestSessionPersistsAutoByTastetate(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "session.jsonl")
	sess := New()
	sess.AutoByTaste = &AutoByTastetate{
		Active:            true,
		Skill:             "brainstorming",
		SourceType:        "bundled",
		SourcePath:        "/Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/assets/skills/brainstorming/SKILL.md",
		Gate:              "brainstorming_hard_gate",
		Mode:              "transformer",
		Requirement:       "build pairing recovery",
		AutoClearSpecGate: true,
		WorkflowStage:     "planning",
		SelectedSkills:    []string{"using-AutoByTaste", "brainstorming", "writing-plans"},
		Status:            "active",
		Blocked:           true,
		NextRequired:      "context_explored",
		Milestones: map[string]bool{
			"context_explored": false,
		},
	}
	if err := sess.SaveToPath(path); err != nil {
		t.Fatalf("save: %v", err)
	}
	loaded, err := LoadFromPath(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if loaded.AutoByTaste == nil || !loaded.AutoByTaste.Active {
		t.Fatalf("AutoByTaste state not loaded: %+v", loaded.AutoByTaste)
	}
	if loaded.AutoByTaste.Skill != "brainstorming" || !loaded.AutoByTaste.Blocked {
		t.Fatalf("unexpected state: %+v", loaded.AutoByTaste)
	}
	if loaded.AutoByTaste.Mode != "transformer" ||
		loaded.AutoByTaste.Requirement != "build pairing recovery" ||
		!loaded.AutoByTaste.AutoClearSpecGate ||
		loaded.AutoByTaste.WorkflowStage != "planning" {
		t.Fatalf("transformer metadata not preserved: %+v", loaded.AutoByTaste)
	}
	if got := strings.Join(loaded.AutoByTaste.SelectedSkills, ","); got != "using-AutoByTaste,brainstorming,writing-plans" {
		t.Fatalf("selected skills = %q", got)
	}
}
