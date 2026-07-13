// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tailnet

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestNewAdminClientRequiresCredentials verifies the behavior covered by new admin client
// requires credentials.
func TestNewAdminClientRequiresCredentials(t *testing.T) {
	_, err := NewAdminClient(AdminConfig{Enabled: true})
	if err == nil || !strings.Contains(err.Error(), "requires OAuth credentials or API key") {
		t.Fatalf("NewAdminClient error = %v", err)
	}
}

// TestNewAdminClientRequiresOAuthPair verifies the behavior covered by new admin client
// requires o auth pair.
func TestNewAdminClientRequiresOAuthPair(t *testing.T) {
	_, err := NewAdminClient(AdminConfig{Enabled: true, OAuthClientID: "id"})
	if err == nil || !strings.Contains(err.Error(), "both required") {
		t.Fatalf("NewAdminClient error = %v", err)
	}
}

// TestNewAdminClientAcceptsAPIKey verifies the behavior covered by new admin client accepts api key.
func TestNewAdminClientAcceptsAPIKey(t *testing.T) {
	client, err := NewAdminClient(AdminConfig{Enabled: true, Tailnet: "example.com", APIKey: "secret"})
	if err != nil {
		t.Fatalf("NewAdminClient: %v", err)
	}
	if client == nil {
		t.Fatalf("client is nil")
	}
}

// TestAdminClientReadViewsUseExpectedAPIRequests verifies the behavior covered by admin client
// read views use expected api requests.
func TestAdminClientReadViewsUseExpectedAPIRequests(t *testing.T) {
	seen := make(map[string]int)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != "tskey-test" || pass != "" {
			t.Errorf("BasicAuth = %q, %q, %v", user, pass, ok)
		}
		if got := r.Header.Get("User-Agent"); got != "tastecode-go" {
			t.Errorf("User-Agent = %q", got)
		}
		key := r.Method + " " + r.URL.Path
		if r.URL.RawQuery != "" {
			key += "?" + r.URL.RawQuery
		}
		seen[key]++

		switch r.URL.Path {
		case "/api/v2/tailnet/example.com/devices":
			if r.URL.Query().Get("fields") != "all" {
				t.Errorf("devices fields query = %q", r.URL.Query().Get("fields"))
			}
			writeTestJSON(t, w, map[string]any{"devices": []map[string]any{testDeviceJSON()}})
		case "/api/v2/device/node-1":
			if r.URL.Query().Get("fields") != "all" {
				t.Errorf("device fields query = %q", r.URL.Query().Get("fields"))
			}
			writeTestJSON(t, w, testDeviceJSON())
		case "/api/v2/tailnet/example.com/users":
			writeTestJSON(t, w, map[string]any{"users": []map[string]any{testUserJSON()}})
		case "/api/v2/users/user-1":
			writeTestJSON(t, w, testUserJSON())
		case "/api/v2/tailnet/example.com/keys":
			if r.URL.Query().Get("all") != "true" {
				t.Errorf("keys all query = %q", r.URL.Query().Get("all"))
			}
			writeTestJSON(t, w, map[string]any{"keys": []map[string]any{testKeyJSON()}})
		case "/api/v2/tailnet/example.com/acl":
			if got := r.Header.Get("Accept"); got != "application/hujson" {
				t.Errorf("policy Accept = %q", got)
			}
			w.Header().Set("Content-Type", "application/hujson")
			w.Header().Set("ETag", "etag-1")
			_, _ = w.Write([]byte(`{"tagOwners":{}}`))
		case "/api/v2/tailnet/example.com/settings":
			writeTestJSON(t, w, map[string]any{
				"devicesApprovalOn":                      true,
				"devicesKeyDurationDays":                 90,
				"usersRoleAllowedToJoinExternalTailnets": "member",
				"httpsEnabled":                           true,
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client, err := NewAdminClient(AdminConfig{
		Enabled: true,
		Tailnet: "example.com",
		APIKey:  "tskey-test",
		BaseURL: server.URL,
	})
	if err != nil {
		t.Fatalf("NewAdminClient: %v", err)
	}
	ctx := context.Background()

	devices, err := client.ListDeviceViews(ctx)
	if err != nil {
		t.Fatalf("ListDeviceViews: %v", err)
	}
	if len(devices) != 1 || devices[0].ID != "node-legacy-1" || devices[0].AdvertisedRoutes[0] != "10.0.0.0/24" {
		t.Fatalf("ListDeviceViews = %#v", devices)
	}
	device, err := client.GetDeviceView(ctx, "node-1")
	if err != nil {
		t.Fatalf("GetDeviceView: %v", err)
	}
	if device == nil || device.NodeID != "node-1" || device.LastSeen == nil {
		t.Fatalf("GetDeviceView = %#v", device)
	}
	users, err := client.ListUserViews(ctx)
	if err != nil {
		t.Fatalf("ListUserViews: %v", err)
	}
	if len(users) != 1 || users[0].LoginName != "dev@example.com" || users[0].Role != "admin" {
		t.Fatalf("ListUserViews = %#v", users)
	}
	user, err := client.GetUserView(ctx, "user-1")
	if err != nil {
		t.Fatalf("GetUserView: %v", err)
	}
	if user == nil || user.ID != "user-1" || !user.CurrentlyConnected {
		t.Fatalf("GetUserView = %#v", user)
	}
	keys, err := client.ListKeyViews(ctx, true)
	if err != nil {
		t.Fatalf("ListKeyViews: %v", err)
	}
	if len(keys) != 1 || keys[0].ID != "key-1" || keys[0].Tags[0] != "tag:tastecode-runtime" {
		t.Fatalf("ListKeyViews = %#v", keys)
	}
	policy, err := client.GetRawPolicy(ctx)
	if err != nil {
		t.Fatalf("GetRawPolicy: %v", err)
	}
	if policy.HuJSON != `{"tagOwners":{}}` || policy.ETag != "etag-1" {
		t.Fatalf("GetRawPolicy = %#v", policy)
	}
	settings, err := client.GetTailnetSettings(ctx)
	if err != nil {
		t.Fatalf("GetTailnetSettings: %v", err)
	}
	if !settings.DevicesApprovalOn || settings.DevicesKeyDurationDays != 90 || settings.UsersRoleAllowedToJoinExternalTailnets != "member" {
		t.Fatalf("GetTailnetSettings = %#v", settings)
	}

	for _, want := range []string{
		"GET /api/v2/tailnet/example.com/devices?fields=all",
		"GET /api/v2/device/node-1?fields=all",
		"GET /api/v2/tailnet/example.com/users",
		"GET /api/v2/users/user-1",
		"GET /api/v2/tailnet/example.com/keys?all=true",
		"GET /api/v2/tailnet/example.com/acl",
		"GET /api/v2/tailnet/example.com/settings",
	} {
		if seen[want] != 1 {
			t.Fatalf("seen[%q] = %d, want 1; all seen = %#v", want, seen[want], seen)
		}
	}
}

// TestAdminClientListOptionsUseUpstreamFilters verifies the behavior covered by admin client
// list options use upstream filters.
func TestAdminClientListOptionsUseUpstreamFilters(t *testing.T) {
	seen := make(map[string]int)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Method + " " + r.URL.Path
		seen[key]++
		switch r.URL.Path {
		case "/api/v2/tailnet/example.com/devices":
			query := r.URL.Query()
			if query.Get("fields") != "all" {
				t.Errorf("devices fields query = %q", query.Get("fields"))
			}
			if got := query["tags"]; len(got) != 2 || got[0] != "tag:tastecode-agent" || got[1] != "tag:tastecode-runtime" {
				t.Errorf("devices tags query = %#v", got)
			}
			if got := query.Get("isEphemeral"); got != "true" {
				t.Errorf("devices isEphemeral query = %q", got)
			}
			writeTestJSON(t, w, map[string]any{"devices": []map[string]any{testDeviceJSON()}})
		case "/api/v2/tailnet/example.com/users":
			query := r.URL.Query()
			if got := query.Get("type"); got != "member" {
				t.Errorf("users type query = %q", got)
			}
			if got := query.Get("role"); got != "admin" {
				t.Errorf("users role query = %q", got)
			}
			writeTestJSON(t, w, map[string]any{"users": []map[string]any{testUserJSON()}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client, err := NewAdminClient(AdminConfig{
		Enabled: true,
		Tailnet: "example.com",
		APIKey:  "tskey-test",
		BaseURL: server.URL,
	})
	if err != nil {
		t.Fatalf("NewAdminClient: %v", err)
	}
	if _, err := client.ListDevicesWithOptions(context.Background(), DeviceListOptions{Filters: map[string][]string{
		"tags":        {"tag:tastecode-agent", "tag:tastecode-runtime", "tag:tastecode-agent"},
		"isEphemeral": {"true"},
	}}); err != nil {
		t.Fatalf("ListDevicesWithOptions: %v", err)
	}
	if _, err := client.ListUsersWithOptions(context.Background(), UserListOptions{Type: "member", Role: "admin"}); err != nil {
		t.Fatalf("ListUsersWithOptions: %v", err)
	}
	if seen["GET /api/v2/tailnet/example.com/devices"] != 1 || seen["GET /api/v2/tailnet/example.com/users"] != 1 {
		t.Fatalf("seen = %#v", seen)
	}
}

// TestAdminClientGuardedWritesUseExpectedAPIRequestsAndAudit verifies the behavior covered by
// admin client guarded writes use expected api requests and audit.
func TestAdminClientGuardedWritesUseExpectedAPIRequestsAndAudit(t *testing.T) {
	seen := make(map[string]int)
	var auditEvents []AdminAuditEvent
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Method + " " + r.URL.Path
		seen[key]++
		switch key {
		case "POST /api/v2/device/node-1/authorized":
			assertJSONBody(t, r, map[string]any{"authorized": false})
			w.WriteHeader(http.StatusOK)
		case "POST /api/v2/device/node-1/name":
			assertJSONBody(t, r, map[string]any{"name": "tastecode-prod"})
			w.WriteHeader(http.StatusOK)
		case "POST /api/v2/device/node-1/tags":
			assertJSONBody(t, r, map[string]any{"tags": []any{"tag:tastecode-runtime", "tag:tastecode-agent"}})
			w.WriteHeader(http.StatusOK)
		case "POST /api/v2/device/node-1/key":
			assertJSONBody(t, r, map[string]any{"keyExpiryDisabled": true})
			w.WriteHeader(http.StatusOK)
		case "POST /api/v2/device/node-1/routes":
			assertJSONBody(t, r, map[string]any{"routes": []any{"10.0.0.0/24"}})
			w.WriteHeader(http.StatusOK)
		case "DELETE /api/v2/device/node-1":
			w.WriteHeader(http.StatusOK)
		case "POST /api/v2/tailnet/example.com/keys":
			assertJSONBody(t, r, map[string]any{
				"capabilities": map[string]any{
					"devices": map[string]any{
						"create": map[string]any{
							"reusable":      true,
							"ephemeral":     true,
							"tags":          []any{"tag:tastecode-runtime"},
							"preauthorized": true,
						},
					},
				},
				"expirySeconds": float64(3600),
				"description":   "runtime key",
			})
			writeTestJSON(t, w, map[string]any{
				"id":          "key-created",
				"keyType":     "auth",
				"key":         "tskey-generated-secret",
				"description": "runtime key",
				"tags":        []string{"tag:tastecode-runtime"},
			})
		case "DELETE /api/v2/tailnet/example.com/keys/key-created":
			w.WriteHeader(http.StatusOK)
		case "POST /api/v2/tailnet/example.com/acl":
			if got := r.Header.Get("Content-Type"); got != "application/hujson" {
				t.Errorf("policy Content-Type = %q", got)
			}
			if got := r.Header.Get("If-Match"); got != `"etag-1"` {
				t.Errorf("policy If-Match = %q", got)
			}
			body := readRequestBody(t, r)
			if body != `{"tagOwners":{}}` {
				t.Errorf("policy body = %q", body)
			}
			w.WriteHeader(http.StatusOK)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client, err := NewAdminClient(AdminConfig{
		Enabled: true,
		Tailnet: "example.com",
		APIKey:  "tskey-test",
		BaseURL: server.URL,
		AuditSink: func(_ context.Context, event AdminAuditEvent) {
			auditEvents = append(auditEvents, event)
		},
	})
	if err != nil {
		t.Fatalf("NewAdminClient: %v", err)
	}
	ctx := context.Background()
	if err := client.SetDeviceAuthorized(ctx, "node-1", false); err != nil {
		t.Fatalf("SetDeviceAuthorized: %v", err)
	}
	if err := client.RenameDevice(ctx, "node-1", "tastecode-prod"); err != nil {
		t.Fatalf("RenameDevice: %v", err)
	}
	if err := client.SetDeviceTags(ctx, "node-1", []string{" tag:tastecode-runtime ", "tag:tastecode-agent", "tag:tastecode-agent"}); err != nil {
		t.Fatalf("SetDeviceTags: %v", err)
	}
	if err := client.SetDeviceKeyExpiryDisabled(ctx, "node-1", true); err != nil {
		t.Fatalf("SetDeviceKeyExpiryDisabled: %v", err)
	}
	if err := client.SetDeviceSubnetRoutes(ctx, "node-1", []string{"10.0.0.0/24"}); err != nil {
		t.Fatalf("SetDeviceSubnetRoutes: %v", err)
	}
	if err := client.DeleteDevice(ctx, "node-1"); err != nil {
		t.Fatalf("DeleteDevice: %v", err)
	}
	key, err := client.CreateAuthKeyView(ctx, AuthKeyCreateRequest{
		Description:   "runtime key",
		ExpirySeconds: 3600,
		Reusable:      true,
		Ephemeral:     true,
		Preauthorized: true,
		Tags:          []string{"tag:tastecode-runtime"},
	})
	if err != nil {
		t.Fatalf("CreateAuthKeyView: %v", err)
	}
	if key == nil || key.ID != "key-created" || key.Description != "runtime key" {
		t.Fatalf("CreateAuthKeyView = %#v", key)
	}
	if err := client.DeleteKey(ctx, "key-created"); err != nil {
		t.Fatalf("DeleteKey: %v", err)
	}
	if err := client.SetRawPolicy(ctx, `{"tagOwners":{}}`, "etag-1"); err != nil {
		t.Fatalf("SetRawPolicy: %v", err)
	}

	for _, want := range []string{
		"POST /api/v2/device/node-1/authorized",
		"POST /api/v2/device/node-1/name",
		"POST /api/v2/device/node-1/tags",
		"POST /api/v2/device/node-1/key",
		"POST /api/v2/device/node-1/routes",
		"DELETE /api/v2/device/node-1",
		"POST /api/v2/tailnet/example.com/keys",
		"DELETE /api/v2/tailnet/example.com/keys/key-created",
		"POST /api/v2/tailnet/example.com/acl",
	} {
		if seen[want] != 1 {
			t.Fatalf("seen[%q] = %d, want 1; all seen = %#v", want, seen[want], seen)
		}
	}
	if len(auditEvents) != 9 {
		t.Fatalf("auditEvents len = %d, want 9: %#v", len(auditEvents), auditEvents)
	}
	for _, event := range auditEvents {
		if strings.Contains(event.Action, "tskey") || strings.Contains(event.TargetID, "tskey") {
			t.Fatalf("audit event leaked key material: %#v", event)
		}
		for key, value := range event.Metadata {
			if strings.Contains(key, "tskey") || strings.Contains(value, "tskey-generated-secret") {
				t.Fatalf("audit metadata leaked key material: %#v", event.Metadata)
			}
		}
	}
}

// TestAdminClientPolicyWritesRequireETagAndNormalizeStaleETag verifies the behavior covered by
// admin client policy writes require e tag and normalize stale e tag.
func TestAdminClientPolicyWritesRequireETagAndNormalizeStaleETag(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v2/tailnet/example.com/acl" {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(http.StatusPreconditionFailed)
		writeTestJSON(t, w, map[string]any{"message": "policy changed for tskey-secret"})
	}))
	defer server.Close()

	client, err := NewAdminClient(AdminConfig{
		Enabled: true,
		Tailnet: "example.com",
		APIKey:  "tskey-test",
		BaseURL: server.URL,
	})
	if err != nil {
		t.Fatalf("NewAdminClient: %v", err)
	}

	err = client.SetRawPolicy(context.Background(), `{"tagOwners":{}}`, "")
	var adminErr *AdminError
	if !errors.As(err, &adminErr) || adminErr.Code != "missing_policy_etag" || adminErr.Status != http.StatusPreconditionRequired {
		t.Fatalf("missing ETag error = %#v, %v", adminErr, err)
	}

	err = client.SetRawPolicy(context.Background(), `{"tagOwners":{}}`, "etag-stale")
	if !errors.As(err, &adminErr) {
		t.Fatalf("SetRawPolicy stale error = %T %v, want AdminError", err, err)
	}
	if adminErr.Code != "stale_policy_etag" || adminErr.Status != http.StatusPreconditionFailed {
		t.Fatalf("stale AdminError = %#v", adminErr)
	}
	if strings.Contains(adminErr.Message, "tskey-secret") || strings.Contains(SafeAdminErrorMessage(err), "tskey-secret") {
		t.Fatalf("stale error leaked secret: %#v safe=%q", adminErr, SafeAdminErrorMessage(err))
	}
}

// TestAdminClientSetRawPolicyPreservesHuJSONBody verifies the behavior covered by admin client
// set raw policy preserves hu json body.
func TestAdminClientSetRawPolicyPreservesHuJSONBody(t *testing.T) {
	raw := "{\n  // TasteCode tag owners\n  \"tagOwners\": {\n    \"tag:tastecode-runtime\": [\"tag:tastecode-runtime\"],\n  },\n}\n"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v2/tailnet/example.com/acl" {
			http.NotFound(w, r)
			return
		}
		if got := r.Header.Get("If-Match"); got != `"etag-hujson"` {
			t.Errorf("If-Match = %q", got)
		}
		if body := readRequestBody(t, r); body != raw {
			t.Fatalf("policy body was not preserved:\ngot:\n%s\nwant:\n%s", body, raw)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client, err := NewAdminClient(AdminConfig{
		Enabled: true,
		Tailnet: "example.com",
		APIKey:  "tskey-test",
		BaseURL: server.URL,
	})
	if err != nil {
		t.Fatalf("NewAdminClient: %v", err)
	}
	if err := client.SetRawPolicy(context.Background(), raw, "etag-hujson"); err != nil {
		t.Fatalf("SetRawPolicy: %v", err)
	}
}

// assertJSONBody implements the assert json body operation.
func assertJSONBody(t *testing.T, r *http.Request, want map[string]any) {
	t.Helper()
	var got map[string]any
	if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
		t.Fatalf("decode request body: %v", err)
	}
	if !jsonBodyEqual(got, want) {
		t.Fatalf("request body = %#v, want %#v", got, want)
	}
}

// readRequestBody implements the read request body operation.
func readRequestBody(t *testing.T, r *http.Request) string {
	t.Helper()
	var buf bytes.Buffer
	if _, err := buf.ReadFrom(r.Body); err != nil {
		t.Fatalf("read request body: %v", err)
	}
	return buf.String()
}

// jsonBodyEqual implements the json body equal operation.
func jsonBodyEqual(got map[string]any, want map[string]any) bool {
	gotBytes, err := json.Marshal(got)
	if err != nil {
		return false
	}
	wantBytes, err := json.Marshal(want)
	if err != nil {
		return false
	}
	return bytes.Equal(gotBytes, wantBytes)
}

// writeTestJSON implements the write test json operation.
func writeTestJSON(t *testing.T, w http.ResponseWriter, value any) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(value); err != nil {
		t.Fatalf("encode test response: %v", err)
	}
}

// testDeviceJSON implements the test device json operation.
func testDeviceJSON() map[string]any {
	return map[string]any{
		"addresses":                 []string{"100.64.0.10"},
		"name":                      "tastecode-dev.example.ts.net",
		"id":                        "node-legacy-1",
		"nodeId":                    "node-1",
		"authorized":                true,
		"user":                      "dev@example.com",
		"tags":                      []string{"tag:tastecode-runtime"},
		"keyExpiryDisabled":         true,
		"blocksIncomingConnections": false,
		"clientVersion":             "1.98.1",
		"created":                   "2026-05-10T00:00:00Z",
		"expires":                   "2026-06-10T00:00:00Z",
		"hostname":                  "tastecode-dev",
		"isEphemeral":               true,
		"isExternal":                false,
		"connectedToControl":        true,
		"lastSeen":                  "2026-05-11T00:00:00Z",
		"os":                        "macOS",
		"updateAvailable":           false,
		"AdvertisedRoutes":          []string{"10.0.0.0/24"},
		"enabledRoutes":             []string{"10.0.0.0/24"},
	}
}

// testUserJSON implements the test user json operation.
func testUserJSON() map[string]any {
	return map[string]any{
		"id":                 "user-1",
		"displayName":        "Dev User",
		"loginName":          "dev@example.com",
		"tailnetId":          "tailnet-1",
		"created":            "2026-05-10T00:00:00Z",
		"type":               "member",
		"role":               "admin",
		"status":             "active",
		"deviceCount":        1,
		"lastSeen":           "2026-05-11T00:00:00Z",
		"currentlyConnected": true,
	}
}

// testKeyJSON implements the test key json operation.
func testKeyJSON() map[string]any {
	return map[string]any{
		"id":          "key-1",
		"keyType":     "auth",
		"description": "Runtime key",
		"created":     "2026-05-10T00:00:00Z",
		"updated":     "2026-05-10T00:00:00Z",
		"expires":     "2026-06-10T00:00:00Z",
		"invalid":     false,
		"scopes":      []string{"devices:core"},
		"tags":        []string{"tag:tastecode-runtime"},
		"userId":      "user-1",
	}
}
