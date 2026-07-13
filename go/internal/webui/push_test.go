// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"strings"
	"testing"
	"time"
)

// TestPushEventPayloadAllowsOnlyMetadata verifies the behavior covered by push event payload
// allows only metadata.
func TestPushEventPayloadAllowsOnlyMetadata(t *testing.T) {
	event := pushEvent{
		Type:      pushEventApprovalNeeded,
		RuntimeID: "runtime-1",
		ProjectID: "project-1",
		SessionID: "session-1",
		TargetID:  "ask-1",
		Message:   "Approval needed",
		CreatedAt: time.Date(2026, 5, 9, 12, 0, 0, 0, time.UTC),
	}

	payload := event.payload()
	if payload["type"] != string(pushEventApprovalNeeded) {
		t.Fatalf("type = %v", payload["type"])
	}
	if payload["runtimeId"] != "runtime-1" || payload["sessionId"] != "session-1" {
		t.Fatalf("identity metadata missing: %+v", payload)
	}
	for _, key := range []string{"prompt", "assistantText", "fileContent", "diff", "terminalOutput", "commandOutput", "secret"} {
		if _, ok := payload[key]; ok {
			t.Fatalf("private key %q leaked in payload %+v", key, payload)
		}
	}
}

// TestPushEventNormalizesUnknownMessage verifies the behavior covered by push event normalizes
// unknown message.
func TestPushEventNormalizesUnknownMessage(t *testing.T) {
	event := pushEvent{
		Type:    pushEventRuntimeFailed,
		Message: "fatal command output: SECRET=abc123",
	}
	payload := event.payload()
	message := payload["message"].(string)
	if message != "Runtime failed" {
		t.Fatalf("message = %q, want generic Runtime failed", message)
	}
	if strings.Contains(message, "SECRET") || strings.Contains(message, "command output") {
		t.Fatalf("private text leaked: %q", message)
	}
}
