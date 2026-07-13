// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package session

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// ExportFormat identifies a supported session export format. Markdown and text
// are intended for humans, while JSON and JSONL preserve structured data for
// tooling or round-trip persistence workflows.
type ExportFormat string

const (
	ExportFormatMarkdown ExportFormat = "markdown"
	ExportFormatText     ExportFormat = "text"
	ExportFormatJSON     ExportFormat = "json"
	ExportFormatJSONL    ExportFormat = "jsonl"
)

// ParseExportFormat parses a user-facing export format string. Empty input
// defaults to Markdown because it is the safest readable format for ad-hoc CLI
// exports, while common aliases such as "md" and "txt" are accepted.
func ParseExportFormat(value string) (ExportFormat, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "md", "markdown":
		return ExportFormatMarkdown, nil
	case "txt", "text":
		return ExportFormatText, nil
	case "json":
		return ExportFormatJSON, nil
	case "jsonl":
		return ExportFormatJSONL, nil
	default:
		return "", fmt.Errorf("unsupported export format %q", value)
	}
}

// InferExportFormat returns a format from the output path extension, or fallback
// when the extension is not recognized.
func InferExportFormat(path string, fallback ExportFormat) ExportFormat {
	lower := strings.ToLower(strings.TrimSpace(path))
	switch {
	case strings.HasSuffix(lower, ".jsonl"):
		return ExportFormatJSONL
	case strings.HasSuffix(lower, ".json"):
		return ExportFormatJSON
	case strings.HasSuffix(lower, ".txt"):
		return ExportFormatText
	case strings.HasSuffix(lower, ".md"), strings.HasSuffix(lower, ".markdown"):
		return ExportFormatMarkdown
	default:
		return fallback
	}
}

// RenderExport renders a session in the requested export format. It centralizes
// export dispatch so CLI and API callers get consistent validation, nil-session
// errors, and serialization behavior regardless of the selected format.
func RenderExport(sess *Session, format ExportFormat) ([]byte, error) {
	if sess == nil {
		return nil, fmt.Errorf("session is nil")
	}
	switch format {
	case ExportFormatMarkdown:
		return []byte(RenderMarkdownExport(sess)), nil
	case ExportFormatText:
		return []byte(RenderTextExport(sess)), nil
	case ExportFormatJSON:
		return renderJSONExport(sess)
	case ExportFormatJSONL:
		return sess.RenderJSONL()
	default:
		return nil, fmt.Errorf("unsupported export format %q", format)
	}
}

// RenderJSONL renders a session in the native JSONL persistence format.
func (s *Session) RenderJSONL() ([]byte, error) {
	if s == nil {
		return nil, fmt.Errorf("session is nil")
	}
	data, err := s.renderJSONL()
	if err != nil {
		return nil, err
	}
	return []byte(data), nil
}

// RenderMarkdownExport renders a full markdown transcript, including tool input
// and output details.
func RenderMarkdownExport(sess *Session) string {
	var b strings.Builder
	b.WriteString("# Conversation Export\n\n")
	b.WriteString(fmt.Sprintf("Session: %s\n", sess.SessionID))
	if sess.Title != "" {
		b.WriteString(fmt.Sprintf("Title: %s\n", sess.Title))
	}
	if sess.Model != "" {
		b.WriteString(fmt.Sprintf("Model: %s\n", sess.Model))
	}
	if root := sess.WorkspaceRoot(); root != "" {
		b.WriteString(fmt.Sprintf("Workspace: %s\n", root))
	}
	b.WriteString("\n")
	for i, msg := range sess.Messages {
		b.WriteString(fmt.Sprintf("## %d. %s\n\n", i+1, exportRoleLabel(msg.Role)))
		for _, block := range msg.Blocks {
			switch block.Type {
			case "text":
				if strings.TrimSpace(block.Text) != "" {
					b.WriteString(block.Text + "\n")
				}
			case "tool_use":
				b.WriteString(fmt.Sprintf("**Tool call** `%s` _(id `%s`)_\n", block.ToolName, block.ToolUseID))
				if strings.TrimSpace(block.ToolInput) != "" {
					b.WriteString("```json\n" + block.ToolInput + "\n```\n")
				}
			case "tool_result":
				status := "ok"
				if block.IsError {
					status = "error"
				}
				b.WriteString(fmt.Sprintf("**Tool result** `%s` _(id `%s`, %s)_\n", block.ToolName, block.ToolUseID, status))
				if strings.TrimSpace(block.Output) != "" {
					b.WriteString("```\n" + block.Output + "\n```\n")
				}
			}
		}
		b.WriteString("---\n\n")
	}
	return b.String()
}

// RenderTextExport renders a plain text transcript suitable for terminals or
// simple archives.
func RenderTextExport(sess *Session) string {
	var b strings.Builder
	b.WriteString("Conversation Export\n")
	b.WriteString(fmt.Sprintf("Session: %s\n", sess.SessionID))
	if sess.Title != "" {
		b.WriteString(fmt.Sprintf("Title: %s\n", sess.Title))
	}
	if sess.Model != "" {
		b.WriteString(fmt.Sprintf("Model: %s\n", sess.Model))
	}
	if root := sess.WorkspaceRoot(); root != "" {
		b.WriteString(fmt.Sprintf("Workspace: %s\n", root))
	}
	b.WriteString("\n")
	for i, msg := range sess.Messages {
		b.WriteString(fmt.Sprintf("[%d] %s\n", i+1, exportRoleLabel(msg.Role)))
		for _, block := range msg.Blocks {
			switch block.Type {
			case "text":
				if strings.TrimSpace(block.Text) != "" {
					b.WriteString(block.Text + "\n")
				}
			case "tool_use":
				b.WriteString(fmt.Sprintf("Tool call: %s id=%s\n", block.ToolName, block.ToolUseID))
				if strings.TrimSpace(block.ToolInput) != "" {
					b.WriteString(block.ToolInput + "\n")
				}
			case "tool_result":
				status := "ok"
				if block.IsError {
					status = "error"
				}
				b.WriteString(fmt.Sprintf("Tool result: %s id=%s status=%s\n", block.ToolName, block.ToolUseID, status))
				if strings.TrimSpace(block.Output) != "" {
					b.WriteString(block.Output + "\n")
				}
			}
		}
		b.WriteString("\n")
	}
	return b.String()
}

// renderJSONExport implements the render json export operation.
func renderJSONExport(sess *Session) ([]byte, error) {
	payload := map[string]interface{}{
		"version":        sess.Version,
		"session_id":     sess.SessionID,
		"created_at_ms":  sess.CreatedAtMS,
		"updated_at_ms":  sess.UpdatedAtMS,
		"title":          sess.Title,
		"model":          sess.Model,
		"workspace_root": sess.WorkspaceRoot(),
		"messages":       sess.Messages,
		"compaction":     sess.Compaction,
		"fork":           sess.ForkInfo,
		"prompt_history": sess.PromptHistory,
	}
	return json.MarshalIndent(payload, "", "  ")
}

// exportRoleLabel implements the export role label operation.
func exportRoleLabel(role types.MessageRole) string {
	switch role {
	case types.MessageRoleSystem:
		return "System"
	case types.MessageRoleUser:
		return "User"
	case types.MessageRoleAssistant:
		return "Assistant"
	case types.MessageRoleTool:
		return "Tool"
	default:
		return "Unknown"
	}
}
