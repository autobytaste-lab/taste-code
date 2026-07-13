// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

type pushEventType string

const (
	pushEventApprovalNeeded      pushEventType = "approval_needed"
	pushEventTurnCompleted       pushEventType = "turn_completed"
	pushEventRuntimeFailed       pushEventType = "runtime_failed"
	pushEventDeploymentLive      pushEventType = "deployment_live"
	pushEventRuntimeDisconnected pushEventType = "runtime_disconnected"
	pushEventTunnelUnavailable   pushEventType = "tunnel_unavailable"
)

type pushEvent struct {
	Type      pushEventType
	RuntimeID string
	ProjectID string
	SessionID string
	TargetID  string
	Message   string
	CreatedAt time.Time
}

// pushEvent.payload implements the payload operation for the pushEvent receiver.
func (e pushEvent) payload() map[string]any {
	createdAt := e.CreatedAt
	if createdAt.IsZero() {
		createdAt = time.Now().UTC()
	}
	payload := map[string]any{
		"type":      string(e.Type),
		"runtimeId": strings.TrimSpace(e.RuntimeID),
		"projectId": strings.TrimSpace(e.ProjectID),
		"sessionId": strings.TrimSpace(e.SessionID),
		"targetId":  strings.TrimSpace(e.TargetID),
		"message":   genericPushMessage(e.Type),
		"createdAt": createdAt.UTC().Format(time.RFC3339),
	}
	for key, value := range payload {
		if text, ok := value.(string); ok && strings.TrimSpace(text) == "" {
			delete(payload, key)
		}
	}
	return payload
}

// genericPushMessage implements the generic push message operation.
func genericPushMessage(eventType pushEventType) string {
	switch eventType {
	case pushEventApprovalNeeded:
		return "Approval needed"
	case pushEventTurnCompleted:
		return "Task completed"
	case pushEventRuntimeFailed:
		return "Runtime failed"
	case pushEventDeploymentLive:
		return "Deployment live"
	case pushEventRuntimeDisconnected:
		return "Runtime disconnected"
	case pushEventTunnelUnavailable:
		return "Public tunnel unavailable"
	default:
		return "TasteCode update"
	}
}

type pushDeviceRegistration struct {
	DeviceToken string `json:"deviceToken"`
	Platform    string `json:"platform"`
	RuntimeID   string `json:"runtimeId,omitempty"`
	ProjectID   string `json:"projectId,omitempty"`
}

type pushStatus struct {
	Enabled      bool   `json:"enabled"`
	Registered   bool   `json:"registered"`
	RelayURL     string `json:"relayUrl,omitempty"`
	LastError    string `json:"lastError,omitempty"`
	LastEvent    string `json:"lastEvent,omitempty"`
	RegisteredAt string `json:"registeredAt,omitempty"`
}

type pushRelay interface {
	RegisterDevice(ctx context.Context, reg pushDeviceRegistration) error
	SendEvent(ctx context.Context, event pushEvent) error
}

type noopPushRelay struct{}

// noopPushRelay.RegisterDevice implements the register device operation for the noopPushRelay
// receiver.
func (noopPushRelay) RegisterDevice(context.Context, pushDeviceRegistration) error { return nil }

// noopPushRelay.SendEvent implements the send event operation for the noopPushRelay receiver.
func (noopPushRelay) SendEvent(context.Context, pushEvent) error { return nil }

type httpPushRelay struct {
	URL    string
	Token  string
	Client *http.Client
}

// httpPushRelay.RegisterDevice implements the register device operation for the httpPushRelay
// receiver.
func (r httpPushRelay) RegisterDevice(ctx context.Context, reg pushDeviceRegistration) error {
	return r.post(ctx, "/devices", reg)
}

// httpPushRelay.SendEvent implements the send event operation for the httpPushRelay receiver.
func (r httpPushRelay) SendEvent(ctx context.Context, event pushEvent) error {
	return r.post(ctx, "/events", event.payload())
}

// httpPushRelay.post implements the post operation for the httpPushRelay receiver.
func (r httpPushRelay) post(ctx context.Context, path string, body any) error {
	base := strings.TrimRight(strings.TrimSpace(r.URL), "/")
	if base == "" {
		return nil
	}
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}
	client := r.Client
	if client == nil {
		client = http.DefaultClient
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+path, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if token := strings.TrimSpace(r.Token); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("push relay returned status %d", resp.StatusCode)
	}
	return nil
}
