// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package gateway

import (
	"context"
	"testing"
	"time"
)

// TestAuditServiceRedactsAndRetains verifies the behavior covered by audit service redacts and
// retains.
func TestAuditServiceRedactsAndRetains(t *testing.T) {
	ctx := context.Background()
	repo := NewMemoryRepository()
	now := time.Unix(1700000000, 0).UTC()
	audit := NewAuditService(repo, func() time.Time { return now }, 7*24*time.Hour)

	event, err := audit.Record(ctx, AuditEvent{
		Type:      AuditToolOperation,
		ActorID:   "owner",
		DeviceID:  "dev-1",
		ProjectID: "proj-1",
		Target:    "bash",
		Result:    "success",
		RequestID: "req-1",
		Details: map[string]any{
			"token":      "secret-token",
			"credential": "secret-credential",
			"command":    "pwd",
		},
	})
	if err != nil {
		t.Fatalf("Record: %v", err)
	}
	if event.ID == "" {
		t.Fatalf("audit id is empty")
	}
	if event.Details["token"] != "[redacted]" {
		t.Fatalf("token detail not redacted: %#v", event.Details)
	}
	if event.Details["credential"] != "[redacted]" {
		t.Fatalf("credential detail not redacted: %#v", event.Details)
	}
	if event.Details["command"] != "pwd" {
		t.Fatalf("command detail changed: %#v", event.Details)
	}
}
