// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package gateway

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

// TestMemoryRuntimeBridgeCreatesSessionAndPublishesMessageEvent verifies the behavior covered
// by memory runtime bridge creates session and publishes message event.
func TestMemoryRuntimeBridgeCreatesSessionAndPublishesMessageEvent(t *testing.T) {
	ctx := context.Background()
	bridge := NewMemoryRuntimeBridge(func() time.Time { return time.Unix(1700000000, 0).UTC() })

	session, err := bridge.StartSession(ctx, ProjectID("proj-1"), "hello gateway")
	if err != nil {
		t.Fatalf("StartSession: %v", err)
	}
	if session.ID == "" || session.ProjectID != "proj-1" || session.State != RuntimeSessionReady {
		t.Fatalf("unexpected session: %#v", session)
	}

	events, cancel := bridge.Subscribe(ctx, session.ID)
	defer cancel()
	message, err := bridge.SendMessage(ctx, session.ID, "summarize this project")
	if err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	if message.Event != RuntimeEventMessage || message.SessionID != session.ID {
		t.Fatalf("unexpected message event: %#v", message)
	}

	select {
	case got := <-events:
		if got.ID == "" || got.Event != RuntimeEventMessage || got.Payload["text"] != "summarize this project" {
			t.Fatalf("unexpected subscribed event: %#v", got)
		}
	case <-time.After(time.Second):
		t.Fatalf("timed out waiting for subscribed event")
	}
}

// TestMemoryRuntimeBridgeExecutesInjectedTool verifies the behavior covered by memory runtime
// bridge executes injected tool.
func TestMemoryRuntimeBridgeExecutesInjectedTool(t *testing.T) {
	ctx := context.Background()
	bridge := NewMemoryRuntimeBridge(func() time.Time { return time.Unix(1700000000, 0).UTC() })
	bridge.SetToolExecutor(staticToolExecutor{output: `{"ok":true}`})
	session, err := bridge.StartSession(ctx, ProjectID("proj-1"), "")
	if err != nil {
		t.Fatalf("StartSession: %v", err)
	}
	result, err := bridge.ExecuteTool(ctx, session.ID, "read_file", `{"path":"/tmp/demo"}`)
	if err != nil {
		t.Fatalf("ExecuteTool: %v", err)
	}
	if result.ToolName != "read_file" || result.Output != `{"ok":true}` {
		t.Fatalf("unexpected tool result: %#v", result)
	}
	var decoded map[string]any
	if err := json.Unmarshal([]byte(result.Output), &decoded); err != nil {
		t.Fatalf("tool output should stay JSON: %v", err)
	}
}

type staticToolExecutor struct{ output string }

// staticToolExecutor.Execute implements the execute operation for the staticToolExecutor receiver.
func (s staticToolExecutor) Execute(context.Context, string, string) (string, error) {
	return s.output, nil
}
