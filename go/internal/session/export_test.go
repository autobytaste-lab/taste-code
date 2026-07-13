// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package session

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// TestRenderExportFormats verifies the behavior covered by render export formats.
func TestRenderExportFormats(t *testing.T) {
	sess := New().WithWorkspaceRoot("/work")
	sess.Title = "Export Test"
	sess.Model = "test-model"
	sess.Messages = []types.ConversationMessage{
		types.NewUserText("hello"),
		types.NewAssistant([]types.ContentBlock{types.NewToolUseBlock("call-1", "bash", `{"command":"pwd"}`)}),
		types.NewToolResult("call-1", "bash", "/work\n", false),
	}

	markdown, err := RenderExport(sess, ExportFormatMarkdown)
	if err != nil {
		t.Fatalf("RenderExport markdown: %v", err)
	}
	for _, want := range []string{"# Conversation Export", "Session: " + sess.SessionID, "Title: Export Test", "**Tool call** `bash`", `"command":"pwd"`, "**Tool result** `bash`", "/work"} {
		if !strings.Contains(string(markdown), want) {
			t.Fatalf("markdown missing %q:\n%s", want, markdown)
		}
	}

	text, err := RenderExport(sess, ExportFormatText)
	if err != nil {
		t.Fatalf("RenderExport text: %v", err)
	}
	for _, want := range []string{"Conversation Export", "[1] User", "Tool call: bash", "Tool result: bash", "/work"} {
		if !strings.Contains(string(text), want) {
			t.Fatalf("text missing %q:\n%s", want, text)
		}
	}

	rawJSON, err := RenderExport(sess, ExportFormatJSON)
	if err != nil {
		t.Fatalf("RenderExport json: %v", err)
	}
	var payload map[string]interface{}
	if err := json.Unmarshal(rawJSON, &payload); err != nil {
		t.Fatalf("json export invalid: %v\n%s", err, rawJSON)
	}
	if payload["session_id"] != sess.SessionID {
		t.Fatalf("session_id = %v, want %s", payload["session_id"], sess.SessionID)
	}
	if payload["workspace_root"] != "/work" {
		t.Fatalf("workspace_root = %v, want /work", payload["workspace_root"])
	}

	jsonl, err := RenderExport(sess, ExportFormatJSONL)
	if err != nil {
		t.Fatalf("RenderExport jsonl: %v", err)
	}
	if !strings.Contains(string(jsonl), `"type":"session_meta"`) || !strings.Contains(string(jsonl), `"type":"message"`) {
		t.Fatalf("jsonl export missing expected records: %s", jsonl)
	}
}

// TestParseAndInferExportFormat verifies the behavior covered by parse and infer export format.
func TestParseAndInferExportFormat(t *testing.T) {
	cases := map[string]ExportFormat{
		"":         ExportFormatMarkdown,
		"md":       ExportFormatMarkdown,
		"markdown": ExportFormatMarkdown,
		"text":     ExportFormatText,
		"txt":      ExportFormatText,
		"json":     ExportFormatJSON,
		"jsonl":    ExportFormatJSONL,
	}
	for input, want := range cases {
		got, err := ParseExportFormat(input)
		if err != nil {
			t.Fatalf("ParseExportFormat(%q): %v", input, err)
		}
		if got != want {
			t.Fatalf("ParseExportFormat(%q) = %s, want %s", input, got, want)
		}
	}

	if _, err := ParseExportFormat("xml"); err == nil {
		t.Fatal("expected unsupported format error")
	}
	if got := InferExportFormat("session.json", ExportFormatMarkdown); got != ExportFormatJSON {
		t.Fatalf("InferExportFormat json = %s, want json", got)
	}
	if got := InferExportFormat("session.jsonl", ExportFormatMarkdown); got != ExportFormatJSONL {
		t.Fatalf("InferExportFormat jsonl = %s, want jsonl", got)
	}
	if got := InferExportFormat("session.txt", ExportFormatMarkdown); got != ExportFormatText {
		t.Fatalf("InferExportFormat text = %s, want text", got)
	}
	if got := InferExportFormat("session.unknown", ExportFormatMarkdown); got != ExportFormatMarkdown {
		t.Fatalf("InferExportFormat fallback = %s, want markdown", got)
	}
}
