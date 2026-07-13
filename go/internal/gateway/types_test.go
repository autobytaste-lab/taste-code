// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package gateway

import (
	"encoding/json"
	"testing"
	"time"
)

// TestAuthProviderClerkConstant verifies the behavior covered by auth provider clerk constant.
func TestAuthProviderClerkConstant(t *testing.T) {
	if AuthProviderClerk != AuthProvider("clerk") {
		t.Fatalf("AuthProviderClerk = %q, want clerk", AuthProviderClerk)
	}
}

// TestGatewayErrorJSON verifies the behavior covered by gateway error json.
func TestGatewayErrorJSON(t *testing.T) {
	err := GatewayError{
		Code:      "unauthenticated",
		Message:   "pair a device before using this endpoint",
		RequestID: "req-123",
		Details:   map[string]any{"auth": "required"},
	}

	data, marshalErr := json.Marshal(err)
	if marshalErr != nil {
		t.Fatalf("marshal error: %v", marshalErr)
	}

	var decoded map[string]any
	if unmarshalErr := json.Unmarshal(data, &decoded); unmarshalErr != nil {
		t.Fatalf("unmarshal error: %v", unmarshalErr)
	}
	if decoded["code"] != "unauthenticated" {
		t.Fatalf("code = %v", decoded["code"])
	}
	if decoded["message"] != "pair a device before using this endpoint" {
		t.Fatalf("message = %v", decoded["message"])
	}
	if decoded["request_id"] != "req-123" {
		t.Fatalf("request_id = %v", decoded["request_id"])
	}
}

// TestModelDefaultsAreExplicit verifies the behavior covered by model defaults are explicit.
func TestModelDefaultsAreExplicit(t *testing.T) {
	now := time.Unix(1700000000, 0).UTC()
	device := PairedDevice{ID: "dev-1", OwnerID: "owner", Label: "MacBook", CreatedAt: now, LastSeenAt: now}
	if device.RevokedAt != nil {
		t.Fatalf("new device should not be revoked")
	}
	project := Project{ID: "proj-1", WorkspacePath: "/tmp/work", Trusted: true, SandboxProfile: SandboxProfileMacOS}
	if project.SandboxProfile != SandboxProfileMacOS {
		t.Fatalf("sandbox profile = %q", project.SandboxProfile)
	}
}
