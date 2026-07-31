// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Session struct: messages, metadata, persistence via LoadFromPath/SaveToPath as JSONL format with auto-rotation after 256KB and maxRotatedFiles=3 backup files. Generates UUID session IDs with monotonic timestamps.
package session

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

const (
	sessionVersion       = uint32(1)
	rotateAfterBytes     = 256 * 1024 // 256KB
	maxRotatedFiles      = 3
	jsonlTypeMeta        = "session_meta"
	jsonlTypeMessage     = "message"
	jsonlTypeCompaction  = "compaction"
	jsonlTypePromptEntry = "prompt_history"
)

var (
	sessionIDCounter atomic.Uint64
	lastTimestampMS  atomic.Uint64
)

// SessionCompaction holds metadata about the latest compaction that summarized a session.
type SessionCompaction struct {
	Count               uint32 `json:"count"`
	RemovedMessageCount int    `json:"removed_message_count"`
	Summary             string `json:"summary"`
}

// SessionFork holds provenance when a session is forked from another.
type SessionFork struct {
	ParentSessionID string  `json:"parent_session_id"`
	BranchName      *string `json:"branch_name,omitempty"`
}

// SessionPromptEntry records a user prompt with timestamp for history tracking.
type SessionPromptEntry struct {
	TimestampMS uint64 `json:"timestamp_ms"`
	Text        string `json:"text"`
}

// WorkflowPromptMetadata records backend-owned workflow/system prompt provenance
// without storing the full prompt in chat messages or prompt history.
type WorkflowPromptMetadata struct {
	Detected     bool   `json:"detected"`
	Kind         string `json:"kind,omitempty"`
	Label        string `json:"label,omitempty"`
	Reason       string `json:"reason,omitempty"`
	PromptSHA256 string `json:"prompt_sha256,omitempty"`
	PromptChars  int    `json:"prompt_chars,omitempty"`
	RecordedAtMS uint64 `json:"recorded_at_ms,omitempty"`
}

// AutoByTastetate stores runtime AutoByTaste workflow gate state in session JSON without importing runtime.
type AutoByTastetate struct {
	Active            bool            `json:"active"`
	Skill             string          `json:"skill,omitempty"`
	SourceType        string          `json:"source_type,omitempty"`
	SourcePath        string          `json:"source_path,omitempty"`
	Gate              string          `json:"gate,omitempty"`
	Mode              string          `json:"mode,omitempty"`
	Requirement       string          `json:"requirement,omitempty"`
	AutoClearSpecGate bool            `json:"auto_clear_spec_gate,omitempty"`
	WorkflowStage     string          `json:"workflow_stage,omitempty"`
	SelectedSkills    []string        `json:"selected_skills,omitempty"`
	Status            string          `json:"status"`
	Blocked           bool            `json:"blocked"`
	Milestones        map[string]bool `json:"milestones,omitempty"`
	NextRequired      string          `json:"next_required,omitempty"`
	SpecPath          string          `json:"spec_path,omitempty"`
	SpecCommit        string          `json:"spec_commit,omitempty"`
	Message           string          `json:"message,omitempty"`
	ActivatedAtMS     uint64          `json:"activated_at_ms,omitempty"`
	UpdatedAtMS       uint64          `json:"updated_at_ms,omitempty"`
	Degraded          bool            `json:"degraded,omitempty"`
	DegradedReason    string          `json:"degraded_reason,omitempty"`
}

// SessionError represents errors during session loading, parsing, or saving.
type SessionError struct {
	Kind SessionErrorKind
	Msg  string
	Wrap error
}

// SessionErrorKind classifies the type of session error.
type SessionErrorKind int

const (
	_ SessionErrorKind = iota
	SessionErrorIO
	SessionErrorJSON
	SessionErrorFormat
)

// SessionError.Error returns the error message for this error value.
func (e *SessionError) Error() string {
	if e.Wrap != nil {
		return fmt.Sprintf("%s: %v", e.Msg, e.Wrap)
	}
	return e.Msg
}

// Session represents persisted conversational state for the runtime.
type Session struct {
	Version        uint32                      `json:"version"`
	SessionID      string                      `json:"session_id"`
	CreatedAtMS    uint64                      `json:"created_at_ms"`
	UpdatedAtMS    uint64                      `json:"updated_at_ms"`
	Messages       []types.ConversationMessage `json:"messages"`
	Title          string                      `json:"title,omitempty"`
	Compaction     *SessionCompaction          `json:"compaction,omitempty"`
	ForkInfo       *SessionFork                `json:"fork,omitempty"`
	AutoByTaste    *AutoByTastetate            `json:"AutoByTaste,omitempty"`
	WorkflowPrompt *WorkflowPromptMetadata     `json:"workflow_prompt,omitempty"`
	//nolint:govet // Required for JSONL session persistence — we use custom serialization, not standard json.Marshal/Unmarshal
	workspaceRoot   *string              `json:"-"`
	PromptHistory   []SessionPromptEntry `json:"prompt_history,omitempty"`
	Model           string               `json:"model,omitempty"`
	persistencePath string
}

// New creates a new empty session.
func New() *Session {
	now := currentTimestampMS()
	return &Session{
		Version:     sessionVersion,
		SessionID:   generateSessionID(),
		CreatedAtMS: now,
		UpdatedAtMS: now,
		Messages:    make([]types.ConversationMessage, 0),
	}
}

// WithPersistencePath sets the file path for JSONL persistence.
//
// Deprecated: prefer carrying a persist.SessionHandle through repository-backed
// runtime code. This path is retained for the JSONL adapter and legacy
// import/debug/export flows.
func (s *Session) WithPersistencePath(path string) *Session {
	s.persistencePath = path
	return s
}

// PersistencePath returns the configured persistence path.
//
// Deprecated: prefer repository handles and logical session IDs. This path is
// retained for the JSONL adapter and legacy import/debug/export flows.
func (s *Session) PersistencePath() string {
	return s.persistencePath
}

// WithWorkspaceRoot binds this session to a workspace root directory.
func (s *Session) WithWorkspaceRoot(root string) *Session {
	s.workspaceRoot = &root
	return s
}

// WorkspaceRoot returns the workspace root if set.
func (s *Session) WorkspaceRoot() string {
	if s.workspaceRoot == nil {
		return ""
	}
	return *s.workspaceRoot
}

// Rename updates the user-facing session title.
func (s *Session) Rename(title string) error {
	title = strings.TrimSpace(title)
	if title == "" {
		return &SessionError{Kind: SessionErrorFormat, Msg: "session title must not be empty"}
	}
	touch(s)
	s.Title = title
	return nil
}

// SaveToPath writes the session to a JSONL file using atomic write semantics.
//
// Deprecated: use a persist.Repository for runtime persistence. Direct JSONL
// writes are retained only for the JSONL adapter and explicit import/debug/export
// compatibility flows.
func (s *Session) SaveToPath(path string) error {
	snapshot, err := s.renderJSONL()
	if err != nil {
		return &SessionError{Kind: SessionErrorFormat, Msg: "render JSONL snapshot", Wrap: err}
	}

	if err := rotateIfNeeded(path); err != nil {
		return err
	}

	if err := atomicWrite(path, []byte(snapshot)); err != nil {
		return &SessionError{Kind: SessionErrorIO, Msg: "write session file", Wrap: err}
	}

	if err := cleanupRotated(path); err != nil {
		return err
	}

	s.persistencePath = path
	return nil
}

// LoadFromPath reads a session from a JSONL or legacy JSON file.
//
// Deprecated: use a persist.Repository for runtime persistence. Direct JSONL
// reads are retained only for the JSONL adapter and explicit import/debug/export
// compatibility flows.
func LoadFromPath(path string) (*Session, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, &SessionError{Kind: SessionErrorIO, Msg: "read session file", Wrap: err}
	}

	content := string(data)
	sess, err := parseJSONL(content)
	if err != nil {
		// Try legacy JSON format
		sess, err = parseLegacyJSON(content)
		if err != nil {
			return nil, &SessionError{Kind: SessionErrorFormat, Msg: "parse session", Wrap: err}
		}
	}

	sess.Messages = RepairMalformedMessages(sess.Messages)
	// Ensure every loaded message carries a stable ID, real CreatedAt, and position-based Seq.
	// Legacy files (written before these fields existed) load with zero values; backfilling here
	// makes the store consistent and gives the web UI a reliable ordering key from first load.
	backfillLegacyMessageIDs(sess)
	sess.persistencePath = path
	return sess, nil
}

// PushMessage appends a message to the in-memory session.
func (s *Session) PushMessage(msg types.ConversationMessage) error {
	touch(s)
	s.Messages = append(s.Messages, msg)
	return nil
}

// PushUserText appends a user text message.
func (s *Session) PushUserText(text string) error {
	msg := types.NewUserText(text)
	return s.PushMessage(msg)
}

// RecordWorkflowPrompt records metadata for backend-owned workflow/system prompts
// without storing the prompt body in the session transcript or prompt history.
func (s *Session) RecordWorkflowPrompt(meta WorkflowPromptMetadata) {
	if !meta.Detected {
		return
	}
	touch(s)
	if meta.RecordedAtMS == 0 {
		meta.RecordedAtMS = s.UpdatedAtMS
	}
	s.WorkflowPrompt = &meta
}

// RecordCompaction records compaction metadata on the session.
func (s *Session) RecordCompaction(summary string, removedCount int) {
	touch(s)
	count := uint32(1)
	if s.Compaction != nil {
		count = s.Compaction.Count + 1
	}
	s.Compaction = &SessionCompaction{
		Count:               count,
		RemovedMessageCount: removedCount,
		Summary:             summary,
	}
}

// Fork creates a copy of this session with new provenance metadata.
func (s *Session) Fork(branchName string) *Session {
	now := currentTimestampMS()
	var bn *string
	trimmed := strings.TrimSpace(branchName)
	if trimmed != "" {
		bn = &trimmed
	}
	return &Session{
		Version:     s.Version,
		SessionID:   generateSessionID(),
		CreatedAtMS: now,
		UpdatedAtMS: now,
		Messages:    copyMessages(s.Messages),
		Title:       s.Title,
		Compaction:  s.Compaction,
		ForkInfo: &SessionFork{
			ParentSessionID: s.SessionID,
			BranchName:      bn,
		},
		workspaceRoot:  s.workspaceRoot,
		PromptHistory:  copySlice(s.PromptHistory),
		Model:          s.Model,
		AutoByTaste:    copyAutoByTastetate(s.AutoByTaste),
		WorkflowPrompt: copyWorkflowPromptMetadata(s.WorkflowPrompt),
	}
}

// PushPromptEntry records a user prompt with timestamp.
func (s *Session) PushPromptEntry(text string) error {
	entry := SessionPromptEntry{
		TimestampMS: currentTimestampMS(),
		Text:        text,
	}
	s.PromptHistory = append(s.PromptHistory, entry)
	return nil
}

// LastMessage returns the last message in the session, or nil if empty.
func (s *Session) LastMessage() *types.ConversationMessage {
	if len(s.Messages) == 0 {
		return nil
	}
	return &s.Messages[len(s.Messages)-1]
}

// MessageCount returns the number of messages.
func (s *Session) MessageCount() int {
	return len(s.Messages)
}

// --- JSONL serialization ---

type jsonlRecord struct {
	Type    string          `json:"type"`
	Payload json.RawMessage `json:",inline"`
}

// Session.renderJSONL implements the render jsonl operation for the Session receiver.
func (s *Session) renderJSONL() (string, error) {
	var lines []string

	// Meta record
	meta := map[string]interface{}{
		"type":          jsonlTypeMeta,
		"version":       s.Version,
		"session_id":    s.SessionID,
		"created_at_ms": s.CreatedAtMS,
		"updated_at_ms": s.UpdatedAtMS,
	}
	if s.ForkInfo != nil {
		meta["fork"] = s.ForkInfo
	}
	if s.workspaceRoot != nil {
		meta["workspace_root"] = *s.workspaceRoot
	}
	if s.Model != "" {
		meta["model"] = s.Model
	}
	if s.Title != "" {
		meta["title"] = s.Title
	}
	if s.AutoByTaste != nil {
		meta["AutoByTaste"] = s.AutoByTaste
	}
	if s.WorkflowPrompt != nil {
		meta["workflow_prompt"] = s.WorkflowPrompt
	}
	metaBytes, err := json.Marshal(meta)
	if err != nil {
		return "", err
	}
	lines = append(lines, string(metaBytes))

	// Compaction record
	if s.Compaction != nil {
		cmp := map[string]interface{}{
			"type":                  jsonlTypeCompaction,
			"count":                 s.Compaction.Count,
			"removed_message_count": s.Compaction.RemovedMessageCount,
			"summary":               s.Compaction.Summary,
		}
		cmpBytes, err := json.Marshal(cmp)
		if err != nil {
			return "", err
		}
		lines = append(lines, string(cmpBytes))
	}

	// Prompt history entries
	for _, entry := range s.PromptHistory {
		rec := map[string]interface{}{
			"type":         jsonlTypePromptEntry,
			"timestamp_ms": entry.TimestampMS,
			"text":         entry.Text,
		}
		recBytes, err := json.Marshal(rec)
		if err != nil {
			return "", err
		}
		lines = append(lines, string(recBytes))
	}

	// Messages
	for _, msg := range s.Messages {
		msgRec := map[string]interface{}{
			"type":    jsonlTypeMessage,
			"message": msg,
		}
		msgBytes, err := json.Marshal(msgRec)
		if err != nil {
			return "", err
		}
		lines = append(lines, string(msgBytes))
	}

	return strings.Join(lines, "\n") + "\n", nil
}

// parseJSONL implements the parse jsonl operation.
func parseJSONL(content string) (*Session, error) {
	var version uint32
	var sessionID string
	var createdAtMS, updatedAtMS uint64
	var messages []types.ConversationMessage
	var compaction *SessionCompaction
	var fork *SessionFork
	var workspaceRoot *string
	var model string
	var title string
	var promptHistory []SessionPromptEntry
	var AutoByTaste *AutoByTastetate
	var workflowPrompt *WorkflowPromptMetadata

	now := currentTimestampMS()

	for lineNum, rawLine := range splitLines(content) {
		line := trimSpace(rawLine)
		if line == "" {
			continue
		}

		// Parse as a map first to extract the type field
		var rawMap map[string]json.RawMessage
		if err := json.Unmarshal([]byte(line), &rawMap); err != nil {
			return nil, &SessionError{Kind: SessionErrorFormat, Msg: fmt.Sprintf("invalid JSONL at line %d", lineNum+1)}
		}

		typeRaw, ok := rawMap["type"]
		if !ok {
			return nil, &SessionError{Kind: SessionErrorFormat, Msg: fmt.Sprintf("missing type field at line %d", lineNum+1)}
		}
		var recType string
		if err := json.Unmarshal(typeRaw, &recType); err != nil {
			return nil, &SessionError{Kind: SessionErrorFormat, Msg: fmt.Sprintf("invalid type at line %d", lineNum+1)}
		}

		switch recType {
		case jsonlTypeMeta:
			var meta struct {
				Version        uint32                  `json:"version"`
				SessionID      string                  `json:"session_id"`
				CreatedAtMS    uint64                  `json:"created_at_ms"`
				UpdatedAtMS    uint64                  `json:"updated_at_ms"`
				ForkInfo       *SessionFork            `json:"fork,omitempty"`
				WorkspaceRoot  *string                 `json:"workspace_root,omitempty"`
				Model          string                  `json:"model,omitempty"`
				Title          string                  `json:"title,omitempty"`
				AutoByTaste    *AutoByTastetate        `json:"AutoByTaste,omitempty"`
				WorkflowPrompt *WorkflowPromptMetadata `json:"workflow_prompt,omitempty"`
			}
			if err := json.Unmarshal([]byte(line), &meta); err != nil {
				return nil, &SessionError{Kind: SessionErrorFormat, Msg: fmt.Sprintf("invalid meta at line %d", lineNum+1)}
			}
			version = meta.Version
			sessionID = meta.SessionID
			createdAtMS = meta.CreatedAtMS
			updatedAtMS = meta.UpdatedAtMS
			fork = meta.ForkInfo
			workspaceRoot = meta.WorkspaceRoot
			model = meta.Model
			title = meta.Title
			AutoByTaste = meta.AutoByTaste
			workflowPrompt = meta.WorkflowPrompt

		case jsonlTypeMessage:
			msgRaw, ok := rawMap["message"]
			if !ok {
				return nil, &SessionError{Kind: SessionErrorFormat, Msg: fmt.Sprintf("missing message field at line %d", lineNum+1)}
			}
			var msg types.ConversationMessage
			if err := json.Unmarshal(msgRaw, &msg); err != nil {
				return nil, &SessionError{Kind: SessionErrorFormat, Msg: fmt.Sprintf("invalid message at line %d", lineNum+1)}
			}
			messages = append(messages, msg)

		case jsonlTypeCompaction:
			var cmp SessionCompaction
			if err := json.Unmarshal([]byte(line), &cmp); err != nil {
				return nil, &SessionError{Kind: SessionErrorFormat, Msg: fmt.Sprintf("invalid compaction at line %d", lineNum+1)}
			}
			compaction = &cmp

		case jsonlTypePromptEntry:
			var entry SessionPromptEntry
			if err := json.Unmarshal([]byte(line), &entry); err != nil {
				return nil, &SessionError{Kind: SessionErrorFormat, Msg: fmt.Sprintf("invalid prompt entry at line %d", lineNum+1)}
			}
			promptHistory = append(promptHistory, entry)

		default:
			return nil, &SessionError{Kind: SessionErrorFormat, Msg: fmt.Sprintf("unknown record type '%s' at line %d", recType, lineNum+1)}
		}
	}

	if sessionID == "" {
		sessionID = generateSessionID()
	}
	if createdAtMS == 0 {
		createdAtMS = now
	}
	if updatedAtMS == 0 {
		updatedAtMS = createdAtMS
	}

	return &Session{
		Version:        version,
		SessionID:      sessionID,
		CreatedAtMS:    createdAtMS,
		UpdatedAtMS:    updatedAtMS,
		Messages:       messages,
		Title:          title,
		Compaction:     compaction,
		ForkInfo:       fork,
		workspaceRoot:  workspaceRoot,
		PromptHistory:  promptHistory,
		Model:          model,
		AutoByTaste:    AutoByTaste,
		WorkflowPrompt: workflowPrompt,
	}, nil
}

// parseLegacyJSON implements the parse legacy json operation.
func parseLegacyJSON(content string) (*Session, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal([]byte(content), &raw); err != nil {
		return nil, &SessionError{Kind: SessionErrorFormat, Msg: "parse legacy JSON", Wrap: err}
	}

	// Must have messages array for legacy format
	if _, ok := raw["messages"]; !ok {
		return nil, &SessionError{Kind: SessionErrorFormat, Msg: "legacy session must contain 'messages' field"}
	}

	var sess Session
	if err := json.Unmarshal([]byte(content), &sess); err != nil {
		return nil, &SessionError{Kind: SessionErrorJSON, Msg: "decode legacy session", Wrap: err}
	}

	if sess.SessionID == "" {
		sess.SessionID = generateSessionID()
	}
	sess.Messages = RepairMalformedMessages(sess.Messages)
	return &sess, nil
}

// RepairMalformedMessages removes malformed streamed tool-call fragments and
// orphaned tool results from loaded sessions before they can poison future
// provider requests.
func RepairMalformedMessages(messages []types.ConversationMessage) []types.ConversationMessage {
	if len(messages) == 0 {
		return nil
	}
	repaired := make([]types.ConversationMessage, 0, len(messages))
	for _, msg := range messages {
		msg = normalizeToolResultMessageRole(msg)
		cleaned := repairMalformedBlocks(msg)
		if len(cleaned.Blocks) == 0 {
			continue
		}
		repaired = append(repaired, cleaned)
	}
	repaired = dropUnpairedToolUses(repaired)
	return dropOrphanToolResults(repaired)
}

// normalizeToolResultMessageRole implements the normalize tool result message role operation.
func normalizeToolResultMessageRole(msg types.ConversationMessage) types.ConversationMessage {
	if msg.Role == types.MessageRoleTool || len(msg.Blocks) == 0 {
		return msg
	}
	for _, block := range msg.Blocks {
		if block.Type != "tool_result" {
			return msg
		}
	}
	msg.Role = types.MessageRoleTool
	return msg
}

// repairMalformedBlocks implements the repair malformed blocks operation.
func repairMalformedBlocks(msg types.ConversationMessage) types.ConversationMessage {
	blocks := make([]types.ContentBlock, 0, len(msg.Blocks))
	switch msg.Role {
	case types.MessageRoleAssistant:
		for _, block := range msg.Blocks {
			switch block.Type {
			case "text":
				if strings.TrimSpace(block.Text) != "" {
					blocks = append(blocks, block)
				}
			case "tool_use":
				if block.ToolUseID != "" && block.ToolName != "" {
					blocks = append(blocks, block)
				}
			default:
				blocks = append(blocks, block)
			}
		}
	case types.MessageRoleTool:
		for _, block := range msg.Blocks {
			if block.Type == "tool_result" && block.ToolUseID != "" {
				blocks = append(blocks, block)
			}
		}
	default:
		blocks = append(blocks, msg.Blocks...)
	}
	msg.Blocks = blocks
	return msg
}

// dropOrphanToolResults implements the drop orphan tool results operation.
func dropOrphanToolResults(messages []types.ConversationMessage) []types.ConversationMessage {
	result := make([]types.ConversationMessage, 0, len(messages))
	for i, msg := range messages {
		if msg.Role != types.MessageRoleTool {
			result = append(result, msg)
			continue
		}
		assistantIdx := nearestPrecedingNonToolMessage(messages, i)
		if assistantIdx < 0 || messages[assistantIdx].Role != types.MessageRoleAssistant {
			continue
		}
		validToolUseIDs := make(map[string]bool)
		for _, block := range messages[assistantIdx].Blocks {
			if block.Type == "tool_use" && block.ToolUseID != "" && block.ToolName != "" {
				validToolUseIDs[block.ToolUseID] = true
			}
		}
		if len(validToolUseIDs) == 0 {
			continue
		}
		cleaned := msg
		cleaned.Blocks = make([]types.ContentBlock, 0, len(msg.Blocks))
		for _, block := range msg.Blocks {
			if block.Type == "tool_result" && validToolUseIDs[block.ToolUseID] {
				cleaned.Blocks = append(cleaned.Blocks, block)
			}
		}
		if len(cleaned.Blocks) > 0 {
			result = append(result, cleaned)
		}
	}
	return result
}

// dropUnpairedToolUses implements the drop unpaired tool uses operation.
func dropUnpairedToolUses(messages []types.ConversationMessage) []types.ConversationMessage {
	result := make([]types.ConversationMessage, 0, len(messages))
	for i, msg := range messages {
		if msg.Role != types.MessageRoleAssistant {
			result = append(result, msg)
			continue
		}
		resultIDs := followingToolResultIDs(messages, i)
		if len(resultIDs) == 0 {
			cleaned := dropToolUseBlocks(msg, nil)
			if len(cleaned.Blocks) > 0 {
				result = append(result, cleaned)
			}
			continue
		}
		cleaned := dropToolUseBlocks(msg, resultIDs)
		if len(cleaned.Blocks) > 0 {
			result = append(result, cleaned)
		}
	}
	return result
}

// dropToolUseBlocks implements the drop tool use blocks operation.
func dropToolUseBlocks(msg types.ConversationMessage, keepIDs map[string]bool) types.ConversationMessage {
	cleaned := msg
	cleaned.Blocks = make([]types.ContentBlock, 0, len(msg.Blocks))
	for _, block := range msg.Blocks {
		if block.Type != "tool_use" {
			cleaned.Blocks = append(cleaned.Blocks, block)
			continue
		}
		if keepIDs != nil && keepIDs[block.ToolUseID] {
			cleaned.Blocks = append(cleaned.Blocks, block)
		}
	}
	return cleaned
}

// followingToolResultIDs implements the following tool result i ds operation.
func followingToolResultIDs(messages []types.ConversationMessage, assistantIndex int) map[string]bool {
	ids := make(map[string]bool)
	for i := assistantIndex + 1; i < len(messages); i++ {
		if messages[i].Role != types.MessageRoleTool {
			break
		}
		for _, block := range messages[i].Blocks {
			if block.Type == "tool_result" && block.ToolUseID != "" {
				ids[block.ToolUseID] = true
			}
		}
	}
	return ids
}

// nearestPrecedingNonToolMessage implements the nearest preceding non tool message operation.
func nearestPrecedingNonToolMessage(messages []types.ConversationMessage, index int) int {
	for i := index - 1; i >= 0; i-- {
		if messages[i].Role != types.MessageRoleTool {
			return i
		}
	}
	return -1
}

// --- Timestamp & ID generation (monotonic, thread-safe) ---

func copyWorkflowPromptMetadata(in *WorkflowPromptMetadata) *WorkflowPromptMetadata {
	if in == nil {
		return nil
	}
	out := *in
	return &out
}

func copyAutoByTastetate(in *AutoByTastetate) *AutoByTastetate {
	if in == nil {
		return nil
	}
	out := *in
	if in.Milestones != nil {
		out.Milestones = make(map[string]bool, len(in.Milestones))
		for key, value := range in.Milestones {
			out.Milestones[key] = value
		}
	}
	return &out
}

// currentTimestampMS implements the current timestamp ms operation.
func currentTimestampMS() uint64 {
	wall := uint64(time.Now().UnixMilli())
	for {
		prev := lastTimestampMS.Load()
		if wall <= prev {
			wall = prev + 1
		}
		if lastTimestampMS.CompareAndSwap(prev, wall) {
			return wall
		}
	}
}

// generateSessionID implements the generate session id operation.
func generateSessionID() string {
	ms := currentTimestampMS()
	counter := sessionIDCounter.Add(1) - 1
	return fmt.Sprintf("session-%d-%d", ms, counter)
}

// --- File helpers ---

func atomicWrite(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	tmpPath := path + ".tmp-" + fmt.Sprintf("%d", currentTimestampMS())
	if err := os.WriteFile(tmpPath, data, 0600); err != nil {
		return err
	}

	return os.Rename(tmpPath, path)
}

// rotateIfNeeded implements the rotate if needed operation.
func rotateIfNeeded(path string) error {
	info, err := os.Stat(path)
	if err != nil || info.Size() < rotateAfterBytes {
		return nil
	}

	rotated := rotatedPath(path)
	return os.Rename(path, rotated)
}

// rotatedPath implements the rotated path operation.
func rotatedPath(path string) string {
	ext := filepath.Ext(path)
	base := path[:len(path)-len(ext)]
	return fmt.Sprintf("%s.rot-%d.jsonl", base, currentTimestampMS())
}

// cleanupRotated implements the cleanup rotated operation.
func cleanupRotated(path string) error {
	dir := filepath.Dir(path)
	stem := filepath.Base(path)
	stem = stem[:len(stem)-len(filepath.Ext(stem))] // remove .jsonl
	prefix := stem + ".rot-"

	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}

	var rotated []string
	for _, e := range entries {
		name := e.Name()
		if len(name) > len(prefix)+5 && // prefix + at least 1 digit + .jsonl
			name[:len(prefix)] == prefix &&
			len(name)-6 >= 0 &&
			name[len(name)-6:] == ".jsonl" {
			rotated = append(rotated, filepath.Join(dir, name))
		}
	}

	if len(rotated) <= maxRotatedFiles {
		return nil
	}

	// Sort by modification time (simple: oldest first by filename since it contains timestamp)
	for i := 0; i < len(rotated)-(maxRotatedFiles-1); i++ {
		os.Remove(rotated[i])
	}

	return nil
}

// fileExists implements the file exists operation.
func fileExists(path string) bool {
	_, err := os.Stat(path)
	return !os.IsNotExist(err)
}

// fileSize implements the file size operation.
func fileSize(path string) int64 {
	info, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return info.Size()
}

// --- Utility functions (duplicated from types package to avoid import cycle) ---

// copyMessages returns a shallow copy of conversation messages, preserving an
// empty non-nil slice for nil inputs.
func copyMessages(msgs []types.ConversationMessage) []types.ConversationMessage {
	if msgs == nil {
		return make([]types.ConversationMessage, 0)
	}
	out := make([]types.ConversationMessage, len(msgs))
	copy(out, msgs)
	return out
}

// copySlice returns a shallow copy of a generic slice, preserving nil inputs as
// nil.
func copySlice[T any](src []T) []T {
	if src == nil {
		return nil
	}
	out := make([]T, len(src))
	copy(out, src)
	return out
}

// touch implements the touch operation.
func touch(s *Session) {
	s.UpdatedAtMS = currentTimestampMS()
}
