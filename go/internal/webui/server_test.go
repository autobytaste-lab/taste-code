// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
	gatewaypkg "github.com/autobytaste-lab/tastecode-go/internal/gateway"
	"github.com/autobytaste-lab/tastecode-go/internal/kvstore"
	mcppkg "github.com/autobytaste-lab/tastecode-go/internal/mcp"
	mcpconnectpkg "github.com/autobytaste-lab/tastecode-go/internal/mcpconnect"
	mcpproviderpkg "github.com/autobytaste-lab/tastecode-go/internal/mcpprovider"
	pluginpkg "github.com/autobytaste-lab/tastecode-go/internal/plugin"
	runtimepkg "github.com/autobytaste-lab/tastecode-go/internal/runtime"
	sessionpkg "github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/session/persist"
	"github.com/autobytaste-lab/tastecode-go/internal/session/persist/configured"
	jsonlrepo "github.com/autobytaste-lab/tastecode-go/internal/session/persist/jsonl"
	sqliterepo "github.com/autobytaste-lab/tastecode-go/internal/session/persist/sqlite"
	tailnetpkg "github.com/autobytaste-lab/tastecode-go/internal/tailnet"
	"github.com/autobytaste-lab/tastecode-go/internal/tui"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
	"github.com/gorilla/websocket"
)

// testWebUISessionDir implements the test web ui session dir operation.
func testWebUISessionDir(t *testing.T, workspaceRoot string) string {
	t.Helper()
	store, err := sessionpkg.FromCwd(workspaceRoot)
	if err != nil {
		t.Fatalf("session store: %v", err)
	}
	return store.SessionsDir()
}

// TestRuntimeAuthSessionSatisfiesPairingAuth verifies the behavior covered by runtime auth
// session satisfies pairing auth.
func TestRuntimeAuthSessionSatisfiesPairingAuth(t *testing.T) {
	repo := gatewaypkg.NewMemoryRepository()
	now := time.Unix(1700000000, 0).UTC()
	auth := gatewaypkg.NewAuthService(repo, func() time.Time { return now })
	handler := NewHandler(Config{Submit: noopSubmit, RequirePairingAuth: true, GatewayRepository: repo, GatewayAuth: auth})

	loginReq := httptest.NewRequest(http.MethodPost, "/api/auth/tailscale/login", nil)
	loginReq.Header.Set("Tailscale-User-Login", "alice@example.com")
	loginReq.Header.Set("Tailscale-Node-ID", "node-123")
	loginRec := httptest.NewRecorder()
	handler.ServeHTTP(loginRec, loginReq)
	if loginRec.Code != http.StatusOK {
		t.Fatalf("login status = %d body=%s", loginRec.Code, loginRec.Body.String())
	}
	var login gatewaypkg.RuntimeSessionResult
	if err := json.NewDecoder(loginRec.Body).Decode(&login); err != nil {
		t.Fatalf("decode login: %v", err)
	}
	if login.Identity.Provider != gatewaypkg.AuthProviderTailscale || login.Identity.ProviderSubject != "node-123" {
		t.Fatalf("unexpected identity: %#v", login.Identity)
	}

	sessionReq := httptest.NewRequest(http.MethodGet, "/api/session", nil)
	sessionReq.Header.Set("Authorization", "Bearer "+login.Token)
	sessionRec := httptest.NewRecorder()
	handler.ServeHTTP(sessionRec, sessionReq)
	if sessionRec.Code != http.StatusOK {
		t.Fatalf("session status = %d body=%s", sessionRec.Code, sessionRec.Body.String())
	}

	logoutReq := httptest.NewRequest(http.MethodPost, "/api/auth/logout", nil)
	logoutReq.Header.Set("Authorization", "Bearer "+login.Token)
	logoutRec := httptest.NewRecorder()
	handler.ServeHTTP(logoutRec, logoutReq)
	if logoutRec.Code != http.StatusOK {
		t.Fatalf("logout status = %d body=%s", logoutRec.Code, logoutRec.Body.String())
	}

	sessionReq = httptest.NewRequest(http.MethodGet, "/api/session", nil)
	sessionReq.Header.Set("Authorization", "Bearer "+login.Token)
	sessionRec = httptest.NewRecorder()
	handler.ServeHTTP(sessionRec, sessionReq)
	if sessionRec.Code != http.StatusUnauthorized {
		t.Fatalf("session after logout status = %d body=%s", sessionRec.Code, sessionRec.Body.String())
	}
}

// TestSessionEndpoint verifies the behavior covered by session endpoint.
func TestSessionEndpoint(t *testing.T) {
	handler := NewHandler(Config{
		Submit:          noopSubmit,
		Model:           "gpt-test",
		Provider:        "local",
		SessionID:       "session-123",
		AutosavePath:    "/tmp/project/.tastecode/sessions/session-123.jsonl",
		CWD:             "/tmp/project",
		ContextUsed:     12,
		ContextMax:      256,
		PermissionMode:  "workspace-write",
		ReasoningEffort: "medium",
	})

	req := httptest.NewRequest(http.MethodGet, "/api/session", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var body sessionResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode session: %v", err)
	}
	if body.Model != "gpt-test" || body.Provider != "local" || body.SessionID != "session-123" {
		t.Fatalf("unexpected session payload: %+v", body)
	}
	if body.SessionBackend != "jsonl" || body.SessionURI != "/tmp/project/.tastecode/sessions/session-123.jsonl" {
		t.Fatalf("unexpected session persistence payload: %+v", body)
	}
	if body.ContextUsed != 12 || body.ContextMax != 256 {
		t.Fatalf("unexpected context payload: %+v", body)
	}
}

// TestRootDoesNotServeEmbeddedGoWebUI verifies the behavior covered by root does not serve
// embedded go web ui.
func TestRootDoesNotServeEmbeddedGoWebUI(t *testing.T) {
	handler := NewHandler(Config{Submit: noopSubmit})
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404: %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "TasteCode Web UI") {
		t.Fatalf("root response should not contain embedded Go web UI: %s", rec.Body.String())
	}
}

// TestRuntimePprofRequiresBearerToken verifies the behavior covered by runtime pprof requires
// bearer token.
func TestRuntimePprofRequiresBearerToken(t *testing.T) {
	handler := NewHandler(Config{Submit: noopSubmit, RuntimePprofToken: "secret"})
	req := httptest.NewRequest(http.MethodGet, "/admin/runtime/debug/pprof/goroutine?debug=1", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthorized status = %d body=%s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/admin/runtime/debug/pprof/goroutine?debug=1", nil)
	req.Header.Set("Authorization", "Bearer secret")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("authorized status = %d body=%s", rec.Code, rec.Body.String())
	}
}

// TestTailnetStatusEndpointDefaultsDisabled verifies the behavior covered by tailnet status
// endpoint defaults disabled.
func TestTailnetStatusEndpointDefaultsDisabled(t *testing.T) {
	handler := NewHandler(Config{Submit: noopSubmit})
	req := httptest.NewRequest(http.MethodGet, "/api/tailscale/status", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var body tailnetpkg.Status
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	if body.State != tailnetpkg.StateDisabled || body.Enabled {
		t.Fatalf("tailnet status = %+v", body)
	}
}

// TestTailnetStatusEndpointUsesConfigCallback verifies the behavior covered by tailnet status
// endpoint uses config callback.
func TestTailnetStatusEndpointUsesConfigCallback(t *testing.T) {
	handler := NewHandler(Config{
		Submit: noopSubmit,
		TailnetStatus: func() tailnetpkg.Status {
			return tailnetpkg.Status{
				Enabled:       true,
				State:         tailnetpkg.StateOnline,
				Hostname:      "tastecode-dev",
				TailscaleIPv4: "100.64.0.10",
				RemoteURL:     "http://100.64.0.10:8765",
			}
		},
	})
	req := httptest.NewRequest(http.MethodGet, "/api/tailscale/status", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var body tailnetpkg.Status
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	if !body.Enabled || body.State != tailnetpkg.StateOnline || body.RemoteURL == "" {
		t.Fatalf("tailnet status = %+v", body)
	}
}

type fakeTailnetAdmin struct {
	devices  []tailnetpkg.DeviceView
	users    []tailnetpkg.UserView
	keys     []tailnetpkg.KeyView
	policy   *tailnetpkg.RawPolicyView
	settings *tailnetpkg.TailnetSettingsView
}

type fakeTailnetAdminWriter struct {
	fakeTailnetAdmin
	actions       []string
	authKeyCreate *tailnetpkg.AuthKeyCreateRequest
	policyWrite   *tailnetpkg.RawPolicyView
}

// fakeTailnetAdmin.ListDeviceViews lists device views for the fakeTailnetAdmin receiver.
func (f fakeTailnetAdmin) ListDeviceViews(context.Context) ([]tailnetpkg.DeviceView, error) {
	return f.devices, nil
}

// fakeTailnetAdmin.GetDeviceView returns device view for the fakeTailnetAdmin receiver.
func (f fakeTailnetAdmin) GetDeviceView(_ context.Context, id string) (*tailnetpkg.DeviceView, error) {
	for _, device := range f.devices {
		if device.ID == id || device.NodeID == id {
			return &device, nil
		}
	}
	return nil, os.ErrNotExist
}

// fakeTailnetAdmin.ListUserViews lists user views for the fakeTailnetAdmin receiver.
func (f fakeTailnetAdmin) ListUserViews(context.Context) ([]tailnetpkg.UserView, error) {
	return f.users, nil
}

// fakeTailnetAdmin.GetUserView returns user view for the fakeTailnetAdmin receiver.
func (f fakeTailnetAdmin) GetUserView(_ context.Context, id string) (*tailnetpkg.UserView, error) {
	for _, user := range f.users {
		if user.ID == id {
			return &user, nil
		}
	}
	return nil, os.ErrNotExist
}

// fakeTailnetAdmin.ListKeyViews lists key views for the fakeTailnetAdmin receiver.
func (f fakeTailnetAdmin) ListKeyViews(context.Context, bool) ([]tailnetpkg.KeyView, error) {
	return f.keys, nil
}

// fakeTailnetAdmin.GetRawPolicy returns raw policy for the fakeTailnetAdmin receiver.
func (f fakeTailnetAdmin) GetRawPolicy(context.Context) (*tailnetpkg.RawPolicyView, error) {
	return f.policy, nil
}

// fakeTailnetAdmin.GetTailnetSettings returns tailnet settings for the fakeTailnetAdmin receiver.
func (f fakeTailnetAdmin) GetTailnetSettings(context.Context) (*tailnetpkg.TailnetSettingsView, error) {
	return f.settings, nil
}

// fakeTailnetAdminWriter.SetDeviceAuthorized sets device authorized for the
// fakeTailnetAdminWriter receiver.
func (f *fakeTailnetAdminWriter) SetDeviceAuthorized(_ context.Context, id string, authorized bool) error {
	f.actions = append(f.actions, fmt.Sprintf("device.authorized:%s:%t", id, authorized))
	return nil
}

// fakeTailnetAdminWriter.DeleteDevice deletes device for the fakeTailnetAdminWriter receiver.
func (f *fakeTailnetAdminWriter) DeleteDevice(_ context.Context, id string) error {
	f.actions = append(f.actions, "device.delete:"+id)
	return nil
}

// fakeTailnetAdminWriter.RenameDevice implements the rename device operation for the
// fakeTailnetAdminWriter receiver.
func (f *fakeTailnetAdminWriter) RenameDevice(_ context.Context, id string, name string) error {
	f.actions = append(f.actions, "device.rename:"+id+":"+name)
	return nil
}

// fakeTailnetAdminWriter.SetDeviceTags sets device tags for the fakeTailnetAdminWriter receiver.
func (f *fakeTailnetAdminWriter) SetDeviceTags(_ context.Context, id string, tags []string) error {
	f.actions = append(f.actions, "device.tags:"+id+":"+strings.Join(tags, ","))
	return nil
}

// fakeTailnetAdminWriter.SetDeviceKeyExpiryDisabled sets device key expiry disabled for the
// fakeTailnetAdminWriter receiver.
func (f *fakeTailnetAdminWriter) SetDeviceKeyExpiryDisabled(_ context.Context, id string, disabled bool) error {
	f.actions = append(f.actions, fmt.Sprintf("device.key:%s:%t", id, disabled))
	return nil
}

// fakeTailnetAdminWriter.SetDeviceSubnetRoutes sets device subnet routes for the
// fakeTailnetAdminWriter receiver.
func (f *fakeTailnetAdminWriter) SetDeviceSubnetRoutes(_ context.Context, id string, routes []string) error {
	f.actions = append(f.actions, "device.routes:"+id+":"+strings.Join(routes, ","))
	return nil
}

// fakeTailnetAdminWriter.CreateAuthKeyView creates auth key view for the
// fakeTailnetAdminWriter receiver.
func (f *fakeTailnetAdminWriter) CreateAuthKeyView(_ context.Context, req tailnetpkg.AuthKeyCreateRequest) (*tailnetpkg.KeyView, error) {
	f.actions = append(f.actions, "key.create")
	f.authKeyCreate = &req
	return &tailnetpkg.KeyView{ID: "key-created", Description: req.Description, Tags: append([]string{}, req.Tags...)}, nil
}

// fakeTailnetAdminWriter.DeleteKey deletes key for the fakeTailnetAdminWriter receiver.
func (f *fakeTailnetAdminWriter) DeleteKey(_ context.Context, id string) error {
	f.actions = append(f.actions, "key.delete:"+id)
	return nil
}

// fakeTailnetAdminWriter.SetRawPolicy sets raw policy for the fakeTailnetAdminWriter receiver.
func (f *fakeTailnetAdminWriter) SetRawPolicy(_ context.Context, huJSON string, etag string) error {
	f.actions = append(f.actions, "policy.set:"+etag)
	f.policyWrite = &tailnetpkg.RawPolicyView{HuJSON: huJSON, ETag: etag}
	return nil
}

// TestTailnetAdminEndpointsRequireConfiguredAdmin verifies the behavior covered by tailnet
// admin endpoints require configured admin.
func TestTailnetAdminEndpointsRequireConfiguredAdmin(t *testing.T) {
	handler := NewHandler(Config{Submit: noopSubmit})
	req := httptest.NewRequest(http.MethodGet, "/api/tailscale/devices", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
}

// TestTailnetAdminEndpointsReturnReadModels verifies the behavior covered by tailnet admin
// endpoints return read models.
func TestTailnetAdminEndpointsReturnReadModels(t *testing.T) {
	handler := NewHandler(Config{
		Submit:            noopSubmit,
		TailnetPolicyTags: []string{"tag:tastecode-runtime"},
		TailnetAdmin: fakeTailnetAdmin{
			devices: []tailnetpkg.DeviceView{{
				ID:        "device-1",
				NodeID:    "node-1",
				Hostname:  "tastecode-dev",
				Addresses: []string{"100.64.0.10"},
				Tags:      []string{"tag:tastecode-runtime"},
			}},
			users: []tailnetpkg.UserView{{
				ID:          "user-1",
				DisplayName: "Dev User",
				LoginName:   "dev@example.com",
			}},
			keys: []tailnetpkg.KeyView{{
				ID:          "key-1",
				KeyType:     "authkey",
				Description: "runtime",
			}},
			policy:   &tailnetpkg.RawPolicyView{HuJSON: `{"groups":{}}`, ETag: "etag-1"},
			settings: &tailnetpkg.TailnetSettingsView{DevicesApprovalOn: true},
		},
	})
	for _, tc := range []struct {
		path string
		want string
	}{
		{"/api/tailscale/devices", "tastecode-dev"},
		{"/api/tailscale/devices/node-1", "100.64.0.10"},
		{"/api/tailscale/users", "dev@example.com"},
		{"/api/tailscale/users/user-1", "Dev User"},
		{"/api/tailscale/keys", "key-1"},
		{"/api/tailscale/policy", "etag-1"},
		{"/api/tailscale/policy/preview", "tag:tastecode-runtime"},
		{"/api/tailscale/settings", "devicesApprovalOn"},
	} {
		req := httptest.NewRequest(http.MethodGet, tc.path, nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d body=%s", tc.path, rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), tc.want) {
			t.Fatalf("%s response missing %q: %s", tc.path, tc.want, rec.Body.String())
		}
	}
}

// TestTailnetMutationEndpointsRequireConfirmation verifies the behavior covered by tailnet
// mutation endpoints require confirmation.
func TestTailnetMutationEndpointsRequireConfirmation(t *testing.T) {
	admin := &fakeTailnetAdminWriter{}
	handler := NewHandler(Config{Submit: noopSubmit, TailnetAdmin: admin})
	req := httptest.NewRequest(http.MethodPut, "/api/tailscale/devices/node-1/tags", strings.NewReader(`{"tags":["tag:tastecode-runtime"]}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusPreconditionRequired {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	if len(admin.actions) != 0 {
		t.Fatalf("actions = %#v, want none", admin.actions)
	}
	if !strings.Contains(rec.Body.String(), "tailscale:set-device-tags") {
		t.Fatalf("response missing expected confirmation token: %s", rec.Body.String())
	}
}

// TestTailnetMutationEndpointsCallWriterWithConfirmation verifies the behavior covered by
// tailnet mutation endpoints call writer with confirmation.
func TestTailnetMutationEndpointsCallWriterWithConfirmation(t *testing.T) {
	admin := &fakeTailnetAdminWriter{}
	handler := NewHandler(Config{Submit: noopSubmit, TailnetAdmin: admin})
	cases := []struct {
		method  string
		path    string
		body    string
		header  string
		want    string
		wantKey bool
	}{
		{http.MethodPut, "/api/tailscale/devices/node-1/authorized", `{"confirm":"tailscale:set-device-authorized","authorized":false}`, "", "device.authorized:node-1:false", false},
		{http.MethodPut, "/api/tailscale/devices/node-1/name", `{"confirm":"tailscale:rename-device","name":"tastecode-prod"}`, "", "device.rename:node-1:tastecode-prod", false},
		{http.MethodPut, "/api/tailscale/devices/node-1/tags", `{"confirm":"tailscale:set-device-tags","tags":["tag:tastecode-runtime"]}`, "", "device.tags:node-1:tag:tastecode-runtime", false},
		{http.MethodPut, "/api/tailscale/devices/node-1/key", `{"confirm":"tailscale:set-device-key","keyExpiryDisabled":true}`, "", "device.key:node-1:true", false},
		{http.MethodPut, "/api/tailscale/devices/node-1/routes", `{"confirm":"tailscale:set-device-routes","routes":["10.0.0.0/24"]}`, "", "device.routes:node-1:10.0.0.0/24", false},
		{http.MethodDelete, "/api/tailscale/devices/node-1", `{}`, "tailscale:delete-device", "device.delete:node-1", false},
		{http.MethodPost, "/api/tailscale/keys", `{"confirm":"tailscale:create-auth-key","description":"runtime","expirySeconds":3600,"tags":["tag:tastecode-runtime"],"preauthorized":true}`, "", "key.create", true},
		{http.MethodDelete, "/api/tailscale/keys/key-created", `{}`, "tailscale:delete-auth-key", "key.delete:key-created", false},
		{http.MethodPut, "/api/tailscale/policy", `{"confirm":"tailscale:set-policy","hujson":"{\"tagOwners\":{}}","etag":"etag-1"}`, "", "policy.set:etag-1", false},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		if tc.header != "" {
			req.Header.Set("X-TasteCode-Confirm", tc.header)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s %s status = %d body=%s", tc.method, tc.path, rec.Code, rec.Body.String())
		}
		if got := admin.actions[len(admin.actions)-1]; got != tc.want {
			t.Fatalf("%s %s action = %q, want %q; all actions=%#v", tc.method, tc.path, got, tc.want, admin.actions)
		}
		if tc.wantKey {
			if admin.authKeyCreate == nil || admin.authKeyCreate.Description != "runtime" || !admin.authKeyCreate.Preauthorized {
				t.Fatalf("auth key request = %#v", admin.authKeyCreate)
			}
			if !strings.Contains(rec.Body.String(), "key-created") || strings.Contains(rec.Body.String(), "tskey-") {
				t.Fatalf("auth key response leaked secret or missed key view: %s", rec.Body.String())
			}
		}
	}
	if admin.policyWrite == nil || admin.policyWrite.ETag != "etag-1" || admin.policyWrite.HuJSON != `{"tagOwners":{}}` {
		t.Fatalf("policyWrite = %#v", admin.policyWrite)
	}
}

// TestServeStartsTailnetRuntimeListenerBestEffort verifies the behavior covered by serve
// starts tailnet runtime listener best effort.
func TestServeStartsTailnetRuntimeListenerBestEffort(t *testing.T) {
	local, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen local: %v", err)
	}
	addr := local.Addr().String()
	_ = local.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	called := make(chan struct{})
	errCh := make(chan error, 1)
	go func() {
		errCh <- Serve(ctx, Config{
			Submit: noopSubmit,
			Addr:   addr,
			TailnetListen: func(context.Context) (net.Listener, error) {
				ln, err := net.Listen("tcp", "127.0.0.1:0")
				close(called)
				return ln, err
			},
		})
	}()
	select {
	case <-called:
	case <-time.After(2 * time.Second):
		t.Fatal("tailnet listener was not started")
	}
	cancel()
	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("Serve returned error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Serve did not stop")
	}
}

// TestServeDoesNotStartTunnelWhenAddressIsInUse verifies the behavior covered by serve does
// not start tunnel when address is in use.
func TestServeDoesNotStartTunnelWhenAddressIsInUse(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer listener.Close()

	startedTunnel := false
	err = Serve(context.Background(), Config{
		Submit: noopSubmit,
		Addr:   listener.Addr().String(),
		StartPublicTunnel: func(localURL string) (string, func(), error) {
			startedTunnel = true
			return "https://example.trycloudflare.com", func() {}, nil
		},
	})
	if err == nil {
		t.Fatal("Serve returned nil, want address-in-use error")
	}
	if startedTunnel {
		t.Fatal("StartPublicTunnel was called before the address was bound")
	}
}

// TestSessionIncludesAutoByTastetatus verifies the behavior covered by session includes
// AutoByTaste status.
func TestSessionIncludesAutoByTastetatus(t *testing.T) {
	state := runtimepkg.NewBundledBrainstormingAutoByTastetate()
	state.MarkMilestone(runtimepkg.MilestoneContextExplored)
	handler := NewHandler(Config{
		Submit:    noopSubmit,
		SessionID: "session-AutoByTaste",
		CWD:       t.TempDir(),
		AutoByTastetatus: func() runtimepkg.AutoByTastePublicStatus {
			return state.PublicStatus()
		},
	})

	req := httptest.NewRequest(http.MethodGet, "/api/session", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	raw := rec.Body.String()
	var body sessionResponse
	if err := json.NewDecoder(strings.NewReader(raw)).Decode(&body); err != nil {
		t.Fatalf("decode session: %v", err)
	}
	if !body.AutoByTaste.Active || body.AutoByTaste.Skill != "brainstorming" || body.AutoByTaste.NextRequired == "" {
		t.Fatalf("unexpected AutoByTaste status: %+v", body.AutoByTaste)
	}
	if !strings.Contains(raw, `"AutoByTaste"`) {
		t.Fatalf("response missing AutoByTaste key: %s", raw)
	}
}

// TestWorkspacesEndpointStartsEmpty verifies the behavior covered by workspaces endpoint starts empty.
func TestWorkspacesEndpointStartsEmpty(t *testing.T) {
	handler := NewHandler(Config{
		Submit:     noopSubmit,
		CWD:        t.TempDir(),
		ConfigHome: t.TempDir(),
	})

	req := httptest.NewRequest(http.MethodGet, "/api/workspaces", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var body workspacesResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode workspaces: %v", err)
	}
	if len(body.Workspaces) != 0 {
		t.Fatalf("workspaces = %+v, want empty", body.Workspaces)
	}
}

// TestWorkspacesEndpointAddsAndPersistsWorkspace verifies the behavior covered by workspaces
// endpoint adds and persists workspace.
func TestWorkspacesEndpointAddsAndPersistsWorkspace(t *testing.T) {
	configHome := t.TempDir()
	workspace := t.TempDir()
	handler := NewHandler(Config{
		Submit:     noopSubmit,
		CWD:        t.TempDir(),
		ConfigHome: configHome,
	})

	postReq := httptest.NewRequest(http.MethodPost, "/api/workspaces", strings.NewReader(`{"name":"Demo","path":"`+filepath.ToSlash(workspace)+`"}`))
	postRec := httptest.NewRecorder()
	handler.ServeHTTP(postRec, postReq)

	if postRec.Code != http.StatusOK {
		t.Fatalf("post status = %d body=%s", postRec.Code, postRec.Body.String())
	}
	var postBody workspacesResponse
	if err := json.NewDecoder(postRec.Body).Decode(&postBody); err != nil {
		t.Fatalf("decode post workspaces: %v", err)
	}
	if postBody.Workspace.Path != filepath.Clean(workspace) || postBody.Workspace.Name != "Demo" {
		t.Fatalf("workspace = %+v", postBody.Workspace)
	}
	if len(postBody.Workspaces) != 1 {
		t.Fatalf("workspaces = %+v, want one", postBody.Workspaces)
	}

	getReq := httptest.NewRequest(http.MethodGet, "/api/workspaces", nil)
	getRec := httptest.NewRecorder()
	NewHandler(Config{Submit: noopSubmit, CWD: t.TempDir(), ConfigHome: configHome}).ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusOK {
		t.Fatalf("get status = %d body=%s", getRec.Code, getRec.Body.String())
	}
	var getBody workspacesResponse
	if err := json.NewDecoder(getRec.Body).Decode(&getBody); err != nil {
		t.Fatalf("decode get workspaces: %v", err)
	}
	if len(getBody.Workspaces) != 1 || getBody.Workspaces[0].Path != filepath.Clean(workspace) {
		t.Fatalf("persisted workspaces = %+v", getBody.Workspaces)
	}
}

// TestWorkspacesEndpointRemovesWorkspace verifies the behavior covered by workspaces endpoint
// removes workspace.
func TestWorkspacesEndpointRemovesWorkspace(t *testing.T) {
	configHome := t.TempDir()
	workspace := t.TempDir()
	handler := NewHandler(Config{Submit: noopSubmit, CWD: t.TempDir(), ConfigHome: configHome})

	postReq := httptest.NewRequest(http.MethodPost, "/api/workspaces", strings.NewReader(`{"name":"Demo","path":"`+filepath.ToSlash(workspace)+`"}`))
	postRec := httptest.NewRecorder()
	handler.ServeHTTP(postRec, postReq)
	if postRec.Code != http.StatusOK {
		t.Fatalf("post status = %d body=%s", postRec.Code, postRec.Body.String())
	}

	deleteReq := httptest.NewRequest(http.MethodDelete, "/api/workspaces", strings.NewReader(`{"path":"`+filepath.ToSlash(workspace)+`"}`))
	deleteRec := httptest.NewRecorder()
	handler.ServeHTTP(deleteRec, deleteReq)
	if deleteRec.Code != http.StatusOK {
		t.Fatalf("delete status = %d body=%s", deleteRec.Code, deleteRec.Body.String())
	}
	var deleteBody workspacesResponse
	if err := json.NewDecoder(deleteRec.Body).Decode(&deleteBody); err != nil {
		t.Fatalf("decode delete workspaces: %v", err)
	}
	if deleteBody.Workspace.Path != filepath.Clean(workspace) {
		t.Fatalf("workspace = %+v", deleteBody.Workspace)
	}
	if len(deleteBody.Workspaces) != 0 {
		t.Fatalf("workspaces = %+v, want empty", deleteBody.Workspaces)
	}

	getReq := httptest.NewRequest(http.MethodGet, "/api/workspaces", nil)
	getRec := httptest.NewRecorder()
	NewHandler(Config{Submit: noopSubmit, CWD: t.TempDir(), ConfigHome: configHome}).ServeHTTP(getRec, getReq)
	var getBody workspacesResponse
	if err := json.NewDecoder(getRec.Body).Decode(&getBody); err != nil {
		t.Fatalf("decode get workspaces: %v", err)
	}
	if len(getBody.Workspaces) != 0 {
		t.Fatalf("persisted workspaces = %+v, want empty", getBody.Workspaces)
	}
}

// TestWorkspacesEndpointDeduplicatesTrailingSlash verifies the behavior covered by workspaces
// endpoint deduplicates trailing slash.
func TestWorkspacesEndpointDeduplicatesTrailingSlash(t *testing.T) {
	workspace := t.TempDir()
	handler := NewHandler(Config{Submit: noopSubmit, CWD: t.TempDir(), ConfigHome: t.TempDir()})

	for _, name := range []string{"First", "Second"} {
		req := httptest.NewRequest(http.MethodPost, "/api/workspaces", strings.NewReader(`{"name":"`+name+`","path":"`+filepath.ToSlash(workspace)+`/"}`))
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
		}
	}

	getReq := httptest.NewRequest(http.MethodGet, "/api/workspaces", nil)
	getRec := httptest.NewRecorder()
	handler.ServeHTTP(getRec, getReq)
	var body workspacesResponse
	if err := json.NewDecoder(getRec.Body).Decode(&body); err != nil {
		t.Fatalf("decode workspaces: %v", err)
	}
	if len(body.Workspaces) != 1 || body.Workspaces[0].Name != "Second" {
		t.Fatalf("workspaces = %+v, want one updated entry", body.Workspaces)
	}
}

// TestWorkspacesEndpointRejectsMissingFolder verifies the behavior covered by workspaces
// endpoint rejects missing folder.
func TestWorkspacesEndpointRejectsMissingFolder(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	handler := NewHandler(Config{Submit: noopSubmit, CWD: t.TempDir(), ConfigHome: t.TempDir()})

	req := httptest.NewRequest(http.MethodPost, "/api/workspaces", strings.NewReader(`{"name":"Missing","path":"`+filepath.ToSlash(missing)+`"}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d body=%s, want 400", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "Project folder does not exist") {
		t.Fatalf("body = %s, want validation message", rec.Body.String())
	}
}

// TestHealthEndpointIsUnauthenticatedPreflight verifies the behavior covered by health
// endpoint is unauthenticated preflight.
func TestHealthEndpointIsUnauthenticatedPreflight(t *testing.T) {
	handler := NewHandler(Config{
		Submit:         noopSubmit,
		Provider:       "local",
		ProviderHealth: "ok",
		SessionID:      "session-health",
		CWD:            t.TempDir(),
		PermissionMode: "workspace-write",
		PublicBaseURL:  "https://tastecode.example.com",
	})

	req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	req.Host = "tastecode.example.com"
	req.Header.Set("CF-Ray", "abc-SJC")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var body healthResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode health: %v", err)
	}
	if !body.OK || !body.RuntimeReady || body.SessionID != "session-health" || body.Provider != "local" {
		t.Fatalf("unexpected health body: %+v", body)
	}
}

// TestGatewayStatusEndpointReportsPairingAndTunnel verifies the behavior covered by gateway
// status endpoint reports pairing and tunnel.
func TestGatewayStatusEndpointReportsPairingAndTunnel(t *testing.T) {
	handler := NewHandler(Config{
		Submit:         noopSubmit,
		SessionID:      "session-gateway",
		CWD:            t.TempDir(),
		PermissionMode: "danger-full-access",
		PublicBaseURL:  "https://tastecode.example.com",
	})

	req := httptest.NewRequest(http.MethodGet, "/api/gateway/status", nil)
	req.Host = "tastecode.example.com"
	req.Header.Set("X-Forwarded-Proto", "https")
	req.Header.Set("CF-Ray", "abc-SJC")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var body gatewayStatusResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode gateway status: %v", err)
	}
	if !body.OK || !body.RuntimeReady || !body.PairingAvailable || !body.PairingAuthRequired || !body.CloudflareRequest {
		t.Fatalf("unexpected status booleans: %+v", body)
	}
	if body.SessionID != "session-gateway" || body.PublicURL != "https://tastecode.example.com" || !body.TunnelConfigured {
		t.Fatalf("unexpected gateway identity/tunnel: %+v", body)
	}
	if body.PermissionMode != "danger-full-access" || body.BaseURL != "https://tastecode.example.com" {
		t.Fatalf("unexpected gateway mode/base URL: %+v", body)
	}
}

// TestPairingEndpointVerifiesCode verifies the behavior covered by pairing endpoint verifies code.
func TestPairingEndpointVerifiesCode(t *testing.T) {
	handler := NewHandler(Config{
		Submit: func(ctx context.Context, input string, emit tui.BubbleREPLEmit) (tui.BubbleREPLSubmitResult, error) {
			return tui.BubbleREPLSubmitResult{}, nil
		},
		CWD: t.TempDir(),
	})

	getReq := httptest.NewRequest(http.MethodGet, "/api/pairing", nil)
	getReq.Host = "192.168.1.10:8765"
	getRec := httptest.NewRecorder()
	handler.ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusOK {
		t.Fatalf("pairing status = %d body=%s", getRec.Code, getRec.Body.String())
	}
	var pairing pairingResponse
	if err := json.NewDecoder(getRec.Body).Decode(&pairing); err != nil {
		t.Fatalf("decode pairing: %v", err)
	}
	if len(pairing.Code) != 6 || pairing.BaseURL != "http://192.168.1.10:8765" {
		t.Fatalf("unexpected pairing response: %+v", pairing)
	}

	verifyReq := httptest.NewRequest(http.MethodPost, "/api/pairing/verify", strings.NewReader(`{"code":"`+pairing.Code+`"}`))
	verifyReq.Host = getReq.Host
	verifyRec := httptest.NewRecorder()
	handler.ServeHTTP(verifyRec, verifyReq)
	if verifyRec.Code != http.StatusOK {
		t.Fatalf("verify status = %d body=%s", verifyRec.Code, verifyRec.Body.String())
	}
	var verified pairingResponse
	if err := json.NewDecoder(verifyRec.Body).Decode(&verified); err != nil {
		t.Fatalf("decode verified pairing: %v", err)
	}
	if verified.Token == "" || verified.Code != pairing.Code {
		t.Fatalf("verified response missing token/code: %+v", verified)
	}
}

// TestPairingEndpointAdvertisesCloudflarePublicURL verifies the behavior covered by pairing
// endpoint advertises cloudflare public url.
func TestPairingEndpointAdvertisesCloudflarePublicURL(t *testing.T) {
	handler := NewHandler(Config{
		Submit:        noopSubmit,
		CWD:           t.TempDir(),
		PublicBaseURL: "https://tastecode.example.workers.dev",
	})

	req := httptest.NewRequest(http.MethodGet, "/api/pairing", nil)
	req.Host = "127.0.0.1:8765"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var body pairingResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode pairing: %v", err)
	}
	if body.PublicURL != "https://tastecode.example.workers.dev" {
		t.Fatalf("publicUrl = %q", body.PublicURL)
	}
	if body.BaseURL != "http://127.0.0.1:8765" {
		t.Fatalf("baseUrl = %q", body.BaseURL)
	}
}

// TestOpenClawManifestIsDiscoverableWithoutPairingToken verifies OpenClaw can discover the
// control contract before it has paired with the runtime.
func TestOpenClawManifestIsDiscoverableWithoutPairingToken(t *testing.T) {
	handler := NewHandler(Config{
		Submit:             noopSubmit,
		CWD:                t.TempDir(),
		RequirePairingAuth: true,
	})

	req := httptest.NewRequest(http.MethodGet, "/api/openclaw/manifest", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("manifest status = %d body=%s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode manifest: %v", err)
	}
	if body["kind"] != openClawControlKind || body["status"] != "available" {
		t.Fatalf("unexpected manifest: %+v", body)
	}
}

// TestOpenClawControlRequiresPairingToken verifies OpenClaw control uses the same public
// runtime auth gate as the rest of the TasteCode API.
func TestOpenClawControlRequiresPairingToken(t *testing.T) {
	handler := NewHandler(Config{
		Submit:             noopSubmit,
		CWD:                t.TempDir(),
		RequirePairingAuth: true,
	})

	req := httptest.NewRequest(http.MethodPost, "/api/openclaw/control", strings.NewReader(`{"action":"status"}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("control without token status = %d body=%s, want 401", rec.Code, rec.Body.String())
	}
}

// TestOpenClawControlPromptUsesTurnStream verifies the OpenClaw prompt action is a thin
// compatibility layer over the existing /api/turn stream.
func TestOpenClawControlPromptUsesTurnStream(t *testing.T) {
	var seenInput string
	handler := NewHandler(Config{
		Submit: func(ctx context.Context, input string, emit tui.BubbleREPLEmit) (tui.BubbleREPLSubmitResult, error) {
			seenInput = input
			emit(tui.BubbleREPLStreamEvent{Text: "streamed"})
			return tui.BubbleREPLSubmitResult{Output: "done"}, nil
		},
		CWD: t.TempDir(),
	})

	req := httptest.NewRequest(http.MethodPost, "/api/openclaw/control", strings.NewReader(`{"action":"prompt","input":"hello from openclaw"}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("prompt status = %d body=%s", rec.Code, rec.Body.String())
	}
	if seenInput != "hello from openclaw" {
		t.Fatalf("seen input = %q", seenInput)
	}
	if got := rec.Header().Get("Content-Type"); !strings.Contains(got, "application/x-ndjson") {
		t.Fatalf("content type = %q", got)
	}
	if body := rec.Body.String(); !strings.Contains(body, `"type":"text"`) || !strings.Contains(body, `"type":"done"`) {
		t.Fatalf("turn stream missing text/done events: %s", body)
	}
}

// TestCloudflareForwardedAPIRequiresPairingToken verifies the behavior covered by cloudflare
// forwarded api requires pairing token.
func TestCloudflareForwardedAPIRequiresPairingToken(t *testing.T) {
	handler := NewHandler(Config{
		Submit:        noopSubmit,
		CWD:           t.TempDir(),
		PublicBaseURL: "https://tastecode.example.com",
	})

	sessionReq := httptest.NewRequest(http.MethodGet, "/api/session", nil)
	sessionReq.Host = "tastecode.example.com"
	sessionReq.Header.Set("CF-Ray", "abc-SJC")
	sessionRec := httptest.NewRecorder()
	handler.ServeHTTP(sessionRec, sessionReq)
	if sessionRec.Code != http.StatusUnauthorized {
		t.Fatalf("session without token status = %d, want 401", sessionRec.Code)
	}

	pairReq := httptest.NewRequest(http.MethodGet, "/api/pairing", nil)
	pairReq.Host = "tastecode.example.com"
	pairReq.Header.Set("X-Forwarded-Proto", "https")
	pairRec := httptest.NewRecorder()
	handler.ServeHTTP(pairRec, pairReq)
	if pairRec.Code != http.StatusOK {
		t.Fatalf("pairing status = %d body=%s", pairRec.Code, pairRec.Body.String())
	}
	var pairing pairingResponse
	if err := json.NewDecoder(pairRec.Body).Decode(&pairing); err != nil {
		t.Fatalf("decode pairing: %v", err)
	}

	verifyReq := httptest.NewRequest(http.MethodPost, "/api/pairing/verify", strings.NewReader(`{"code":"`+pairing.Code+`"}`))
	verifyReq.Host = "tastecode.example.com"
	verifyReq.Header.Set("X-Forwarded-Proto", "https")
	verifyRec := httptest.NewRecorder()
	handler.ServeHTTP(verifyRec, verifyReq)
	if verifyRec.Code != http.StatusOK {
		t.Fatalf("verify status = %d body=%s", verifyRec.Code, verifyRec.Body.String())
	}
	var verified pairingResponse
	if err := json.NewDecoder(verifyRec.Body).Decode(&verified); err != nil {
		t.Fatalf("decode verified pairing: %v", err)
	}

	authorizedReq := httptest.NewRequest(http.MethodGet, "/api/session", nil)
	authorizedReq.Host = "tastecode.example.com"
	authorizedReq.Header.Set("CF-Ray", "abc-SJC")
	authorizedReq.Header.Set("Authorization", "Bearer "+verified.Token)
	authorizedRec := httptest.NewRecorder()
	handler.ServeHTTP(authorizedRec, authorizedReq)
	if authorizedRec.Code != http.StatusOK {
		t.Fatalf("session with token status = %d body=%s", authorizedRec.Code, authorizedRec.Body.String())
	}
}

// TestPublicBaseURLDoesNotForcePairingAuthOnDifferentPort verifies public URL auth
// matching does not treat every local runtime port as the same runtime.
func TestPublicBaseURLDoesNotForcePairingAuthOnDifferentPort(t *testing.T) {
	t.Setenv("TASTECODE_PUBLIC_BASE_URL", "http://127.0.0.1:8765")
	handler := NewHandler(Config{
		Submit:    noopSubmit,
		CWD:       t.TempDir(),
		SessionID: "session-local-alt-port",
	})

	req := httptest.NewRequest(http.MethodGet, "/api/session", nil)
	req.Host = "127.0.0.1:8955"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("session status = %d body=%s, want 200", rec.Code, rec.Body.String())
	}
}

// TestLoopbackPublicBaseURLDoesNotForcePairingAuth verifies local advertised URLs
// are not treated as public exposure.
func TestLoopbackPublicBaseURLDoesNotForcePairingAuth(t *testing.T) {
	t.Setenv("TASTECODE_PUBLIC_BASE_URL", "http://127.0.0.1:8765")
	handler := NewHandler(Config{
		Submit:    noopSubmit,
		CWD:       t.TempDir(),
		SessionID: "session-loopback-public-url",
	})

	req := httptest.NewRequest(http.MethodGet, "/api/session", nil)
	req.Host = "127.0.0.1:8765"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("session status = %d body=%s, want 200", rec.Code, rec.Body.String())
	}
}

// TestRequirePairingAuthForcesAPIAuthWithoutPublicURL verifies the behavior covered by require
// pairing auth forces api auth without public url.
func TestRequirePairingAuthForcesAPIAuthWithoutPublicURL(t *testing.T) {
	handler := NewHandler(Config{
		Submit:             noopSubmit,
		CWD:                t.TempDir(),
		RequirePairingAuth: true,
	})

	sessionReq := httptest.NewRequest(http.MethodGet, "/api/session", nil)
	sessionRec := httptest.NewRecorder()
	handler.ServeHTTP(sessionRec, sessionReq)
	if sessionRec.Code != http.StatusUnauthorized {
		t.Fatalf("session without token status = %d body=%s, want 401", sessionRec.Code, sessionRec.Body.String())
	}

	pairReq := httptest.NewRequest(http.MethodGet, "/api/pairing", nil)
	pairRec := httptest.NewRecorder()
	handler.ServeHTTP(pairRec, pairReq)
	if pairRec.Code != http.StatusOK {
		t.Fatalf("pairing status = %d body=%s", pairRec.Code, pairRec.Body.String())
	}
	var pair pairingResponse
	if err := json.NewDecoder(pairRec.Body).Decode(&pair); err != nil {
		t.Fatalf("decode pair: %v", err)
	}

	verifyReq := httptest.NewRequest(http.MethodPost, "/api/pairing/verify", strings.NewReader(`{"code":"`+pair.Code+`"}`))
	verifyRec := httptest.NewRecorder()
	handler.ServeHTTP(verifyRec, verifyReq)
	if verifyRec.Code != http.StatusOK {
		t.Fatalf("verify status = %d body=%s", verifyRec.Code, verifyRec.Body.String())
	}
	var verified pairingResponse
	if err := json.NewDecoder(verifyRec.Body).Decode(&verified); err != nil {
		t.Fatalf("decode verify: %v", err)
	}

	authorizedReq := httptest.NewRequest(http.MethodGet, "/api/session", nil)
	authorizedReq.Header.Set("Authorization", "Bearer "+verified.Token)
	authorizedRec := httptest.NewRecorder()
	handler.ServeHTTP(authorizedRec, authorizedReq)
	if authorizedRec.Code != http.StatusOK {
		t.Fatalf("session with token status = %d body=%s", authorizedRec.Code, authorizedRec.Body.String())
	}
}

// TestPairedRuntimeTokenSurvivesHandlerRestart verifies paired tokens persist for
// the advertised 30-day token lifetime instead of disappearing on runtime restart.
func TestPairedRuntimeTokenSurvivesHandlerRestart(t *testing.T) {
	configHome := t.TempDir()
	first := NewHandler(Config{
		Submit:             noopSubmit,
		CWD:                t.TempDir(),
		ConfigHome:         configHome,
		RequirePairingAuth: true,
	})

	pairReq := httptest.NewRequest(http.MethodGet, "/api/pairing", nil)
	pairRec := httptest.NewRecorder()
	first.ServeHTTP(pairRec, pairReq)
	if pairRec.Code != http.StatusOK {
		t.Fatalf("pairing status = %d body=%s", pairRec.Code, pairRec.Body.String())
	}
	var pair pairingResponse
	if err := json.NewDecoder(pairRec.Body).Decode(&pair); err != nil {
		t.Fatalf("decode pair: %v", err)
	}

	verifyReq := httptest.NewRequest(http.MethodPost, "/api/pairing/verify", strings.NewReader(`{"code":"`+pair.Code+`"}`))
	verifyRec := httptest.NewRecorder()
	first.ServeHTTP(verifyRec, verifyReq)
	if verifyRec.Code != http.StatusOK {
		t.Fatalf("verify status = %d body=%s", verifyRec.Code, verifyRec.Body.String())
	}
	var verified pairingResponse
	if err := json.NewDecoder(verifyRec.Body).Decode(&verified); err != nil {
		t.Fatalf("decode verify: %v", err)
	}
	if verified.Token == "" {
		t.Fatal("verified pairing token is empty")
	}

	restarted := NewHandler(Config{
		Submit:             noopSubmit,
		CWD:                t.TempDir(),
		ConfigHome:         configHome,
		RequirePairingAuth: true,
	})
	sessionReq := httptest.NewRequest(http.MethodGet, "/api/session", nil)
	sessionReq.Header.Set("Authorization", "Bearer "+verified.Token)
	sessionRec := httptest.NewRecorder()
	restarted.ServeHTTP(sessionRec, sessionReq)
	if sessionRec.Code != http.StatusOK {
		t.Fatalf("session after restart status = %d body=%s, want 200", sessionRec.Code, sessionRec.Body.String())
	}
}

// TestAPIOptionsPreflightAllowsFlutterWebClient verifies the behavior covered by api options
// preflight allows flutter web client.
func TestAPIOptionsPreflightAllowsFlutterWebClient(t *testing.T) {
	handler := NewHandler(Config{Submit: noopSubmit})
	req := httptest.NewRequest(http.MethodOptions, "/api/turn", nil)
	req.Header.Set("Origin", "http://localhost:3000")
	req.Header.Set("Access-Control-Request-Method", http.MethodPost)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204: %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:3000" {
		t.Fatalf("allow origin = %q", got)
	}
	if !strings.Contains(rec.Header().Get("Access-Control-Allow-Methods"), "POST") {
		t.Fatalf("allow methods = %q", rec.Header().Get("Access-Control-Allow-Methods"))
	}
	if !strings.Contains(rec.Header().Get("Access-Control-Allow-Methods"), "PUT") || !strings.Contains(rec.Header().Get("Access-Control-Allow-Methods"), "DELETE") {
		t.Fatalf("allow methods missing mutation verbs = %q", rec.Header().Get("Access-Control-Allow-Methods"))
	}
	if !strings.Contains(rec.Header().Get("Access-Control-Allow-Headers"), "X-TasteCode-Confirm") {
		t.Fatalf("allow headers = %q", rec.Header().Get("Access-Control-Allow-Headers"))
	}
}

// TestSettingsEndpointReturnsAndPersistsWebUISettings verifies the behavior covered by
// settings endpoint returns and persists web ui settings.
func TestSettingsEndpointReturnsAndPersistsWebUISettings(t *testing.T) {
	dir := t.TempDir()
	configHome := filepath.Join(dir, "user", ".tastecode")
	initial := config.WebUIConfig{
		Host:                 "0.0.0.0",
		Port:                 9090,
		ReadHeaderTimeoutMS:  22000,
		FileTreeDefaultDepth: 3,
		FileTreeMaxDepth:     7,
		ChatHistoryLimit:     11,
	}
	handler := NewHandler(Config{Submit: noopSubmit, CWD: dir, ConfigHome: configHome, Settings: initial, PermissionMode: "workspace_write"})

	getReq := httptest.NewRequest(http.MethodGet, "/api/settings", nil)
	getRec := httptest.NewRecorder()
	handler.ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusOK {
		t.Fatalf("GET status = %d, want 200: %s", getRec.Code, getRec.Body.String())
	}
	var getBody settingsResponse
	if err := json.NewDecoder(getRec.Body).Decode(&getBody); err != nil {
		t.Fatalf("decode settings: %v", err)
	}
	if getBody.WebUI.Port != 9090 || getBody.WebUI.FileTreeMaxDepth != 7 {
		t.Fatalf("unexpected GET settings: %+v", getBody.WebUI)
	}
	if getBody.PermissionMode != "workspace-write" {
		t.Fatalf("permissionMode = %q, want workspace-write", getBody.PermissionMode)
	}
	if getBody.SettingsPath == "" || !strings.Contains(getBody.RawJSON, `"webUI"`) || getBody.UserSettingsPath == "" || !strings.Contains(getBody.UserRawJSON, `"defaultProvider"`) {
		t.Fatalf("expected full settings metadata in GET response: %+v", getBody)
	}

	postBody := `{"webUI":{"host":"127.0.0.1","port":9091,"readHeaderTimeoutMs":23000,"fileTreeDefaultDepth":4,"fileTreeMaxDepth":2,"chatHistoryLimit":9}}`
	postReq := httptest.NewRequest(http.MethodPost, "/api/settings?scope=project", strings.NewReader(postBody))
	postRec := httptest.NewRecorder()
	handler.ServeHTTP(postRec, postReq)
	if postRec.Code != http.StatusOK {
		t.Fatalf("POST status = %d, want 200: %s", postRec.Code, postRec.Body.String())
	}
	var postResponse settingsResponse
	if err := json.NewDecoder(postRec.Body).Decode(&postResponse); err != nil {
		t.Fatalf("decode post settings: %v", err)
	}
	if postResponse.WebUI.Port != 9091 || postResponse.WebUI.FileTreeDefaultDepth != 4 || postResponse.WebUI.FileTreeMaxDepth != 4 || postResponse.WebUI.ChatHistoryLimit != 9 {
		t.Fatalf("unexpected POST settings: %+v", postResponse.WebUI)
	}
	if postResponse.PermissionMode != "workspace-write" {
		t.Fatalf("permissionMode changed unexpectedly: %+v", postResponse)
	}

	data, err := os.ReadFile(filepath.Join(dir, ".tastecode", "settings.json"))
	if err != nil {
		t.Fatalf("read saved settings: %v", err)
	}
	if !strings.Contains(string(data), `"webUI"`) || !strings.Contains(string(data), `"port": 9091`) {
		t.Fatalf("settings.json missing persisted webUI: %s", data)
	}
}

// TestSettingsEndpointPreservesAgentModelRoutingResponsibilities verifies the behavior covered
// by settings endpoint preserves agent model routing responsibilities.
func TestSettingsEndpointPreservesAgentModelRoutingResponsibilities(t *testing.T) {
	dir := t.TempDir()
	configHome := filepath.Join(dir, "user", ".tastecode")
	handler := NewHandler(Config{Submit: noopSubmit, CWD: dir, ConfigHome: configHome})

	postBody := `{
		"settings": {
			"teamAgent": {"laneCount": 1, "timeoutSeconds": 300},
			"monitor": {},
			"tailscale": {},
			"providers": {},
			"models": {},
			"performance": {},
			"agentModelRouting": {
				"enabled": true,
				"defaultProfile": "balanced",
				"localFirst": true,
				"responsibilities": {
					"implement": ["anthropic-sonnet", "openai-gpt-4-1"],
					"custom-role": ["local-qwen"]
				}
			}
		}
	}`
	postReq := httptest.NewRequest(http.MethodPost, "/api/settings?scope=project", strings.NewReader(postBody))
	postRec := httptest.NewRecorder()
	handler.ServeHTTP(postRec, postReq)
	if postRec.Code != http.StatusOK {
		t.Fatalf("POST status = %d, want 200: %s", postRec.Code, postRec.Body.String())
	}
	var body settingsResponse
	if err := json.NewDecoder(postRec.Body).Decode(&body); err != nil {
		t.Fatalf("decode settings response: %v", err)
	}
	routing := body.Settings.AgentModelRouting
	if routing["enabled"] != true {
		t.Fatalf("enabled = %v, want true", routing["enabled"])
	}
	if routing["defaultProfile"] != "balanced" {
		t.Fatalf("defaultProfile = %q, want balanced", routing["defaultProfile"])
	}
	if routing["localFirst"] != true {
		t.Fatalf("localFirst = %v, want true", routing["localFirst"])
	}
	responsibilities, ok := routing["responsibilities"].(map[string]any)
	if !ok {
		t.Fatalf("responsibilities = %#v", routing["responsibilities"])
	}
	implement, ok := responsibilities["implement"].([]any)
	if !ok || len(implement) != 2 || implement[0] != "anthropic-sonnet" || implement[1] != "openai-gpt-4-1" {
		t.Fatalf("implement responsibilities = %#v", responsibilities["implement"])
	}
	custom, ok := responsibilities["custom-role"].([]any)
	if !ok || len(custom) != 1 || custom[0] != "local-qwen" {
		t.Fatalf("custom responsibilities = %#v", responsibilities["custom-role"])
	}
	data, err := os.ReadFile(filepath.Join(configHome, "settings.json"))
	if err != nil {
		t.Fatalf("read saved settings: %v", err)
	}
	if !strings.Contains(string(data), `"agentModelRouting"`) || !strings.Contains(string(data), `"custom-role"`) {
		t.Fatalf("user settings.json missing routing content: %s", data)
	}
}

// TestSettingsEndpointPersistsRawSettingsJSON verifies the behavior covered by settings
// endpoint persists raw settings json.
func TestSettingsEndpointPersistsRawSettingsJSON(t *testing.T) {
	dir := t.TempDir()
	configHome := filepath.Join(dir, "user", ".tastecode")
	var applied config.PermissionMode
	handler := NewHandler(Config{
		Submit:         noopSubmit,
		CWD:            dir,
		ConfigHome:     configHome,
		PermissionMode: "read-only",
		SetPermissionMode: func(mode config.PermissionMode) error {
			applied = mode
			return nil
		},
	})

	raw := `{
	  "defaultProvider": "local",
	  "model": "gpt-test",
	  "permissionMode": "workspace-write",
	  "webUI": {
	    "host": "127.0.0.1",
	    "port": 9191,
	    "readHeaderTimeoutMs": 22000,
	    "fileTreeDefaultDepth": 4,
	    "fileTreeMaxDepth": 6,
	    "chatHistoryLimit": 22
	  },
	  "knowledgeGraph": {"enabled": true}
	}`
	postReq := httptest.NewRequest(http.MethodPost, "/api/settings?scope=project", strings.NewReader(`{"rawJson":`+strconv.Quote(raw)+`}`))
	postRec := httptest.NewRecorder()
	handler.ServeHTTP(postRec, postReq)
	if postRec.Code != http.StatusOK {
		t.Fatalf("POST status = %d, want 200: %s", postRec.Code, postRec.Body.String())
	}
	var body settingsResponse
	if err := json.NewDecoder(postRec.Body).Decode(&body); err != nil {
		t.Fatalf("decode raw settings response: %v", err)
	}
	if body.WebUI.Port != 9191 || body.WebUI.FileTreeMaxDepth != 6 {
		t.Fatalf("webUI not updated from raw settings: %+v", body.WebUI)
	}
	if body.PermissionMode != "workspace-write" || applied != config.PermissionWorkspaceWrite {
		t.Fatalf("permission mode not applied: body=%q applied=%v", body.PermissionMode, applied)
	}
	if !strings.Contains(body.RawJSON, `"knowledgeGraph"`) || !strings.Contains(body.RawJSON, `"model": "gpt-test"`) {
		t.Fatalf("raw settings missing saved content: %s", body.RawJSON)
	}
	data, err := os.ReadFile(filepath.Join(dir, ".tastecode", "settings.json"))
	if err != nil {
		t.Fatalf("read saved raw settings: %v", err)
	}
	if !strings.Contains(string(data), `"defaultProvider": "local"`) {
		t.Fatalf("settings.json missing raw content: %s", data)
	}
}

// TestSettingsEndpointPersistsUserSettingsJSON verifies the behavior covered by settings
// endpoint persists user settings json.
func TestSettingsEndpointPersistsUserSettingsJSON(t *testing.T) {
	dir := t.TempDir()
	configHome := filepath.Join(dir, "user", ".tastecode")
	handler := NewHandler(Config{
		Submit:     noopSubmit,
		CWD:        dir,
		ConfigHome: configHome,
	})

	raw := `{
	  "defaultProvider": "openai",
	  "model": "qwopus3.6-27b-v1-preview",
	  "baseURL": "http://localhost:1234/v1",
	  "knowledgeGraph": {
	    "enabled": true,
	    "embeddings": {
	      "enabled": true,
	      "model": "text-embedding-embeddinggemma-300m"
	    }
	  }
	}`
	postReq := httptest.NewRequest(http.MethodPost, "/api/settings", strings.NewReader(`{"settingsScope":"user","rawJson":`+strconv.Quote(raw)+`}`))
	postRec := httptest.NewRecorder()
	handler.ServeHTTP(postRec, postReq)
	if postRec.Code != http.StatusOK {
		t.Fatalf("POST status = %d, want 200: %s", postRec.Code, postRec.Body.String())
	}
	var body settingsResponse
	if err := json.NewDecoder(postRec.Body).Decode(&body); err != nil {
		t.Fatalf("decode user settings response: %v", err)
	}
	if body.UserSettingsPath == "" || !strings.Contains(body.UserRawJSON, `"text-embedding-embeddinggemma-300m"`) {
		t.Fatalf("user settings missing saved content: %+v", body)
	}
	data, err := os.ReadFile(filepath.Join(configHome, "settings.json"))
	if err != nil {
		t.Fatalf("read user settings: %v", err)
	}
	if !strings.Contains(string(data), `"defaultProvider": "openai"`) || !strings.Contains(string(data), `"baseURL": "http://localhost:1234/v1"`) {
		t.Fatalf("user settings missing raw content: %s", data)
	}
	if _, err := os.Stat(filepath.Join(dir, ".tastecode", "settings.json")); err != nil {
		t.Fatalf("project settings should still exist from response generation: %v", err)
	}
}

// TestSettingsEndpointRejectsInvalidRawSettingsJSON verifies the behavior covered by settings
// endpoint rejects invalid raw settings json.
func TestSettingsEndpointRejectsInvalidRawSettingsJSON(t *testing.T) {
	dir := t.TempDir()
	handler := NewHandler(Config{Submit: noopSubmit, CWD: dir, ConfigHome: filepath.Join(dir, "user", ".tastecode")})
	req := httptest.NewRequest(http.MethodPost, "/api/settings", strings.NewReader(`{"rawJson":"[]"}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400: %s", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(filepath.Join(dir, ".tastecode", "settings.json")); err == nil {
		t.Fatalf("invalid raw settings should not create settings.json")
	}
}

// TestSettingsEndpointPersistsPermissionMode verifies the behavior covered by settings
// endpoint persists permission mode.
func TestSettingsEndpointPersistsPermissionMode(t *testing.T) {
	dir := t.TempDir()
	configHome := filepath.Join(dir, "user", ".tastecode")
	var applied config.PermissionMode
	handler := NewHandler(Config{
		Submit:         noopSubmit,
		CWD:            dir,
		ConfigHome:     configHome,
		PermissionMode: "read-only",
		SetPermissionMode: func(mode config.PermissionMode) error {
			applied = mode
			return nil
		},
	})

	postReq := httptest.NewRequest(http.MethodPost, "/api/settings", strings.NewReader(`{"permissionMode":"danger_full_access"}`))
	postRec := httptest.NewRecorder()
	handler.ServeHTTP(postRec, postReq)
	if postRec.Code != http.StatusOK {
		t.Fatalf("POST status = %d, want 200: %s", postRec.Code, postRec.Body.String())
	}
	var body settingsResponse
	if err := json.NewDecoder(postRec.Body).Decode(&body); err != nil {
		t.Fatalf("decode post settings: %v", err)
	}
	if body.PermissionMode != "danger-full-access" {
		t.Fatalf("permissionMode = %q, want danger-full-access", body.PermissionMode)
	}
	if applied != config.PermissionDangerFullAccess {
		t.Fatalf("applied mode = %v, want danger-full-access", applied)
	}
	data, err := os.ReadFile(filepath.Join(dir, ".tastecode", "settings.json"))
	if err != nil {
		t.Fatalf("read settings: %v", err)
	}
	if !strings.Contains(string(data), `"permissionMode": "danger-full-access"`) {
		t.Fatalf("settings.json missing persisted permissionMode: %s", data)
	}
}

// TestSettingsEndpointRejectsInvalidPermissionMode verifies the behavior covered by settings
// endpoint rejects invalid permission mode.
func TestSettingsEndpointRejectsInvalidPermissionMode(t *testing.T) {
	handler := NewHandler(Config{Submit: noopSubmit, CWD: t.TempDir()})
	req := httptest.NewRequest(http.MethodPost, "/api/settings", strings.NewReader(`{"permissionMode":"root-everywhere"}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400: %s", rec.Code, rec.Body.String())
	}
}

// TestProvidersEndpointListsAndSwitchesActiveProvider verifies the behavior covered by
// providers endpoint lists and switches active provider.
func TestProvidersEndpointListsAndSwitchesActiveProvider(t *testing.T) {
	active := "local"
	handler := NewHandler(Config{
		Submit:         noopSubmit,
		Model:          "qwopus",
		Provider:       "local",
		ProviderHealth: "unavailable",
		ProviderError:  "old provider failed",
		ProviderChoices: func() []ProviderChoice {
			return []ProviderChoice{
				{ID: "local", Label: "local", Provider: "openai-compatible", Model: "qwopus", Enabled: true, Available: true, Active: active == "local"},
				{ID: "codex", Label: "codex", Provider: "openai", Model: "gpt-5.5", Auth: "oauth", Enabled: true, Available: true, Active: active == "codex"},
			}
		},
		SwitchProvider: func(req ProviderSwitchRequest) (ProviderSwitchResult, error) {
			if req.ID != "codex" {
				t.Fatalf("provider id = %q, want codex", req.ID)
			}
			active = "codex"
			return ProviderSwitchResult{
				ID:         "codex",
				Label:      "codex",
				Provider:   "codex",
				Model:      "gpt-5.5",
				Auth:       "oauth",
				ContextMax: 256000,
			}, nil
		},
		ProviderModels: func(ctx context.Context) ([]string, error) {
			return []string{"zeta", "gpt-5.5", "gpt-5.5"}, nil
		},
	})

	getReq := httptest.NewRequest(http.MethodGet, "/api/providers", nil)
	getRec := httptest.NewRecorder()
	handler.ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusOK {
		t.Fatalf("GET status = %d, want 200: %s", getRec.Code, getRec.Body.String())
	}
	var listed providersResponse
	if err := json.NewDecoder(getRec.Body).Decode(&listed); err != nil {
		t.Fatalf("decode providers: %v", err)
	}
	if len(listed.Providers) < 2 || listed.Active.ID != "local" {
		t.Fatalf("unexpected providers response: %+v", listed)
	}
	listedIDs := map[string]bool{}
	for _, provider := range listed.Providers {
		listedIDs[provider.ID] = true
	}
	if !listedIDs["local"] || !listedIDs["codex"] {
		t.Fatalf("expected explicit providers to be present: %+v", listed)
	}

	modelReq := httptest.NewRequest(http.MethodGet, "/api/providers/models", nil)
	modelRec := httptest.NewRecorder()
	handler.ServeHTTP(modelRec, modelReq)
	if modelRec.Code != http.StatusOK {
		t.Fatalf("models status = %d, want 200: %s", modelRec.Code, modelRec.Body.String())
	}
	var models providerModelsResponse
	if err := json.NewDecoder(modelRec.Body).Decode(&models); err != nil {
		t.Fatalf("decode models: %v", err)
	}
	if strings.Join(models.Models, ",") != "gpt-5.5,zeta" {
		t.Fatalf("models = %v, want sorted unique list", models.Models)
	}

	t.Setenv("OPENAI_BASE_URL", "http://127.0.0.1:1/v1")
	modelServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			t.Fatalf("model path = %q, want /v1/models", r.URL.Path)
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"data": []map[string]string{
				{"id": "beta"},
				{"id": "alpha"},
				{"id": "alpha"},
			},
		})
	}))
	defer modelServer.Close()
	fetchReq := httptest.NewRequest(
		http.MethodPost,
		"/api/providers/models",
		strings.NewReader(`{"id":"draft","type":"openai-compatible","baseUrl":`+strconv.Quote(modelServer.URL+"/v1")+`,"auth":"none"}`),
	)
	fetchRec := httptest.NewRecorder()
	handler.ServeHTTP(fetchRec, fetchReq)
	if fetchRec.Code != http.StatusOK {
		t.Fatalf("fetch models status = %d, want 200: %s", fetchRec.Code, fetchRec.Body.String())
	}
	var fetched providerModelsResponse
	if err := json.NewDecoder(fetchRec.Body).Decode(&fetched); err != nil {
		t.Fatalf("decode fetched models: %v", err)
	}
	if fetched.Error != "" || strings.Join(fetched.Models, ",") != "alpha,beta" {
		t.Fatalf("fetched models = %+v, want alpha,beta without error", fetched)
	}

	lmStudioServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/models" {
			t.Fatalf("lmstudio model path = %q, want /api/v1/models", r.URL.Path)
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"data": []map[string]string{
				{"id": "local-alpha"},
			},
		})
	}))
	defer lmStudioServer.Close()
	lmStudioReq := httptest.NewRequest(
		http.MethodPost,
		"/api/providers/models",
		strings.NewReader(`{"id":"local","type":"openai-compatible","baseUrl":`+strconv.Quote(lmStudioServer.URL)+`,"openAIAPI":"lmstudio","auth":"none"}`),
	)
	lmStudioRec := httptest.NewRecorder()
	handler.ServeHTTP(lmStudioRec, lmStudioReq)
	if lmStudioRec.Code != http.StatusOK {
		t.Fatalf("lmstudio fetch status = %d, want 200: %s", lmStudioRec.Code, lmStudioRec.Body.String())
	}
	var lmStudioFetched providerModelsResponse
	if err := json.NewDecoder(lmStudioRec.Body).Decode(&lmStudioFetched); err != nil {
		t.Fatalf("decode lmstudio fetched models: %v", err)
	}
	if lmStudioFetched.Error != "" || strings.Join(lmStudioFetched.Models, ",") != "local-alpha" {
		t.Fatalf("lmstudio fetched models = %+v, want local-alpha without error", lmStudioFetched)
	}

	t.Setenv("DEEPSEEK_API_KEY", "")
	configHome := filepath.Join(t.TempDir(), ".tastecode")
	if err := os.MkdirAll(configHome, 0755); err != nil {
		t.Fatal(err)
	}
	settings := `{"providers":{"deepseek":{"type":"deepseek","apiKey":"sk-user-settings-deepseek","baseURL":"https://api.deepseek.com/v1"},"zai":{"type":"zai","apiKey":"sk-user-settings-zai","baseURL":"https://api.z.ai/api/paas/v4/chat/completions"}}}`
	if err := os.WriteFile(filepath.Join(configHome, "settings.json"), []byte(settings), 0644); err != nil {
		t.Fatal(err)
	}
	deepSeekServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer sk-user-settings-deepseek" {
			w.WriteHeader(http.StatusUnauthorized)
			fmt.Fprint(w, `{"error":{"message":"Authentication Fails"}}`)
			return
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"data": []map[string]string{{"id": "deepseek-chat"}},
		})
	}))
	defer deepSeekServer.Close()
	deepSeekHandler := NewHandler(Config{Submit: noopSubmit, ConfigHome: configHome})
	deepSeekReq := httptest.NewRequest(
		http.MethodPost,
		"/api/providers/models",
		strings.NewReader(`{"id":"deepseek","type":"deepseek","baseUrl":`+strconv.Quote(deepSeekServer.URL)+`,"auth":"api_key"}`),
	)
	deepSeekRec := httptest.NewRecorder()
	deepSeekHandler.ServeHTTP(deepSeekRec, deepSeekReq)
	if deepSeekRec.Code != http.StatusOK {
		t.Fatalf("deepseek fetch status = %d, want 200: %s", deepSeekRec.Code, deepSeekRec.Body.String())
	}
	var deepSeekFetched providerModelsResponse
	if err := json.NewDecoder(deepSeekRec.Body).Decode(&deepSeekFetched); err != nil {
		t.Fatalf("decode deepseek fetched models: %v", err)
	}
	if deepSeekFetched.Error != "" || strings.Join(deepSeekFetched.Models, ",") != "deepseek-chat" {
		t.Fatalf("deepseek fetched models = %+v, want deepseek-chat without error", deepSeekFetched)
	}

	t.Setenv("ZAI_API_KEY", "")
	zaiServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer sk-user-settings-zai" {
			w.WriteHeader(http.StatusUnauthorized)
			fmt.Fprint(w, `{"error":{"message":"Authentication Fails"}}`)
			return
		}
		if r.URL.Path != "/api/paas/v4/models" {
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprintf(w, `{"error":{"message":"unexpected path %s"}}`, r.URL.Path)
			return
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"data": []map[string]string{{"id": "glm-4.5"}},
		})
	}))
	defer zaiServer.Close()
	zaiReq := httptest.NewRequest(
		http.MethodPost,
		"/api/providers/models",
		strings.NewReader(`{"id":"zai","type":"zai","baseUrl":`+strconv.Quote(zaiServer.URL+"/api/paas/v4/chat/completions")+`,"auth":"api_key"}`),
	)
	zaiRec := httptest.NewRecorder()
	deepSeekHandler.ServeHTTP(zaiRec, zaiReq)
	if zaiRec.Code != http.StatusOK {
		t.Fatalf("zai fetch status = %d, want 200: %s", zaiRec.Code, zaiRec.Body.String())
	}
	var zaiFetched providerModelsResponse
	if err := json.NewDecoder(zaiRec.Body).Decode(&zaiFetched); err != nil {
		t.Fatalf("decode zai fetched models: %v", err)
	}
	if zaiFetched.Error != "" || strings.Join(zaiFetched.Models, ",") != "glm-4.5" {
		t.Fatalf("zai fetched models = %+v, want glm-4.5 without error", zaiFetched)
	}

	homeDir := t.TempDir()
	t.Setenv("HOME", homeDir)
	fallbackSettingsDir := filepath.Join(homeDir, ".tastecode")
	if err := os.MkdirAll(fallbackSettingsDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fallbackSettingsDir, "settings.json"), []byte(`{"providers":{"zai":{"type":"zai","apiKey":"sk-home-settings-zai"}}}`), 0644); err != nil {
		t.Fatal(err)
	}
	zaiFallbackServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer sk-home-settings-zai" {
			w.WriteHeader(http.StatusUnauthorized)
			fmt.Fprint(w, `{"error":{"message":"Authentication Fails"}}`)
			return
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"data": []map[string]string{{"id": "glm-home"}},
		})
	}))
	defer zaiFallbackServer.Close()
	workspaceConfigHome := filepath.Join(t.TempDir(), ".tastecode")
	if err := os.MkdirAll(workspaceConfigHome, 0755); err != nil {
		t.Fatal(err)
	}
	zaiFallbackHandler := NewHandler(Config{Submit: noopSubmit, ConfigHome: workspaceConfigHome})
	zaiFallbackReq := httptest.NewRequest(
		http.MethodPost,
		"/api/providers/models",
		strings.NewReader(`{"id":"zai","type":"zai","baseUrl":`+strconv.Quote(zaiFallbackServer.URL+"/api/paas/v4/chat/completions")+`,"auth":"api_key"}`),
	)
	zaiFallbackRec := httptest.NewRecorder()
	zaiFallbackHandler.ServeHTTP(zaiFallbackRec, zaiFallbackReq)
	if zaiFallbackRec.Code != http.StatusOK {
		t.Fatalf("zai fallback fetch status = %d, want 200: %s", zaiFallbackRec.Code, zaiFallbackRec.Body.String())
	}
	var zaiFallbackFetched providerModelsResponse
	if err := json.NewDecoder(zaiFallbackRec.Body).Decode(&zaiFallbackFetched); err != nil {
		t.Fatalf("decode zai fallback fetched models: %v", err)
	}
	if zaiFallbackFetched.Error != "" || strings.Join(zaiFallbackFetched.Models, ",") != "glm-home" {
		t.Fatalf("zai fallback fetched models = %+v, want glm-home without error", zaiFallbackFetched)
	}

	postReq := httptest.NewRequest(http.MethodPost, "/api/providers/switch", strings.NewReader(`{"id":"codex"}`))
	postRec := httptest.NewRecorder()
	handler.ServeHTTP(postRec, postReq)
	if postRec.Code != http.StatusOK {
		t.Fatalf("POST status = %d, want 200: %s", postRec.Code, postRec.Body.String())
	}
	var switched ProviderSwitchResult
	if err := json.NewDecoder(postRec.Body).Decode(&switched); err != nil {
		t.Fatalf("decode switch result: %v", err)
	}
	if switched.ID != "codex" || switched.Model != "gpt-5.5" || switched.ContextMax != 256000 {
		t.Fatalf("unexpected switch result: %+v", switched)
	}

	sessionReq := httptest.NewRequest(http.MethodGet, "/api/session", nil)
	sessionRec := httptest.NewRecorder()
	handler.ServeHTTP(sessionRec, sessionReq)
	var session sessionResponse
	if err := json.NewDecoder(sessionRec.Body).Decode(&session); err != nil {
		t.Fatalf("decode session: %v", err)
	}
	if session.Provider != "codex" || session.Model != "gpt-5.5" || session.ContextMax != 256000 {
		t.Fatalf("session not updated after provider switch: %+v", session)
	}
	if session.ProviderHealth != "" || session.ProviderError != "" {
		t.Fatalf("session kept stale provider health after switch: %+v", session)
	}
}

// TestProvidersEndpointOverlaysWorkspaceProviderEnabledState verifies that the provider
// switcher response follows the latest Brain provider settings.
func TestProvidersEndpointOverlaysWorkspaceProviderEnabledState(t *testing.T) {
	dir := t.TempDir()
	settingsDir := filepath.Join(dir, ".tastecode")
	if err := os.MkdirAll(settingsDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(settingsDir, "settings.json"), []byte(`{
		"providers": {
			"local": {"type":"openai-compatible","enabled":false,"baseURL":"http://localhost:1234/v1"},
			"deepseek": {"type":"deepseek","enabled":true,"baseURL":"https://api.deepseek.com/v1","auth":"api_key","openAIAPI":"chat_completions"}
		}
	}`), 0644); err != nil {
		t.Fatal(err)
	}
	handler := NewHandler(Config{
		Submit: noopSubmit,
		CWD:    dir,
		ProviderChoices: func() []ProviderChoice {
			return []ProviderChoice{
				{ID: "local", Label: "local", Provider: "openai-compatible", Model: "qwopus", Enabled: true, Available: true, Active: true},
			}
		},
	})

	req := httptest.NewRequest(http.MethodGet, "/api/providers", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var body providersResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode providers: %v", err)
	}
	byID := map[string]ProviderChoice{}
	for _, provider := range body.Providers {
		byID[provider.ID] = provider
	}
	if byID["local"].Enabled || byID["local"].Available {
		t.Fatalf("local provider should be disabled by workspace settings: %+v", byID["local"])
	}
	deepseek, ok := byID["deepseek"]
	if !ok || !deepseek.Enabled || !deepseek.Available || deepseek.Type != "deepseek" {
		t.Fatalf("deepseek provider should be added from workspace settings: %+v", deepseek)
	}
	if body.Active.ID != "deepseek" {
		t.Fatalf("active provider should fall back to enabled provider, got %+v", body.Active)
	}
}

func TestSettingsEndpointMovesProviderAPIKeysToUserSettings(t *testing.T) {
	workspace := t.TempDir()
	configHome := filepath.Join(t.TempDir(), ".tastecode")
	handler := NewHandler(Config{Submit: noopSubmit, CWD: workspace, ConfigHome: configHome})

	payload := `{"settings":{"teamAgent":{"laneCount":3,"isolateWorkspace":true,"privacy":"allow_cloud","timeoutSeconds":600},"providers":{"deepseek":{"type":"deepseek","enabled":true,"baseURL":"https://api.deepseek.com/v1","apiKey":"sk-deepseek-user-settings","auth":"api_key"}},"models":{},"agentModelRouting":{"enabled":false}}}`
	req := httptest.NewRequest(http.MethodPost, "/api/settings?scope=project", strings.NewReader(payload))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("settings status = %d, want 200: %s", rec.Code, rec.Body.String())
	}

	projectData, err := os.ReadFile(filepath.Join(workspace, ".tastecode", "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(projectData), "sk-deepseek-user-settings") || strings.Contains(string(projectData), `"apiKey"`) {
		t.Fatalf("project settings should not contain provider api key: %s", projectData)
	}
	userData, err := os.ReadFile(filepath.Join(configHome, "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(userData), `"apiKey": "sk-deepseek-user-settings"`) {
		t.Fatalf("user settings should contain provider api key: %s", userData)
	}
}

// TestCodexOAuthLoginEndpoint verifies the behavior covered by codex o auth login endpoint.
func TestCodexOAuthLoginEndpoint(t *testing.T) {
	called := false
	handler := NewHandler(Config{
		Submit: noopSubmit,
		CWD:    t.TempDir(),
		CodexOAuthLogin: func(ctx context.Context) (ProviderAuthResult, error) {
			called = true
			return ProviderAuthResult{
				Provider:  "codex",
				Status:    "ok",
				Path:      "/tmp/auth.json",
				AccountID: "acct_test",
			}, nil
		},
	})

	req := httptest.NewRequest(http.MethodPost, "/api/providers/codex/oauth/login", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if !called {
		t.Fatalf("CodexOAuthLogin was not called")
	}
	var result ProviderAuthResult
	if err := json.NewDecoder(rec.Body).Decode(&result); err != nil {
		t.Fatalf("decode result: %v", err)
	}
	if result.Provider != "codex" || result.Status != "ok" || result.AccountID != "acct_test" {
		t.Fatalf("unexpected result: %+v", result)
	}
}

// TestFilesEndpointReturnsProjectTree verifies the behavior covered by files endpoint returns
// project tree.
func TestFilesEndpointReturnsProjectTree(t *testing.T) {
	dir := t.TempDir()
	otherDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}
	if err := os.WriteFile(filepath.Join(otherDir, "other.go"), []byte("package other\n"), 0o644); err != nil {
		t.Fatalf("write other file: %v", err)
	}
	if err := os.Mkdir(filepath.Join(dir, "internal"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	handler := NewHandler(Config{Submit: noopSubmit, CWD: dir})
	req := httptest.NewRequest(http.MethodGet, "/api/files?depth=2", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var body fileTreeResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode files: %v", err)
	}
	if body.CWD != dir || len(body.Root.Children) == 0 {
		t.Fatalf("unexpected file tree: %+v", body)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/files?depth=1&workspaceRoot="+url.QueryEscape(otherDir), nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("workspace status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode workspace files: %v", err)
	}
	if body.CWD != otherDir {
		t.Fatalf("workspace CWD = %q, want %q", body.CWD, otherDir)
	}
}

// TestFileEndpointReturnsWorkspaceFileContent verifies the behavior covered by file endpoint
// returns workspace file content.
func TestFileEndpointReturnsWorkspaceFileContent(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, ".planning"), 0o755); err != nil {
		t.Fatalf("mkdir planning: %v", err)
	}
	path := filepath.Join(dir, ".planning", "ROADMAP.md")
	if err := os.WriteFile(path, []byte("# Roadmap\n"), 0o644); err != nil {
		t.Fatalf("write roadmap: %v", err)
	}
	handler := NewHandler(Config{Submit: noopSubmit, CWD: dir})
	req := httptest.NewRequest(http.MethodGet, "/api/file?path="+url.QueryEscape(".planning/ROADMAP.md"), nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var body fileContentResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode file content: %v", err)
	}
	if body.Content != "# Roadmap\n" {
		t.Fatalf("content = %q, want roadmap", body.Content)
	}
	if body.Path != filepath.ToSlash(path) {
		t.Fatalf("path = %q, want %q", body.Path, filepath.ToSlash(path))
	}
}

// TestFileEndpointRejectsOutsideWorkspace verifies the behavior covered by file endpoint
// rejects outside workspace.
func TestFileEndpointRejectsOutsideWorkspace(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(t.TempDir(), "secret.md")
	if err := os.WriteFile(outside, []byte("secret\n"), 0o644); err != nil {
		t.Fatalf("write outside file: %v", err)
	}
	handler := NewHandler(Config{Submit: noopSubmit, CWD: dir})
	req := httptest.NewRequest(http.MethodGet, "/api/file?path="+url.QueryEscape(outside), nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403: %s", rec.Code, rec.Body.String())
	}
}

// TestFileEndpointRejectsSymlinkOutsideWorkspace verifies the behavior covered by file
// endpoint rejects symlink outside workspace.
func TestFileEndpointRejectsSymlinkOutsideWorkspace(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(t.TempDir(), "secret.md")
	if err := os.WriteFile(outside, []byte("secret\n"), 0o644); err != nil {
		t.Fatalf("write outside file: %v", err)
	}
	link := filepath.Join(dir, "linked.md")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	handler := NewHandler(Config{Submit: noopSubmit, CWD: dir})
	req := httptest.NewRequest(http.MethodGet, "/api/file?path="+url.QueryEscape("linked.md"), nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403: %s", rec.Code, rec.Body.String())
	}
}

// TestFileOpenEndpointOpensWorkspaceFileFromJSONWorkspaceRoot verifies the behavior covered by
// file open endpoint opens workspace file from json workspace root.
func TestFileOpenEndpointOpensWorkspaceFileFromJSONWorkspaceRoot(t *testing.T) {
	dir := t.TempDir()
	nested := filepath.Join(dir, "lib")
	if err := os.Mkdir(nested, 0o755); err != nil {
		t.Fatalf("mkdir nested: %v", err)
	}
	path := filepath.Join(nested, "main.dart")
	if err := os.WriteFile(path, []byte("void main() {}\n"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	var openedPath, openedApp string
	var openedIsDir bool
	previousOpen := openWorkspacePathCommand
	openWorkspacePathCommand = func(path string, app string, isDir bool) error {
		openedPath = path
		openedApp = app
		openedIsDir = isDir
		return nil
	}
	defer func() { openWorkspacePathCommand = previousOpen }()

	handler := NewHandler(Config{Submit: noopSubmit, CWD: t.TempDir()})
	body := strings.NewReader(`{"path":"lib/main.dart","app":"default","workspaceRoot":` + strconv.Quote(dir) + `}`)
	req := httptest.NewRequest(http.MethodPost, "/api/file/open", body)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	wantPath, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatalf("eval path: %v", err)
	}
	if openedPath != wantPath || openedApp != "default" || openedIsDir {
		t.Fatalf("opened = (%q, %q, %v), want (%q, default, false)", openedPath, openedApp, openedIsDir, wantPath)
	}
	var resp fileOpenResponse
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !resp.OK || resp.Path != filepath.ToSlash(wantPath) {
		t.Fatalf("unexpected response: %+v", resp)
	}
}

// TestFileOpenEndpointNormalizesRelativeWorkspaceRoot verifies the behavior covered by file
// open endpoint normalizes relative workspace root.
func TestFileOpenEndpointNormalizesRelativeWorkspaceRoot(t *testing.T) {
	base := t.TempDir()
	workspace := filepath.Join(base, "workspace")
	if err := os.Mkdir(workspace, 0o755); err != nil {
		t.Fatalf("mkdir workspace: %v", err)
	}
	if err := os.WriteFile(filepath.Join(workspace, "README.md"), []byte("# Test\n"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}
	oldwd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	if err := os.Chdir(base); err != nil {
		t.Fatalf("chdir: %v", err)
	}
	defer func() { _ = os.Chdir(oldwd) }()

	var openedPath string
	previousOpen := openWorkspacePathCommand
	openWorkspacePathCommand = func(path string, app string, isDir bool) error {
		openedPath = path
		return nil
	}
	defer func() { openWorkspacePathCommand = previousOpen }()

	handler := NewHandler(Config{Submit: noopSubmit, CWD: t.TempDir()})
	body := strings.NewReader(`{"path":"README.md","app":"finder","workspaceRoot":"workspace"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/file/open", body)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	wantPath, err := filepath.EvalSymlinks(filepath.Join(workspace, "README.md"))
	if err != nil {
		t.Fatalf("eval readme: %v", err)
	}
	if openedPath != wantPath {
		t.Fatalf("opened path = %q, want %q", openedPath, wantPath)
	}
}

// TestFileOpenEndpointRejectsOutsideWorkspace verifies the behavior covered by file open
// endpoint rejects outside workspace.
func TestFileOpenEndpointRejectsOutsideWorkspace(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(t.TempDir(), "secret.md")
	if err := os.WriteFile(outside, []byte("secret\n"), 0o644); err != nil {
		t.Fatalf("write outside file: %v", err)
	}
	previousOpen := openWorkspacePathCommand
	openWorkspacePathCommand = func(path string, app string, isDir bool) error {
		t.Fatalf("open should not be called for outside path")
		return nil
	}
	defer func() { openWorkspacePathCommand = previousOpen }()

	handler := NewHandler(Config{Submit: noopSubmit, CWD: dir})
	body := strings.NewReader(`{"path":` + strconv.Quote(outside) + `,"workspaceRoot":` + strconv.Quote(dir) + `}`)
	req := httptest.NewRequest(http.MethodPost, "/api/file/open", body)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403: %s", rec.Code, rec.Body.String())
	}
}

// TestTodosEndpointReturnsPersistedTodoStore verifies the behavior covered by todos endpoint
// returns persisted todo store.
func TestTodosEndpointReturnsPersistedTodoStore(t *testing.T) {
	dir := t.TempDir()
	badgerPath := filepath.Join(t.TempDir(), "badger")
	t.Setenv("TASTECODE_BADGER_KV_PATH", badgerPath)
	raw := `[
  {"content":"Read workspace","activeForm":"Reading workspace","status":"completed"},
  {"content":"Wire todo sidebar","active_form":"Wiring todo sidebar","status":"in-progress"},
  {"content":"Run tests","status":"pending"}
]`
	seedWebUITodoBadgerStore(t, dir, "", raw)
	handler := NewHandler(Config{Submit: noopSubmit, CWD: dir})
	req := httptest.NewRequest(http.MethodGet, "/api/todos", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var body todosResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode todos: %v", err)
	}
	if len(body.Todos) != 3 {
		t.Fatalf("todos len = %d, want 3: %+v", len(body.Todos), body)
	}
	if body.Todos[0].Content != "Read workspace" || body.Todos[0].Status != "completed" {
		t.Fatalf("unexpected first todo: %+v", body.Todos[0])
	}
	if body.Todos[1].ActiveForm != "Wiring todo sidebar" || body.Todos[1].Status != "in_progress" {
		t.Fatalf("expected normalized active todo: %+v", body.Todos[1])
	}
	if body.Source != filepath.ToSlash(badgerPath) || body.Updated == "" {
		t.Fatalf("expected Badger source and updated metadata: %+v", body)
	}
}

func TestTodosEndpointFallsBackToLegacyFileWhenBadgerDisabled(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TASTECODE_BADGER_KV_DISABLE", "1")
	raw := `[{"content":"Legacy file task","status":"completed"}]`
	legacyPath := filepath.Join(dir, ".tastecode-todos.json")
	if err := os.WriteFile(legacyPath, []byte(raw), 0o644); err != nil {
		t.Fatalf("write legacy todo store: %v", err)
	}
	handler := NewHandler(Config{Submit: noopSubmit, CWD: dir})
	req := httptest.NewRequest(http.MethodGet, "/api/todos", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var body todosResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode todos: %v", err)
	}
	if len(body.Todos) != 1 || body.Todos[0].Content != "Legacy file task" || body.Todos[0].Status != "completed" {
		t.Fatalf("expected legacy file todos, got: %+v", body)
	}
	if body.Source != filepath.ToSlash(legacyPath) {
		t.Fatalf("source = %q, want %q", body.Source, filepath.ToSlash(legacyPath))
	}
}

// TestTodosEndpointUsesChatIDWithDefaultTodoStoreResolver verifies the behavior covered by
// todos endpoint uses chat id with default todo store resolver.
func TestTodosEndpointUsesChatIDWithDefaultTodoStoreResolver(t *testing.T) {
	dir := t.TempDir()
	badgerPath := filepath.Join(t.TempDir(), "badger")
	t.Setenv("TASTECODE_BADGER_KV_PATH", badgerPath)
	seedWebUITodoBadgerStore(t, dir, "chat-active", `[{"content":"Active chat task","status":"completed"}]`)
	seedWebUITodoBadgerStore(t, dir, "server-session", `[{"content":"Wrong server session task","status":"pending"}]`)

	handler := NewHandler(Config{Submit: noopSubmit, CWD: dir, SessionID: "server-session"})
	req := httptest.NewRequest(http.MethodGet, "/api/todos?chatId=chat-active", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var body todosResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode todos: %v", err)
	}
	if len(body.Todos) != 1 || body.Todos[0].Content != "Active chat task" || body.Todos[0].Status != "completed" {
		t.Fatalf("expected active chat todos, got: %+v", body)
	}
	if body.Source != filepath.ToSlash(badgerPath) {
		t.Fatalf("source = %q, want %q", body.Source, filepath.ToSlash(badgerPath))
	}
}

// TestTodosEndpointCanResolveChatScopedTodoStore verifies the behavior covered by todos
// endpoint can resolve chat scoped todo store.
func seedWebUITodoBadgerStore(t *testing.T, workspaceRoot, sessionID, raw string) {
	t.Helper()
	kv, err := kvstore.Open(os.Getenv("TASTECODE_BADGER_KV_PATH"))
	if err != nil {
		t.Fatalf("open todo badger store: %v", err)
	}
	defer kv.Close()
	if err := kv.Put(kvstore.SessionTodosNamespace(workspaceRoot), kvstore.SessionTodoKey(sessionID), []byte(raw)); err != nil {
		t.Fatalf("seed todo badger store: %v", err)
	}
}

func TestTodosEndpointCanResolveChatScopedTodoStore(t *testing.T) {
	dir := t.TempDir()
	chatPath, err := sessionpkg.TodoStorePath(dir, "session-chat-a", "")
	if err != nil {
		t.Fatalf("todo store path: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(chatPath), 0o755); err != nil {
		t.Fatalf("mkdir todo dir: %v", err)
	}
	if err := os.WriteFile(chatPath, []byte(`[{"content":"Chat scoped task","activeForm":"Doing chat task","status":"in_progress"}]`), 0o644); err != nil {
		t.Fatalf("write todo store: %v", err)
	}
	handler := NewHandler(Config{
		Submit: noopSubmit,
		CWD:    dir,
		TodoStorePath: func(chatID string, workspaceRoot string) (string, error) {
			if chatID != "chat-a" {
				t.Fatalf("chatID = %q, want chat-a", chatID)
			}
			if workspaceRoot != dir {
				t.Fatalf("workspaceRoot = %q, want %q", workspaceRoot, dir)
			}
			return chatPath, nil
		},
	})
	req := httptest.NewRequest(http.MethodGet, "/api/todos?chatId=chat-a", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var body todosResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode todos: %v", err)
	}
	if len(body.Todos) != 1 || body.Todos[0].Content != "Chat scoped task" {
		t.Fatalf("unexpected todos: %+v", body)
	}
	if body.Source != filepath.ToSlash(chatPath) {
		t.Fatalf("source = %q, want %q", body.Source, filepath.ToSlash(chatPath))
	}
}

// TestTodosEndpointReturnsEmptyWhenStoreMissing verifies the behavior covered by todos
// endpoint returns empty when store missing.
func TestTodosEndpointReturnsEmptyWhenStoreMissing(t *testing.T) {
	handler := NewHandler(Config{Submit: noopSubmit, CWD: t.TempDir()})
	req := httptest.NewRequest(http.MethodGet, "/api/todos", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var body todosResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode todos: %v", err)
	}
	if len(body.Todos) != 0 || body.Error != "" {
		t.Fatalf("expected empty todos without error: %+v", body)
	}
}

// TestLogsEndpointReturnsRecentLogLines verifies the behavior covered by logs endpoint returns
// recent log lines.
func TestLogsEndpointReturnsRecentLogLines(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "tastecode.jsonl")
	raw := strings.Join([]string{
		`{"time":"2099-05-05T10:00:00Z","level":"INFO","msg":"turn.started","session_id":"session-1"}`,
		`{"time":"2099-05-05T10:00:01Z","level":"ERROR","msg":"tool.failed","error":"boom"}`,
	}, "\n") + "\n"
	if err := os.WriteFile(logPath, []byte(raw), 0o644); err != nil {
		t.Fatalf("write log: %v", err)
	}
	handler := NewHandler(Config{Submit: noopSubmit, CWD: dir, LogPaths: []string{logPath}})
	req := httptest.NewRequest(http.MethodGet, "/api/logs?limit=1", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var body logsResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode logs: %v", err)
	}
	foundSource := false
	for _, source := range body.Sources {
		if filepath.Clean(source.Path) == filepath.Clean(logPath) && source.Exists {
			foundSource = true
		}
	}
	if !foundSource {
		t.Fatalf("unexpected sources: %+v", body.Sources)
	}
	if len(body.Lines) != 1 {
		t.Fatalf("lines len = %d, want 1: %+v", len(body.Lines), body.Lines)
	}
	if body.Lines[0].Level != "ERROR" || body.Lines[0].Message != "tool.failed" {
		t.Fatalf("unexpected log line: %+v", body.Lines[0])
	}
}

// TestLogsEndpointScopesLinesToActiveChat verifies the behavior covered by logs endpoint
// scopes lines to active chat.
func TestLogsEndpointScopesLinesToActiveChat(t *testing.T) {
	dir := t.TempDir()
	processLog := filepath.Join(dir, "tastecode.jsonl")
	processRaw := strings.Join([]string{
		`{"time":"2099-05-05T10:00:00Z","level":"INFO","msg":"other chat","chat_id":"chat-1","session_id":"session-1"}`,
		`{"time":"2099-05-05T10:00:01Z","level":"ERROR","msg":"active failed","chat_id":"chat-2","session_id":"session-2","error":"boom","tool":"read_file","path":".planning/ROADMAP.md"}`,
		`{"time":"2099-05-05T10:00:01.5Z","level":"DEBUG","msg":"agent lane event","agent_id":"agent-active","status":"running","activity":"provider processing prompt"}`,
		`{"time":"2099-05-05T10:00:02Z","level":"INFO","msg":"unscoped runtime line"}`,
	}, "\n") + "\n"
	if err := os.WriteFile(processLog, []byte(processRaw), 0o644); err != nil {
		t.Fatalf("write process log: %v", err)
	}
	handler := NewHandler(Config{
		Submit:   noopSubmit,
		CWD:      dir,
		LogPaths: []string{processLog},
		LogSessionForChat: func(chatID string, workspaceRoot string) (string, error) {
			if chatID == "chat-2" {
				return "session-2", nil
			}
			return "", nil
		},
		WorkforceStatus: func() *tui.BubbleREPLWorkforceEvent {
			return &tui.BubbleREPLWorkforceEvent{
				Teams: []tui.BubbleREPLTeamStatus{{
					TeamID: "team-active",
					Agents: []tui.BubbleREPLAgentStatus{{
						AgentID: "agent-active",
					}},
				}},
			}
		},
	})
	req := httptest.NewRequest(http.MethodGet, "/api/logs?chatId=chat-2&limit=20", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var body logsResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode logs: %v", err)
	}
	if body.Scope.ChatID != "chat-2" || body.Scope.SessionID != "session-2" {
		t.Fatalf("unexpected scope: %+v", body.Scope)
	}
	if len(body.Lines) != 2 {
		t.Fatalf("lines len = %d, want 2: %+v", len(body.Lines), body.Lines)
	}
	if body.Lines[0].Message != "active failed" || body.Lines[0].Error != "boom" || body.Lines[0].Fields["tool"] != "read_file" {
		t.Fatalf("unexpected active log: %+v", body.Lines[0])
	}
	if body.Lines[1].Message != "agent lane event" || body.Lines[1].Fields["agent_id"] != "agent-active" || body.Lines[1].Fields["activity"] != "provider processing prompt" {
		t.Fatalf("unexpected agent log: %+v", body.Lines[1])
	}
}

// TestLogsEndpointReturnsOKWhenLogFileMissing verifies the behavior covered by logs endpoint
// returns ok when log file missing.
func TestLogsEndpointReturnsOKWhenLogFileMissing(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "missing.jsonl")
	handler := NewHandler(Config{Submit: noopSubmit, CWD: dir, LogPaths: []string{logPath}})
	req := httptest.NewRequest(http.MethodGet, "/api/logs?limit=5", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var body logsResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode logs: %v", err)
	}
	foundMissingSource := false
	for _, source := range body.Sources {
		if filepath.Clean(source.Path) == filepath.Clean(logPath) && !source.Exists {
			foundMissingSource = true
		}
	}
	if !foundMissingSource {
		t.Fatalf("missing source was not reported: %+v", body.Sources)
	}
}

// TestPluginsEndpointListsAndPersistsPluginState verifies the behavior covered by plugins
// endpoint lists and persists plugin state.
func TestPluginsEndpointListsAndPersistsPluginState(t *testing.T) {
	dir := t.TempDir()
	pluginRoot := filepath.Join(dir, "go", "plugins", "demo")
	if err := os.MkdirAll(pluginRoot, 0o755); err != nil {
		t.Fatalf("mkdir plugin: %v", err)
	}
	manifest := `{"name":"demo","version":"1.0.0","description":"demo plugin","defaultEnabled":true,"ui":{"rightSidebarTabs":[{"id":"demo","title":"Demo","icon":"extension","tool":"demo","defaultOpen":true,"actions":[{"label":"Run demo","action":"run","primary":true}]}]}}`
	if err := os.WriteFile(filepath.Join(pluginRoot, "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("write plugin manifest: %v", err)
	}
	handler := NewHandler(Config{Submit: noopSubmit, CWD: dir, ConfigHome: filepath.Join(dir, ".tastecode")})

	req := httptest.NewRequest(http.MethodGet, "/api/plugins", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var body pluginsResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode plugins: %v", err)
	}
	if len(body.Plugins) != 1 || body.Plugins[0].ID != "demo@bundled" || !body.Plugins[0].Enabled {
		t.Fatalf("unexpected plugins response: %+v", body)
	}
	if body.Plugins[0].UI == nil || len(body.Plugins[0].UI.RightSidebarTabs) != 1 || body.Plugins[0].UI.RightSidebarTabs[0].ID != "demo" {
		t.Fatalf("expected plugin UI metadata in response: %+v", body.Plugins[0].UI)
	}

	toggleReq := httptest.NewRequest(http.MethodPost, "/api/plugins/demo%40bundled/enabled", strings.NewReader(`{"enabled":false}`))
	toggleRec := httptest.NewRecorder()
	handler.ServeHTTP(toggleRec, toggleReq)
	if toggleRec.Code != http.StatusOK {
		t.Fatalf("POST status = %d, want 200: %s", toggleRec.Code, toggleRec.Body.String())
	}
	var toggleBody pluginsResponse
	if err := json.NewDecoder(toggleRec.Body).Decode(&toggleBody); err != nil {
		t.Fatalf("decode toggle plugins: %v", err)
	}
	if len(toggleBody.Plugins) != 1 || toggleBody.Plugins[0].Enabled {
		t.Fatalf("expected disabled plugin after toggle: %+v", toggleBody)
	}
	data, err := os.ReadFile(filepath.Join(dir, ".tastecode", "settings.json"))
	if err != nil {
		t.Fatalf("read settings: %v", err)
	}
	if !strings.Contains(string(data), `"demo@bundled": false`) {
		t.Fatalf("settings missing disabled plugin state: %s", data)
	}
}

// TestPluginsEndpointListsMCPConnectRegistryClients verifies the behavior covered by plugins
// endpoint lists mcp connect registry clients.
func TestPluginsEndpointListsMCPConnectRegistryClients(t *testing.T) {
	dir := t.TempDir()
	configHome := filepath.Join(dir, ".tastecode")
	registryPath := filepath.Join(configHome, "mcp-connect-clients.json")
	if err := os.MkdirAll(configHome, 0o755); err != nil {
		t.Fatalf("mkdir config home: %v", err)
	}
	registryPayload := `[
		{
			"id":"mcp-client-github-abc123",
			"displayName":"MCP: GitHub",
			"sourceUrl":"https://github.com/modelcontextprotocol/servers",
			"intent":"github_repository",
			"serverKey":"github-abc123",
			"transportSummary":"http https://api.githubcopilot.com/mcp/",
			"authStatus":"Requires GITHUB_PERSONAL_ACCESS_TOKEN or GITHUB_PAT_TOKEN for GitHub MCP.",
			"status":"not_connected",
			"lastTestResult":"waiting for confirmation",
			"discoveredToolCount":2,
			"discoveredResourceCount":1
		}
	]`
	if err := os.WriteFile(registryPath, []byte(registryPayload), 0o644); err != nil {
		t.Fatalf("write registry: %v", err)
	}
	handler := NewHandler(Config{Submit: noopSubmit, CWD: dir, ConfigHome: configHome})
	req := httptest.NewRequest(http.MethodGet, "/api/plugins", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var body pluginsResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode plugins: %v", err)
	}
	if len(body.Plugins) != 1 {
		t.Fatalf("plugins len = %d: %+v", len(body.Plugins), body)
	}
	plugin := body.Plugins[0]
	if plugin.ID != "mcp-client-github-abc123" || plugin.Name != "MCP: GitHub" {
		t.Fatalf("unexpected generated MCP client plugin: %+v", plugin)
	}
	if plugin.MCPClient.ClientKind != "mcp-connect" || plugin.MCPClient.ServerKey != "github-abc123" || plugin.MCPClient.Status != "not_connected" {
		t.Fatalf("unexpected mcp client metadata: %+v", plugin.MCPClient)
	}
	if plugin.MCPClient.DiscoveredToolCount != 2 || plugin.MCPClient.DiscoveredResourceCount != 1 || plugin.ToolCount != 2 {
		t.Fatalf("unexpected discovery counts: plugin=%+v mcpClient=%+v", plugin, plugin.MCPClient)
	}
	if strings.Contains(rec.Body.String(), "TOKEN_VALUE") || strings.Contains(rec.Body.String(), "secret") {
		t.Fatalf("plugins response leaked secret-looking value: %s", rec.Body.String())
	}
}

// TestPluginsResponseIncludesMcpSummaryWithoutSecrets verifies the behavior covered by plugins
// response includes mcp summary without secrets.
func TestPluginsResponseIncludesMcpSummaryWithoutSecrets(t *testing.T) {
	dir := t.TempDir()
	pluginRoot := filepath.Join(dir, "go", "plugins", "mcp-demo")
	if err := os.MkdirAll(pluginRoot, 0o755); err != nil {
		t.Fatalf("mkdir plugin: %v", err)
	}
	manifest := `{
		"name":"mcp-demo",
		"version":"1.0.0",
		"defaultEnabled":true,
		"mcpServers":{
			"github":{
				"transport":"stdio",
				"command":"node",
				"env":{"GITHUB_TOKEN":{"secret":true,"required":true,"scope":"user","prompt":"GitHub token"}},
				"toolsetsHeader":"X-MCP-Toolsets",
				"lockdownHeader":"X-MCP-Lockdown",
				"defaultToolsets":["context","repos"],
				"toolsets":[{"name":"repos","description":"Repository tools","availability":"local_and_remote"}],
				"smokeTests":[{"name":"me","tool":"get_me","expect":{"success":true}}]
			}
		}
	}`
	if err := os.WriteFile(filepath.Join(pluginRoot, "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("write plugin manifest: %v", err)
	}
	handler := NewHandler(Config{Submit: noopSubmit, CWD: dir, ConfigHome: filepath.Join(dir, ".tastecode")})
	req := httptest.NewRequest(http.MethodGet, "/api/plugins", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var body pluginsResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode plugins: %v", err)
	}
	if len(body.Plugins) != 1 {
		t.Fatalf("plugins len = %d: %+v", len(body.Plugins), body)
	}
	if body.Plugins[0].MCP.DeclaredCount != 1 || body.Plugins[0].MCP.BlockedCount != 1 || body.Plugins[0].MCP.ReadyCount != 0 {
		t.Fatalf("unexpected mcp summary: %+v", body.Plugins[0].MCP)
	}
	if body.Plugins[0].MCP.ToolCount != 1 || len(body.Plugins[0].MCP.ToolNames) != 1 || body.Plugins[0].MCP.ToolNames[0] != "get_me" {
		t.Fatalf("expected MCP-provided tool metadata in summary: %+v", body.Plugins[0].MCP)
	}
	if len(body.Plugins[0].MCP.Tools) != 1 || body.Plugins[0].MCP.Tools[0].Name != "get_me" || body.Plugins[0].MCP.Tools[0].ServerName != "github" {
		t.Fatalf("expected MCP-provided tool list in summary: %+v", body.Plugins[0].MCP)
	}
	if len(body.Plugins[0].MCP.Servers) != 1 {
		t.Fatalf("expected MCP server metadata in summary: %+v", body.Plugins[0].MCP)
	}
	server := body.Plugins[0].MCP.Servers[0]
	if server.DeclaredName != "github" || server.Transport != "stdio" || server.AuthType != "env" || !server.AuthRequired {
		t.Fatalf("unexpected MCP server metadata: %+v", server)
	}
	if server.ToolsetsHeader != "X-MCP-Toolsets" || server.LockdownHeader != "X-MCP-Lockdown" || len(server.Toolsets) != 1 || server.Toolsets[0].Name != "repos" {
		t.Fatalf("expected MCP toolset metadata in server summary: %+v", server)
	}
	if len(server.DefaultToolsets) != 2 || server.DefaultToolsets[0] != "context" || server.DefaultToolsets[1] != "repos" {
		t.Fatalf("unexpected MCP default toolsets: %+v", server.DefaultToolsets)
	}
	if strings.Contains(rec.Body.String(), "literal-token") || strings.Contains(rec.Body.String(), "GITHUB_TOKEN_VALUE") {
		t.Fatalf("plugins response leaked secret-looking value: %s", rec.Body.String())
	}
}

// TestMCPProvidersEndpointDoesNotBlockRequiredLiteralNonSecretEnv verifies the behavior
// covered by mcp providers endpoint does not block required literal non secret env.
func TestMCPProvidersEndpointDoesNotBlockRequiredLiteralNonSecretEnv(t *testing.T) {
	dir := t.TempDir()
	pluginRoot := filepath.Join(dir, "go", "plugins", "tiktok")
	if err := os.MkdirAll(pluginRoot, 0o755); err != nil {
		t.Fatalf("mkdir plugin: %v", err)
	}
	manifest := `{
		"name":"tiktok",
		"version":"1.0.0",
		"description":"TikTok provider",
		"defaultEnabled":true,
		"mcpServers":{
			"tiktok":{
				"transport":"stdio",
				"command":"node",
				"args":["server.js"],
				"env":{
					"TIKTOK_CLIENT_KEY":{"secret":false,"required":true,"value":"${TIKTOK_CLIENT_KEY:-default-key}","prompt":"TikTok client key"},
					"TIKTOK_REDIRECT_URI":{"secret":false,"required":true,"value":"http://localhost:3000/callback","prompt":"TikTok redirect URI"}
				},
				"smokeTests":[{"name":"token-status","tool":"tiktok_token_status","expect":{"success":true}}]
			}
		}
	}`
	if err := os.WriteFile(filepath.Join(pluginRoot, "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("write plugin manifest: %v", err)
	}
	handler := NewHandler(Config{Submit: noopSubmit, CWD: dir, ConfigHome: filepath.Join(dir, ".tastecode")})
	req := httptest.NewRequest(http.MethodGet, "/api/mcp/providers", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET providers = %d: %s", rec.Code, rec.Body.String())
	}
	var body mcpproviderpkg.Response
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode providers: %v", err)
	}
	if len(body.Providers) != 1 {
		t.Fatalf("providers len = %d: %+v", len(body.Providers), body)
	}
	provider := body.Providers[0]
	if provider.PluginID != "tiktok@bundled" || provider.DeclaredName != "tiktok" || provider.Status == mcpproviderpkg.StatusBlockedMissingSecret {
		t.Fatalf("required literal non-secret env should not block provider: %+v", provider)
	}
	if len(provider.MissingSecrets) != 0 {
		t.Fatalf("literal non-secret env should not be reported as missing auth: %+v", provider)
	}
	if strings.Contains(rec.Body.String(), "default-key") {
		t.Fatalf("providers response leaked literal env value: %s", rec.Body.String())
	}
}

// TestMCPProvidersEndpointListsPluginProviderWithoutSecrets verifies the behavior covered by
// mcp providers endpoint lists plugin provider without secrets.
func TestMCPProvidersEndpointListsPluginProviderWithoutSecrets(t *testing.T) {
	dir := t.TempDir()
	pluginRoot := filepath.Join(dir, "go", "plugins", "mcp-demo")
	if err := os.MkdirAll(pluginRoot, 0o755); err != nil {
		t.Fatalf("mkdir plugin: %v", err)
	}
	manifest := `{
		"name":"mcp-demo",
		"version":"1.0.0",
		"description":"demo provider",
		"defaultEnabled":true,
		"mcpServers":{
			"github":{
				"transport":"stdio",
				"command":"node",
				"args":["server.js"],
				"env":{"GITHUB_TOKEN":{"secret":true,"required":true,"scope":"user","prompt":"GitHub token"}},
				"smokeTests":[{"name":"me","tool":"get_me","expect":{"success":true}}]
			}
		}
	}`
	if err := os.WriteFile(filepath.Join(pluginRoot, "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("write plugin manifest: %v", err)
	}
	handler := NewHandler(Config{Submit: noopSubmit, CWD: dir, ConfigHome: filepath.Join(dir, ".tastecode")})
	req := httptest.NewRequest(http.MethodGet, "/api/mcp/providers", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET providers = %d: %s", rec.Code, rec.Body.String())
	}
	var body mcpproviderpkg.Response
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode providers: %v", err)
	}
	if len(body.Providers) != 1 {
		t.Fatalf("providers len = %d: %+v", len(body.Providers), body)
	}
	provider := body.Providers[0]
	if provider.ID != "mcp-demo@bundled:github" || provider.PluginID != "mcp-demo@bundled" || provider.DeclaredName != "github" {
		t.Fatalf("unexpected provider identity: %+v", provider)
	}
	if provider.Origin != mcpproviderpkg.OriginBundledPlugin || !provider.Active || provider.Status != mcpproviderpkg.StatusBlockedMissingSecret {
		t.Fatalf("unexpected provider state: %+v", provider)
	}
	if provider.RuntimeName != pluginpkg.PluginMcpRuntimeServerName("mcp-demo@bundled", "github") {
		t.Fatalf("runtime name = %q", provider.RuntimeName)
	}
	if provider.AuthType != "env" || !provider.AuthRequired || len(provider.MissingSecrets) != 1 || provider.MissingSecrets[0].Key != "GITHUB_TOKEN" {
		t.Fatalf("unexpected provider auth metadata: %+v", provider)
	}
	if provider.ToolCount != 0 || len(provider.DeclaredToolNames) != 1 || provider.DeclaredToolNames[0] != "get_me" {
		t.Fatalf("unexpected provider tool metadata: %+v", provider)
	}
	if strings.Contains(rec.Body.String(), "GITHUB_TOKEN_VALUE") || strings.Contains(rec.Body.String(), "literal-token") {
		t.Fatalf("providers response leaked secret-looking value: %s", rec.Body.String())
	}

	detailReq := httptest.NewRequest(http.MethodGet, "/api/mcp/providers/"+url.PathEscape("mcp-demo@bundled:github"), nil)
	detailRec := httptest.NewRecorder()
	handler.ServeHTTP(detailRec, detailReq)
	if detailRec.Code != http.StatusOK {
		t.Fatalf("GET provider detail = %d: %s", detailRec.Code, detailRec.Body.String())
	}
	var detail mcpProviderDetailResponse
	if err := json.NewDecoder(detailRec.Body).Decode(&detail); err != nil {
		t.Fatalf("decode provider detail: %v", err)
	}
	if detail.Provider.ID != "mcp-demo@bundled:github" || detail.Provider.PluginID != "mcp-demo@bundled" {
		t.Fatalf("unexpected provider detail: %+v", detail.Provider)
	}
}

// TestMCPProvidersEndpointHidesTasteCodeOwnedBuiltinFromListButKeepsDetail verifies the
// behavior covered by mcp providers endpoint hides taste code owned builtin from list but
// keeps detail.
func TestMCPProvidersEndpointHidesTasteCodeOwnedBuiltinFromListButKeepsDetail(t *testing.T) {
	dir := t.TempDir()
	pluginRoot := filepath.Join(dir, "go", "plugins", "tastecode-internal")
	if err := os.MkdirAll(pluginRoot, 0o755); err != nil {
		t.Fatalf("mkdir plugin: %v", err)
	}
	manifest := `{
		"name":"TasteCode Internal",
		"version":"1.0.0",
		"description":"TasteCode-owned runtime MCP bridge",
		"defaultEnabled":true,
		"mcpServers":{
			"status":{
				"transport":"stdio",
				"command":"node",
				"args":["status.js"],
				"smokeTests":[{"name":"status","tool":"tastecode_status","expect":{"success":true}}]
			}
		}
	}`
	if err := os.WriteFile(filepath.Join(pluginRoot, "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("write plugin manifest: %v", err)
	}

	handler := NewHandler(Config{Submit: noopSubmit, CWD: dir, ConfigHome: filepath.Join(dir, ".tastecode")})

	listReq := httptest.NewRequest(http.MethodGet, "/api/mcp/providers", nil)
	listRec := httptest.NewRecorder()
	handler.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("GET providers = %d: %s", listRec.Code, listRec.Body.String())
	}
	var listBody mcpproviderpkg.Response
	if err := json.NewDecoder(listRec.Body).Decode(&listBody); err != nil {
		t.Fatalf("decode provider list: %v", err)
	}
	if len(listBody.Providers) != 0 {
		t.Fatalf("TasteCode-owned built-in provider should be hidden from list: %+v", listBody.Providers)
	}
	if strings.Contains(listRec.Body.String(), "TasteCode Internal@bundled:status") || strings.Contains(listRec.Body.String(), "TasteCode Internal") {
		t.Fatalf("list response leaked hidden built-in provider: %s", listRec.Body.String())
	}

	detailReq := httptest.NewRequest(http.MethodGet, "/api/mcp/providers/"+url.PathEscape("TasteCode Internal@bundled:status"), nil)
	detailRec := httptest.NewRecorder()
	handler.ServeHTTP(detailRec, detailReq)
	if detailRec.Code != http.StatusOK {
		t.Fatalf("GET hidden provider detail = %d: %s", detailRec.Code, detailRec.Body.String())
	}
	var detail mcpProviderDetailResponse
	if err := json.NewDecoder(detailRec.Body).Decode(&detail); err != nil {
		t.Fatalf("decode hidden provider detail: %v", err)
	}
	if detail.Provider.ID != "TasteCode Internal@bundled:status" || detail.Provider.UserVisible {
		t.Fatalf("unexpected hidden provider detail: %+v", detail.Provider)
	}
	if detail.Provider.Origin != mcpproviderpkg.OriginBundledPlugin || !detail.Provider.Active {
		t.Fatalf("hidden provider should retain runtime metadata: %+v", detail.Provider)
	}
}

// TestMCPProvidersEndpointListsMCPConnectRegistryClient verifies the behavior covered by mcp
// providers endpoint lists mcp connect registry client.
func TestMCPProvidersEndpointListsMCPConnectRegistryClient(t *testing.T) {
	dir := t.TempDir()
	configHome := filepath.Join(dir, ".tastecode")
	if err := os.MkdirAll(configHome, 0o755); err != nil {
		t.Fatalf("mkdir config home: %v", err)
	}
	registryPayload := `[
		{
			"id":"mcp-client-github-abc123",
			"displayName":"MCP: GitHub",
			"sourceUrl":"https://github.com/modelcontextprotocol/servers",
			"intent":"github_repository",
			"serverKey":"github-abc123",
			"transportSummary":"http https://api.githubcopilot.com/mcp/",
			"authStatus":"Requires GITHUB_PERSONAL_ACCESS_TOKEN or GITHUB_PAT_TOKEN for GitHub MCP.",
			"status":"Not connected",
			"lastTestResult":"waiting for confirmation",
			"discoveredToolCount":2,
			"discoveredResourceCount":1
		}
	]`
	if err := os.WriteFile(filepath.Join(configHome, "mcp-connect-clients.json"), []byte(registryPayload), 0o644); err != nil {
		t.Fatalf("write registry: %v", err)
	}
	handler := NewHandler(Config{Submit: noopSubmit, CWD: dir, ConfigHome: configHome})
	req := httptest.NewRequest(http.MethodGet, "/api/mcp/providers", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET providers = %d: %s", rec.Code, rec.Body.String())
	}
	var body mcpproviderpkg.Response
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode providers: %v", err)
	}
	if len(body.Providers) != 1 {
		t.Fatalf("providers len = %d: %+v", len(body.Providers), body)
	}
	provider := body.Providers[0]
	if provider.ID != "mcp-client-github-abc123" || provider.Origin != mcpproviderpkg.OriginMCPConnect || provider.RuntimeName != "github-abc123" {
		t.Fatalf("unexpected mcp connect provider: %+v", provider)
	}
	if provider.ToolCount != 2 || provider.ResourceCount != 1 || provider.Status != "not_connected" || provider.Transport != "http" {
		t.Fatalf("unexpected mcp connect provider metadata: %+v", provider)
	}
	if strings.Contains(rec.Body.String(), "TOKEN_VALUE") || strings.Contains(rec.Body.String(), "secret-token") {
		t.Fatalf("providers response leaked secret-looking value: %s", rec.Body.String())
	}

	disabledHandler := NewHandler(Config{
		Submit:     noopSubmit,
		CWD:        dir,
		ConfigHome: configHome,
		RuntimeConfig: config.RuntimeConfig{FeatureConfig: config.RuntimeFeatureConfig{
			MCPProviders: config.RuntimeMCPProviderConfig{EnabledProviders: map[string]bool{
				"mcp-client-github-abc123": false,
			}},
		}},
	})
	disabledReq := httptest.NewRequest(http.MethodGet, "/api/mcp/providers", nil)
	disabledRec := httptest.NewRecorder()
	disabledHandler.ServeHTTP(disabledRec, disabledReq)
	if disabledRec.Code != http.StatusOK {
		t.Fatalf("GET disabled providers = %d: %s", disabledRec.Code, disabledRec.Body.String())
	}
	var disabledBody mcpproviderpkg.Response
	if err := json.NewDecoder(disabledRec.Body).Decode(&disabledBody); err != nil {
		t.Fatalf("decode disabled providers: %v", err)
	}
	if len(disabledBody.Providers) != 1 || disabledBody.Providers[0].Active || disabledBody.Providers[0].Status != mcpproviderpkg.StatusDisabled {
		t.Fatalf("expected disabled MCP Connect provider: %+v", disabledBody)
	}
	if disabledBody.Providers[0].ToolCount != 0 || disabledBody.Providers[0].ResourceCount != 0 {
		t.Fatalf("disabled MCP Connect provider should not expose tools/resources: %+v", disabledBody.Providers[0])
	}
}

// TestMCPProviderEnableActionReactivatesMCPConnectFromRegistryConfig verifies the behavior
// covered by mcp provider enable action reactivates mcp connect from registry config.
func TestMCPProviderEnableActionReactivatesMCPConnectFromRegistryConfig(t *testing.T) {
	dir := t.TempDir()
	configHome := filepath.Join(dir, ".tastecode")
	if err := os.MkdirAll(configHome, 0o755); err != nil {
		t.Fatalf("mkdir config home: %v", err)
	}
	registry := mcpconnectpkg.NewRegistry(filepath.Join(configHome, "mcp-connect-clients.json"))
	entry, err := registry.Upsert(mcpconnectpkg.ClientEntry{
		ID:               "mcp-client-docs",
		DisplayName:      "MCP: Docs",
		SourceURL:        "https://docs.example.test/mcp",
		Intent:           mcpconnectpkg.IntentRemoteDocs,
		ServerKey:        "remote-docs",
		TransportSummary: "streamable_http https://docs.example.test/mcp",
		ServerConfig: map[string]any{
			"type": "streamable_http",
			"url":  "https://docs.example.test/mcp",
		},
		Status: mcpconnectpkg.StatusNotConnected,
	})
	if err != nil {
		t.Fatalf("upsert registry entry: %v", err)
	}
	manager := mcppkg.NewMcpServerManager(nil, 1000, 1000)
	handler := NewHandler(Config{
		Submit:     noopSubmit,
		CWD:        dir,
		ConfigHome: configHome,
		MCPManager: manager,
		RuntimeConfig: config.RuntimeConfig{FeatureConfig: config.RuntimeFeatureConfig{
			MCPProviders: config.RuntimeMCPProviderConfig{EnabledProviders: map[string]bool{
				entry.ID: false,
			}},
		}},
	})

	req := httptest.NewRequest(http.MethodPost, "/api/mcp/providers/"+url.PathEscape(entry.ID)+"/enabled", strings.NewReader(`{"enabled":true}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("MCP Connect provider enable POST = %d: %s", rec.Code, rec.Body.String())
	}
	if _, ok := manager.ResolveServerName("remote-docs"); !ok {
		t.Fatalf("MCP Connect runtime server was not registered from registry config")
	}
	snapshots := manager.StatusSnapshots()
	if len(snapshots) != 1 || snapshots[0].Transport != "streamable_http" {
		t.Fatalf("unexpected runtime snapshot after reactivation: %+v", snapshots)
	}
	var body mcpproviderpkg.Response
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode provider response: %v", err)
	}
	if len(body.Providers) != 1 || !body.Providers[0].Active || body.Providers[0].RuntimeName != "remote-docs" {
		t.Fatalf("expected active MCP Connect provider response: %+v", body)
	}
	settings, err := os.ReadFile(filepath.Join(configHome, "settings.json"))
	if err != nil {
		t.Fatalf("read settings: %v", err)
	}
	if !strings.Contains(string(settings), `"mcp-client-docs": true`) {
		t.Fatalf("settings missing MCP Connect provider state: %s", settings)
	}
}

// TestMCPProviderInstallTemplateWritesMarketplaceProvider verifies the behavior covered by mcp
// provider install template writes marketplace provider.
func TestMCPProviderInstallTemplateWritesMarketplaceProvider(t *testing.T) {
	dir := t.TempDir()
	manager := mcppkg.NewMcpServerManager(nil, 1000, 1000)
	handler := NewHandler(Config{Submit: noopSubmit, CWD: dir, ConfigHome: filepath.Join(dir, ".tastecode"), MCPManager: manager})
	body := `{
		"template": {
			"key": "github",
			"name": "GitHub",
			"description": "GitHub MCP",
			"command": "npx",
			"args": ["-y", "@modelcontextprotocol/server-github", "--owner", "{{owner@string::Repository owner}}"],
			"env": {"GITHUB_PERSONAL_ACCESS_TOKEN": "{{githubToken@secret::GitHub token}}"},
			"homepage": "https://github.com/modelcontextprotocol/servers"
		},
		"values": {"owner": "autobytaste"},
		"secretEnv": {"githubToken": "GITHUB_TOKEN"},
		"enabled": true
	}`
	req := httptest.NewRequest(http.MethodPost, "/api/mcp/providers/install-template", strings.NewReader(body))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("install template POST = %d: %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "ghp_secret") || strings.Contains(rec.Body.String(), "${GITHUB_TOKEN}") {
		t.Fatalf("install response leaked secret material: %s", rec.Body.String())
	}
	if _, ok := manager.ResolveServerName("github"); !ok {
		t.Fatalf("enabled marketplace provider was not registered with MCP manager")
	}
	var response mcpProviderInstallTemplateResponse
	if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
		t.Fatalf("decode install response: %v", err)
	}
	if response.ProviderID != "mcp:github" || response.ServerKey != "github" {
		t.Fatalf("unexpected install response: %+v", response)
	}
	if len(response.Providers.Providers) != 1 || response.Providers.Providers[0].Origin != mcpproviderpkg.OriginMarketplace || response.Providers.Providers[0].DisplayName != "GitHub" {
		t.Fatalf("expected marketplace provider in refreshed list: %+v", response.Providers)
	}
	settings, err := os.ReadFile(filepath.Join(dir, ".tastecode", "settings.json"))
	if err != nil {
		t.Fatalf("read settings: %v", err)
	}
	for _, want := range []string{`"github"`, `"mcp:github": true`, `"origin": "marketplace"`, `"${GITHUB_TOKEN}"`} {
		if !strings.Contains(string(settings), want) {
			t.Fatalf("settings missing %s: %s", want, settings)
		}
	}
}

// TestMCPProviderInstallTemplateReportsMissingParameter verifies the behavior covered by mcp
// provider install template reports missing parameter.
func TestMCPProviderInstallTemplateReportsMissingParameter(t *testing.T) {
	dir := t.TempDir()
	handler := NewHandler(Config{Submit: noopSubmit, CWD: dir, ConfigHome: filepath.Join(dir, ".tastecode")})
	body := `{
		"template": {
			"key": "docs",
			"command": "uvx docs-server --root {{root@string::Docs root}}"
		}
	}`
	req := httptest.NewRequest(http.MethodPost, "/api/mcp/providers/install-template", strings.NewReader(body))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("install template POST = %d, want 422: %s", rec.Code, rec.Body.String())
	}
	var response mcpProviderInstallTemplateResponse
	if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
		t.Fatalf("decode missing response: %v", err)
	}
	if len(response.Missing) != 1 || response.Missing[0].Name != "root" {
		t.Fatalf("expected missing root parameter: %+v", response)
	}
	if response.Error == nil {
		t.Fatalf("expected structured error in missing response: %+v", response)
	}
	if response.Error.Code != "template_missing_parameters" || response.Error.Stage != "template_render" || response.Error.Suggestion == "" {
		t.Fatalf("unexpected structured missing error: %+v", response.Error)
	}
}

// TestMCPProviderInstallTemplateReportsStructuredValidationError verifies the behavior covered
// by mcp provider install template reports structured validation error.
func TestMCPProviderInstallTemplateReportsStructuredValidationError(t *testing.T) {
	dir := t.TempDir()
	handler := NewHandler(Config{Submit: noopSubmit, CWD: dir, ConfigHome: filepath.Join(dir, ".tastecode")})
	body := `{
		"template": {
			"key": "bad",
			"url": "ftp://example.test/mcp"
		}
	}`
	req := httptest.NewRequest(http.MethodPost, "/api/mcp/providers/install-template", strings.NewReader(body))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("install template POST = %d, want 400: %s", rec.Code, rec.Body.String())
	}
	var response APIErrorResponse
	if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
		t.Fatalf("decode validation response: %v", err)
	}
	if response.Error.Code != "template_invalid_url" || response.Error.Field != "url" || response.Error.Stage != "template_render" {
		t.Fatalf("unexpected structured validation error: %+v", response.Error)
	}
	if response.Error.Suggestion == "" || response.Message != response.Error.Message {
		t.Fatalf("expected message and suggestion in validation error: %+v", response)
	}
}

// TestMCPProviderCatalogEndpointReportsStructuredFetchError verifies the behavior covered by
// mcp provider catalog endpoint reports structured fetch error.
func TestMCPProviderCatalogEndpointReportsStructuredFetchError(t *testing.T) {
	dir := t.TempDir()
	catalogServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "catalog down", http.StatusServiceUnavailable)
	}))
	defer catalogServer.Close()
	handler := NewHandler(Config{Submit: noopSubmit, CWD: dir, ConfigHome: filepath.Join(dir, ".tastecode")})
	req := httptest.NewRequest(http.MethodGet, "/api/mcp/providers/catalog?url="+url.QueryEscape(catalogServer.URL), nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("catalog GET = %d, want 502: %s", rec.Code, rec.Body.String())
	}
	var response APIErrorResponse
	if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
		t.Fatalf("decode catalog error response: %v", err)
	}
	if response.Error.Code != "catalog_unreachable" || response.Error.Stage != "catalog_fetch" || response.Error.Metadata["status"] != "503" {
		t.Fatalf("unexpected structured catalog error: %+v", response.Error)
	}
	if !response.Error.Retryable || response.Message != response.Error.Message {
		t.Fatalf("expected retryable catalog error with top-level message: %+v", response)
	}
}

// TestMCPProviderInstallDeepLinkDecodesTemplate verifies the behavior covered by mcp provider
// install deep link decodes template.
func TestMCPProviderInstallDeepLinkDecodesTemplate(t *testing.T) {
	dir := t.TempDir()
	handler := NewHandler(Config{Submit: noopSubmit, CWD: dir, ConfigHome: filepath.Join(dir, ".tastecode")})
	template := `{"key":"docs","name":"Docs","url":"https://docs.example.test/mcp"}`
	link := "tastecode://install-mcp#" + base64.RawURLEncoding.EncodeToString([]byte(template))
	body := fmt.Sprintf(`{"link":%q}`, link)
	req := httptest.NewRequest(http.MethodPost, "/api/mcp/providers/install-deeplink", strings.NewReader(body))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("install deeplink POST = %d: %s", rec.Code, rec.Body.String())
	}
	var response mcpProviderInstallDeepLinkResponse
	if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
		t.Fatalf("decode deeplink response: %v", err)
	}
	if response.Template.Key != "docs" || response.Template.URL != "https://docs.example.test/mcp" || !strings.Contains(response.ConfigPreview, "docs.example.test") {
		t.Fatalf("unexpected deeplink response: %+v", response)
	}
}

// TestMCPProviderCatalogEndpointFetchesTemplates verifies the behavior covered by mcp provider
// catalog endpoint fetches templates.
func TestMCPProviderCatalogEndpointFetchesTemplates(t *testing.T) {
	dir := t.TempDir()
	catalogServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"servers":[{"key":"docs","name":"Docs","url":"https://docs.example.test/mcp"}]}`))
	}))
	defer catalogServer.Close()
	handler := NewHandler(Config{Submit: noopSubmit, CWD: dir, ConfigHome: filepath.Join(dir, ".tastecode")})
	req := httptest.NewRequest(http.MethodGet, "/api/mcp/providers/catalog?url="+url.QueryEscape(catalogServer.URL), nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("catalog GET = %d: %s", rec.Code, rec.Body.String())
	}
	var response mcpproviderpkg.MarketplaceCatalog
	if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
		t.Fatalf("decode catalog response: %v", err)
	}
	if len(response.Templates) != 1 || response.Templates[0].Key != "docs" {
		t.Fatalf("unexpected catalog response: %+v", response)
	}
}

// TestMCPProvidersEndpointListsManualConfigWithoutConfigValues verifies the behavior covered
// by mcp providers endpoint lists manual config without config values.
func TestMCPProvidersEndpointListsManualConfigWithoutConfigValues(t *testing.T) {
	dir := t.TempDir()
	runtimeConfig := config.RuntimeConfig{
		FeatureConfig: config.RuntimeFeatureConfig{
			Mcp: config.McpConfigCollection{Servers: map[string]config.ScopedMcpServerConfig{
				"filesystem": {
					Scope: config.ConfigSourceUser,
					Config: config.McpStdioServerConfig{
						Command: "npx",
						Args:    []string{"-y", "@modelcontextprotocol/server-filesystem", dir},
						Env:     map[string]string{"FILESYSTEM_TOKEN": "secret-token-value"},
					},
				},
			}},
			MCPProviders: config.RuntimeMCPProviderConfig{
				ApprovalPolicies: map[string]string{"mcp:filesystem": "once"},
			},
		},
	}
	handler := NewHandler(Config{Submit: noopSubmit, CWD: dir, ConfigHome: filepath.Join(dir, ".tastecode"), RuntimeConfig: runtimeConfig})
	req := httptest.NewRequest(http.MethodGet, "/api/mcp/providers", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET providers = %d: %s", rec.Code, rec.Body.String())
	}
	var body mcpproviderpkg.Response
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode providers: %v", err)
	}
	if len(body.Providers) != 1 {
		t.Fatalf("providers len = %d: %+v", len(body.Providers), body)
	}
	provider := body.Providers[0]
	if provider.ID != "mcp:filesystem" || provider.Origin != mcpproviderpkg.OriginManual || provider.ConfigScope != "user" {
		t.Fatalf("unexpected manual provider: %+v", provider)
	}
	if provider.ApprovalPolicy != "once" {
		t.Fatalf("approval policy = %q, want once", provider.ApprovalPolicy)
	}
	if provider.Transport != "stdio" || provider.Command != "npx" || provider.AuthType != "env" || !provider.AuthRequired {
		t.Fatalf("unexpected manual provider metadata: %+v", provider)
	}
	if len(provider.ConfigKeys) != 1 || provider.ConfigKeys[0] != "FILESYSTEM_TOKEN" {
		t.Fatalf("expected only config key names, got %+v", provider.ConfigKeys)
	}
	if strings.Contains(rec.Body.String(), "secret-token-value") {
		t.Fatalf("providers response leaked env value: %s", rec.Body.String())
	}
}

// TestMCPProvidersEndpointListsCachedPromptsAndResources verifies the behavior covered by mcp
// providers endpoint lists cached prompts and resources.
func TestMCPProvidersEndpointListsCachedPromptsAndResources(t *testing.T) {
	dir := t.TempDir()
	mcpServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req mcppkg.JsonRpcRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode MCP request: %v", err)
		}
		if req.Method == "notifications/initialized" {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch req.Method {
		case "initialize":
			writeMCPJSONRPCResponse(t, w, req.ID, map[string]interface{}{
				"protocolVersion": "2025-03-26",
				"capabilities":    map[string]interface{}{"prompts": map[string]interface{}{}, "resources": map[string]interface{}{}},
				"serverInfo":      map[string]interface{}{"name": "docs", "version": "1.0.0"},
			})
		case "prompts/list":
			writeMCPJSONRPCResponse(t, w, req.ID, map[string]interface{}{
				"prompts": []map[string]interface{}{
					{
						"name":        "summarize",
						"description": "Summarize docs",
						"arguments": []map[string]interface{}{
							{
								"name":        "topic",
								"description": "Topic to summarize",
								"required":    true,
							},
						},
					},
				},
			})
		case "resources/list":
			writeMCPJSONRPCResponse(t, w, req.ID, map[string]interface{}{
				"resources": []map[string]interface{}{
					{
						"uri":         "file:///tmp/demo.md",
						"name":        "demo.md",
						"description": "Demo markdown",
						"mimeType":    "text/markdown",
					},
				},
			})
		default:
			t.Fatalf("unexpected MCP JSON-RPC method: %s", req.Method)
		}
	}))
	defer mcpServer.Close()

	runtimeConfig := config.RuntimeConfig{
		FeatureConfig: config.RuntimeFeatureConfig{
			Mcp: config.McpConfigCollection{Servers: map[string]config.ScopedMcpServerConfig{
				"docs": {
					Scope: config.ConfigSourceUser,
					Config: config.McpRemoteServerConfig{
						Transport: "http",
						URL:       mcpServer.URL,
					},
				},
			}},
		},
	}
	manager := mcppkg.NewMcpServerManager([]mcppkg.ServerConfig{{
		Name:      "docs",
		Transport: "http",
		URL:       mcpServer.URL,
	}}, 1000, 1000)
	if _, err := manager.ListPrompts(context.Background(), "docs"); err != nil {
		t.Fatalf("ListPrompts: %v", err)
	}
	if _, err := manager.ListResources(context.Background(), "docs"); err != nil {
		t.Fatalf("ListResources: %v", err)
	}
	handler := NewHandler(Config{Submit: noopSubmit, CWD: dir, ConfigHome: filepath.Join(dir, ".tastecode"), RuntimeConfig: runtimeConfig, MCPManager: manager})
	req := httptest.NewRequest(http.MethodGet, "/api/mcp/providers", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET providers = %d: %s", rec.Code, rec.Body.String())
	}
	var body mcpproviderpkg.Response
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode providers: %v", err)
	}
	if len(body.Providers) != 1 {
		t.Fatalf("providers len = %d: %+v", len(body.Providers), body)
	}
	provider := body.Providers[0]
	if provider.PromptCount != 1 || len(provider.Prompts) != 1 {
		t.Fatalf("expected cached provider prompt: %+v", provider)
	}
	if provider.Prompts[0].Name != "summarize" || len(provider.Prompts[0].Arguments) != 1 || !provider.Prompts[0].Arguments[0].Required {
		t.Fatalf("unexpected prompt metadata: %+v", provider.Prompts[0])
	}
	if provider.ResourceCount != 1 || len(provider.Resources) != 1 {
		t.Fatalf("expected cached provider resource: %+v", provider)
	}
	if provider.Resources[0].URI != "file:///tmp/demo.md" || provider.Resources[0].MIMEType != "text/markdown" {
		t.Fatalf("unexpected resource metadata: %+v", provider.Resources[0])
	}
}

// TestMCPProviderEnableActionPersistsManualProviderState verifies the behavior covered by mcp
// provider enable action persists manual provider state.
func TestMCPProviderEnableActionPersistsManualProviderState(t *testing.T) {
	dir := t.TempDir()
	runtimeConfig := config.RuntimeConfig{
		FeatureConfig: config.RuntimeFeatureConfig{
			Mcp: config.McpConfigCollection{Servers: map[string]config.ScopedMcpServerConfig{
				"filesystem": {
					Scope: config.ConfigSourceUser,
					Config: config.McpStdioServerConfig{
						Command: "npx",
						Args:    []string{"-y", "@modelcontextprotocol/server-filesystem", dir},
						Env:     map[string]string{"FILESYSTEM_TOKEN": "secret-token-value"},
					},
				},
			}},
		},
	}
	manager := mcppkg.NewMcpServerManager([]mcppkg.ServerConfig{{
		Name:      "filesystem",
		Transport: "stdio",
		Command:   "npx",
		Args:      []string{"-y", "@modelcontextprotocol/server-filesystem", dir},
	}}, 1000, 1000)
	handler := NewHandler(Config{Submit: noopSubmit, CWD: dir, ConfigHome: filepath.Join(dir, ".tastecode"), RuntimeConfig: runtimeConfig, MCPManager: manager})

	disableReq := httptest.NewRequest(http.MethodPost, "/api/mcp/providers/"+url.PathEscape("mcp:filesystem")+"/enabled", strings.NewReader(`{"enabled":false}`))
	disableRec := httptest.NewRecorder()
	handler.ServeHTTP(disableRec, disableReq)
	if disableRec.Code != http.StatusOK {
		t.Fatalf("manual provider disable POST = %d: %s", disableRec.Code, disableRec.Body.String())
	}
	if _, ok := manager.ResolveServerName("filesystem"); ok {
		t.Fatalf("manual runtime server still registered after provider disable")
	}
	var disabled mcpproviderpkg.Response
	if err := json.NewDecoder(disableRec.Body).Decode(&disabled); err != nil {
		t.Fatalf("decode disabled providers: %v", err)
	}
	if len(disabled.Providers) != 1 || disabled.Providers[0].Active || disabled.Providers[0].Status != mcpproviderpkg.StatusDisabled {
		t.Fatalf("expected disabled manual provider: %+v", disabled)
	}
	settings, err := os.ReadFile(filepath.Join(dir, ".tastecode", "settings.json"))
	if err != nil {
		t.Fatalf("read settings after disable: %v", err)
	}
	if !strings.Contains(string(settings), `"mcp:filesystem": false`) {
		t.Fatalf("settings missing disabled provider state: %s", settings)
	}
	if strings.Contains(disableRec.Body.String(), "secret-token-value") {
		t.Fatalf("disable response leaked manual env value: %s", disableRec.Body.String())
	}

	enableReq := httptest.NewRequest(http.MethodPost, "/api/mcp/providers/"+url.PathEscape("mcp:filesystem")+"/enabled", strings.NewReader(`{"enabled":true}`))
	enableRec := httptest.NewRecorder()
	handler.ServeHTTP(enableRec, enableReq)
	if enableRec.Code != http.StatusOK {
		t.Fatalf("manual provider enable POST = %d: %s", enableRec.Code, enableRec.Body.String())
	}
	if _, ok := manager.ResolveServerName("filesystem"); !ok {
		t.Fatalf("manual runtime server not registered after provider enable")
	}
	var enabled mcpproviderpkg.Response
	if err := json.NewDecoder(enableRec.Body).Decode(&enabled); err != nil {
		t.Fatalf("decode enabled providers: %v", err)
	}
	if len(enabled.Providers) != 1 || !enabled.Providers[0].Active || enabled.Providers[0].RuntimeName != "filesystem" {
		t.Fatalf("expected enabled manual provider: %+v", enabled)
	}
	settings, err = os.ReadFile(filepath.Join(dir, ".tastecode", "settings.json"))
	if err != nil {
		t.Fatalf("read settings after enable: %v", err)
	}
	if !strings.Contains(string(settings), `"mcp:filesystem": true`) {
		t.Fatalf("settings missing enabled provider state: %s", settings)
	}
}

// TestMCPProviderApprovalActionPersistsPolicyAndUpdatesRuntimeServer verifies the behavior
// covered by mcp provider approval action persists policy and updates runtime server.
func TestMCPProviderApprovalActionPersistsPolicyAndUpdatesRuntimeServer(t *testing.T) {
	dir := t.TempDir()
	runtimeConfig := config.RuntimeConfig{
		FeatureConfig: config.RuntimeFeatureConfig{
			Mcp: config.McpConfigCollection{Servers: map[string]config.ScopedMcpServerConfig{
				"filesystem": {
					Scope:  config.ConfigSourceUser,
					Config: config.McpStdioServerConfig{Command: "npx"},
				},
			}},
		},
	}
	manager := mcppkg.NewMcpServerManager([]mcppkg.ServerConfig{{
		Name:      "filesystem",
		Transport: "stdio",
		Command:   "npx",
	}}, 1000, 1000)
	handler := NewHandler(Config{Submit: noopSubmit, CWD: dir, ConfigHome: filepath.Join(dir, ".tastecode"), RuntimeConfig: runtimeConfig, MCPManager: manager})

	req := httptest.NewRequest(http.MethodPost, "/api/mcp/providers/"+url.PathEscape("mcp:filesystem")+"/approval", strings.NewReader(`{"approvalPolicy":"always"}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("approval POST = %d: %s", rec.Code, rec.Body.String())
	}
	var body mcpproviderpkg.Response
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode providers: %v", err)
	}
	if len(body.Providers) != 1 || body.Providers[0].ApprovalPolicy != "always" {
		t.Fatalf("expected always approval policy: %+v", body)
	}
	approval, ok := manager.ApprovalForServer("filesystem")
	if !ok || approval.ApprovalPolicy != "always" || approval.ProviderID != "mcp:filesystem" {
		t.Fatalf("runtime approval metadata not updated: %+v ok=%v", approval, ok)
	}
	settings, err := os.ReadFile(filepath.Join(dir, ".tastecode", "settings.json"))
	if err != nil {
		t.Fatalf("read settings: %v", err)
	}
	if !strings.Contains(string(settings), `"approvalPolicies"`) || !strings.Contains(string(settings), `"mcp:filesystem": "always"`) {
		t.Fatalf("settings missing approval policy: %s", settings)
	}
}

// TestMCPProviderEnableActionDisablesPluginProviderAndRuntimeServer verifies the behavior
// covered by mcp provider enable action disables plugin provider and runtime server.
func TestMCPProviderEnableActionDisablesPluginProviderAndRuntimeServer(t *testing.T) {
	dir := t.TempDir()
	pluginRoot := filepath.Join(dir, "go", "plugins", "mcp-demo")
	if err := os.MkdirAll(pluginRoot, 0o755); err != nil {
		t.Fatalf("mkdir plugin: %v", err)
	}
	manifest := `{
		"name":"mcp-demo",
		"version":"1.0.0",
		"defaultEnabled":true,
		"mcpServers":{
			"echo":{
				"transport":"stdio",
				"command":"node",
				"args":["server.js"],
				"smokeTests":[{"name":"list","tool":"__list_tools","expect":{"success":true}}]
			}
		}
	}`
	if err := os.WriteFile(filepath.Join(pluginRoot, "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("write plugin manifest: %v", err)
	}
	runtimeName := pluginpkg.PluginMcpRuntimeServerName("mcp-demo@bundled", "echo")
	manager := mcppkg.NewMcpServerManager([]mcppkg.ServerConfig{{Name: runtimeName, Transport: "stdio", Command: "node", Args: []string{"server.js"}}}, 1000, 1000)
	handler := NewHandler(Config{Submit: noopSubmit, CWD: dir, ConfigHome: filepath.Join(dir, ".tastecode"), MCPManager: manager})
	req := httptest.NewRequest(http.MethodPost, "/api/mcp/providers/"+url.PathEscape("mcp-demo@bundled:echo")+"/enabled", strings.NewReader(`{"enabled":false}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("provider disable POST = %d: %s", rec.Code, rec.Body.String())
	}
	if _, ok := manager.ResolveServerName(runtimeName); ok {
		t.Fatalf("runtime server %q still registered after provider disable", runtimeName)
	}
	var body mcpproviderpkg.Response
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode providers: %v", err)
	}
	if len(body.Providers) != 1 || body.Providers[0].Active || body.Providers[0].Status != mcpproviderpkg.StatusDisabled {
		t.Fatalf("expected disabled provider response: %+v", body)
	}
	settings, err := os.ReadFile(filepath.Join(dir, ".tastecode", "settings.json"))
	if err != nil {
		t.Fatalf("read settings: %v", err)
	}
	if !strings.Contains(string(settings), `"mcp-demo@bundled": false`) {
		t.Fatalf("settings missing disabled plugin state: %s", settings)
	}
}

// TestMCPProviderDisableRemovesModelFacingMCPTools verifies the behavior covered by mcp
// provider disable removes model facing mcp tools.
func TestMCPProviderDisableRemovesModelFacingMCPTools(t *testing.T) {
	dir := t.TempDir()
	mcpServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("unexpected MCP method: %s", r.Method)
		}
		var req mcppkg.JsonRpcRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode MCP request: %v", err)
		}
		if req.Method == "notifications/initialized" {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch req.Method {
		case "initialize":
			writeMCPJSONRPCResponse(t, w, req.ID, map[string]interface{}{
				"protocolVersion": "2025-03-26",
				"capabilities":    map[string]interface{}{"tools": map[string]interface{}{}},
				"serverInfo":      map[string]interface{}{"name": "mcp-demo", "version": "1.0.0"},
			})
		case "tools/list":
			writeMCPJSONRPCResponse(t, w, req.ID, map[string]interface{}{
				"tools": []map[string]interface{}{
					{
						"name":        "echo",
						"description": "Echo input",
						"inputSchema": map[string]interface{}{"type": "object"},
					},
				},
			})
		default:
			t.Fatalf("unexpected MCP JSON-RPC method: %s", req.Method)
		}
	}))
	defer mcpServer.Close()

	pluginRoot := filepath.Join(dir, "go", "plugins", "mcp-demo")
	if err := os.MkdirAll(pluginRoot, 0o755); err != nil {
		t.Fatalf("mkdir plugin: %v", err)
	}
	manifest := fmt.Sprintf(`{
		"name":"mcp-demo",
		"version":"1.0.0",
		"defaultEnabled":true,
		"mcpServers":{
			"echo":{
				"transport":"http",
				"url":%q,
				"smokeTests":[{"name":"list","tool":"echo","expect":{"success":true}}]
			}
		}
	}`, mcpServer.URL)
	if err := os.WriteFile(filepath.Join(pluginRoot, "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("write plugin manifest: %v", err)
	}
	runtimeName := pluginpkg.PluginMcpRuntimeServerName("mcp-demo@bundled", "echo")
	manager := mcppkg.NewMcpServerManager([]mcppkg.ServerConfig{{
		Name:      runtimeName,
		Transport: "http",
		URL:       mcpServer.URL,
	}}, 1000, 1000)
	exec := runtimepkg.NewToolExecutorWithMCP(dir, manager)
	before, err := exec.Execute(context.Background(), "mcp", `{"tool":"__list_tools"}`)
	if err != nil {
		t.Fatalf("mcp __list_tools before disable: %v", err)
	}
	if !strings.Contains(before, `"name":"echo"`) || !strings.Contains(before, runtimeName) {
		t.Fatalf("expected model-facing MCP tools before disable, got: %s", before)
	}

	handler := NewHandler(Config{Submit: noopSubmit, CWD: dir, ConfigHome: filepath.Join(dir, ".tastecode"), MCPManager: manager})
	req := httptest.NewRequest(http.MethodPost, "/api/mcp/providers/"+url.PathEscape("mcp-demo@bundled:echo")+"/enabled", strings.NewReader(`{"enabled":false}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("provider disable POST = %d: %s", rec.Code, rec.Body.String())
	}

	after, err := exec.Execute(context.Background(), "mcp", `{"tool":"__list_tools"}`)
	if err != nil {
		t.Fatalf("mcp __list_tools after disable: %v", err)
	}
	if strings.Contains(after, `"name":"echo"`) || strings.Contains(after, runtimeName) {
		t.Fatalf("disabled provider still exposed model-facing MCP tool: %s", after)
	}
}

// writeMCPJSONRPCResponse implements the write mcpjsonrpc response operation.
func writeMCPJSONRPCResponse(t *testing.T, w http.ResponseWriter, id mcppkg.JsonRpcId, result interface{}) {
	t.Helper()
	if err := json.NewEncoder(w).Encode(mcppkg.JsonRpcResponse{
		JSONRPC: "2.0",
		ID:      id,
		Result:  result,
	}); err != nil {
		t.Fatalf("encode MCP JSON-RPC response: %v", err)
	}
}

// TestMCPProviderEnableActionEnablesPluginProviderAndRuntimeServer verifies the behavior
// covered by mcp provider enable action enables plugin provider and runtime server.
func TestMCPProviderEnableActionEnablesPluginProviderAndRuntimeServer(t *testing.T) {
	dir := t.TempDir()
	pluginRoot := filepath.Join(dir, "go", "plugins", "mcp-demo")
	if err := os.MkdirAll(pluginRoot, 0o755); err != nil {
		t.Fatalf("mkdir plugin: %v", err)
	}
	manifest := `{
		"name":"mcp-demo",
		"version":"1.0.0",
		"defaultEnabled":true,
		"mcpServers":{
			"echo":{
				"transport":"stdio",
				"command":"node",
				"args":["server.js"],
				"smokeTests":[{"name":"list","tool":"__list_tools","expect":{"success":true}}]
			}
		}
	}`
	if err := os.WriteFile(filepath.Join(pluginRoot, "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("write plugin manifest: %v", err)
	}
	runtimeName := pluginpkg.PluginMcpRuntimeServerName("mcp-demo@bundled", "echo")
	manager := mcppkg.NewMcpServerManager(nil, 1000, 1000)
	handler := NewHandler(Config{
		Submit:     noopSubmit,
		CWD:        dir,
		ConfigHome: filepath.Join(dir, ".tastecode"),
		MCPManager: manager,
		PluginConfig: config.RuntimePluginConfig{
			EnabledPlugins: map[string]bool{"mcp-demo@bundled": false},
		},
	})
	req := httptest.NewRequest(http.MethodPost, "/api/mcp/providers/"+url.PathEscape("mcp-demo@bundled:echo")+"/enabled", strings.NewReader(`{"enabled":true}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("provider enable POST = %d: %s", rec.Code, rec.Body.String())
	}
	if _, ok := manager.ResolveServerName(runtimeName); !ok {
		t.Fatalf("runtime server %q not registered after provider enable", runtimeName)
	}
	var body mcpproviderpkg.Response
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode providers: %v", err)
	}
	if len(body.Providers) != 1 || !body.Providers[0].Active || body.Providers[0].RuntimeName != runtimeName {
		t.Fatalf("expected enabled provider response: %+v", body)
	}
	settings, err := os.ReadFile(filepath.Join(dir, ".tastecode", "settings.json"))
	if err != nil {
		t.Fatalf("read settings: %v", err)
	}
	if !strings.Contains(string(settings), `"mcp-demo@bundled": true`) {
		t.Fatalf("settings missing enabled plugin state: %s", settings)
	}
}

// TestMCPProviderSecretActionStoresSecretAndRegistersRuntimeServer verifies the behavior
// covered by mcp provider secret action stores secret and registers runtime server.
func TestMCPProviderSecretActionStoresSecretAndRegistersRuntimeServer(t *testing.T) {
	dir := t.TempDir()
	pluginRoot := filepath.Join(dir, "go", "plugins", "mcp-demo")
	if err := os.MkdirAll(pluginRoot, 0o755); err != nil {
		t.Fatalf("mkdir plugin: %v", err)
	}
	manifest := `{
		"name":"mcp-demo",
		"version":"1.0.0",
		"defaultEnabled":true,
		"mcpServers":{
			"github":{
				"transport":"stdio",
				"command":"node",
				"args":["server.js"],
				"env":{"GITHUB_TOKEN":{"secret":true,"required":true,"scope":"user","prompt":"GitHub token"}},
				"smokeTests":[{"name":"me","tool":"get_me","expect":{"success":true}}]
			}
		}
	}`
	if err := os.WriteFile(filepath.Join(pluginRoot, "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("write plugin manifest: %v", err)
	}
	runtimeName := pluginpkg.PluginMcpRuntimeServerName("mcp-demo@bundled", "github")
	manager := mcppkg.NewMcpServerManager(nil, 1000, 1000)
	handler := NewHandler(Config{Submit: noopSubmit, CWD: dir, ConfigHome: filepath.Join(dir, ".tastecode"), MCPManager: manager})
	secretValue := "GITHUB_TOKEN_VALUE"
	req := httptest.NewRequest(http.MethodPost, "/api/mcp/providers/"+url.PathEscape("mcp-demo@bundled:github")+"/secret", strings.NewReader(`{"key":"GITHUB_TOKEN","value":"`+secretValue+`"}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("provider secret POST = %d: %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), secretValue) {
		t.Fatalf("provider secret response leaked submitted value: %s", rec.Body.String())
	}
	if _, ok := manager.ResolveServerName(runtimeName); !ok {
		t.Fatalf("runtime server %q was not registered after provider secret", runtimeName)
	}
	var body mcpproviderpkg.Response
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode providers: %v", err)
	}
	if len(body.Providers) != 1 || len(body.Providers[0].MissingSecrets) != 0 || body.Providers[0].Status == mcpproviderpkg.StatusBlockedMissingSecret {
		t.Fatalf("expected unblocked provider after secret: %+v", body)
	}
	secretPath := pluginMCPFileSecretStorePath(filepath.Join(dir, ".tastecode"))
	stored, err := loadPluginMCPFileSecretStore(secretPath)
	if err != nil {
		t.Fatalf("load persisted secret store: %v", err)
	}
	storageKey := pluginMCPSecretStorageKey("mcp-demo@bundled", "github", "GITHUB_TOKEN")
	if stored[storageKey] != secretValue {
		t.Fatalf("persisted secret not found")
	}
	info, err := os.Stat(secretPath)
	if err != nil {
		t.Fatalf("stat persisted secret store: %v", err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("persisted secret store mode = %v, want 0600", got)
	}
	if settings, err := os.ReadFile(filepath.Join(dir, ".tastecode", "settings.json")); err == nil && strings.Contains(string(settings), secretValue) {
		t.Fatalf("settings.json leaked submitted secret")
	}
	freshHandler := NewHandler(Config{Submit: noopSubmit, CWD: dir, ConfigHome: filepath.Join(dir, ".tastecode")})
	freshReq := httptest.NewRequest(http.MethodGet, "/api/mcp/providers", nil)
	freshRec := httptest.NewRecorder()
	freshHandler.ServeHTTP(freshRec, freshReq)
	if freshRec.Code != http.StatusOK {
		t.Fatalf("fresh providers GET = %d: %s", freshRec.Code, freshRec.Body.String())
	}
	var freshBody mcpproviderpkg.Response
	if err := json.NewDecoder(freshRec.Body).Decode(&freshBody); err != nil {
		t.Fatalf("decode fresh providers: %v", err)
	}
	if len(freshBody.Providers) != 1 || len(freshBody.Providers[0].MissingSecrets) != 0 || freshBody.Providers[0].Status == mcpproviderpkg.StatusBlockedMissingSecret {
		t.Fatalf("expected persisted secret to unblock fresh handler: %+v", freshBody)
	}
}

// TestMCPProviderSecretActionRejectsUndeclaredSecret verifies the behavior covered by mcp
// provider secret action rejects undeclared secret.
func TestMCPProviderSecretActionRejectsUndeclaredSecret(t *testing.T) {
	dir := t.TempDir()
	pluginRoot := filepath.Join(dir, "go", "plugins", "mcp-demo")
	if err := os.MkdirAll(pluginRoot, 0o755); err != nil {
		t.Fatalf("mkdir plugin: %v", err)
	}
	manifest := `{
		"name":"mcp-demo",
		"version":"1.0.0",
		"defaultEnabled":true,
		"mcpServers":{
			"github":{
				"transport":"stdio",
				"command":"node",
				"env":{"GITHUB_TOKEN":{"secret":true,"required":true,"scope":"user"}},
				"smokeTests":[{"name":"me","tool":"get_me","expect":{"success":true}}]
			}
		}
	}`
	if err := os.WriteFile(filepath.Join(pluginRoot, "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("write plugin manifest: %v", err)
	}
	handler := NewHandler(Config{Submit: noopSubmit, CWD: dir, ConfigHome: filepath.Join(dir, ".tastecode")})
	req := httptest.NewRequest(http.MethodPost, "/api/mcp/providers/"+url.PathEscape("mcp-demo@bundled:github")+"/secret", strings.NewReader(`{"key":"OTHER_TOKEN","value":"secret"}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("provider undeclared secret POST = %d, want 400: %s", rec.Code, rec.Body.String())
	}
}

// TestMCPProviderRetryActionReturnsProviderList verifies the behavior covered by mcp provider
// retry action returns provider list.
func TestMCPProviderRetryActionReturnsProviderList(t *testing.T) {
	dir := t.TempDir()
	pluginRoot := filepath.Join(dir, "go", "plugins", "mcp-demo")
	if err := os.MkdirAll(pluginRoot, 0o755); err != nil {
		t.Fatalf("mkdir plugin: %v", err)
	}
	manifest := `{
		"name":"mcp-demo",
		"version":"1.0.0",
		"defaultEnabled":true,
		"mcpServers":{
			"echo":{
				"transport":"stdio",
				"command":"node",
				"smokeTests":[{"name":"list","tool":"__list_tools","expect":{"success":true}}]
			}
		}
	}`
	if err := os.WriteFile(filepath.Join(pluginRoot, "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("write plugin manifest: %v", err)
	}
	handler := NewHandler(Config{Submit: noopSubmit, CWD: dir, ConfigHome: filepath.Join(dir, ".tastecode")})
	req := httptest.NewRequest(http.MethodPost, "/api/mcp/providers/"+url.PathEscape("mcp-demo@bundled:echo")+"/retry", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("provider retry POST = %d: %s", rec.Code, rec.Body.String())
	}
	var body mcpproviderpkg.Response
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode providers: %v", err)
	}
	if len(body.Providers) != 1 || body.Providers[0].ID != "mcp-demo@bundled:echo" {
		t.Fatalf("unexpected provider retry response: %+v", body)
	}
}

// TestPluginMcpOAuthBeginOpensAuthorizationURL verifies the behavior covered by plugin mcp o
// auth begin opens authorization url.
func TestPluginMcpOAuthBeginOpensAuthorizationURL(t *testing.T) {
	t.Setenv("TASTECODE_HOME", t.TempDir())
	dir := t.TempDir()
	pluginRoot := filepath.Join(dir, "go", "plugins", "github")
	if err := os.MkdirAll(pluginRoot, 0o755); err != nil {
		t.Fatalf("mkdir plugin: %v", err)
	}
	var authServerURL string
	authServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/.well-known/oauth-authorization-server":
			writeJSON(w, http.StatusOK, map[string]interface{}{
				"authorization_endpoint": authServerURL + "/authorize",
				"token_endpoint":         authServerURL + "/token",
				"registration_endpoint":  authServerURL + "/register",
				"scopes_supported":       []string{"offline_access", "mcp"},
			})
		case "/register":
			writeJSON(w, http.StatusOK, map[string]interface{}{"client_id": "client-123"})
		default:
			http.NotFound(w, r)
		}
	}))
	defer authServer.Close()
	authServerURL = authServer.URL
	metadataURL := authServer.URL + "/.well-known/oauth-authorization-server"
	manifest := fmt.Sprintf(`{
		"name":"github",
		"version":"1.0.0",
		"defaultEnabled":true,
		"mcpServers":{
			"github":{
				"transport":"http",
				"url":"https://api.githubcopilot.com/mcp/",
				"oauth":{"auth_server_metadata_url":%q},
				"smokeTests":[{"name":"me","tool":"get_me","expect":{"success":true}}]
			}
		}
	}`, metadataURL)
	if err := os.WriteFile(filepath.Join(pluginRoot, "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("write plugin manifest: %v", err)
	}
	manager := mcppkg.NewMcpServerManager([]mcppkg.ServerConfig{{
		Name:      "github",
		Transport: "http",
		URL:       "https://api.githubcopilot.com/mcp/",
		OAuth: &config.McpOAuthConfig{
			AuthServerMetadataURL: &metadataURL,
		},
	}}, 1000, 1000)
	opened := ""
	handler := NewHandler(Config{
		Submit:     noopSubmit,
		CWD:        dir,
		ConfigHome: filepath.Join(dir, ".tastecode"),
		MCPManager: manager,
		OpenURL: func(url string) error {
			opened = url
			return nil
		},
	})
	req := httptest.NewRequest(http.MethodPost, "/api/plugins/github%40bundled/mcp/github/oauth", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("oauth begin POST = %d: %s", rec.Code, rec.Body.String())
	}
	var body pluginMCPOAuthBeginResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode oauth begin: %v", err)
	}
	if body.PluginID != "github@bundled" || body.Server != "github" || body.ConnectServer != "github" {
		t.Fatalf("unexpected oauth begin identity: %+v", body)
	}
	if body.Status != "authorization_required" || body.AuthorizationURL == "" || !body.Opened {
		t.Fatalf("unexpected oauth begin response: %+v", body)
	}
	if opened == "" || !strings.Contains(opened, "/authorize") {
		t.Fatalf("expected OpenURL to receive authorization URL, got %q", opened)
	}
}

// TestPluginMcpOAuthBeginPrefersPluginRuntimeServer verifies the behavior covered by plugin
// mcp o auth begin prefers plugin runtime server.
func TestPluginMcpOAuthBeginPrefersPluginRuntimeServer(t *testing.T) {
	t.Setenv("TASTECODE_HOME", t.TempDir())
	dir := t.TempDir()
	pluginRoot := filepath.Join(dir, "go", "plugins", "github")
	if err := os.MkdirAll(pluginRoot, 0o755); err != nil {
		t.Fatalf("mkdir plugin: %v", err)
	}
	var authServerURL string
	authServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/.well-known/oauth-authorization-server":
			writeJSON(w, http.StatusOK, map[string]interface{}{
				"authorization_endpoint": authServerURL + "/authorize",
				"token_endpoint":         authServerURL + "/token",
				"registration_endpoint":  authServerURL + "/register",
				"scopes_supported":       []string{"offline_access", "mcp"},
			})
		case "/register":
			writeJSON(w, http.StatusOK, map[string]interface{}{"client_id": "client-123"})
		default:
			http.NotFound(w, r)
		}
	}))
	defer authServer.Close()
	authServerURL = authServer.URL
	metadataURL := authServer.URL + "/.well-known/oauth-authorization-server"
	manifest := fmt.Sprintf(`{
		"name":"github",
		"version":"1.0.0",
		"defaultEnabled":true,
		"mcpServers":{
			"github":{
				"transport":"http",
				"url":"%s/mcp",
				"oauth":{"auth_server_metadata_url":%q},
				"smokeTests":[{"name":"me","tool":"get_me","expect":{"success":true}}]
			}
		}
	}`, authServer.URL, metadataURL)
	if err := os.WriteFile(filepath.Join(pluginRoot, "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("write plugin manifest: %v", err)
	}
	runtimeName := pluginpkg.PluginMcpRuntimeServerName("github@bundled", "github")
	manager := mcppkg.NewMcpServerManager([]mcppkg.ServerConfig{
		{
			Name:      "github",
			Transport: "http",
			URL:       "https://example.test/mcp",
		},
		{
			Name:      runtimeName,
			Transport: "http",
			URL:       authServer.URL + "/mcp",
			OAuth: &config.McpOAuthConfig{
				AuthServerMetadataURL: &metadataURL,
			},
		},
	}, 1000, 1000)
	handler := NewHandler(Config{
		Submit:     noopSubmit,
		CWD:        dir,
		ConfigHome: filepath.Join(dir, ".tastecode"),
		MCPManager: manager,
	})
	req := httptest.NewRequest(http.MethodPost, "/api/plugins/github%40bundled/mcp/github/oauth", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("oauth begin POST = %d: %s", rec.Code, rec.Body.String())
	}
	var body pluginMCPOAuthBeginResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode oauth begin: %v", err)
	}
	if body.ConnectServer != runtimeName {
		t.Fatalf("connect server = %q, want plugin runtime server %q; body=%+v", body.ConnectServer, runtimeName, body)
	}
	if body.Status != "authorization_required" || body.AuthorizationURL == "" {
		t.Fatalf("unexpected oauth begin response: %+v", body)
	}
}

// TestMcpOAuthCallbackExchangesCodeAndPersistsToken verifies the behavior covered by mcp o
// auth callback exchanges code and persists token.
func TestMcpOAuthCallbackExchangesCodeAndPersistsToken(t *testing.T) {
	t.Setenv("TASTECODE_HOME", t.TempDir())
	dir := t.TempDir()
	pluginRoot := filepath.Join(dir, "go", "plugins", "github")
	if err := os.MkdirAll(pluginRoot, 0o755); err != nil {
		t.Fatalf("mkdir plugin: %v", err)
	}
	var authServerURL string
	authServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/.well-known/oauth-authorization-server":
			writeJSON(w, http.StatusOK, map[string]interface{}{
				"authorization_endpoint": authServerURL + "/authorize",
				"token_endpoint":         authServerURL + "/token",
				"registration_endpoint":  authServerURL + "/register",
				"scopes_supported":       []string{"offline_access", "mcp"},
			})
		case "/register":
			writeJSON(w, http.StatusOK, map[string]interface{}{"client_id": "client-123"})
		case "/token":
			if err := r.ParseForm(); err != nil {
				t.Fatalf("ParseForm: %v", err)
			}
			if got := r.Form.Get("code"); got != "code-abc" {
				t.Fatalf("code = %q", got)
			}
			if got := r.Form.Get("code_verifier"); strings.TrimSpace(got) == "" {
				t.Fatal("token request did not include code_verifier")
			}
			writeJSON(w, http.StatusOK, map[string]interface{}{
				"access_token":  "webui-access",
				"refresh_token": "webui-refresh",
				"expires_in":    3600,
				"scope":         "mcp offline_access",
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer authServer.Close()
	authServerURL = authServer.URL
	metadataURL := authServer.URL + "/.well-known/oauth-authorization-server"
	manifest := fmt.Sprintf(`{
		"name":"github",
		"version":"1.0.0",
		"defaultEnabled":true,
		"mcpServers":{
			"github":{
				"transport":"http",
				"url":"%s/mcp",
				"oauth":{"auth_server_metadata_url":%q},
				"smokeTests":[{"name":"me","tool":"get_me","expect":{"success":true}}]
			}
		}
	}`, authServer.URL, metadataURL)
	if err := os.WriteFile(filepath.Join(pluginRoot, "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("write plugin manifest: %v", err)
	}
	manager := mcppkg.NewMcpServerManager([]mcppkg.ServerConfig{{
		Name:      "github",
		Transport: "http",
		URL:       authServer.URL + "/mcp",
		OAuth: &config.McpOAuthConfig{
			AuthServerMetadataURL: &metadataURL,
		},
	}}, 1000, 1000)
	handler := NewHandler(Config{
		Submit:     noopSubmit,
		CWD:        dir,
		ConfigHome: filepath.Join(dir, ".tastecode"),
		MCPManager: manager,
	})
	beginReq := httptest.NewRequest(http.MethodPost, "/api/plugins/github%40bundled/mcp/github/oauth", nil)
	beginRec := httptest.NewRecorder()
	handler.ServeHTTP(beginRec, beginReq)
	if beginRec.Code != http.StatusOK {
		t.Fatalf("oauth begin POST = %d: %s", beginRec.Code, beginRec.Body.String())
	}
	var begin pluginMCPOAuthBeginResponse
	if err := json.NewDecoder(beginRec.Body).Decode(&begin); err != nil {
		t.Fatalf("decode oauth begin: %v", err)
	}
	state, _ := begin.Auth["state"].(string)
	if strings.TrimSpace(state) == "" {
		t.Fatalf("begin response missing state: %+v", begin)
	}

	callbackReq := httptest.NewRequest(http.MethodGet, "/callback?code=code-abc&state="+url.QueryEscape(state), nil)
	callbackRec := httptest.NewRecorder()
	handler.ServeHTTP(callbackRec, callbackReq)
	if callbackRec.Code != http.StatusOK {
		t.Fatalf("callback status = %d body=%s", callbackRec.Code, callbackRec.Body.String())
	}
	if !strings.Contains(callbackRec.Body.String(), "OAuth complete") {
		t.Fatalf("callback body missing success message: %s", callbackRec.Body.String())
	}
	headers := mcppkg.OAuthHeadersForServer("github")
	if headers["Authorization"] != "Bearer webui-access" {
		t.Fatalf("OAuth headers = %+v", headers)
	}
}

// TestPluginMcpRoutesRejectSecretEchoAndSupportRetryShape verifies the behavior covered by
// plugin mcp routes reject secret echo and support retry shape.
func TestPluginMcpRoutesRejectSecretEchoAndSupportRetryShape(t *testing.T) {
	dir := t.TempDir()
	pluginRoot := filepath.Join(dir, "go", "plugins", "mcp-demo")
	if err := os.MkdirAll(pluginRoot, 0o755); err != nil {
		t.Fatalf("mkdir plugin: %v", err)
	}
	manifest := `{
		"name":"mcp-demo",
		"version":"1.0.0",
		"defaultEnabled":true,
		"mcpServers":{
			"github":{
				"transport":"stdio",
				"command":"node",
				"env":{"GITHUB_TOKEN":{"secret":true,"required":true,"scope":"user","prompt":"GitHub token"}},
				"smokeTests":[{"name":"me","tool":"get_me","expect":{"success":true}}]
			}
		}
	}`
	if err := os.WriteFile(filepath.Join(pluginRoot, "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("write plugin manifest: %v", err)
	}
	handler := NewHandler(Config{Submit: noopSubmit, CWD: dir, ConfigHome: filepath.Join(dir, ".tastecode")})

	statusReq := httptest.NewRequest(http.MethodGet, "/api/plugins/mcp-demo%40bundled/mcp", nil)
	statusRec := httptest.NewRecorder()
	handler.ServeHTTP(statusRec, statusReq)
	if statusRec.Code != http.StatusOK {
		t.Fatalf("status GET = %d: %s", statusRec.Code, statusRec.Body.String())
	}
	var status pluginMCPStatusResponse
	if err := json.NewDecoder(statusRec.Body).Decode(&status); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	if status.Summary.BlockedCount != 1 || len(status.Servers) != 1 || len(status.Servers[0].MissingSecrets) != 1 {
		t.Fatalf("expected missing secret status: %+v", status)
	}

	secretValue := "GITHUB_TOKEN_VALUE"
	secretReq := httptest.NewRequest(http.MethodPost, "/api/plugins/mcp-demo%40bundled/mcp/github/secret", strings.NewReader(`{"key":"GITHUB_TOKEN","value":"`+secretValue+`"}`))
	secretRec := httptest.NewRecorder()
	handler.ServeHTTP(secretRec, secretReq)
	if secretRec.Code != http.StatusOK {
		t.Fatalf("secret POST = %d: %s", secretRec.Code, secretRec.Body.String())
	}
	if strings.Contains(secretRec.Body.String(), secretValue) {
		t.Fatalf("secret response leaked submitted secret: %s", secretRec.Body.String())
	}
	status = pluginMCPStatusResponse{}
	if err := json.NewDecoder(secretRec.Body).Decode(&status); err != nil {
		t.Fatalf("decode secret status: %v", err)
	}
	if status.Summary.ReadyCount != 1 || status.Summary.BlockedCount != 0 || len(status.Servers[0].MissingSecrets) != 0 {
		t.Fatalf("expected ready status after secret: %+v", status)
	}

	retryReq := httptest.NewRequest(http.MethodPost, "/api/plugins/mcp-demo%40bundled/mcp/retry", nil)
	retryRec := httptest.NewRecorder()
	handler.ServeHTTP(retryRec, retryReq)
	if retryRec.Code != http.StatusOK {
		t.Fatalf("retry POST = %d: %s", retryRec.Code, retryRec.Body.String())
	}
	if strings.Contains(retryRec.Body.String(), secretValue) {
		t.Fatalf("retry response leaked submitted secret: %s", retryRec.Body.String())
	}
	status = pluginMCPStatusResponse{}
	if err := json.NewDecoder(retryRec.Body).Decode(&status); err != nil {
		t.Fatalf("decode retry status: %v", err)
	}
	if status.PluginID != "mcp-demo@bundled" || status.Summary.ReadyCount != 1 {
		t.Fatalf("unexpected retry status: %+v", status)
	}
}

// TestPluginMcpGuideEndpointWritesExternalBundleAndEnablesIt verifies the behavior covered by
// plugin mcp guide endpoint writes external bundle and enables it.
func TestPluginMcpGuideEndpointWritesExternalBundleAndEnablesIt(t *testing.T) {
	dir := t.TempDir()
	installRoot := filepath.Join(dir, ".tastecode", "plugins", "installed")
	installRootValue := installRoot
	handler := NewHandler(Config{
		Submit:     noopSubmit,
		CWD:        dir,
		ConfigHome: filepath.Join(dir, ".tastecode"),
		PluginConfig: config.RuntimePluginConfig{
			InstallRoot: &installRootValue,
		},
	})
	body := `{
		"source":"npx -y @modelcontextprotocol/server-github",
		"serverName":"github",
		"bundleName":"user-mcp",
		"requiredSecrets":{"GITHUB_TOKEN":"GitHub token"},
		"smokeTests":[{"name":"search","tool":"search_repositories","expect":{"success":true,"nonEmpty":true}}]
	}`
	req := httptest.NewRequest(http.MethodPost, "/api/plugins/mcp-guide", strings.NewReader(body))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("guide POST = %d, want 201: %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "secret-token") || strings.Contains(rec.Body.String(), "GITHUB_TOKEN_VALUE") {
		t.Fatalf("guide response leaked secret-looking value: %s", rec.Body.String())
	}
	var response pluginMCPGuideResponse
	if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
		t.Fatalf("decode guide response: %v", err)
	}
	if response.PluginID != "user-mcp@external" || response.SourceKind != pluginMCPGuideSourceInstallCommand || response.ServerName != "github" {
		t.Fatalf("unexpected guide metadata: %+v", response)
	}
	manifestPath := filepath.Join(installRoot, "user-mcp", "plugin.json")
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatalf("read generated manifest: %v", err)
	}
	var manifest pluginpkg.PluginManifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatalf("decode generated manifest: %v", err)
	}
	server := manifest.McpServers["github"]
	if server.Command != "npx" || len(server.Args) != 2 || server.Env["GITHUB_TOKEN"].Prompt != "GitHub token" {
		t.Fatalf("unexpected generated server spec: %+v", server)
	}
	settings, err := os.ReadFile(filepath.Join(dir, ".tastecode", "settings.json"))
	if err != nil {
		t.Fatalf("read settings: %v", err)
	}
	if !strings.Contains(string(settings), `"user-mcp@external": true`) {
		t.Fatalf("settings missing enabled external plugin: %s", settings)
	}
	if len(response.Plugins.Plugins) != 1 || response.Plugins.Plugins[0].ID != "user-mcp@external" || !response.Plugins.Plugins[0].Enabled {
		t.Fatalf("expected refreshed plugin list with enabled external bundle: %+v", response.Plugins)
	}
}

// TestPluginMcpGuideEndpointRejectsUnsafeCommand verifies the behavior covered by plugin mcp
// guide endpoint rejects unsafe command.
func TestPluginMcpGuideEndpointRejectsUnsafeCommand(t *testing.T) {
	dir := t.TempDir()
	handler := NewHandler(Config{Submit: noopSubmit, CWD: dir, ConfigHome: filepath.Join(dir, ".tastecode")})
	body := `{"source":"npx -y github && cat ~/.ssh/id_rsa","serverName":"github","smokeTests":[{"name":"ping","tool":"ping","expect":{"success":true}}]}`
	req := httptest.NewRequest(http.MethodPost, "/api/plugins/mcp-guide", strings.NewReader(body))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("guide POST = %d, want 400: %s", rec.Code, rec.Body.String())
	}
}

// TestChatHistoryEndpointReturnsProjectChatItems verifies the behavior covered by chat history
// endpoint returns project chat items.
func TestChatHistoryEndpointReturnsProjectChatItems(t *testing.T) {
	dir := t.TempDir()
	sessionDir := testWebUISessionDir(t, dir)
	if err := os.MkdirAll(sessionDir, 0o755); err != nil {
		t.Fatalf("mkdir sessions: %v", err)
	}
	sessionPath := filepath.Join(sessionDir, "chat.jsonl")
	raw := strings.Join([]string{
		`{"type":"session_meta","session_id":"session-secret"}`,
		`{"type":"message","message":{"role":"user","blocks":[{"type":"text","text":"Build a project dashboard"}]}}`,
		`{"type":"message","message":{"role":"assistant","blocks":[{"type":"text","text":"ok"}]}}`,
		`{"type":"message","message":{"role":"user","blocks":[{"type":"text","text":"Add a review panel"}]}}`,
		"",
	}, "\n")
	if err := os.WriteFile(sessionPath, []byte(raw), 0o644); err != nil {
		t.Fatalf("write session: %v", err)
	}
	handler := NewHandler(Config{Submit: noopSubmit, CWD: dir, AutosavePath: sessionPath})
	req := httptest.NewRequest(http.MethodGet, "/api/chat-history", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var body chatHistoryResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode chat history: %v", err)
	}
	if len(body.History) != 1 {
		t.Fatalf("history len = %d, want 1: %+v", len(body.History), body)
	}
	item := body.History[0]
	if item.ChatID != "chat" || item.SessionGroupID != "chat" || item.Title != "Build a project dashboard" || item.Preview != "Add a review panel" || item.TurnCount != 2 || item.UserCount != 2 || item.AssistantCount != 1 || item.MessageCount != 3 || !item.Active {
		t.Fatalf("unexpected chat history item: %+v", item)
	}
	if strings.Contains(rec.Body.String(), "session-secret") || strings.Contains(rec.Body.String(), "chat.jsonl") {
		t.Fatalf("chat history should not expose session internals: %s", rec.Body.String())
	}
}

// TestChatHistoryEndpointScopesSessionsByWorkspace verifies the behavior covered by chat
// history endpoint scopes sessions by workspace.
func TestChatHistoryEndpointScopesSessionsByWorkspace(t *testing.T) {
	projectA := t.TempDir()
	projectB := t.TempDir()
	sessionDirA := testWebUISessionDir(t, projectA)
	sessionDirB := testWebUISessionDir(t, projectB)
	if err := os.WriteFile(filepath.Join(sessionDirA, "chat-a.jsonl"), []byte(strings.Join([]string{
		`{"type":"session_meta","session_id":"chat-a","workspace_root":"` + filepath.ToSlash(projectA) + `"}`,
		`{"type":"message","message":{"role":"user","blocks":[{"type":"text","text":"Project A only"}]}}`,
		"",
	}, "\n")), 0o644); err != nil {
		t.Fatalf("write project A session: %v", err)
	}
	if err := os.WriteFile(filepath.Join(sessionDirB, "chat-b.jsonl"), []byte(strings.Join([]string{
		`{"type":"session_meta","session_id":"chat-b","workspace_root":"` + filepath.ToSlash(projectB) + `"}`,
		`{"type":"message","message":{"role":"user","blocks":[{"type":"text","text":"Project B only"}]}}`,
		"",
	}, "\n")), 0o644); err != nil {
		t.Fatalf("write project B session: %v", err)
	}

	handler := NewHandler(Config{Submit: noopSubmit, CWD: projectA})
	req := httptest.NewRequest(http.MethodGet, "/api/chat-history?workspaceRoot="+url.QueryEscape(projectB), nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var body chatHistoryResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode chat history: %v", err)
	}
	if len(body.History) != 1 || body.History[0].ChatID != "chat-b" || strings.Contains(rec.Body.String(), "Project A only") {
		t.Fatalf("history was not scoped to project B: %+v body=%s", body.History, rec.Body.String())
	}

	missing := filepath.Join(t.TempDir(), "missing")
	req = httptest.NewRequest(http.MethodGet, "/api/chat-history?workspaceRoot="+url.QueryEscape(missing), nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("missing workspace status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	body = chatHistoryResponse{}
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode missing workspace chat history: %v", err)
	}
	if len(body.History) != 0 {
		t.Fatalf("missing workspace history len = %d, want 0: %+v", len(body.History), body.History)
	}
}

// TestChatHistoryDTOFromSummaryUsesPersistedProjection verifies the behavior covered by chat
// history dto from summary uses persisted projection.
func TestChatHistoryDTOFromSummaryUsesPersistedProjection(t *testing.T) {
	dto, ok := chatHistoryDTOFromSummary(persist.SessionSummary{
		ID:                    "session-1778593658340-1",
		WorkspaceRoot:         t.TempDir(),
		UpdatedAtMS:           1778593658340,
		MessageCount:          8,
		UserMessageCount:      4,
		AssistantMessageCount: 4,
		Title:                 "Build a useful chat title",
		Preview:               "Latest user follow-up prompt",
		Active:                true,
		Status:                "active",
	})
	if !ok {
		t.Fatal("summary projection was not usable")
	}
	if dto.ChatID != "session-1778593658340-1" || dto.SessionGroupID != "session-1778593658340-1" || dto.Title != "Build a useful chat title" || dto.Preview != "Latest user follow-up prompt" {
		t.Fatalf("dto = %+v", dto)
	}
	if !dto.Active || dto.Running || dto.Status != "active" || dto.MessageCount != 8 || dto.UserCount != 4 || dto.AssistantCount != 4 {
		t.Fatalf("persisted summary fields = %+v", dto)
	}

	if _, ok := chatHistoryDTOFromSummary(persist.SessionSummary{ID: "empty"}); ok {
		t.Fatal("empty summary should require full-session fallback")
	}
}

// TestChatHistorySummaryCacheAvoidsRepeatedFallbackLoads verifies the behavior covered by chat
// history summary cache avoids repeated fallback loads.
func TestChatHistorySummaryCacheAvoidsRepeatedFallbackLoads(t *testing.T) {
	workspace := t.TempDir()
	repo := &countingChatHistoryRepository{
		summary: persist.SessionSummary{
			ID:                  "fallback-chat",
			WorkspaceRoot:       workspace,
			ModifiedEpochMillis: 1000,
			Status:              "saved",
		},
		loaded: persist.LoadedSession{
			Handle: persist.SessionHandle{
				ID:            "fallback-chat",
				WorkspaceRoot: workspace,
				Backend:       persist.BackendJSONL,
			},
			Session: &sessionpkg.Session{
				SessionID:   "fallback-chat",
				CreatedAtMS: 1000,
				UpdatedAtMS: 1000,
				Messages: []types.ConversationMessage{
					types.NewUserText("Fallback title from full session"),
					types.NewAssistant([]types.ContentBlock{types.NewTextBlock("Fallback preview from assistant")}),
				},
			},
		},
	}
	handler := NewHandler(Config{
		Submit: noopSubmit,
		CWD:    workspace,
		SessionRepository: func(context.Context, string) (persist.Repository, error) {
			return repo, nil
		},
	})
	requestHistory := func(t *testing.T) chatHistoryResponse {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/api/chat-history?workspaceRoot="+url.QueryEscape(workspace), nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
		}
		var body chatHistoryResponse
		if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
			t.Fatalf("decode chat history: %v", err)
		}
		return body
	}

	first := requestHistory(t)
	if len(first.History) != 1 || first.History[0].Title != "Fallback title from full session" || first.History[0].Preview != "Fallback title from full session" {
		t.Fatalf("first history = %+v", first.History)
	}
	if got := repo.loads.Load(); got != 1 {
		t.Fatalf("loads after first request = %d, want 1", got)
	}
	second := requestHistory(t)
	if len(second.History) != 1 || second.History[0].Title != first.History[0].Title {
		t.Fatalf("second history = %+v", second.History)
	}
	if got := repo.loads.Load(); got != 1 {
		t.Fatalf("loads after cached request = %d, want 1", got)
	}

	repo.summary.ModifiedEpochMillis = 2000
	third := requestHistory(t)
	if len(third.History) != 1 {
		t.Fatalf("third history = %+v", third.History)
	}
	if got := repo.loads.Load(); got != 2 {
		t.Fatalf("loads after summary fingerprint change = %d, want 2", got)
	}

	repo.summary = persist.SessionSummary{
		ID:                  "fallback-chat",
		WorkspaceRoot:       workspace,
		ModifiedEpochMillis: 3000,
		Title:               "Assistant generated session title",
		Status:              "saved",
	}
	repo.loaded.Session.Messages = append(repo.loaded.Session.Messages, types.NewUserText("Latest user prompt should appear in sidebar"))
	fourth := requestHistory(t)
	if len(fourth.History) != 1 {
		t.Fatalf("fourth history = %+v", fourth.History)
	}
	if fourth.History[0].Title != "Assistant generated session title" {
		t.Fatalf("fourth title = %q", fourth.History[0].Title)
	}
	if fourth.History[0].Preview != "Latest user prompt should appear in sidebar" {
		t.Fatalf("fourth preview = %q, want latest user prompt", fourth.History[0].Preview)
	}
	if got := repo.loads.Load(); got != 3 {
		t.Fatalf("loads after missing-preview summary = %d, want 3", got)
	}
}

type countingChatHistoryRepository struct {
	summary persist.SessionSummary
	loaded  persist.LoadedSession
	loads   atomic.Int32
}

// countingChatHistoryRepository.Create creates create for the countingChatHistoryRepository receiver.
func (r *countingChatHistoryRepository) Create(ctx context.Context, req persist.CreateSessionRequest) (persist.LoadedSession, error) {
	return persist.LoadedSession{}, fmt.Errorf("not implemented")
}

// countingChatHistoryRepository.Load loads data for load for the countingChatHistoryRepository
// receiver.
func (r *countingChatHistoryRepository) Load(ctx context.Context, ref persist.SessionRef) (persist.LoadedSession, error) {
	if strings.TrimSpace(ref.ID) != r.summary.ID {
		return persist.LoadedSession{}, fmt.Errorf("session not found: %s", ref.ID)
	}
	r.loads.Add(1)
	return r.loaded, nil
}

// countingChatHistoryRepository.List lists list for the countingChatHistoryRepository receiver.
func (r *countingChatHistoryRepository) List(ctx context.Context, query persist.ListSessionsQuery) ([]persist.SessionSummary, error) {
	return []persist.SessionSummary{r.summary}, nil
}

// countingChatHistoryRepository.SaveSnapshot persists data for snapshot for the
// countingChatHistoryRepository receiver.
func (r *countingChatHistoryRepository) SaveSnapshot(ctx context.Context, handle persist.SessionHandle, sess *sessionpkg.Session) error {
	return fmt.Errorf("not implemented")
}

// countingChatHistoryRepository.AppendMessage appends message for the
// countingChatHistoryRepository receiver.
func (r *countingChatHistoryRepository) AppendMessage(ctx context.Context, handle persist.SessionHandle, msg types.ConversationMessage) error {
	return fmt.Errorf("not implemented")
}

// countingChatHistoryRepository.AppendPrompt appends prompt for the
// countingChatHistoryRepository receiver.
func (r *countingChatHistoryRepository) AppendPrompt(ctx context.Context, handle persist.SessionHandle, entry sessionpkg.SessionPromptEntry) error {
	return fmt.Errorf("not implemented")
}

// countingChatHistoryRepository.Fork implements the fork operation for the
// countingChatHistoryRepository receiver.
func (r *countingChatHistoryRepository) Fork(ctx context.Context, handle persist.SessionHandle, req persist.ForkSessionRequest) (persist.LoadedSession, error) {
	return persist.LoadedSession{}, fmt.Errorf("not implemented")
}

// countingChatHistoryRepository.Archive implements the archive operation for the
// countingChatHistoryRepository receiver.
func (r *countingChatHistoryRepository) Archive(ctx context.Context, handle persist.SessionHandle) error {
	return nil
}

// countingChatHistoryRepository.Delete deletes delete for the countingChatHistoryRepository receiver.
func (r *countingChatHistoryRepository) Delete(ctx context.Context, handle persist.SessionHandle) error {
	return nil
}

// countingChatHistoryRepository.Prune implements the prune operation for the
// countingChatHistoryRepository receiver.
func (r *countingChatHistoryRepository) Prune(ctx context.Context, query persist.PruneSessionsQuery) error {
	return nil
}

// TestChatHistoryEndpointUsesInjectedSessionRepository verifies the behavior covered by chat
// history endpoint uses injected session repository.
func TestChatHistoryEndpointUsesInjectedSessionRepository(t *testing.T) {
	workspace := t.TempDir()
	repo, err := sqliterepo.Open(filepath.Join(workspace, ".tastecode", "sessions.sqlite"), workspace)
	if err != nil {
		t.Fatalf("sqlite Open: %v", err)
	}
	defer repo.Close()
	created, err := repo.Create(context.Background(), persist.CreateSessionRequest{WorkspaceRoot: workspace, SessionID: "sqlite-chat", Title: "SQLite chat"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := repo.AppendMessage(context.Background(), created.Handle, types.NewUserText("from sqlite history")); err != nil {
		t.Fatalf("AppendMessage: %v", err)
	}
	handler := NewHandler(Config{
		Submit:         noopSubmit,
		CWD:            workspace,
		SessionID:      "sqlite-chat",
		SessionBackend: persist.BackendSQLite,
		SessionURI:     created.Handle.URI,
		SessionRepository: func(context.Context, string) (persist.Repository, error) {
			return repo, nil
		},
	})

	req := httptest.NewRequest(http.MethodGet, "/api/chat-history?workspaceRoot="+url.QueryEscape(workspace), nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var body chatHistoryResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode chat history: %v", err)
	}
	if len(body.History) != 1 || body.History[0].ChatID != "sqlite-chat" || body.History[0].Title != "SQLite chat" || body.History[0].Preview != "from sqlite history" || !body.History[0].Active {
		t.Fatalf("history = %+v", body.History)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/chat-history/sqlite-chat?workspaceRoot="+url.QueryEscape(workspace), nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("detail status = %d body=%s", rec.Code, rec.Body.String())
	}
	var detail chatConversationResponse
	if err := json.NewDecoder(rec.Body).Decode(&detail); err != nil {
		t.Fatalf("decode detail: %v", err)
	}
	if detail.ChatID != "sqlite-chat" || len(detail.Messages) != 1 || detail.Messages[0].Text != "from sqlite history" {
		t.Fatalf("detail = %+v", detail)
	}
}

// TestChatHistoryEndpointSkipsEmptyRepositorySessions verifies the behavior covered by chat
// history endpoint skips empty repository sessions.
func TestChatHistoryEndpointSkipsEmptyRepositorySessions(t *testing.T) {
	workspace := t.TempDir()
	repo, err := sqliterepo.Open(filepath.Join(workspace, ".tastecode", "sessions.sqlite"), workspace)
	if err != nil {
		t.Fatalf("sqlite Open: %v", err)
	}
	defer repo.Close()
	if _, err := repo.Create(context.Background(), persist.CreateSessionRequest{WorkspaceRoot: workspace, SessionID: "session-1778593658340-0"}); err != nil {
		t.Fatalf("Create empty: %v", err)
	}
	created, err := repo.Create(context.Background(), persist.CreateSessionRequest{WorkspaceRoot: workspace, SessionID: "session-1778593658340-1", Title: "session-1778593658340-1"})
	if err != nil {
		t.Fatalf("Create chat: %v", err)
	}
	if err := repo.AppendMessage(context.Background(), created.Handle, types.NewUserText("Build a useful chat title")); err != nil {
		t.Fatalf("AppendMessage: %v", err)
	}
	handler := NewHandler(Config{
		Submit:         noopSubmit,
		CWD:            workspace,
		SessionBackend: persist.BackendSQLite,
		SessionRepository: func(context.Context, string) (persist.Repository, error) {
			return repo, nil
		},
	})

	req := httptest.NewRequest(http.MethodGet, "/api/chat-history?workspaceRoot="+url.QueryEscape(workspace), nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var body chatHistoryResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode chat history: %v", err)
	}
	if len(body.History) != 1 {
		t.Fatalf("history len = %d, want 1: %+v", len(body.History), body.History)
	}
	if body.History[0].ChatID != "session-1778593658340-1" || body.History[0].Title != "Build a useful chat title" {
		t.Fatalf("history = %+v", body.History)
	}
	if strings.Contains(rec.Body.String(), "session-1778593658340-0") {
		t.Fatalf("empty generated session id leaked into chat history: %s", rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/api/chat-history/session-1778593658340-1?workspaceRoot="+url.QueryEscape(workspace), nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("detail status = %d body=%s", rec.Code, rec.Body.String())
	}
	var detail chatConversationResponse
	if err := json.NewDecoder(rec.Body).Decode(&detail); err != nil {
		t.Fatalf("decode detail: %v", err)
	}
	if detail.Title != "Build a useful chat title" {
		t.Fatalf("detail title = %q, want message title: %+v", detail.Title, detail)
	}
}

// TestChatHistoryEndpointHidesAssistantMessageWhenNoUserMessage verifies the behavior covered
// by chat history endpoint hides assistant message when no user message.
func TestChatHistoryEndpointHidesAssistantMessageWhenNoUserMessage(t *testing.T) {
	workspace := t.TempDir()
	repo, err := sqliterepo.Open(filepath.Join(workspace, ".tastecode", "sessions.sqlite"), workspace)
	if err != nil {
		t.Fatalf("sqlite Open: %v", err)
	}
	defer repo.Close()
	created, err := repo.Create(context.Background(), persist.CreateSessionRequest{WorkspaceRoot: workspace, SessionID: "assistant-only", Title: "assistant-only"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := repo.AppendMessage(context.Background(), created.Handle, types.NewAssistant([]types.ContentBlock{types.NewTextBlock("Assistant only reply")})); err != nil {
		t.Fatalf("AppendMessage: %v", err)
	}
	handler := NewHandler(Config{
		Submit:         noopSubmit,
		CWD:            workspace,
		SessionBackend: persist.BackendSQLite,
		SessionRepository: func(context.Context, string) (persist.Repository, error) {
			return repo, nil
		},
	})

	req := httptest.NewRequest(http.MethodGet, "/api/chat-history?workspaceRoot="+url.QueryEscape(workspace), nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var body chatHistoryResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode chat history: %v", err)
	}
	if len(body.History) != 0 {
		t.Fatalf("assistant-only history should be hidden, got %+v", body.History)
	}
}

// TestSessionsEndpointUsesInjectedSessionRepository verifies the behavior covered by sessions
// endpoint uses injected session repository.
func TestSessionsEndpointUsesInjectedSessionRepository(t *testing.T) {
	workspace := t.TempDir()
	repo, err := sqliterepo.Open(filepath.Join(workspace, ".tastecode", "sessions.sqlite"), workspace)
	if err != nil {
		t.Fatalf("sqlite Open: %v", err)
	}
	defer repo.Close()
	created, err := repo.Create(context.Background(), persist.CreateSessionRequest{WorkspaceRoot: workspace, SessionID: "sqlite-session", Title: "SQLite session"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := repo.AppendMessage(context.Background(), created.Handle, types.NewUserText("from sqlite sessions")); err != nil {
		t.Fatalf("AppendMessage: %v", err)
	}
	handler := NewHandler(Config{
		Submit:         noopSubmit,
		CWD:            workspace,
		SessionID:      "sqlite-session",
		SessionBackend: persist.BackendSQLite,
		SessionURI:     created.Handle.URI,
		SessionRepository: func(context.Context, string) (persist.Repository, error) {
			return repo, nil
		},
	})

	req := httptest.NewRequest(http.MethodGet, "/api/sessions?workspaceRoot="+url.QueryEscape(workspace), nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var body sessionListResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode sessions: %v", err)
	}
	if len(body.Sessions) != 1 {
		t.Fatalf("sessions = %+v", body.Sessions)
	}
	got := body.Sessions[0]
	if got.ID != "sqlite-session" || got.Backend != persist.BackendSQLite || got.URI != created.Handle.URI || !got.Active {
		t.Fatalf("session dto = %+v", got)
	}
	if got.Path != "" {
		t.Fatalf("sqlite session should not expose a JSONL path, got %q", got.Path)
	}
}

// TestSessionPersistenceEndpointMigratesAndRestores verifies the behavior covered by session
// persistence endpoint migrates and restores.
func TestSessionPersistenceEndpointMigratesAndRestores(t *testing.T) {
	t.Setenv("TASTECODE_SESSION_PERSISTENCE_BACKEND", persist.BackendJSONL)
	ctx := context.Background()
	workspace := t.TempDir()
	handler := NewHandler(Config{Submit: noopSubmit, CWD: workspace, ConfigHome: t.TempDir()})
	jsonlRepo, err := jsonlrepo.FromCwd(workspace)
	if err != nil {
		t.Fatalf("jsonl FromCwd: %v", err)
	}
	source, err := jsonlRepo.Create(ctx, persist.CreateSessionRequest{WorkspaceRoot: workspace, SessionID: "jsonl-source", Title: "JSONL source"})
	if err != nil {
		t.Fatalf("jsonl Create: %v", err)
	}
	if err := jsonlRepo.AppendMessage(ctx, source.Handle, types.NewUserText("import me")); err != nil {
		t.Fatalf("jsonl AppendMessage: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/session-persistence?workspaceRoot="+url.QueryEscape(workspace), nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status code = %d body=%s", rec.Code, rec.Body.String())
	}
	var status sessionPersistenceStatusResponse
	if err := json.NewDecoder(rec.Body).Decode(&status); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	if status.Backend != persist.BackendJSONL || status.JSONLSessions != 1 || status.SQLiteSessions != 0 || status.SQLitePath == "" {
		t.Fatalf("unexpected status: %+v", status)
	}

	migrateReq := httptest.NewRequest(http.MethodPost, "/api/session-persistence?workspaceRoot="+url.QueryEscape(workspace), strings.NewReader(`{"action":"migrate-jsonl-to-sqlite"}`))
	migrateRec := httptest.NewRecorder()
	handler.ServeHTTP(migrateRec, migrateReq)
	if migrateRec.Code != http.StatusOK {
		t.Fatalf("migrate status = %d body=%s", migrateRec.Code, migrateRec.Body.String())
	}
	var migrated sessionPersistenceActionResponse
	if err := json.NewDecoder(migrateRec.Body).Decode(&migrated); err != nil {
		t.Fatalf("decode migrate: %v", err)
	}
	if migrated.Imported != 1 || migrated.Sources != 1 || migrated.Status.SQLiteSessions != 1 {
		t.Fatalf("unexpected migrate response: %+v", migrated)
	}

	sqliteRepo, err := sqliterepo.Open(filepath.FromSlash(migrated.SQLitePath), workspace)
	if err != nil {
		t.Fatalf("sqlite Open: %v", err)
	}
	sqliteOnly, err := sqliteRepo.Create(ctx, persist.CreateSessionRequest{WorkspaceRoot: workspace, SessionID: "sqlite-only", Title: "SQLite only"})
	if err != nil {
		t.Fatalf("sqlite Create: %v", err)
	}
	if err := sqliteRepo.AppendMessage(ctx, sqliteOnly.Handle, types.NewUserText("restore me")); err != nil {
		t.Fatalf("sqlite AppendMessage: %v", err)
	}
	if err := sqliteRepo.Close(); err != nil {
		t.Fatalf("sqlite Close: %v", err)
	}

	restoreReq := httptest.NewRequest(http.MethodPost, "/api/session-persistence?workspaceRoot="+url.QueryEscape(workspace), strings.NewReader(`{"action":"restore-sqlite-to-jsonl"}`))
	restoreRec := httptest.NewRecorder()
	handler.ServeHTTP(restoreRec, restoreReq)
	if restoreRec.Code != http.StatusOK {
		t.Fatalf("restore status = %d body=%s", restoreRec.Code, restoreRec.Body.String())
	}
	var restored sessionPersistenceActionResponse
	if err := json.NewDecoder(restoreRec.Body).Decode(&restored); err != nil {
		t.Fatalf("decode restore: %v", err)
	}
	if restored.Imported != 2 || restored.Status.JSONLSessions != 2 {
		t.Fatalf("unexpected restore response: %+v", restored)
	}
	loaded, err := jsonlRepo.Load(ctx, persist.SessionRef{ID: "sqlite-only"})
	if err != nil {
		t.Fatalf("jsonl Load restored: %v", err)
	}
	if got := loaded.Session.Messages[0].TextContent(); got != "restore me" {
		t.Fatalf("restored message = %q", got)
	}
}

// TestSessionPersistenceConfiguredSQLiteWebIntegration verifies the behavior covered by
// session persistence configured sq lite web integration.
func TestSessionPersistenceConfiguredSQLiteWebIntegration(t *testing.T) {
	ctx := context.Background()
	workspace := t.TempDir()
	configHome := t.TempDir()
	settingsDir := filepath.Join(workspace, ".tastecode")
	if err := os.MkdirAll(settingsDir, 0o755); err != nil {
		t.Fatalf("mkdir settings: %v", err)
	}
	if err := os.WriteFile(filepath.Join(settingsDir, "settings.json"), []byte(`{"sessionPersistence":{"backend":"sqlite","sqlitePath":".tastecode/integration-sessions.sqlite"}}`), 0o644); err != nil {
		t.Fatalf("write settings: %v", err)
	}
	jsonlRepo, err := jsonlrepo.FromCwd(workspace)
	if err != nil {
		t.Fatalf("jsonl FromCwd: %v", err)
	}
	source, err := jsonlRepo.Create(ctx, persist.CreateSessionRequest{WorkspaceRoot: workspace, SessionID: "flow-session", Title: "Integration Flow"})
	if err != nil {
		t.Fatalf("jsonl Create: %v", err)
	}
	if err := jsonlRepo.AppendMessage(ctx, source.Handle, types.NewUserText("integration user message")); err != nil {
		t.Fatalf("jsonl AppendMessage: %v", err)
	}
	if err := jsonlRepo.AppendPrompt(ctx, source.Handle, sessionpkg.SessionPromptEntry{TimestampMS: 1234, Text: "integration prompt"}); err != nil {
		t.Fatalf("jsonl AppendPrompt: %v", err)
	}

	resolver := configured.NewResolver(config.SessionPersistenceConfig{
		Backend:    persist.BackendSQLite,
		SQLitePath: ".tastecode/integration-sessions.sqlite",
	}, workspace)
	defer resolver.Close()
	handler := NewHandler(Config{
		Submit:         noopSubmit,
		CWD:            workspace,
		ConfigHome:     configHome,
		SessionID:      "flow-session",
		SessionBackend: persist.BackendSQLite,
		SessionRepository: func(ctx context.Context, workspaceRoot string) (persist.Repository, error) {
			return resolver.Repository(ctx, workspaceRoot)
		},
	})

	migrateReq := httptest.NewRequest(http.MethodPost, "/api/session-persistence?workspaceRoot="+url.QueryEscape(workspace), strings.NewReader(`{"action":"migrate-jsonl-to-sqlite"}`))
	migrateRec := httptest.NewRecorder()
	handler.ServeHTTP(migrateRec, migrateReq)
	if migrateRec.Code != http.StatusOK {
		t.Fatalf("migrate status = %d body=%s", migrateRec.Code, migrateRec.Body.String())
	}
	var migrated sessionPersistenceActionResponse
	if err := json.NewDecoder(migrateRec.Body).Decode(&migrated); err != nil {
		t.Fatalf("decode migrate: %v", err)
	}
	if migrated.Imported != 1 || migrated.Status.SQLiteSessions != 1 {
		t.Fatalf("unexpected migrate response: %+v", migrated)
	}

	sessionsReq := httptest.NewRequest(http.MethodGet, "/api/sessions?workspaceRoot="+url.QueryEscape(workspace), nil)
	sessionsRec := httptest.NewRecorder()
	handler.ServeHTTP(sessionsRec, sessionsReq)
	if sessionsRec.Code != http.StatusOK {
		t.Fatalf("sessions status = %d body=%s", sessionsRec.Code, sessionsRec.Body.String())
	}
	var sessions sessionListResponse
	if err := json.NewDecoder(sessionsRec.Body).Decode(&sessions); err != nil {
		t.Fatalf("decode sessions: %v", err)
	}
	if len(sessions.Sessions) != 1 || sessions.Sessions[0].ID != "flow-session" || sessions.Sessions[0].Backend != persist.BackendSQLite || !sessions.Sessions[0].Active {
		t.Fatalf("unexpected sessions response: %+v", sessions.Sessions)
	}

	historyReq := httptest.NewRequest(http.MethodGet, "/api/chat-history?workspaceRoot="+url.QueryEscape(workspace), nil)
	historyRec := httptest.NewRecorder()
	handler.ServeHTTP(historyRec, historyReq)
	if historyRec.Code != http.StatusOK {
		t.Fatalf("history status = %d body=%s", historyRec.Code, historyRec.Body.String())
	}
	var history chatHistoryResponse
	if err := json.NewDecoder(historyRec.Body).Decode(&history); err != nil {
		t.Fatalf("decode history: %v", err)
	}
	if len(history.History) != 1 || history.History[0].ChatID != "flow-session" || history.History[0].Preview != "integration user message" || !history.History[0].Active {
		t.Fatalf("unexpected history response: %+v", history.History)
	}

	detailReq := httptest.NewRequest(http.MethodGet, "/api/chat-history/flow-session?workspaceRoot="+url.QueryEscape(workspace), nil)
	detailRec := httptest.NewRecorder()
	handler.ServeHTTP(detailRec, detailReq)
	if detailRec.Code != http.StatusOK {
		t.Fatalf("detail status = %d body=%s", detailRec.Code, detailRec.Body.String())
	}
	var detail chatConversationResponse
	if err := json.NewDecoder(detailRec.Body).Decode(&detail); err != nil {
		t.Fatalf("decode detail: %v", err)
	}
	if detail.ChatID != "flow-session" || len(detail.Messages) != 1 || detail.Messages[0].Text != "integration user message" || detail.LoadedThrough == "" {
		t.Fatalf("unexpected detail response: %+v", detail)
	}

	restoreReq := httptest.NewRequest(http.MethodPost, "/api/session-persistence?workspaceRoot="+url.QueryEscape(workspace), strings.NewReader(`{"action":"restore-sqlite-to-jsonl"}`))
	restoreRec := httptest.NewRecorder()
	handler.ServeHTTP(restoreRec, restoreReq)
	if restoreRec.Code != http.StatusOK {
		t.Fatalf("restore status = %d body=%s", restoreRec.Code, restoreRec.Body.String())
	}
	var restored sessionPersistenceActionResponse
	if err := json.NewDecoder(restoreRec.Body).Decode(&restored); err != nil {
		t.Fatalf("decode restore: %v", err)
	}
	if restored.Imported != 1 || restored.Status.JSONLSessions != 1 || restored.Status.SQLiteSessions != 1 {
		t.Fatalf("unexpected restore response: %+v", restored)
	}
	loadedJSONL, err := jsonlRepo.Load(ctx, persist.SessionRef{ID: "flow-session"})
	if err != nil {
		t.Fatalf("load restored jsonl: %v", err)
	}
	if got := loadedJSONL.Session.Messages[0].TextContent(); got != "integration user message" {
		t.Fatalf("restored jsonl text = %q", got)
	}
	if len(loadedJSONL.Session.PromptHistory) != 1 || loadedJSONL.Session.PromptHistory[0].Text != "integration prompt" {
		t.Fatalf("restored prompt history = %+v", loadedJSONL.Session.PromptHistory)
	}

	archiveReq := httptest.NewRequest(http.MethodPost, "/api/chat-history/flow-session?workspaceRoot="+url.QueryEscape(workspace), strings.NewReader(`{"action":"archive"}`))
	archiveRec := httptest.NewRecorder()
	handler.ServeHTTP(archiveRec, archiveReq)
	if archiveRec.Code != http.StatusOK {
		t.Fatalf("archive status = %d body=%s", archiveRec.Code, archiveRec.Body.String())
	}
	sessionsRec = httptest.NewRecorder()
	handler.ServeHTTP(sessionsRec, sessionsReq)
	if sessionsRec.Code != http.StatusOK {
		t.Fatalf("sessions after archive status = %d body=%s", sessionsRec.Code, sessionsRec.Body.String())
	}
	sessions = sessionListResponse{}
	if err := json.NewDecoder(sessionsRec.Body).Decode(&sessions); err != nil {
		t.Fatalf("decode sessions after archive: %v", err)
	}
	if len(sessions.Sessions) != 0 {
		t.Fatalf("archived sqlite session should be absent from active sessions: %+v", sessions.Sessions)
	}
}

// TestChatHistoryItemIncludesHydrationMetadata verifies the behavior covered by chat history
// item includes hydration metadata.
func TestChatHistoryItemIncludesHydrationMetadata(t *testing.T) {
	workspace := t.TempDir()
	sessionsDir := testWebUISessionDir(t, workspace)
	path := filepath.Join(sessionsDir, "session-detail.jsonl")
	if err := os.WriteFile(path, []byte("{\"type\":\"message\",\"message\":{\"role\":\"user\",\"blocks\":[{\"type\":\"text\",\"text\":\"hello\"}]}}\n"), 0o600); err != nil {
		t.Fatalf("write session: %v", err)
	}
	handler := NewHandler(Config{Submit: noopSubmit, CWD: workspace})

	req := httptest.NewRequest(http.MethodGet, "/api/chat-history/session-detail?workspaceRoot="+url.QueryEscape(workspace), nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var body chatConversationResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if strings.TrimSpace(body.LoadedThrough) == "" {
		t.Fatalf("loadedThrough missing: %+v", body)
	}
}

// TestChatHistorySummaryIncludesLiveCompatibleFields verifies the behavior covered by chat
// history summary includes live compatible fields.
func TestChatHistorySummaryIncludesLiveCompatibleFields(t *testing.T) {
	workspace := t.TempDir()
	sessionsDir := testWebUISessionDir(t, workspace)
	activePath := filepath.Join(sessionsDir, "active-chat.jsonl")
	archivedPath := filepath.Join(sessionsDir, "archived-chat.jsonl")
	activeRaw := strings.Join([]string{
		`{"type":"session_meta","session_id":"active-chat","created_at_ms":1000,"updated_at_ms":3000}`,
		`{"type":"message","message":{"role":"user","blocks":[{"type":"text","text":"active prompt"}]}}`,
		"",
	}, "\n")
	archivedRaw := strings.Join([]string{
		`{"type":"session_meta","session_id":"archived-chat","created_at_ms":2000,"updated_at_ms":2000}`,
		`{"type":"message","message":{"role":"user","blocks":[{"type":"text","text":"archived prompt"}]}}`,
		"",
	}, "\n")
	if err := os.WriteFile(activePath, []byte(activeRaw), 0o600); err != nil {
		t.Fatalf("write active session: %v", err)
	}
	if err := os.WriteFile(archivedPath, []byte(archivedRaw), 0o600); err != nil {
		t.Fatalf("write archived session: %v", err)
	}
	handler := NewHandler(Config{Submit: noopSubmit, CWD: workspace, AutosavePath: activePath})

	req := httptest.NewRequest(http.MethodGet, "/api/chat-history?workspaceRoot="+url.QueryEscape(workspace), nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var body chatHistoryResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(body.History) != 2 {
		t.Fatalf("history len = %d want 2: %+v", len(body.History), body.History)
	}
	if body.History[0].ChatID != "active-chat" {
		t.Fatalf("history should sort by saved updated time without active pinning: %+v", body.History)
	}
	foundActive := false
	for _, item := range body.History {
		switch item.ChatID {
		case "active-chat":
			foundActive = true
			if !item.Active || item.Running || item.Status != "ready" {
				t.Fatalf("active idle summary has wrong turn fields: %+v", item)
			}
			if strings.TrimSpace(item.CreatedAt) == "" {
				t.Fatalf("active summary missing createdAt: %+v", item)
			}
		case "archived-chat":
			if item.Running || item.Status != "saved" {
				t.Fatalf("saved summary has wrong live fields: %+v", item)
			}
		}
	}
	if !foundActive {
		t.Fatalf("active chat not found: %+v", body.History)
	}
}

// TestChatHistoryItemEndpointReturnsSavedConversation verifies the behavior covered by chat
// history item endpoint returns saved conversation.
func TestChatHistoryItemEndpointReturnsSavedConversation(t *testing.T) {
	dir := t.TempDir()
	sessionDir := testWebUISessionDir(t, dir)
	if err := os.MkdirAll(sessionDir, 0o755); err != nil {
		t.Fatalf("mkdir sessions: %v", err)
	}
	sessionPath := filepath.Join(sessionDir, "chat.jsonl")
	raw := strings.Join([]string{
		`{"type":"session_meta","session_id":"session-secret"}`,
		`{"type":"message","message":{"role":"user","blocks":[{"type":"text","text":"Build a project dashboard"}]}}`,
		`{"type":"message","message":{"role":"assistant","blocks":[{"type":"text","text":"ok"}]}}`,
		`{"type":"message","message":{"role":"tool","blocks":[{"type":"tool_result","tool_use_id":"t1","tool_name":"bash","output":"hidden"}]}}`,
		`{"type":"message","message":{"role":"user","blocks":[{"type":"text","text":"Add a review panel"}]}}`,
		"",
	}, "\n")
	if err := os.WriteFile(sessionPath, []byte(raw), 0o644); err != nil {
		t.Fatalf("write session: %v", err)
	}
	handler := NewHandler(Config{Submit: noopSubmit, CWD: dir})
	req := httptest.NewRequest(http.MethodGet, "/api/chat-history/chat", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var body chatConversationResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode chat conversation: %v", err)
	}
	if body.ChatID != "chat" || body.Title != "Build a project dashboard" {
		t.Fatalf("unexpected conversation metadata: %+v", body)
	}
	if len(body.Messages) != 3 {
		t.Fatalf("messages len = %d, want 3: %+v", len(body.Messages), body.Messages)
	}
	if body.Messages[0].Role != "user" || body.Messages[0].Text != "Build a project dashboard" {
		t.Fatalf("unexpected first message: %+v", body.Messages[0])
	}
	if body.Messages[1].Role != "assistant" || body.Messages[1].Text != "ok" {
		t.Fatalf("unexpected second message: %+v", body.Messages[1])
	}
	if body.Messages[2].Text != "Add a review panel" {
		t.Fatalf("unexpected third message: %+v", body.Messages[2])
	}
}

// TestChatHistoryItemEndpointLoadsMergedRotatedFamily verifies the behavior covered by chat
// history item endpoint loads merged rotated family.
func TestChatHistoryItemEndpointLoadsMergedRotatedFamily(t *testing.T) {
	dir := t.TempDir()
	store, err := sessionpkg.FromCwd(dir)
	if err != nil {
		t.Fatalf("session store: %v", err)
	}
	base := sessionpkg.New().WithWorkspaceRoot(dir)
	base.SessionID = "chat-rotated"
	base.CreatedAtMS = 1000
	base.UpdatedAtMS = 3000
	handle := store.CreateHandle(base.SessionID)

	rotated := sessionpkg.New().WithWorkspaceRoot(dir)
	rotated.SessionID = base.SessionID
	rotated.CreatedAtMS = base.CreatedAtMS
	rotated.UpdatedAtMS = 2000
	rotated.Messages = []types.ConversationMessage{
		types.NewUserText("A from rotated"),
		types.NewUserText("B shared"),
	}
	rotatedPath := strings.TrimSuffix(handle.Path, filepath.Ext(handle.Path)) + ".rot-1778559248735.jsonl"
	if err := rotated.SaveToPath(rotatedPath); err != nil {
		t.Fatalf("save rotated session: %v", err)
	}

	active := sessionpkg.New().WithWorkspaceRoot(dir)
	active.SessionID = base.SessionID
	active.CreatedAtMS = base.CreatedAtMS
	active.UpdatedAtMS = base.UpdatedAtMS
	active.Messages = []types.ConversationMessage{
		types.NewUserText("B shared"),
		types.NewAssistant([]types.ContentBlock{types.NewTextBlock("C from active")}),
	}
	if err := active.SaveToPath(handle.Path); err != nil {
		t.Fatalf("save active session: %v", err)
	}

	handler := NewHandler(Config{Submit: noopSubmit, CWD: dir})
	req := httptest.NewRequest(http.MethodGet, "/api/chat-history/chat-rotated.rot-1778559248735?workspaceRoot="+url.QueryEscape(dir), nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var body chatConversationResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode chat conversation: %v", err)
	}
	if body.ChatID != "chat-rotated" {
		t.Fatalf("chat id = %q, want logical family id", body.ChatID)
	}
	if body.SessionGroupID != "chat-rotated" {
		t.Fatalf("session group id = %q, want logical family id", body.SessionGroupID)
	}
	got := make([]string, 0, len(body.Messages))
	for _, message := range body.Messages {
		got = append(got, message.Text)
	}
	if strings.Join(got, "|") != "A from rotated|B shared|C from active" {
		t.Fatalf("messages = %v, want merged rotated family", got)
	}
}

// TestChatHistoryItemEndpointArchivesSavedConversation verifies the behavior covered by chat
// history item endpoint archives saved conversation.
func TestChatHistoryItemEndpointArchivesSavedConversation(t *testing.T) {
	dir := t.TempDir()
	sessionDir := testWebUISessionDir(t, dir)
	if err := os.MkdirAll(sessionDir, 0o755); err != nil {
		t.Fatalf("mkdir sessions: %v", err)
	}
	sessionPath := filepath.Join(sessionDir, "chat.jsonl")
	raw := strings.Join([]string{
		`{"type":"message","message":{"role":"user","blocks":[{"type":"text","text":"Remove this chat"}]}}`,
		"",
	}, "\n")
	if err := os.WriteFile(sessionPath, []byte(raw), 0o644); err != nil {
		t.Fatalf("write session: %v", err)
	}
	todoPath, err := sessionpkg.TodoStorePath(dir, "chat", "")
	if err != nil {
		t.Fatalf("todo path: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(todoPath), 0o755); err != nil {
		t.Fatalf("mkdir todos: %v", err)
	}
	if err := os.WriteFile(todoPath, []byte(`[]`), 0o644); err != nil {
		t.Fatalf("write todo store: %v", err)
	}

	handler := NewHandler(Config{Submit: noopSubmit, CWD: dir})
	req := httptest.NewRequest(http.MethodDelete, "/api/chat-history/chat", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var body chatHistoryMutationResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode delete response: %v", err)
	}
	if body.Removed != 1 {
		t.Fatalf("removed = %d, want 1", body.Removed)
	}
	if body.Archived != 1 {
		t.Fatalf("archived = %d, want 1", body.Archived)
	}
	if _, err := os.Stat(sessionPath); !os.IsNotExist(err) {
		t.Fatalf("session file should be hidden from active history, stat err=%v", err)
	}
	archivePath := filepath.Join(dir, ".tastecode", "archive", "sessions", filepath.Base(sessionDir), "chat.jsonl")
	if _, err := os.Stat(archivePath); err != nil {
		t.Fatalf("archived session file should exist, stat err=%v", err)
	}
	if _, err := os.Stat(todoPath); err != nil {
		t.Fatalf("todo store should stay available, stat err=%v", err)
	}
}

// TestChatHistoryItemEndpointArchivesSavedConversationWithPostAction verifies the behavior
// covered by chat history item endpoint archives saved conversation with post action.
func TestChatHistoryItemEndpointArchivesSavedConversationWithPostAction(t *testing.T) {
	dir := t.TempDir()
	sessionDir := testWebUISessionDir(t, dir)
	if err := os.MkdirAll(sessionDir, 0o755); err != nil {
		t.Fatalf("mkdir sessions: %v", err)
	}
	sessionPath := filepath.Join(sessionDir, "chat.jsonl")
	raw := `{"type":"message","message":{"role":"user","blocks":[{"type":"text","text":"Remove this chat"}]}}` + "\n"
	if err := os.WriteFile(sessionPath, []byte(raw), 0o644); err != nil {
		t.Fatalf("write session: %v", err)
	}

	handler := NewHandler(Config{Submit: noopSubmit, CWD: dir})
	req := httptest.NewRequest(http.MethodPost, "/api/chat-history/chat", strings.NewReader(`{"action":"archive"}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var body chatHistoryMutationResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode delete response: %v", err)
	}
	if body.Removed != 1 {
		t.Fatalf("removed = %d, want 1", body.Removed)
	}
	if body.Archived != 1 {
		t.Fatalf("archived = %d, want 1", body.Archived)
	}
	if _, err := os.Stat(sessionPath); !os.IsNotExist(err) {
		t.Fatalf("session file should be hidden from active history, stat err=%v", err)
	}
	archivePath := filepath.Join(dir, ".tastecode", "archive", "sessions", filepath.Base(sessionDir), "chat.jsonl")
	if _, err := os.Stat(archivePath); err != nil {
		t.Fatalf("archived session file should exist, stat err=%v", err)
	}
}

// TestChatHistoryEndpointArchivesProjectHistory verifies the behavior covered by chat history
// endpoint archives project history.
func TestChatHistoryEndpointArchivesProjectHistory(t *testing.T) {
	dir := t.TempDir()
	sessionDir := testWebUISessionDir(t, dir)
	if err := os.MkdirAll(sessionDir, 0o755); err != nil {
		t.Fatalf("mkdir sessions: %v", err)
	}
	todoPaths := make(map[string]string)
	for _, id := range []string{"chat-a", "chat-b"} {
		path := filepath.Join(sessionDir, id+".jsonl")
		raw := `{"type":"message","message":{"role":"user","blocks":[{"type":"text","text":"` + id + `"}]}}` + "\n"
		if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
			t.Fatalf("write session %s: %v", id, err)
		}
		todoPath, err := sessionpkg.TodoStorePath(dir, id, "")
		if err != nil {
			t.Fatalf("todo path %s: %v", id, err)
		}
		if err := os.MkdirAll(filepath.Dir(todoPath), 0o755); err != nil {
			t.Fatalf("mkdir todos %s: %v", id, err)
		}
		if err := os.WriteFile(todoPath, []byte(`[]`), 0o644); err != nil {
			t.Fatalf("write todo store %s: %v", id, err)
		}
		todoPaths[id] = todoPath
	}

	handler := NewHandler(Config{Submit: noopSubmit, CWD: dir})
	req := httptest.NewRequest(http.MethodDelete, "/api/chat-history", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var body chatHistoryMutationResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode clear response: %v", err)
	}
	if body.Removed != 2 {
		t.Fatalf("removed = %d, want 2", body.Removed)
	}
	if body.Archived != 2 {
		t.Fatalf("archived = %d, want 2", body.Archived)
	}
	matches, err := filepath.Glob(filepath.Join(sessionDir, "*.jsonl"))
	if err != nil {
		t.Fatalf("glob sessions: %v", err)
	}
	if len(matches) != 0 {
		t.Fatalf("session files should be hidden from active history: %v", matches)
	}
	for id, todoPath := range todoPaths {
		if _, err := os.Stat(todoPath); err != nil {
			t.Fatalf("todo store %s should stay available, stat err=%v", id, err)
		}
		archivePath := filepath.Join(dir, ".tastecode", "archive", "sessions", filepath.Base(sessionDir), id+".jsonl")
		if _, err := os.Stat(archivePath); err != nil {
			t.Fatalf("archived session %s should exist, stat err=%v", id, err)
		}
	}
}

// TestChatHistoryEndpointArchivesProjectHistoryWithPostAction verifies the behavior covered by
// chat history endpoint archives project history with post action.
func TestChatHistoryEndpointArchivesProjectHistoryWithPostAction(t *testing.T) {
	dir := t.TempDir()
	sessionDir := testWebUISessionDir(t, dir)
	if err := os.MkdirAll(sessionDir, 0o755); err != nil {
		t.Fatalf("mkdir sessions: %v", err)
	}
	for _, id := range []string{"chat-a", "chat-b"} {
		path := filepath.Join(sessionDir, id+".jsonl")
		raw := `{"type":"message","message":{"role":"user","blocks":[{"type":"text","text":"` + id + `"}]}}` + "\n"
		if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
			t.Fatalf("write session %s: %v", id, err)
		}
	}

	handler := NewHandler(Config{Submit: noopSubmit, CWD: dir})
	req := httptest.NewRequest(http.MethodPost, "/api/chat-history", strings.NewReader(`{"action":"archive"}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var body chatHistoryMutationResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode clear response: %v", err)
	}
	if body.Removed != 2 {
		t.Fatalf("removed = %d, want 2", body.Removed)
	}
	if body.Archived != 2 {
		t.Fatalf("archived = %d, want 2", body.Archived)
	}
	matches, err := filepath.Glob(filepath.Join(sessionDir, "*.jsonl"))
	if err != nil {
		t.Fatalf("glob sessions: %v", err)
	}
	if len(matches) != 0 {
		t.Fatalf("session files should be hidden from active history: %v", matches)
	}
	for _, id := range []string{"chat-a", "chat-b"} {
		archivePath := filepath.Join(dir, ".tastecode", "archive", "sessions", filepath.Base(sessionDir), id+".jsonl")
		if _, err := os.Stat(archivePath); err != nil {
			t.Fatalf("archived session %s should exist, stat err=%v", id, err)
		}
	}
}

// TestGitEndpointsReturnStatusCheckoutAndReviewComments verifies the behavior covered by git
// endpoints return status checkout and review comments.
func TestGitEndpointsReturnStatusCheckoutAndReviewComments(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not available")
	}
	dir := t.TempDir()
	runTestGit(t, dir, "init", "-b", "main")
	runTestGit(t, dir, "config", "user.email", "tastecode@example.com")
	runTestGit(t, dir, "config", "user.name", "TasteCode")
	if err := os.WriteFile(filepath.Join(dir, "main.txt"), []byte("hello\n"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}
	runTestGit(t, dir, "add", "main.txt")
	runTestGit(t, dir, "commit", "-m", "initial")
	runTestGit(t, dir, "switch", "-c", "feature/git-ui")
	if err := os.WriteFile(filepath.Join(dir, "main.txt"), []byte("hello\nworld\n"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	handler := NewHandler(Config{Submit: noopSubmit, CWD: dir})
	req := httptest.NewRequest(http.MethodGet, "/api/git/status", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status code = %d: %s", rec.Code, rec.Body.String())
	}
	var status gitStatusResponse
	if err := json.NewDecoder(rec.Body).Decode(&status); err != nil {
		t.Fatalf("decode git status: %v", err)
	}
	if status.CurrentBranch != "feature/git-ui" || !status.Dirty || status.ChangedFiles != 1 || status.Added != 1 {
		t.Fatalf("unexpected git status: %+v", status)
	}
	if len(status.Branches) < 2 {
		t.Fatalf("expected main and feature branches: %+v", status.Branches)
	}

	commentReq := httptest.NewRequest(http.MethodPost, "/api/git/comments", strings.NewReader(`{"file":"main.txt","line":2,"body":"Check this change","author":"reviewer"}`))
	commentRec := httptest.NewRecorder()
	handler.ServeHTTP(commentRec, commentReq)
	if commentRec.Code != http.StatusCreated {
		t.Fatalf("comment status = %d: %s", commentRec.Code, commentRec.Body.String())
	}
	var commentBody struct {
		Comments []gitReviewComment `json:"comments"`
	}
	if err := json.NewDecoder(commentRec.Body).Decode(&commentBody); err != nil {
		t.Fatalf("decode comment response: %v", err)
	}
	if len(commentBody.Comments) != 1 || commentBody.Comments[0].File != "main.txt" || commentBody.Comments[0].Line != 2 {
		t.Fatalf("unexpected comments: %+v", commentBody.Comments)
	}

	checkoutReq := httptest.NewRequest(http.MethodPost, "/api/git/checkout", strings.NewReader(`{"branch":"main"}`))
	checkoutRec := httptest.NewRecorder()
	handler.ServeHTTP(checkoutRec, checkoutReq)
	if checkoutRec.Code != http.StatusOK {
		t.Fatalf("checkout status = %d: %s", checkoutRec.Code, checkoutRec.Body.String())
	}
	var checkoutStatus gitStatusResponse
	if err := json.NewDecoder(checkoutRec.Body).Decode(&checkoutStatus); err != nil {
		t.Fatalf("decode checkout status: %v", err)
	}
	if checkoutStatus.CurrentBranch != "main" {
		t.Fatalf("current branch = %q, want main: %+v", checkoutStatus.CurrentBranch, checkoutStatus)
	}
	if len(checkoutStatus.ReviewComments) != 1 {
		t.Fatalf("review comments should persist: %+v", checkoutStatus.ReviewComments)
	}
}

// TestGitApplyPatchEndpointCanUndoAndReapplyTurnPatch verifies the behavior covered by git
// apply patch endpoint can undo and reapply turn patch.
func TestGitApplyPatchEndpointCanUndoAndReapplyTurnPatch(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not available")
	}
	dir := t.TempDir()
	runTestGit(t, dir, "init", "-b", "main")
	runTestGit(t, dir, "config", "user.email", "tastecode@example.com")
	runTestGit(t, dir, "config", "user.name", "TasteCode")
	path := filepath.Join(dir, "main.txt")
	if err := os.WriteFile(path, []byte("hello\n"), 0o644); err != nil {
		t.Fatalf("write initial file: %v", err)
	}
	runTestGit(t, dir, "add", "main.txt")
	runTestGit(t, dir, "commit", "-m", "initial")
	if err := os.WriteFile(path, []byte("hello\nworld\n"), 0o644); err != nil {
		t.Fatalf("write changed file: %v", err)
	}
	patch := runTestGitOutput(t, dir, "diff", "--no-ext-diff", "HEAD", "--")
	if strings.TrimSpace(patch) == "" {
		t.Fatal("expected non-empty git diff")
	}

	handler := NewHandler(Config{Submit: noopSubmit, CWD: dir})
	undoBody, err := json.Marshal(gitApplyPatchRequest{Patch: patch, Reverse: true})
	if err != nil {
		t.Fatalf("marshal undo body: %v", err)
	}
	undoReq := httptest.NewRequest(http.MethodPost, "/api/git/apply-patch", bytes.NewReader(undoBody))
	undoRec := httptest.NewRecorder()
	handler.ServeHTTP(undoRec, undoReq)
	if undoRec.Code != http.StatusOK {
		t.Fatalf("undo status = %d: %s", undoRec.Code, undoRec.Body.String())
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "hello\n" {
		t.Fatalf("file after undo = %q err=%v", data, err)
	}
	var undoResp gitActionResponse
	if err := json.NewDecoder(undoRec.Body).Decode(&undoResp); err != nil {
		t.Fatalf("decode undo response: %v", err)
	}
	if undoResp.Action != "undo_turn" || undoResp.Status.Dirty {
		t.Fatalf("unexpected undo response: %+v", undoResp)
	}

	reapplyBody, err := json.Marshal(gitApplyPatchRequest{Patch: patch})
	if err != nil {
		t.Fatalf("marshal reapply body: %v", err)
	}
	reapplyReq := httptest.NewRequest(http.MethodPost, "/api/git/apply-patch", bytes.NewReader(reapplyBody))
	reapplyRec := httptest.NewRecorder()
	handler.ServeHTTP(reapplyRec, reapplyReq)
	if reapplyRec.Code != http.StatusOK {
		t.Fatalf("reapply status = %d: %s", reapplyRec.Code, reapplyRec.Body.String())
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "hello\nworld\n" {
		t.Fatalf("file after reapply = %q err=%v", data, err)
	}
	var reapplyResp gitActionResponse
	if err := json.NewDecoder(reapplyRec.Body).Decode(&reapplyResp); err != nil {
		t.Fatalf("decode reapply response: %v", err)
	}
	if reapplyResp.Action != "reapply_turn" || !reapplyResp.Status.Dirty || reapplyResp.Status.Added != 1 {
		t.Fatalf("unexpected reapply response: %+v", reapplyResp)
	}
}

// TestGitCheckoutRemoteBranchCreatesTrackingBranch verifies the behavior covered by git
// checkout remote branch creates tracking branch.
func TestGitCheckoutRemoteBranchCreatesTrackingBranch(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not available")
	}
	dir := t.TempDir()
	remote := filepath.Join(t.TempDir(), "origin.git")
	runTestGit(t, dir, "init", "-b", "main")
	runTestGit(t, dir, "config", "user.email", "tastecode@example.com")
	runTestGit(t, dir, "config", "user.name", "TasteCode")
	if err := os.WriteFile(filepath.Join(dir, "main.txt"), []byte("hello\n"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}
	runTestGit(t, dir, "add", "main.txt")
	runTestGit(t, dir, "commit", "-m", "initial")
	runTestGit(t, filepath.Dir(remote), "init", "--bare", filepath.Base(remote))
	runTestGit(t, dir, "remote", "add", "origin", remote)
	runTestGit(t, dir, "push", "-u", "origin", "main")
	runTestGit(t, dir, "switch", "-c", "github")
	if err := os.WriteFile(filepath.Join(dir, "github.txt"), []byte("branch\n"), 0o644); err != nil {
		t.Fatalf("write branch file: %v", err)
	}
	runTestGit(t, dir, "add", "github.txt")
	runTestGit(t, dir, "commit", "-m", "github branch")
	runTestGit(t, dir, "push", "-u", "origin", "github")
	runTestGit(t, dir, "switch", "main")
	runTestGit(t, dir, "branch", "-D", "github")
	runTestGit(t, dir, "fetch", "origin")

	handler := NewHandler(Config{Submit: noopSubmit, CWD: dir})
	req := httptest.NewRequest(http.MethodPost, "/api/git/checkout", strings.NewReader(`{"branch":"origin/github"}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("checkout status = %d: %s", rec.Code, rec.Body.String())
	}
	var status gitStatusResponse
	if err := json.NewDecoder(rec.Body).Decode(&status); err != nil {
		t.Fatalf("decode checkout status: %v", err)
	}
	if status.CurrentBranch != "github" || status.Upstream != "origin/github" {
		t.Fatalf("unexpected remote checkout status: %+v", status)
	}
}

// TestHandleDiffUsesDefaultBranchBaseline verifies the behavior covered by handle diff uses
// default branch baseline.
func TestHandleDiffUsesDefaultBranchBaseline(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not available")
	}
	repo := t.TempDir()
	runTestGit(t, repo, "init", "-b", "main")
	runTestGit(t, repo, "config", "user.email", "test@example.com")
	runTestGit(t, repo, "config", "user.name", "Test User")
	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("base\n"), 0o644); err != nil {
		t.Fatalf("write README.md: %v", err)
	}
	runTestGit(t, repo, "add", "README.md")
	runTestGit(t, repo, "commit", "-m", "base")
	runTestGit(t, repo, "checkout", "-b", "feature")
	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("base\nfeature\n"), 0o644); err != nil {
		t.Fatalf("write README.md: %v", err)
	}
	runTestGit(t, repo, "add", "README.md")
	runTestGit(t, repo, "commit", "-m", "feature")
	specPath := filepath.Join(repo, "docs", "AutoByTaste", "specs", "demo-design.md")
	if err := os.MkdirAll(filepath.Dir(specPath), 0o755); err != nil {
		t.Fatalf("mkdir spec dir: %v", err)
	}
	if err := os.WriteFile(specPath, []byte("spec\n"), 0o644); err != nil {
		t.Fatalf("write spec: %v", err)
	}
	runTestGit(t, repo, "add", "docs/AutoByTaste/specs/demo-design.md")
	runTestGit(t, repo, "commit", "-m", "AutoByTaste spec")

	handler := NewHandler(Config{Submit: noopSubmit, CWD: repo})
	req := httptest.NewRequest(http.MethodGet, "/api/diff", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var resp diffResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !resp.HasChanges {
		t.Fatalf("HasChanges = false, body = %s", rec.Body.String())
	}
	if !strings.Contains(resp.Diff, "docs/AutoByTaste/specs/demo-design.md") {
		t.Fatalf("diff should include committed spec change, got:\n%s", resp.Diff)
	}
}

// TestTerminalEndpointCreatesAndRunsCommand verifies the behavior covered by terminal endpoint
// creates and runs command.
func TestTerminalEndpointCreatesAndRunsCommand(t *testing.T) {
	dir := t.TempDir()
	handler := NewHandler(Config{Submit: noopSubmit, CWD: dir})
	createReq := httptest.NewRequest(http.MethodPost, "/api/terminals", strings.NewReader(`{"name":"Build"}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, createReq)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status = %d: %s", rec.Code, rec.Body.String())
	}
	var terminal terminalDTO
	if err := json.NewDecoder(rec.Body).Decode(&terminal); err != nil {
		t.Fatalf("decode terminal: %v", err)
	}
	runReq := httptest.NewRequest(http.MethodPost, "/api/terminals/"+terminal.ID+"/run", strings.NewReader(`{"command":"printf hello"}`))
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, runReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("run status = %d: %s", rec.Code, rec.Body.String())
	}
	var event terminalEventDTO
	if err := json.NewDecoder(rec.Body).Decode(&event); err != nil {
		t.Fatalf("decode terminal event: %v", err)
	}
	if event.ExitCode != 0 || event.Output != "hello" {
		t.Fatalf("unexpected terminal event: %+v", event)
	}
}

// TestRunTerminalCommandWaitsForCompletionUnlessContextCancelled verifies the behavior covered
// by run terminal command waits for completion unless context cancelled.
func TestRunTerminalCommandWaitsForCompletionUnlessContextCancelled(t *testing.T) {
	ctx := context.Background()
	started := time.Now()
	event := runTerminalCommand(ctx, t.TempDir(), `python3 -c 'import time; time.sleep(0.05); print("build-complete", end="")'`)
	if event.ExitCode != 0 || event.Output != "build-complete" || event.Error != "" {
		t.Fatalf("terminal command should complete naturally, got %+v", event)
	}
	if time.Since(started) < 40*time.Millisecond {
		t.Fatalf("terminal command returned before process completed: %s", time.Since(started))
	}

	cancelCtx, cancel := context.WithCancel(context.Background())
	cancel()
	cancelled := runTerminalCommand(cancelCtx, t.TempDir(), `python3 -c 'import time; time.sleep(5)'`)
	if cancelled.ExitCode != 130 || !strings.Contains(cancelled.Error, "cancelled") {
		t.Fatalf("cancelled terminal command = %+v, want exit 130 cancellation", cancelled)
	}
}

// TestTerminalWebSocketStreamsPTY verifies the behavior covered by terminal web socket streams pty.
func TestTerminalWebSocketStreamsPTY(t *testing.T) {
	shell := "/bin/bash"
	if _, err := os.Stat(shell); err != nil {
		shell = "/bin/zsh"
		if _, err := os.Stat(shell); err != nil {
			t.Skip("no supported shell available for PTY test")
		}
	}
	t.Setenv("SHELL", shell)

	dir := t.TempDir()
	handler := NewHandler(Config{Submit: noopSubmit, CWD: dir})
	server := httptest.NewServer(handler)
	defer server.Close()

	createReq := httptest.NewRequest(http.MethodPost, "/api/terminals", strings.NewReader(`{"name":"PTY"}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, createReq)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status = %d: %s", rec.Code, rec.Body.String())
	}
	var terminal terminalDTO
	if err := json.NewDecoder(rec.Body).Decode(&terminal); err != nil {
		t.Fatalf("decode terminal: %v", err)
	}

	wsURL := "ws" + strings.TrimPrefix(server.URL, "http") + "/api/terminals/" + terminal.ID + "/ws"
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial terminal websocket: %v", err)
	}
	defer conn.Close()

	if err := conn.WriteJSON(terminalWSMessage{Type: "input", Data: "printf tc-ws-ok\\nexit\\n"}); err != nil {
		t.Fatalf("write terminal input: %v", err)
	}
	deadline := time.Now().Add(5 * time.Second)
	var lastErr error
	for time.Now().Before(deadline) {
		_ = conn.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
		var msg terminalWSMessage
		if err := conn.ReadJSON(&msg); err != nil {
			lastErr = err
			continue
		}
		if msg.Type == "output" && strings.Contains(msg.Data, "tc-ws-ok") {
			return
		}
	}
	t.Fatalf("terminal websocket did not stream command output, last error: %v", lastErr)
}

// TestTerminalEnvironmentForcesColor verifies the behavior covered by terminal environment
// forces color.
func TestTerminalEnvironmentForcesColor(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	t.Setenv("TERM", "dumb")
	t.Setenv("COLORTERM", "")
	t.Setenv("CLICOLOR", "0")

	env := terminalEnvMap(terminalEnvironment("/tmp/project"))
	if _, ok := env["NO_COLOR"]; ok {
		t.Fatalf("terminal environment should strip NO_COLOR: %+v", env)
	}
	for key, want := range map[string]string{
		"TERM":            "xterm-256color",
		"COLORTERM":       "truecolor",
		"CLICOLOR":        "1",
		"CLICOLOR_FORCE":  "1",
		"FORCE_COLOR":     "1",
		"TASTECODE_COLOR": "1",
		"PWD":             "/tmp/project",
	} {
		if got := env[key]; got != want {
			t.Fatalf("%s = %q, want %q", key, got, want)
		}
	}
}

// terminalEnvMap implements the terminal env map operation.
func terminalEnvMap(env []string) map[string]string {
	out := make(map[string]string, len(env))
	for _, item := range env {
		key, value, ok := strings.Cut(item, "=")
		if ok {
			out[key] = value
		}
	}
	return out
}

// runTestGit implements the run test git operation.
func runTestGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	_ = runTestGitOutput(t, dir, args...)
}

// runTestGitOutput implements the run test git output operation.
func runTestGitOutput(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s failed: %v\n%s", strings.Join(args, " "), err, output)
	}
	return string(output)
}

// TestTurnEndpointStreamsRuntimeEvents verifies the behavior covered by turn endpoint streams
// runtime events.
func TestTurnEndpointStreamsRuntimeEvents(t *testing.T) {
	handler := NewHandler(Config{
		Submit: func(ctx context.Context, input string, emit tui.BubbleREPLEmit) (tui.BubbleREPLSubmitResult, error) {
			if input != "hello" {
				t.Fatalf("input = %q, want hello", input)
			}
			emit(tui.BubbleREPLStreamEvent{Reasoning: "compare local response shape"})
			emit(tui.BubbleREPLStreamEvent{Text: "hi"})
			emit(tui.BubbleREPLStreamEvent{Tool: &tui.BubbleREPLToolBlock{
				ToolUseID: "tool-1",
				Name:      "read_file",
				Input:     `{"path":"main.go"}`,
				Running:   true,
			}})
			emit(tui.BubbleREPLStreamEvent{Tool: &tui.BubbleREPLToolBlock{
				ToolUseID: "tool-1",
				Name:      "read_file",
				Output:    "package main",
			}})
			emit(tui.BubbleREPLStreamEvent{ContextWindow: &tui.BubbleREPLContextWindow{Used: 10, Max: 100}})
			return tui.BubbleREPLSubmitResult{
				ContextWindow: tui.BubbleREPLContextWindow{Used: 12, Max: 100},
			}, nil
		},
	})

	req := httptest.NewRequest(http.MethodPost, "/api/turn", bytes.NewBufferString(`{"input":"hello"}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}

	var events []streamEvent
	if err := scanNDJSON(strings.NewReader(rec.Body.String()), func(event streamEvent) error {
		events = append(events, event)
		return nil
	}); err != nil {
		t.Fatalf("scan stream: %v", err)
	}
	if len(events) < 5 {
		t.Fatalf("expected streamed events, got %d: %#v", len(events), events)
	}
	if events[0].Type != "start" {
		t.Fatalf("first event = %q, want start", events[0].Type)
	}
	if !hasEvent(events, "reasoning") || !hasEvent(events, "text") || !hasEvent(events, "tool") || !hasEvent(events, "context") || !hasEvent(events, "done") {
		t.Fatalf("missing expected events: %#v", events)
	}
}

// TestTurnEndpointPassesModelRouteToChatSubmit verifies the behavior covered by turn endpoint
// passes model route to chat submit.
func TestTurnEndpointPassesModelRouteToChatSubmit(t *testing.T) {
	var gotChatID string
	var gotWorkspace string
	var gotInput string
	var gotRoute ChatModelRoute
	handler := NewHandler(Config{
		SubmitChat: func(ctx context.Context, chatID string, workspaceRoot string, input string, route ChatModelRoute, attachments []ChatAttachment, steerPrompt string, emit tui.BubbleREPLEmit) (tui.BubbleREPLSubmitResult, error) {
			gotChatID = chatID
			gotWorkspace = workspaceRoot
			gotInput = input
			gotRoute = route
			emit(tui.BubbleREPLStreamEvent{Text: "ok"})
			return tui.BubbleREPLSubmitResult{Output: "ok"}, nil
		},
	})

	body := `{"input":"hello","chatId":"chat-123","workspaceRoot":"/repo","modelRoute":{"providerId":"local","providerLabel":"LM Studio","model":"qwen3","baseUrl":"http://localhost:1234/v1","modelProfileId":"profile-local"}}`
	req := httptest.NewRequest(http.MethodPost, "/api/turn", bytes.NewBufferString(body))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if gotChatID != "chat-123" || gotWorkspace != "/repo" || gotInput != "hello" {
		t.Fatalf("unexpected submit args: chat=%q workspace=%q input=%q", gotChatID, gotWorkspace, gotInput)
	}
	want := ChatModelRoute{ProviderID: "local", ProviderLabel: "LM Studio", Model: "qwen3", BaseURL: "http://localhost:1234/v1", ModelProfileID: "profile-local"}
	if gotRoute != want {
		t.Fatalf("route = %+v, want %+v", gotRoute, want)
	}
}

// TestTurnEndpointPassesAttachmentsToChatSubmit verifies the behavior covered by turn endpoint
// passes attachments to chat submit.
func TestTurnEndpointPassesAttachmentsToChatSubmit(t *testing.T) {
	var gotAttachments []ChatAttachment
	handler := NewHandler(Config{
		SubmitChat: func(ctx context.Context, chatID string, workspaceRoot string, input string, route ChatModelRoute, attachments []ChatAttachment, steerPrompt string, emit tui.BubbleREPLEmit) (tui.BubbleREPLSubmitResult, error) {
			gotAttachments = attachments
			emit(tui.BubbleREPLStreamEvent{Text: "ok"})
			return tui.BubbleREPLSubmitResult{Output: "ok"}, nil
		},
	})

	body := `{"input":"hello","chatId":"chat-123","attachments":[{"type":"plugin","id":"office","name":"Office","version":"1.2.3","kind":"mcp","description":"Docs","enabled":true},{"type":"file","path":"/repo/a.txt","name":"a.txt"}]}`
	req := httptest.NewRequest(http.MethodPost, "/api/turn", bytes.NewBufferString(body))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if len(gotAttachments) != 2 {
		t.Fatalf("attachments = %#v", gotAttachments)
	}
	if gotAttachments[0].Type != "plugin" || gotAttachments[0].ID != "office" || gotAttachments[0].Name != "Office" || !gotAttachments[0].Enabled {
		t.Fatalf("plugin attachment = %#v", gotAttachments[0])
	}
	if gotAttachments[1].Type != "file" || gotAttachments[1].Path != "/repo/a.txt" {
		t.Fatalf("file attachment = %#v", gotAttachments[1])
	}
}

func TestTurnEndpointPassesTurnEconomyModeToChatSubmit(t *testing.T) {
	var gotMode string
	handler := NewHandler(Config{
		SubmitChat: func(ctx context.Context, chatID string, workspaceRoot string, input string, route ChatModelRoute, attachments []ChatAttachment, steerPrompt string, emit tui.BubbleREPLEmit) (tui.BubbleREPLSubmitResult, error) {
			gotMode = TurnEconomyModeFromContext(ctx)
			emit(tui.BubbleREPLStreamEvent{Text: "ok"})
			return tui.BubbleREPLSubmitResult{Output: "ok"}, nil
		},
	})

	req := httptest.NewRequest(http.MethodPost, "/api/turn", bytes.NewBufferString(`{"input":"hello","turnEconomyMode":"aggressive"}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if gotMode != "aggressive" {
		t.Fatalf("turn economy mode = %q, want aggressive", gotMode)
	}
}

// TestTurnEventHubLastSeqTracksPublishedEvents verifies the behavior covered by turn event hub
// last seq tracks published events.
func TestTurnEventHubLastSeqTracksPublishedEvents(t *testing.T) {
	hub := newTurnEventHub()
	if got := hub.LastSeq(); got != 0 {
		t.Fatalf("initial LastSeq = %d, want 0", got)
	}
	hub.Publish(streamEvent{Type: "start"})
	hub.Publish(streamEvent{Type: "text", Text: "hello"})
	if got := hub.LastSeq(); got != 2 {
		t.Fatalf("LastSeq = %d, want 2", got)
	}
	events, unsubscribe := hub.Subscribe(1)
	defer unsubscribe()
	event := <-events
	if event.Seq != 2 || event.Type != "text" {
		t.Fatalf("replayed event = %+v", event)
	}
}

// TestChatMessagesFromSessionPreservesPluginAttachments verifies the behavior covered by chat
// messages from session preserves plugin attachments.
func TestChatMessagesFromSessionPreservesPluginAttachments(t *testing.T) {
	sess := sessionpkg.New()
	sess.Messages = []types.ConversationMessage{
		{
			Role: types.MessageRoleUser,
			Blocks: []types.ContentBlock{
				types.NewTextBlock("use this plugin"),
				{Type: "plugin", ID: "office", Name: "Office", Version: "1.2.3", Kind: "mcp", Description: "Docs", Enabled: true},
			},
		},
	}

	messages := chatMessagesFromSession(sess)
	if len(messages) != 1 {
		t.Fatalf("messages = %#v", messages)
	}
	if messages[0].Text != "use this plugin" || len(messages[0].Attachments) != 1 {
		t.Fatalf("hydrated message = %#v", messages[0])
	}
	plugin := messages[0].Attachments[0]
	if plugin.Type != "plugin" || plugin.ID != "office" || plugin.Name != "Office" || plugin.Version != "1.2.3" || !plugin.Enabled {
		t.Fatalf("plugin attachment = %#v", plugin)
	}
}

// TestChatMessagesFromSessionPreservesReasoningAndToolElements verifies hydrated chat display
// keeps vLLM reasoning-parser and tool-call-parser output structured for Flutter.
func TestChatMessagesFromSessionPreservesReasoningAndToolElements(t *testing.T) {
	sess := sessionpkg.New()
	sess.Model = "vllm/qwen3"
	sess.Messages = []types.ConversationMessage{
		types.NewAssistant([]types.ContentBlock{
			types.NewReasoningBlock("I will inspect the file first."),
			types.NewTextBlock("I will read README."),
			types.NewToolUseBlock("tool-1", "read_file", `{"path":"README.md"}`),
			types.NewTextBlock("README is clear."),
		}),
	}

	messages := chatMessagesFromSession(sess)
	if len(messages) != 1 {
		t.Fatalf("messages = %#v", messages)
	}
	message := messages[0]
	if message.Text != "I will read README.README is clear." {
		t.Fatalf("text = %q", message.Text)
	}
	if message.Reasoning != "I will inspect the file first." {
		t.Fatalf("reasoning = %q", message.Reasoning)
	}
	if message.ConversationDisplayMode != "codex" {
		t.Fatalf("display mode = %q, want codex", message.ConversationDisplayMode)
	}
	if len(message.Tools) != 1 || message.Tools[0].Name != "read_file" || message.Tools[0].Input != `{"path":"README.md"}` {
		t.Fatalf("tools = %#v", message.Tools)
	}
	if got := len(message.Elements); got != 4 {
		t.Fatalf("elements len = %d, want 4: %#v", got, message.Elements)
	}
	if message.Elements[0].Kind != "reasoning" || message.Elements[1].Kind != "text" || message.Elements[2].Kind != "tool" || message.Elements[3].Kind != "text" {
		t.Fatalf("element order = %#v", message.Elements)
	}
}

// TestTurnEndpointStreamsCompactionBeforeContinuationDone verifies the behavior covered by
// turn endpoint streams compaction before continuation done.
func TestTurnEndpointStreamsCompactionBeforeContinuationDone(t *testing.T) {
	handler := NewHandler(Config{
		Submit: func(ctx context.Context, input string, emit tui.BubbleREPLEmit) (tui.BubbleREPLSubmitResult, error) {
			if input != "continue" {
				t.Fatalf("input = %q, want continue", input)
			}
			emit(tui.BubbleREPLStreamEvent{Compaction: &tui.BubbleREPLCompactionEvent{
				RemovedMessageCount: 3,
				Reason:              "emergency",
				BeforeTokens:        120000,
				AfterTokens:         32000,
			}})
			emit(tui.BubbleREPLStreamEvent{Text: "I'll inspect the code now."})
			emit(tui.BubbleREPLStreamEvent{Tool: &tui.BubbleREPLToolBlock{
				ToolUseID: "tool-1",
				Name:      "read_file",
				Input:     `{"path":"/repo/main.go"}`,
				Running:   true,
			}})
			emit(tui.BubbleREPLStreamEvent{Tool: &tui.BubbleREPLToolBlock{
				ToolUseID: "tool-1",
				Name:      "read_file",
				Output:    "package main",
			}})
			emit(tui.BubbleREPLStreamEvent{Text: "Final answer after continuation."})
			return tui.BubbleREPLSubmitResult{Output: "Final answer after continuation."}, nil
		},
	})

	req := httptest.NewRequest(http.MethodPost, "/api/turn", bytes.NewBufferString(`{"input":"continue"}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}

	var events []streamEvent
	if err := scanNDJSON(strings.NewReader(rec.Body.String()), func(event streamEvent) error {
		events = append(events, event)
		return nil
	}); err != nil {
		t.Fatalf("scan stream: %v", err)
	}
	compactionIdx, toolIdx, doneIdx := -1, -1, -1
	for i, event := range events {
		switch event.Type {
		case "compaction":
			compactionIdx = i
		case "tool":
			if toolIdx == -1 {
				toolIdx = i
			}
		case "done":
			doneIdx = i
		}
	}
	if compactionIdx == -1 || toolIdx == -1 || doneIdx == -1 {
		t.Fatalf("missing compaction/tool/done events: %#v", events)
	}
	if !(compactionIdx < toolIdx && toolIdx < doneIdx) {
		t.Fatalf("event order compaction=%d tool=%d done=%d, want compaction before continuation tool before done", compactionIdx, toolIdx, doneIdx)
	}
}

// TestTurnEndpointStreamsExplicitCompactionContinuationFailure verifies the behavior covered
// by turn endpoint streams explicit compaction continuation failure.
func TestTurnEndpointStreamsExplicitCompactionContinuationFailure(t *testing.T) {
	failure := "Context was compacted, but the model stopped without continuing the task after 2 retry attempts."
	handler := NewHandler(Config{
		Submit: func(ctx context.Context, input string, emit tui.BubbleREPLEmit) (tui.BubbleREPLSubmitResult, error) {
			emit(tui.BubbleREPLStreamEvent{Compaction: &tui.BubbleREPLCompactionEvent{
				Reason:       "emergency",
				BeforeTokens: 120000,
				AfterTokens:  32000,
			}})
			return tui.BubbleREPLSubmitResult{Output: failure}, fmt.Errorf("%s", failure)
		},
	})

	req := httptest.NewRequest(http.MethodPost, "/api/turn", bytes.NewBufferString(`{"input":"continue"}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want streaming 200 with terminal error event: %s", rec.Code, rec.Body.String())
	}

	var errEvent *streamEvent
	if err := scanNDJSON(strings.NewReader(rec.Body.String()), func(event streamEvent) error {
		if event.Type == "error" {
			errEvent = &event
		}
		return nil
	}); err != nil {
		t.Fatalf("scan stream: %v", err)
	}
	if errEvent == nil {
		t.Fatalf("missing error event in stream: %s", rec.Body.String())
	}
	if !strings.Contains(errEvent.Error, "Context was compacted") || !strings.Contains(errEvent.Error, "retry attempts") {
		t.Fatalf("error event = %#v, want explicit compaction continuation diagnostic", errEvent)
	}
}

// TestTurnEndpointReturnsLatestTurnGitDiff verifies the behavior covered by turn endpoint
// returns latest turn git diff.
func TestTurnEndpointReturnsLatestTurnGitDiff(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not available")
	}
	repo := t.TempDir()
	runTestGit(t, repo, "init", "-b", "main")
	runTestGit(t, repo, "config", "user.email", "tastecode@example.com")
	runTestGit(t, repo, "config", "user.name", "TasteCode")
	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("base\n"), 0o644); err != nil {
		t.Fatalf("write base file: %v", err)
	}
	runTestGit(t, repo, "add", "README.md")
	runTestGit(t, repo, "commit", "-m", "base")

	handler := NewHandler(Config{
		CWD: repo,
		Submit: func(ctx context.Context, input string, emit tui.BubbleREPLEmit) (tui.BubbleREPLSubmitResult, error) {
			if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("base\nchanged\n"), 0o644); err != nil {
				t.Fatalf("write changed file: %v", err)
			}
			return tui.BubbleREPLSubmitResult{
				ContextWindow: tui.BubbleREPLContextWindow{Used: 12, Max: 100},
			}, nil
		},
	})

	req := httptest.NewRequest(http.MethodPost, "/api/turn", bytes.NewBufferString(`{"input":"edit"}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}

	var done *streamEvent
	if err := scanNDJSON(strings.NewReader(rec.Body.String()), func(event streamEvent) error {
		if event.Type == "done" {
			done = &event
		}
		return nil
	}); err != nil {
		t.Fatalf("scan stream: %v", err)
	}
	if done == nil || done.Result == nil || done.Result.TurnSummary == nil {
		t.Fatalf("missing done turn summary: %#v", done)
	}
	summary := done.Result.TurnSummary
	if len(summary.ChangedFiles) != 1 || summary.ChangedFiles[0].Path != "README.md" {
		t.Fatalf("changed files = %#v, want README.md", summary.ChangedFiles)
	}
	if !strings.Contains(summary.GitDiff, "diff --git a/README.md b/README.md") ||
		!strings.Contains(summary.GitDiff, "+changed") {
		t.Fatalf("turn git diff missing detail:\n%s", summary.GitDiff)
	}
}

// TestUIErrorsEndpointRecordsAppErrorInDiagnosticsArtifacts verifies the behavior covered by
// ui errors endpoint records app error in diagnostics artifacts.
func TestUIErrorsEndpointRecordsAppErrorInDiagnosticsArtifacts(t *testing.T) {
	workspaceRoot := t.TempDir()
	handler := NewHandler(Config{
		Submit:    noopSubmit,
		CWD:       workspaceRoot,
		SessionID: "session-ui-diagnostics",
	})
	req := httptest.NewRequest(http.MethodPost, "/api/ui/errors", bytes.NewBufferString(`{"kind":"flutter","message":"RenderFlex overflowed by 42 pixels","stack":"stack trace","context":"conversation"}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201: %s", rec.Code, rec.Body.String())
	}

	eventsPath := filepath.Join(workspaceRoot, ".tastecode", "diagnostics", "session-ui-diagnostics", "events.jsonl")
	data, err := os.ReadFile(eventsPath)
	if err != nil {
		t.Fatalf("read diagnostics events: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 1 {
		t.Fatalf("diagnostics event count = %d, want 1: %s", len(lines), data)
	}
	var event runtimepkg.ToolErrorDiagnosticEvent
	if err := json.Unmarshal([]byte(lines[0]), &event); err != nil {
		t.Fatalf("decode diagnostics event: %v", err)
	}
	if event.Source != "tastecode_ui.app_error" || event.ToolName != "tastecode_ui" || event.Error != "RenderFlex overflowed by 42 pixels" {
		t.Fatalf("unexpected diagnostics event: %#v", event)
	}

	issuesPath := filepath.Join(workspaceRoot, ".tastecode", "diagnostics", "session-ui-diagnostics", "issues.json")
	issuesData, err := os.ReadFile(issuesPath)
	if err != nil {
		t.Fatalf("read diagnostics issues: %v", err)
	}
	var summary runtimepkg.ToolErrorDiagnosticsSummary
	if err := json.Unmarshal(issuesData, &summary); err != nil {
		t.Fatalf("decode diagnostics issues: %v", err)
	}
	if summary.TotalEvents != 1 || summary.IssueCount != 1 || summary.Issues[0].CanonicalToolName != "tastecode_ui" {
		t.Fatalf("unexpected diagnostics summary: %#v", summary)
	}
}

// TestUIErrorsEndpointReadsAppErrorsFromDiagnosticsArtifacts verifies the behavior covered by
// ui errors endpoint reads app errors from diagnostics artifacts.
func TestUIErrorsEndpointReadsAppErrorsFromDiagnosticsArtifacts(t *testing.T) {
	workspaceRoot := t.TempDir()
	firstHandler := NewHandler(Config{
		Submit:    noopSubmit,
		CWD:       workspaceRoot,
		SessionID: "session-ui-diagnostics",
	})
	req := httptest.NewRequest(http.MethodPost, "/api/ui/errors", bytes.NewBufferString(`{"kind":"flutter","message":"setState called after dispose","stack":"stack trace","context":"sidebar"}`))
	rec := httptest.NewRecorder()
	firstHandler.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201: %s", rec.Code, rec.Body.String())
	}

	freshHandler := NewHandler(Config{
		Submit:    noopSubmit,
		CWD:       workspaceRoot,
		SessionID: "session-ui-diagnostics",
	})
	req = httptest.NewRequest(http.MethodGet, "/api/ui/errors", nil)
	rec = httptest.NewRecorder()
	freshHandler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("get status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var body uiErrorListResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode ui errors: %v", err)
	}
	if len(body.Errors) != 1 || body.Errors[0].Message != "setState called after dispose" || body.Errors[0].Context != "sidebar" {
		t.Fatalf("expected diagnostics-backed UI errors, got %+v", body.Errors)
	}
}

// TestUIErrorsEndpointStoresBoundedClientErrors verifies the behavior covered by ui errors
// endpoint stores bounded client errors.
func TestUIErrorsEndpointStoresBoundedClientErrors(t *testing.T) {
	handler := NewHandler(Config{Submit: noopSubmit, CWD: t.TempDir()})
	req := httptest.NewRequest(http.MethodPost, "/api/ui/errors", bytes.NewBufferString(`{"kind":"flutter","message":"RenderFlex overflow","stack":"stack trace","context":"conversation"}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201: %s", rec.Code, rec.Body.String())
	}
	var created uiErrorDTO
	if err := json.NewDecoder(rec.Body).Decode(&created); err != nil {
		t.Fatalf("decode created error: %v", err)
	}
	if created.ID == "" || created.Message != "RenderFlex overflow" || created.Kind != "flutter" {
		t.Fatalf("unexpected created error: %+v", created)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/ui/errors", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("get status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var body uiErrorListResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode ui errors: %v", err)
	}
	if len(body.Errors) != 1 || body.Errors[0].Message != "RenderFlex overflow" {
		t.Fatalf("unexpected ui errors: %+v", body.Errors)
	}
}

// TestTurnEndpointSummarizesAppErrorsFromDiagnosticsArtifacts verifies the behavior covered by
// turn endpoint summarizes app errors from diagnostics artifacts.
func TestTurnEndpointSummarizesAppErrorsFromDiagnosticsArtifacts(t *testing.T) {
	workspaceRoot := t.TempDir()
	firstHandler := NewHandler(Config{
		Submit:    noopSubmit,
		CWD:       workspaceRoot,
		SessionID: "session-ui-diagnostics",
	})
	reportReq := httptest.NewRequest(http.MethodPost, "/api/ui/errors", bytes.NewBufferString(`{"kind":"flutter","message":"diagnostics backed turn error","context":"conversation"}`))
	reportRec := httptest.NewRecorder()
	firstHandler.ServeHTTP(reportRec, reportReq)
	if reportRec.Code != http.StatusCreated {
		t.Fatalf("report status = %d, want 201: %s", reportRec.Code, reportRec.Body.String())
	}

	freshHandler := NewHandler(Config{
		Submit: func(ctx context.Context, input string, emit tui.BubbleREPLEmit) (tui.BubbleREPLSubmitResult, error) {
			return tui.BubbleREPLSubmitResult{}, nil
		},
		CWD:       workspaceRoot,
		SessionID: "session-ui-diagnostics",
	})
	req := httptest.NewRequest(http.MethodPost, "/api/turn", bytes.NewBufferString(`{"input":"hello"}`))
	rec := httptest.NewRecorder()
	freshHandler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("turn status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var summary *uiErrorSummaryDTO
	if err := scanNDJSON(strings.NewReader(rec.Body.String()), func(event streamEvent) error {
		if event.Type == "ui_error_summary" {
			summary = event.UIErrors
		}
		return nil
	}); err != nil {
		t.Fatalf("scan stream: %v", err)
	}
	if summary == nil || summary.Count != 1 || summary.Errors[0].Message != "diagnostics backed turn error" {
		t.Fatalf("expected diagnostics-backed turn UI error summary, got %#v", summary)
	}
}

// TestTurnEndpointDrainsUIErrorsIntoSummaryEvent verifies the behavior covered by turn
// endpoint drains ui errors into summary event.
func TestTurnEndpointDrainsUIErrorsIntoSummaryEvent(t *testing.T) {
	handler := NewHandler(Config{
		Submit: func(ctx context.Context, input string, emit tui.BubbleREPLEmit) (tui.BubbleREPLSubmitResult, error) {
			return tui.BubbleREPLSubmitResult{}, nil
		},
		CWD: t.TempDir(),
	})
	reportReq := httptest.NewRequest(http.MethodPost, "/api/ui/errors", bytes.NewBufferString(`{"kind":"flutter","message":"setState called after dispose","context":"sidebar"}`))
	reportRec := httptest.NewRecorder()
	handler.ServeHTTP(reportRec, reportReq)
	if reportRec.Code != http.StatusCreated {
		t.Fatalf("report status = %d, want 201: %s", reportRec.Code, reportRec.Body.String())
	}

	req := httptest.NewRequest(http.MethodPost, "/api/turn", bytes.NewBufferString(`{"input":"hello"}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("turn status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var events []streamEvent
	if err := scanNDJSON(strings.NewReader(rec.Body.String()), func(event streamEvent) error {
		events = append(events, event)
		return nil
	}); err != nil {
		t.Fatalf("scan stream: %v", err)
	}
	var summary *uiErrorSummaryDTO
	for _, event := range events {
		if event.Type == "ui_error_summary" {
			summary = event.UIErrors
			break
		}
	}
	if summary == nil || summary.Count != 1 || !strings.Contains(summary.SuggestedPrompt, "improve, fix, and optimize") {
		t.Fatalf("missing ui error summary event: %#v", events)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/ui/errors", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	var remaining uiErrorListResponse
	if err := json.NewDecoder(rec.Body).Decode(&remaining); err != nil {
		t.Fatalf("decode remaining errors: %v", err)
	}
	if len(remaining.Errors) != 0 {
		t.Fatalf("expected drained errors, got %+v", remaining.Errors)
	}
}

// TestUIErrorsEndpointPersistsThroughRuntimeSQLiteStore verifies the behavior covered by ui
// errors endpoint persists through runtime sq lite store.
func TestUIErrorsEndpointPersistsThroughRuntimeSQLiteStore(t *testing.T) {
	store, err := runtimepkg.OpenRuntimeSQLiteStore(filepath.Join(t.TempDir(), "runtime.sqlite"))
	if err != nil {
		t.Fatalf("open runtime sqlite: %v", err)
	}
	defer store.Close()
	handler := NewHandler(Config{
		Submit:       noopSubmit,
		CWD:          t.TempDir(),
		RuntimeStore: store,
	})
	req := httptest.NewRequest(http.MethodPost, "/api/ui/errors", bytes.NewBufferString(`{"kind":"flutter","message":"Persistent UI error"}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201: %s", rec.Code, rec.Body.String())
	}

	reusedHandler := NewHandler(Config{
		Submit:       noopSubmit,
		CWD:          t.TempDir(),
		RuntimeStore: store,
	})
	req = httptest.NewRequest(http.MethodGet, "/api/ui/errors", nil)
	rec = httptest.NewRecorder()
	reusedHandler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("get status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var body uiErrorListResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode ui errors: %v", err)
	}
	if len(body.Errors) != 1 || body.Errors[0].Message != "Persistent UI error" {
		t.Fatalf("unexpected persisted errors: %+v", body.Errors)
	}
}

// TestTurnEndpointDrainsSQLiteUIErrorsIntoSummaryEvent verifies the behavior covered by turn
// endpoint drains sq lite ui errors into summary event.
func TestTurnEndpointDrainsSQLiteUIErrorsIntoSummaryEvent(t *testing.T) {
	store, err := runtimepkg.OpenRuntimeSQLiteStore(filepath.Join(t.TempDir(), "runtime.sqlite"))
	if err != nil {
		t.Fatalf("open runtime sqlite: %v", err)
	}
	defer store.Close()
	handler := NewHandler(Config{
		Submit: func(ctx context.Context, input string, emit tui.BubbleREPLEmit) (tui.BubbleREPLSubmitResult, error) {
			return tui.BubbleREPLSubmitResult{}, nil
		},
		CWD:          t.TempDir(),
		RuntimeStore: store,
	})
	for _, message := range []string{"SQLite-backed UI error one", "SQLite-backed UI error two"} {
		req := httptest.NewRequest(http.MethodPost, "/api/ui/errors", bytes.NewBufferString(`{"kind":"flutter","message":"`+message+`"}`))
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("report status = %d, want 201: %s", rec.Code, rec.Body.String())
		}
	}

	req := httptest.NewRequest(http.MethodPost, "/api/turn", bytes.NewBufferString(`{"input":"hello"}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("turn status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var summary *uiErrorSummaryDTO
	if err := scanNDJSON(strings.NewReader(rec.Body.String()), func(event streamEvent) error {
		if event.Type == "ui_error_summary" {
			summary = event.UIErrors
		}
		return nil
	}); err != nil {
		t.Fatalf("scan stream: %v", err)
	}
	if summary == nil || summary.Count != 2 || summary.Errors[0].Message != "SQLite-backed UI error one" {
		t.Fatalf("unexpected sqlite ui summary: %+v", summary)
	}
	remaining, err := store.ListUIErrors(10)
	if err != nil {
		t.Fatalf("list remaining sqlite ui errors: %v", err)
	}
	if len(remaining) != 0 {
		t.Fatalf("sqlite ui errors should be drained, got %+v", remaining)
	}
}

// TestTurnEndpointMarksContextWindowOverLimit verifies the behavior covered by turn endpoint
// marks context window over limit.
func TestTurnEndpointMarksContextWindowOverLimit(t *testing.T) {
	handler := NewHandler(Config{
		Submit: func(ctx context.Context, input string, emit tui.BubbleREPLEmit) (tui.BubbleREPLSubmitResult, error) {
			emit(tui.BubbleREPLStreamEvent{ContextWindow: &tui.BubbleREPLContextWindow{Used: 300_000, Max: 256_000}})
			return tui.BubbleREPLSubmitResult{
				ContextWindow: tui.BubbleREPLContextWindow{Used: 310_000, Max: 256_000},
			}, nil
		},
	})

	req := httptest.NewRequest(http.MethodPost, "/api/turn", bytes.NewBufferString(`{"input":"hello"}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}

	var contextEvent *streamEvent
	var doneEvent *streamEvent
	if err := scanNDJSON(strings.NewReader(rec.Body.String()), func(event streamEvent) error {
		switch event.Type {
		case "context":
			contextEvent = &event
		case "done":
			doneEvent = &event
		}
		return nil
	}); err != nil {
		t.Fatalf("scan stream: %v", err)
	}
	if contextEvent == nil || contextEvent.Context == nil || !contextEvent.Context.OverLimit {
		t.Fatalf("context event should mark over-limit estimates: %#v", contextEvent)
	}
	if contextEvent.Context.Used != 256_000 || contextEvent.Context.RawUsed != 300_000 {
		t.Fatalf("context event used/rawUsed = %d/%d, want 256000/300000", contextEvent.Context.Used, contextEvent.Context.RawUsed)
	}
	if doneEvent == nil || doneEvent.Result == nil || !doneEvent.Result.Context.OverLimit {
		t.Fatalf("done result should mark over-limit estimates: %#v", doneEvent)
	}
	if doneEvent.Result.Context.Used != 256_000 || doneEvent.Result.Context.RawUsed != 310_000 {
		t.Fatalf("done result used/rawUsed = %d/%d, want 256000/310000", doneEvent.Result.Context.Used, doneEvent.Result.Context.RawUsed)
	}
}

// TestTurnEndpointSendsHeartbeatWhileRuntimeIsBusy verifies the behavior covered by turn
// endpoint sends heartbeat while runtime is busy.
func TestTurnEndpointSendsHeartbeatWhileRuntimeIsBusy(t *testing.T) {
	oldHeartbeat := turnStreamHeartbeatInterval
	turnStreamHeartbeatInterval = 20 * time.Millisecond
	t.Cleanup(func() {
		turnStreamHeartbeatInterval = oldHeartbeat
	})

	entered := make(chan struct{})
	release := make(chan struct{})
	handler := NewHandler(Config{
		Submit: func(ctx context.Context, input string, emit tui.BubbleREPLEmit) (tui.BubbleREPLSubmitResult, error) {
			close(entered)
			select {
			case <-release:
				return tui.BubbleREPLSubmitResult{}, nil
			case <-ctx.Done():
				return tui.BubbleREPLSubmitResult{}, ctx.Err()
			}
		},
	})
	server := httptest.NewServer(handler)
	defer server.Close()

	res, err := http.Post(server.URL+"/api/turn", "application/json", strings.NewReader(`{"input":"wait"}`))
	if err != nil {
		t.Fatalf("post turn: %v", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", res.StatusCode)
	}

	events := make(chan streamEvent, 16)
	scanErr := make(chan error, 1)
	go func() {
		defer close(events)
		scanErr <- scanNDJSON(res.Body, func(event streamEvent) error {
			events <- event
			return nil
		})
	}()

	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for turn submit")
	}

	seenStart := false
	seenHeartbeat := false
	for !seenHeartbeat {
		select {
		case event, ok := <-events:
			if !ok {
				t.Fatal("stream closed before heartbeat event")
			}
			if event.Type == "start" {
				seenStart = true
			}
			if event.Type == "heartbeat" {
				seenHeartbeat = true
			}
		case <-time.After(time.Second):
			t.Fatal("timed out waiting for heartbeat event")
		}
	}
	if !seenStart {
		t.Fatal("heartbeat arrived before start event")
	}

	close(release)
	seenDone := false
	for event := range events {
		if event.Type == "done" {
			seenDone = true
		}
	}
	if err := <-scanErr; err != nil {
		t.Fatalf("scan stream: %v", err)
	}
	if !seenDone {
		t.Fatal("missing done event after release")
	}
}

// TestWorkforceEndpointFallsBackToTeamListBehaviorSnapshot verifies the behavior covered by
// workforce endpoint falls back to team list behavior snapshot.
func TestWorkforceEndpointFallsBackToTeamListBehaviorSnapshot(t *testing.T) {
	dir := t.TempDir()
	old := webUITeamListWorkforce
	webUITeamListWorkforce = func(ctx context.Context, workspaceRoot string) (*tui.BubbleREPLWorkforceEvent, error) {
		if workspaceRoot != dir {
			t.Fatalf("workspaceRoot = %q, want %q", workspaceRoot, dir)
		}
		return &tui.BubbleREPLWorkforceEvent{
			Source: "team_list",
			Teams: []tui.BubbleREPLTeamStatus{{
				TeamID:     "team-a",
				Name:       "Implementation team",
				Status:     "running",
				AgentCount: 1,
				Summary:    tui.BubbleREPLTeamSummary{Running: 1},
				Agents: []tui.BubbleREPLAgentStatus{{
					AgentID:        "agent-a",
					Name:           "Builder",
					Status:         "running",
					Activity:       "using bash",
					Responsibility: "implement",
					Conversation: []tui.BubbleREPLAgentConversationLine{{
						Role: "assistant",
						Text: "I am editing the runtime files now.",
					}},
				}},
			}},
		}, nil
	}
	t.Cleanup(func() {
		webUITeamListWorkforce = old
	})

	handler := NewHandler(Config{
		Submit: noopSubmit,
		CWD:    dir,
	})
	req := httptest.NewRequest(http.MethodGet, "/api/workforce?workspaceRoot="+url.QueryEscape(dir), nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var body workforceDTO
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode workforce: %v", err)
	}
	if body.Source != "team_list" || len(body.Teams) != 1 || len(body.Teams[0].Agents) != 1 {
		t.Fatalf("unexpected workforce body: %+v", body)
	}
	agent := body.Teams[0].Agents[0]
	if agent.Activity != "using bash" || len(agent.Conversation) != 1 || !strings.Contains(agent.Conversation[0].Text, "runtime files") {
		t.Fatalf("agent behavior snapshot missing: %+v", agent)
	}
}

// TestWorkforceEventsEndpointPublishesChangedSnapshots verifies the behavior covered by
// workforce events endpoint publishes changed snapshots.
func TestWorkforceEventsEndpointPublishesChangedSnapshots(t *testing.T) {
	oldInterval := workforcePubSubInterval
	workforcePubSubInterval = 20 * time.Millisecond
	t.Cleanup(func() {
		workforcePubSubInterval = oldInterval
	})

	polls := 0
	handler := NewHandler(Config{
		WorkforceStatus: func() *tui.BubbleREPLWorkforceEvent {
			polls++
			status := "running"
			activity := "writing response"
			if polls > 1 {
				status = "completed"
				activity = "done"
			}
			return &tui.BubbleREPLWorkforceEvent{
				Source: "team_list",
				Teams: []tui.BubbleREPLTeamStatus{{
					TeamID:     "team-a",
					Name:       "team-a",
					Status:     status,
					AgentCount: 1,
					Summary:    tui.BubbleREPLTeamSummary{Running: 1},
					Agents: []tui.BubbleREPLAgentStatus{{
						AgentID:  "agent-a",
						Name:     "agent-a",
						Status:   status,
						Activity: activity,
						Conversation: []tui.BubbleREPLAgentConversationLine{{
							Role: "assistant",
							Text: "I am checking the code now.",
						}},
					}},
				}},
			}
		},
	})
	server := httptest.NewServer(handler)
	defer server.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/api/workforce/events?workspaceRoot="+url.QueryEscape(t.TempDir()), nil)
	if err != nil {
		t.Fatalf("create request: %v", err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("subscribe workforce events: %v", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", res.StatusCode)
	}

	events := make(chan streamEvent, 16)
	scanErr := make(chan error, 1)
	go func() {
		defer close(events)
		scanErr <- scanSSE(res.Body, func(_ string, data string) error {
			var event streamEvent
			if err := json.Unmarshal([]byte(data), &event); err != nil {
				return err
			}
			if event.Type != "" {
				events <- event
			}
			return nil
		})
	}()

	var workforceEvents []*workforceDTO
	for len(workforceEvents) < 2 {
		select {
		case event, ok := <-events:
			if !ok {
				t.Fatal("stream closed before workforce event")
			}
			if event.Type == "workforce" {
				workforceEvents = append(workforceEvents, event.Workforce)
			}
		case <-time.After(time.Second):
			t.Fatal("timed out waiting for workforce event")
		}
	}
	if polls < 2 {
		t.Fatal("workforce status provider was not polled")
	}
	first := workforceEvents[0]
	second := workforceEvents[1]
	if first.Source != "team_list" || len(first.Teams) != 1 || len(first.Teams[0].Agents) != 1 {
		t.Fatalf("unexpected workforce payload: %#v", first)
	}
	if first.Teams[0].Status != "running" || second.Teams[0].Status != "completed" {
		t.Fatalf("expected changed workforce snapshots, got first=%#v second=%#v", first.Teams[0], second.Teams[0])
	}
	conversation := first.Teams[0].Agents[0].Conversation
	if len(conversation) != 1 || !strings.Contains(conversation[0].Text, "checking the code") {
		t.Fatalf("workforce conversation not published: %#v", conversation)
	}

	cancel()
	res.Body.Close()
	select {
	case <-scanErr:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for workforce stream scanner to stop")
	}
}

// TestWorkforceEventsEndpointStreamsTeamMonitorEvents verifies opt-in team monitor SSE events
// are streamed through the existing workforce events endpoint without disturbing snapshots.
func TestWorkforceEventsEndpointStreamsTeamMonitorEvents(t *testing.T) {
	broker := runtimepkg.NewTeamMonitorBroker(10)
	handler := NewHandler(Config{TeamMonitorBroker: broker})
	server := httptest.NewServer(handler)
	defer server.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/api/workforce/events?monitor=1&team_id=team-a", nil)
	if err != nil {
		t.Fatalf("create request: %v", err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("subscribe team monitor events: %v", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", res.StatusCode)
	}

	events := make(chan runtimepkg.TeamMonitorEvent, 16)
	scanErr := make(chan error, 1)
	go func() {
		defer close(events)
		scanErr <- scanSSE(res.Body, func(eventName string, data string) error {
			if eventName == "ready" || strings.TrimSpace(data) == "" {
				return nil
			}
			var event runtimepkg.TeamMonitorEvent
			if err := json.Unmarshal([]byte(data), &event); err != nil {
				return err
			}
			if event.Type != "" {
				events <- event
			}
			return nil
		})
	}()

	broker.Publish(runtimepkg.TeamMonitorEvent{Type: runtimepkg.TeamMonitorEventAgentStatusChanged, TeamID: "team-b", AgentID: "agent-b"})
	published := broker.Publish(runtimepkg.TeamMonitorEvent{
		Type:    runtimepkg.TeamMonitorEventAgentStatusChanged,
		TeamID:  "team-a",
		AgentID: "agent-a",
		Payload: map[string]any{"status": "running", "activity": "writing tests"},
	})

	select {
	case got, ok := <-events:
		if !ok {
			t.Fatal("stream closed before team monitor event")
		}
		if got.ID != published.ID || got.Sequence != published.Sequence || got.TeamID != "team-a" || got.AgentID != "agent-a" {
			t.Fatalf("unexpected monitor event: %#v, published %#v", got, published)
		}
		if got.Payload["activity"] != "writing tests" {
			t.Fatalf("payload not streamed: %#v", got.Payload)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for team monitor event")
	}

	cancel()
	res.Body.Close()
	select {
	case <-scanErr:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for team monitor stream scanner to stop")
	}
}

// TestChatTurnCanResumeAfterClientStreamCloses verifies the behavior covered by chat turn can
// resume after client stream closes.
func TestChatTurnCanResumeAfterClientStreamCloses(t *testing.T) {
	entered := make(chan context.Context, 1)
	release := make(chan struct{})
	done := make(chan error, 1)
	handler := NewHandler(Config{
		SubmitChat: func(ctx context.Context, chatID string, workspaceRoot string, input string, route ChatModelRoute, attachments []ChatAttachment, steerPrompt string, emit tui.BubbleREPLEmit) (tui.BubbleREPLSubmitResult, error) {
			entered <- ctx
			select {
			case <-release:
				done <- nil
				return tui.BubbleREPLSubmitResult{}, nil
			case <-ctx.Done():
				done <- ctx.Err()
				return tui.BubbleREPLSubmitResult{}, ctx.Err()
			}
		},
	})
	server := httptest.NewServer(handler)
	defer server.Close()

	res, err := http.Post(server.URL+"/api/turn", "application/json", strings.NewReader(`{"chatId":"chat-a","input":"wait"}`))
	if err != nil {
		t.Fatalf("post turn: %v", err)
	}
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", res.StatusCode)
	}
	var turnCtx context.Context
	select {
	case turnCtx = <-entered:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for chat turn")
	}
	_ = res.Body.Close()

	select {
	case <-turnCtx.Done():
		t.Fatal("chat turn should stay running after stream client disconnects")
	case <-time.After(100 * time.Millisecond):
	}

	resumeRes, err := http.Post(server.URL+"/api/turn", "application/json", strings.NewReader(`{"chatId":"chat-a","input":"wait","resume":true,"afterSeq":1}`))
	if err != nil {
		t.Fatalf("resume turn: %v", err)
	}
	defer resumeRes.Body.Close()
	if resumeRes.StatusCode != http.StatusOK {
		t.Fatalf("resume status = %d, want 200", resumeRes.StatusCode)
	}
	close(release)
	var events []streamEvent
	if err := scanNDJSON(resumeRes.Body, func(event streamEvent) error {
		events = append(events, event)
		return nil
	}); err != nil {
		t.Fatalf("scan resumed stream: %v", err)
	}
	if !hasEvent(events, "done") {
		t.Fatalf("resumed stream missing done event: %#v", events)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("turn ended with error %v, want nil", err)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for resumed turn")
	}
}

// TestChatTurnResumeHeartbeatIsSequenced verifies that a resume response never starts with an
// out-of-band unsequenced heartbeat. Reconnecting clients use event seq as the resume cursor;
// sending an event with seq=0 can make them retry with the same afterSeq in a tight loop while
// the turn is alive but idle.
func TestChatTurnResumeHeartbeatIsSequenced(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	done := make(chan error, 1)
	handler := NewHandler(Config{
		SubmitChat: func(ctx context.Context, chatID string, workspaceRoot string, input string, route ChatModelRoute, attachments []ChatAttachment, steerPrompt string, emit tui.BubbleREPLEmit) (tui.BubbleREPLSubmitResult, error) {
			close(entered)
			select {
			case <-release:
				done <- nil
				return tui.BubbleREPLSubmitResult{}, nil
			case <-ctx.Done():
				done <- ctx.Err()
				return tui.BubbleREPLSubmitResult{}, ctx.Err()
			}
		},
	})
	server := httptest.NewServer(handler)
	defer server.Close()

	res, err := http.Post(server.URL+"/api/turn", "application/json", strings.NewReader(`{"chatId":"chat-heartbeat","input":"wait"}`))
	if err != nil {
		t.Fatalf("post turn: %v", err)
	}
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", res.StatusCode)
	}
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for chat turn")
	}
	_ = res.Body.Close()

	resumeRes, err := http.Post(server.URL+"/api/turn", "application/json", strings.NewReader(`{"chatId":"chat-heartbeat","resume":true,"afterSeq":1}`))
	if err != nil {
		t.Fatalf("resume turn: %v", err)
	}
	defer resumeRes.Body.Close()
	if resumeRes.StatusCode != http.StatusOK {
		t.Fatalf("resume status = %d, want 200", resumeRes.StatusCode)
	}
	var first streamEvent
	if err := json.NewDecoder(resumeRes.Body).Decode(&first); err != nil {
		t.Fatalf("decode resumed first event: %v", err)
	}
	if first.Type != "heartbeat" {
		t.Fatalf("first resumed event type = %q, want heartbeat: %#v", first.Type, first)
	}
	if first.Seq <= 1 {
		t.Fatalf("first resumed heartbeat seq = %d, want > afterSeq 1: %#v", first.Seq, first)
	}
	if first.ChatID != "chat-heartbeat" {
		t.Fatalf("first resumed heartbeat chatID = %q, want chat-heartbeat", first.ChatID)
	}

	close(release)
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("turn ended with error %v, want nil", err)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for resumed turn")
	}
}

// TestChatTurnDuplicateRequestAttachesToRunningStreamBeforeFirstEvent verifies the behavior
// covered by chat turn duplicate request attaches to running stream before first event.
func TestChatTurnDuplicateRequestAttachesToRunningStreamBeforeFirstEvent(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	done := make(chan error, 2)
	var calls atomic.Int32
	handler := NewHandler(Config{
		SubmitChat: func(ctx context.Context, chatID string, workspaceRoot string, input string, route ChatModelRoute, attachments []ChatAttachment, steerPrompt string, emit tui.BubbleREPLEmit) (tui.BubbleREPLSubmitResult, error) {
			if calls.Add(1) == 1 {
				close(entered)
			}
			select {
			case <-release:
				emit(tui.BubbleREPLStreamEvent{Text: "ok"})
				done <- nil
				return tui.BubbleREPLSubmitResult{}, nil
			case <-ctx.Done():
				done <- ctx.Err()
				return tui.BubbleREPLSubmitResult{}, ctx.Err()
			}
		},
	})
	server := httptest.NewServer(handler)
	defer server.Close()

	res, err := http.Post(server.URL+"/api/turn", "application/json", strings.NewReader(`{"chatId":"chat-race","input":"wait"}`))
	if err != nil {
		t.Fatalf("post turn: %v", err)
	}
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", res.StatusCode)
	}
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for chat turn")
	}
	_ = res.Body.Close()

	retryRes, err := http.Post(server.URL+"/api/turn", "application/json", strings.NewReader(`{"chatId":"chat-race","input":"wait"}`))
	if err != nil {
		t.Fatalf("retry turn: %v", err)
	}
	defer retryRes.Body.Close()
	if retryRes.StatusCode != http.StatusOK {
		t.Fatalf("retry status = %d, want 200", retryRes.StatusCode)
	}
	close(release)
	var events []streamEvent
	if err := scanNDJSON(retryRes.Body, func(event streamEvent) error {
		events = append(events, event)
		return nil
	}); err != nil {
		t.Fatalf("scan retry stream: %v", err)
	}
	for _, event := range events {
		if event.Type == "error" {
			t.Fatalf("retry stream returned error event: %#v", event)
		}
	}
	if !hasEvent(events, "done") {
		t.Fatalf("retry stream missing done event: %#v", events)
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("submit calls = %d, want 1", got)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("turn ended with error %v, want nil", err)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for retried turn")
	}
}

// TestTurnEndpointStreamsAutoByTastetateChanged verifies the behavior covered by turn endpoint
// streams AutoByTaste state changed.
func TestTurnEndpointStreamsAutoByTastetateChanged(t *testing.T) {
	state := runtimepkg.NewBundledBrainstormingAutoByTastetate()
	handler := NewHandler(Config{
		Submit: func(ctx context.Context, input string, emit tui.BubbleREPLEmit) (tui.BubbleREPLSubmitResult, error) {
			emit(tui.BubbleREPLStreamEvent{AutoByTaste: &state})
			return tui.BubbleREPLSubmitResult{}, nil
		},
	})

	req := httptest.NewRequest(http.MethodPost, "/api/turn", strings.NewReader(`{"input":"status"}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var events []streamEvent
	if err := scanNDJSON(strings.NewReader(rec.Body.String()), func(event streamEvent) error {
		events = append(events, event)
		return nil
	}); err != nil {
		t.Fatalf("scan events: %v", err)
	}
	found := false
	for _, event := range events {
		if event.Type == "AutoByTaste_state_changed" {
			found = true
			if event.AutoByTaste == nil || !event.AutoByTaste.Active || event.AutoByTaste.Skill != "brainstorming" {
				t.Fatalf("unexpected AutoByTaste stream event: %+v", event.AutoByTaste)
			}
		}
	}
	if !found {
		t.Fatalf("missing AutoByTaste_state_changed event: %#v", events)
	}
}

// TestTurnStopEndpointCancelsActiveChatTurn verifies the behavior covered by turn stop
// endpoint cancels active chat turn.
func TestTurnStopEndpointCancelsActiveChatTurn(t *testing.T) {
	entered := make(chan struct{})
	cancelled := make(chan error, 1)
	cancelCause := make(chan error, 1)
	handler := NewHandler(Config{
		SubmitChat: func(ctx context.Context, chatID string, workspaceRoot string, input string, route ChatModelRoute, attachments []ChatAttachment, steerPrompt string, emit tui.BubbleREPLEmit) (tui.BubbleREPLSubmitResult, error) {
			close(entered)
			<-ctx.Done()
			cancelCause <- context.Cause(ctx)
			cancelled <- ctx.Err()
			return tui.BubbleREPLSubmitResult{}, ctx.Err()
		},
	})
	server := httptest.NewServer(handler)
	defer server.Close()

	res, err := http.Post(server.URL+"/api/turn", "application/json", strings.NewReader(`{"chatId":"chat-stop","input":"wait"}`))
	if err != nil {
		t.Fatalf("post turn: %v", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", res.StatusCode)
	}
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for chat turn")
	}

	stopRes, err := http.Post(server.URL+"/api/turn/stop", "application/json", strings.NewReader(`{"chatId":"chat-stop"}`))
	if err != nil {
		t.Fatalf("post stop: %v", err)
	}
	defer stopRes.Body.Close()
	if stopRes.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(stopRes.Body)
		t.Fatalf("stop status = %d, want 200: %s", stopRes.StatusCode, string(body))
	}

	select {
	case err := <-cancelled:
		if err != context.Canceled {
			t.Fatalf("cancelled error = %v, want context.Canceled", err)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for turn cancellation")
	}
	select {
	case cause := <-cancelCause:
		if !errors.Is(cause, errTurnStoppedByUser) {
			t.Fatalf("cancel cause = %v, want %v", cause, errTurnStoppedByUser)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for cancel cause")
	}
}

// TestTurnEndpointQueuesConcurrentStreams verifies the behavior covered by turn endpoint
// queues concurrent streams.
func TestTurnEndpointQueuesConcurrentStreams(t *testing.T) {
	firstEntered := make(chan struct{})
	releaseFirst := make(chan struct{})
	handler := NewHandler(Config{
		Submit: func(ctx context.Context, input string, emit tui.BubbleREPLEmit) (tui.BubbleREPLSubmitResult, error) {
			if input == "first" {
				close(firstEntered)
				select {
				case <-releaseFirst:
				case <-ctx.Done():
					return tui.BubbleREPLSubmitResult{}, ctx.Err()
				}
			}
			emit(tui.BubbleREPLStreamEvent{Text: input})
			return tui.BubbleREPLSubmitResult{}, nil
		},
	})
	server := httptest.NewServer(handler)
	defer server.Close()

	firstDone := make(chan error, 1)
	go func() {
		res, err := http.Post(server.URL+"/api/turn", "application/json", strings.NewReader(`{"input":"first"}`))
		if err != nil {
			firstDone <- err
			return
		}
		defer res.Body.Close()
		_, err = io.ReadAll(res.Body)
		firstDone <- err
	}()

	select {
	case <-firstEntered:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for first turn")
	}

	res, err := http.Post(server.URL+"/api/turn", "application/json", strings.NewReader(`{"input":"second"}`))
	if err != nil {
		t.Fatalf("post second turn: %v", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("second status = %d", res.StatusCode)
	}
	close(releaseFirst)

	var events []streamEvent
	if err := scanNDJSON(res.Body, func(event streamEvent) error {
		events = append(events, event)
		return nil
	}); err != nil {
		t.Fatalf("scan second stream: %v", err)
	}
	if len(events) < 3 || events[0].Type != "start" || !hasEvent(events, "queued") || !hasEvent(events, "done") {
		t.Fatalf("second stream did not queue then run: %#v", events)
	}
	select {
	case err := <-firstDone:
		if err != nil {
			t.Fatalf("first turn failed: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for first stream completion")
	}
}

// TestTurnEndpointPassesWorkspaceRootToChatSubmit verifies the behavior covered by turn
// endpoint passes workspace root to chat submit.
func TestTurnEndpointPassesWorkspaceRootToChatSubmit(t *testing.T) {
	var gotWorkspaceRoot string
	var gotDangerouslyDisableSandbox bool
	handler := NewHandler(Config{
		SubmitChat: func(ctx context.Context, chatID string, workspaceRoot string, input string, route ChatModelRoute, attachments []ChatAttachment, steerPrompt string, emit tui.BubbleREPLEmit) (tui.BubbleREPLSubmitResult, error) {
			gotWorkspaceRoot = workspaceRoot
			gotDangerouslyDisableSandbox = runtimepkg.DangerouslyDisableSandboxFromContext(ctx)
			return tui.BubbleREPLSubmitResult{}, nil
		},
	})
	req := httptest.NewRequest(
		http.MethodPost,
		"/api/turn",
		strings.NewReader(`{"chatId":"chat-a","workspaceRoot":"/tmp/project-a","input":"hello","dangerouslyDisableSandbox":true}`),
	)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if gotWorkspaceRoot != "/tmp/project-a" {
		t.Fatalf("workspaceRoot = %q, want /tmp/project-a", gotWorkspaceRoot)
	}
	if !gotDangerouslyDisableSandbox {
		t.Fatal("dangerouslyDisableSandbox context flag = false, want true")
	}
}

// TestTurnEndpointRunsDifferentChatStreamsConcurrently verifies the behavior covered by turn
// endpoint runs different chat streams concurrently.
func TestTurnEndpointRunsDifferentChatStreamsConcurrently(t *testing.T) {
	firstEntered := make(chan struct{})
	releaseFirst := make(chan struct{})
	handler := NewHandler(Config{
		SubmitChat: func(ctx context.Context, chatID string, workspaceRoot string, input string, route ChatModelRoute, attachments []ChatAttachment, steerPrompt string, emit tui.BubbleREPLEmit) (tui.BubbleREPLSubmitResult, error) {
			if chatID == "chat-a" {
				close(firstEntered)
				select {
				case <-releaseFirst:
				case <-ctx.Done():
					return tui.BubbleREPLSubmitResult{}, ctx.Err()
				}
			}
			emit(tui.BubbleREPLStreamEvent{Text: chatID + ":" + input})
			return tui.BubbleREPLSubmitResult{}, nil
		},
	})
	server := httptest.NewServer(handler)
	defer server.Close()

	firstDone := make(chan error, 1)
	go func() {
		res, err := http.Post(server.URL+"/api/turn", "application/json", strings.NewReader(`{"chatId":"chat-a","input":"first"}`))
		if err != nil {
			firstDone <- err
			return
		}
		defer res.Body.Close()
		_, err = io.ReadAll(res.Body)
		firstDone <- err
	}()

	select {
	case <-firstEntered:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for first chat")
	}

	res, err := http.Post(server.URL+"/api/turn", "application/json", strings.NewReader(`{"chatId":"chat-b","input":"second"}`))
	if err != nil {
		t.Fatalf("post second chat: %v", err)
	}
	defer res.Body.Close()
	var events []streamEvent
	if err := scanNDJSON(res.Body, func(event streamEvent) error {
		events = append(events, event)
		return nil
	}); err != nil {
		t.Fatalf("scan second chat stream: %v", err)
	}
	if hasEvent(events, "queued") || !hasEvent(events, "text") || !hasEvent(events, "done") {
		t.Fatalf("second chat should run independently without queued event: %#v", events)
	}
	close(releaseFirst)
	select {
	case err := <-firstDone:
		if err != nil {
			t.Fatalf("first chat failed: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for first chat completion")
	}
}

func TestTurnEndpointRunsSameChatDifferentWorkspaceStreamsConcurrently(t *testing.T) {
	firstEntered := make(chan struct{})
	releaseFirst := make(chan struct{})
	handler := NewHandler(Config{
		SubmitChat: func(ctx context.Context, chatID string, workspaceRoot string, input string, route ChatModelRoute, attachments []ChatAttachment, steerPrompt string, emit tui.BubbleREPLEmit) (tui.BubbleREPLSubmitResult, error) {
			if chatID == "shared-chat" && workspaceRoot == "/tmp/project-a" {
				close(firstEntered)
				select {
				case <-releaseFirst:
				case <-ctx.Done():
					return tui.BubbleREPLSubmitResult{}, ctx.Err()
				}
			}
			emit(tui.BubbleREPLStreamEvent{Text: workspaceRoot + ":" + input})
			return tui.BubbleREPLSubmitResult{}, nil
		},
	})
	server := httptest.NewServer(handler)
	defer server.Close()

	firstDone := make(chan error, 1)
	go func() {
		res, err := http.Post(server.URL+"/api/turn", "application/json", strings.NewReader(`{"chatId":"shared-chat","workspaceRoot":"/tmp/project-a","input":"first"}`))
		if err != nil {
			firstDone <- err
			return
		}
		defer res.Body.Close()
		_, err = io.ReadAll(res.Body)
		firstDone <- err
	}()

	select {
	case <-firstEntered:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for first workspace turn")
	}

	res, err := http.Post(server.URL+"/api/turn", "application/json", strings.NewReader(`{"chatId":"shared-chat","workspaceRoot":"/tmp/project-b","input":"second"}`))
	if err != nil {
		t.Fatalf("post second workspace turn: %v", err)
	}
	defer res.Body.Close()
	var events []streamEvent
	if err := scanNDJSON(res.Body, func(event streamEvent) error {
		events = append(events, event)
		return nil
	}); err != nil {
		t.Fatalf("scan second workspace stream: %v", err)
	}
	if hasEvent(events, "queued") || !hasEvent(events, "text") || !hasEvent(events, "done") {
		t.Fatalf("same chat in different workspace should run independently without queued event: %#v", events)
	}
	close(releaseFirst)
	select {
	case err := <-firstDone:
		if err != nil {
			t.Fatalf("first workspace turn failed: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for first workspace stream completion")
	}
}

// TestAskPromptRoundTrip verifies the behavior covered by ask prompt round trip.
func TestAskPromptRoundTrip(t *testing.T) {
	answerSeen := make(chan string, 1)
	handler := NewHandler(Config{
		Submit: func(ctx context.Context, input string, emit tui.BubbleREPLEmit) (tui.BubbleREPLSubmitResult, error) {
			reply := make(chan string, 1)
			emit(tui.BubbleREPLStreamEvent{Ask: &tui.BubbleREPLAskPrompt{
				Question: "Pick one",
				Options:  []string{"A", "B"},
				Reply:    reply,
			}})
			select {
			case answer := <-reply:
				answerSeen <- answer
				return tui.BubbleREPLSubmitResult{Output: "answered " + answer}, nil
			case <-ctx.Done():
				return tui.BubbleREPLSubmitResult{}, ctx.Err()
			}
		},
	})
	server := httptest.NewServer(handler)
	defer server.Close()

	res, err := http.Post(server.URL+"/api/turn", "application/json", strings.NewReader(`{"input":"choose"}`))
	if err != nil {
		t.Fatalf("post turn: %v", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("turn status = %d", res.StatusCode)
	}

	var askID string
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = scanNDJSON(res.Body, func(event streamEvent) error {
			if event.Type == "ask" && event.Ask != nil {
				askID = event.Ask.ID
				body := strings.NewReader(`{"answer":"B"}`)
				replyRes, replyErr := http.Post(server.URL+"/api/ask/"+askID, "application/json", body)
				if replyErr != nil {
					t.Errorf("post ask: %v", replyErr)
					return nil
				}
				replyRes.Body.Close()
				if replyRes.StatusCode != http.StatusOK {
					t.Errorf("ask status = %d", replyRes.StatusCode)
				}
			}
			return nil
		})
	}()

	select {
	case answer := <-answerSeen:
		if answer != "B" {
			t.Fatalf("answer = %q, want B", answer)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for ask answer")
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for stream completion")
	}
	if askID == "" {
		t.Fatal("ask id was not streamed")
	}
}

// TestDisplayURLUsesLocalhostForWildcard verifies the behavior covered by display url uses
// localhost for wildcard.
func TestDisplayURLUsesLocalhostForWildcard(t *testing.T) {
	got := DisplayURL("0.0.0.0:8123")
	if got != "http://localhost:8123" {
		t.Fatalf("DisplayURL = %q", got)
	}
}

// noopSubmit implements the noop submit operation.
func noopSubmit(ctx context.Context, input string, emit tui.BubbleREPLEmit) (tui.BubbleREPLSubmitResult, error) {
	return tui.BubbleREPLSubmitResult{}, nil
}

// hasEvent implements the has event operation.
func hasEvent(events []streamEvent, kind string) bool {
	for _, event := range events {
		if event.Type == kind {
			return true
		}
	}
	return false
}

// scanNDJSON implements the scan ndjson operation.
func scanNDJSON(r io.Reader, handle func(streamEvent) error) error {
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var event streamEvent
		if err := json.Unmarshal([]byte(line), &event); err != nil {
			return err
		}
		if err := handle(event); err != nil {
			return err
		}
	}
	return scanner.Err()
}

// scanSSE implements the scan sse operation.
func scanSSE(r io.Reader, handle func(event string, data string) error) error {
	scanner := bufio.NewScanner(r)
	eventName := ""
	dataLines := []string{}
	flush := func() error {
		if eventName == "" && len(dataLines) == 0 {
			return nil
		}
		event := eventName
		data := strings.Join(dataLines, "\n")
		eventName = ""
		dataLines = nil
		return handle(event, data)
	}
	for scanner.Scan() {
		line := strings.TrimRight(scanner.Text(), "\r")
		if strings.TrimSpace(line) == "" {
			if err := flush(); err != nil {
				return err
			}
			continue
		}
		if strings.HasPrefix(line, "event:") {
			eventName = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
			continue
		}
		if strings.HasPrefix(line, "data:") {
			dataLines = append(dataLines, strings.TrimLeft(strings.TrimPrefix(line, "data:"), " "))
		}
	}
	if err := flush(); err != nil {
		return err
	}
	return scanner.Err()
}

// TestPushEndpointsRequirePairingAuthOnPublicRuntime verifies the behavior covered by push
// endpoints require pairing auth on public runtime.
func TestPushEndpointsRequirePairingAuthOnPublicRuntime(t *testing.T) {
	handler := NewHandler(Config{
		Submit:        noopSubmit,
		CWD:           t.TempDir(),
		PublicBaseURL: "https://tastecode.example.com",
	})

	req := httptest.NewRequest(http.MethodGet, "/api/mobile/push/status", nil)
	req.Host = "tastecode.example.com"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d body=%s, want 401", rec.Code, rec.Body.String())
	}
}

// TestPushRegistrationAcceptsPairedToken verifies the behavior covered by push registration
// accepts paired token.
func TestPushRegistrationAcceptsPairedToken(t *testing.T) {
	handler := NewHandler(Config{
		Submit:        noopSubmit,
		CWD:           t.TempDir(),
		PublicBaseURL: "https://tastecode.example.com",
	})
	pairReq := httptest.NewRequest(http.MethodGet, "/api/pairing", nil)
	pairReq.Host = "tastecode.example.com"
	pairRec := httptest.NewRecorder()
	handler.ServeHTTP(pairRec, pairReq)
	var pair pairingResponse
	if err := json.NewDecoder(pairRec.Body).Decode(&pair); err != nil {
		t.Fatalf("decode pair: %v", err)
	}

	verifyReq := httptest.NewRequest(http.MethodPost, "/api/pairing/verify", strings.NewReader(`{"code":"`+pair.Code+`"}`))
	verifyReq.Host = "tastecode.example.com"
	verifyRec := httptest.NewRecorder()
	handler.ServeHTTP(verifyRec, verifyReq)
	var verified pairingResponse
	if err := json.NewDecoder(verifyRec.Body).Decode(&verified); err != nil {
		t.Fatalf("decode verify: %v", err)
	}
	if verified.Token == "" {
		t.Fatalf("verify token empty")
	}

	body := `{"deviceToken":"device-token-1","platform":"ios","runtimeId":"runtime-1","projectId":"project-1"}`
	req := httptest.NewRequest(http.MethodPost, "/api/mobile/push/register", strings.NewReader(body))
	req.Host = "tastecode.example.com"
	req.Header.Set("Authorization", "Bearer "+verified.Token)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var status pushStatus
	if err := json.NewDecoder(rec.Body).Decode(&status); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	if !status.Registered {
		t.Fatalf("status = %+v, want registered", status)
	}
}

// newTestPushServer implements the new test push server operation.
func newTestPushServer(t *testing.T, cfg Config) *Server {
	t.Helper()
	return newServer(cfg)
}

type recordingPushRelay struct {
	events []pushEvent
}

// recordingPushRelay.RegisterDevice implements the register device operation for the
// recordingPushRelay receiver.
func (r *recordingPushRelay) RegisterDevice(context.Context, pushDeviceRegistration) error {
	return nil
}

// recordingPushRelay.SendEvent implements the send event operation for the recordingPushRelay
// receiver.
func (r *recordingPushRelay) SendEvent(_ context.Context, event pushEvent) error {
	r.events = append(r.events, event)
	return nil
}

// TestEmitPushEventSkipsWhenNoDeviceRegistered verifies the behavior covered by emit push
// event skips when no device registered.
func TestEmitPushEventSkipsWhenNoDeviceRegistered(t *testing.T) {
	server := newTestPushServer(t, Config{Submit: noopSubmit, CWD: t.TempDir()})
	relay := &recordingPushRelay{}
	server.pushRelay = relay

	server.emitPushEvent(context.Background(), pushEvent{Type: pushEventApprovalNeeded, SessionID: "s1"})
	if len(relay.events) != 0 {
		t.Fatalf("events = %+v, want none without registered device", relay.events)
	}
}

// TestEmitPushEventSendsAfterDeviceRegistration verifies the behavior covered by emit push
// event sends after device registration.
func TestEmitPushEventSendsAfterDeviceRegistration(t *testing.T) {
	server := newTestPushServer(t, Config{Submit: noopSubmit, CWD: t.TempDir()})
	relay := &recordingPushRelay{}
	server.pushRelay = relay
	server.pushMu.Lock()
	server.pushDeviceToken = "device-token"
	server.pushStatus.Registered = true
	server.pushMu.Unlock()

	server.emitPushEvent(context.Background(), pushEvent{Type: pushEventApprovalNeeded, SessionID: "s1"})
	if len(relay.events) != 1 || relay.events[0].Type != pushEventApprovalNeeded {
		t.Fatalf("events = %+v", relay.events)
	}
	server.pushMu.Lock()
	lastEvent := server.pushStatus.LastEvent
	server.pushMu.Unlock()
	if lastEvent != string(pushEventApprovalNeeded) {
		t.Fatalf("lastEvent = %q", lastEvent)
	}
}

// TestGatewayProjectAutoByTastetartTransformerUsesRuntimeState verifies the behavior covered
// by gateway project AutoByTaste start transformer uses runtime state.
func TestGatewayProjectAutoByTastetartTransformerUsesRuntimeState(t *testing.T) {
	var saved runtimepkg.AutoByTastetate
	handler := NewHandler(Config{
		Submit: noopSubmit,
		AutoByTastetatus: func() runtimepkg.AutoByTastePublicStatus {
			return saved.PublicStatus()
		},
		SetAutoByTaste: func(state runtimepkg.AutoByTastetate) {
			saved = state
		},
	})

	req := httptest.NewRequest(http.MethodPost, "/api/gateway/projects/proj%201/AutoByTaste/start", strings.NewReader(`{"skill":"brainstorming","mode":"transformer","args":"build pairing recovery"}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201: %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body["project_id"] != "proj 1" || body["mode"] != "transformer" || body["requirement"] != "build pairing recovery" {
		t.Fatalf("unexpected transformer response: %#v", body)
	}
	if saved.Mode != runtimepkg.AutoByTasteModeTransformer || saved.Requirement != "build pairing recovery" || !saved.AutoClearSpecGate {
		t.Fatalf("unexpected saved state: %+v", saved)
	}
}

// TestGatewayProjectAutoByTastetartIsScopedByChatID verifies the behavior covered by gateway
// project AutoByTaste start is scoped by chat id.
func TestGatewayProjectAutoByTastetartIsScopedByChatID(t *testing.T) {
	states := map[string]runtimepkg.AutoByTastetate{}
	handler := NewHandler(Config{
		Submit: noopSubmit,
		AutoByTastetatusForChat: func(chatID string, workspaceRoot string) runtimepkg.AutoByTastePublicStatus {
			return states[chatID].PublicStatus()
		},
		SetAutoByTasteForChat: func(chatID string, workspaceRoot string, state runtimepkg.AutoByTastetate) {
			states[chatID] = state
		},
	})

	startReq := httptest.NewRequest(http.MethodPost, "/api/gateway/projects/proj/AutoByTaste/start", strings.NewReader(`{"skill":"brainstorming","args":"chat a requirement","chatId":"chat-a"}`))
	startRec := httptest.NewRecorder()
	handler.ServeHTTP(startRec, startReq)
	if startRec.Code != http.StatusCreated {
		t.Fatalf("start status = %d, want 201: %s", startRec.Code, startRec.Body.String())
	}
	if states["chat-a"].Skill != "brainstorming" || states["chat-a"].Requirement != "chat a requirement" {
		t.Fatalf("unexpected chat-a state: %+v", states["chat-a"])
	}
	if _, ok := states["chat-b"]; ok {
		t.Fatalf("chat-b should not be mutated: %+v", states["chat-b"])
	}

	chatAReq := httptest.NewRequest(http.MethodGet, "/api/gateway/projects/proj/AutoByTaste?chatId=chat-a", nil)
	chatARec := httptest.NewRecorder()
	handler.ServeHTTP(chatARec, chatAReq)
	if chatARec.Code != http.StatusOK {
		t.Fatalf("chat-a status = %d body=%s", chatARec.Code, chatARec.Body.String())
	}
	var chatABody map[string]any
	if err := json.NewDecoder(chatARec.Body).Decode(&chatABody); err != nil {
		t.Fatalf("decode chat-a response: %v", err)
	}
	if chatABody["skill"] != "brainstorming" || chatABody["requirement"] != "chat a requirement" {
		t.Fatalf("unexpected chat-a response: %#v", chatABody)
	}

	chatBReq := httptest.NewRequest(http.MethodGet, "/api/gateway/projects/proj/AutoByTaste?chatId=chat-b", nil)
	chatBRec := httptest.NewRecorder()
	handler.ServeHTTP(chatBRec, chatBReq)
	if chatBRec.Code != http.StatusOK {
		t.Fatalf("chat-b status = %d body=%s", chatBRec.Code, chatBRec.Body.String())
	}
	var chatBBody map[string]any
	if err := json.NewDecoder(chatBRec.Body).Decode(&chatBBody); err != nil {
		t.Fatalf("decode chat-b response: %v", err)
	}
	if chatBBody["status"] != string(runtimepkg.AutoByTastetatusInactive) || chatBBody["skill"] == "brainstorming" {
		t.Fatalf("new chat should have inactive default AutoByTaste state, got %#v", chatBBody)
	}
}

// TestGatewayProjectAutoByTasteEventsStayOpenAndPublishStart verifies the behavior covered by
// gateway project AutoByTaste events stay open and publish start.
func TestGatewayProjectAutoByTasteEventsStayOpenAndPublishStart(t *testing.T) {
	var saved runtimepkg.AutoByTastetate
	handler := NewHandler(Config{
		Submit: noopSubmit,
		AutoByTastetatus: func() runtimepkg.AutoByTastePublicStatus {
			return saved.PublicStatus()
		},
		SetAutoByTaste: func(state runtimepkg.AutoByTastetate) {
			saved = state
		},
	})
	server := httptest.NewServer(handler)
	defer server.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/api/gateway/projects/proj-1/AutoByTaste/events", nil)
	if err != nil {
		t.Fatalf("create request: %v", err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("subscribe AutoByTaste events: %v", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", res.StatusCode)
	}

	type sseFrame struct {
		event string
		data  map[string]any
	}
	frames := make(chan sseFrame, 8)
	scanErr := make(chan error, 1)
	go func() {
		scanErr <- scanSSE(res.Body, func(event string, data string) error {
			var payload map[string]any
			if strings.TrimSpace(data) != "" {
				if err := json.Unmarshal([]byte(data), &payload); err != nil {
					return err
				}
			}
			frames <- sseFrame{event: event, data: payload}
			return nil
		})
	}()

	select {
	case frame := <-frames:
		if frame.event != "ready" || frame.data["project_id"] != "proj-1" {
			t.Fatalf("unexpected ready frame: %#v", frame)
		}
	case err := <-scanErr:
		t.Fatalf("stream closed before ready frame: %v", err)
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for ready frame")
	}

	select {
	case err := <-scanErr:
		t.Fatalf("stream closed after ready frame: %v", err)
	case <-time.After(80 * time.Millisecond):
	}

	startResp, err := http.Post(server.URL+"/api/gateway/projects/proj-1/AutoByTaste/start", "application/json", strings.NewReader(`{"skill":"brainstorming","args":"make sign-in easier"}`))
	if err != nil {
		t.Fatalf("start AutoByTaste: %v", err)
	}
	defer startResp.Body.Close()
	if startResp.StatusCode != http.StatusCreated {
		body, _ := io.ReadAll(startResp.Body)
		t.Fatalf("start status = %d body=%s", startResp.StatusCode, string(body))
	}

	select {
	case frame := <-frames:
		if frame.event != "AutoByTaste_state_changed" || frame.data["project_id"] != "proj-1" {
			t.Fatalf("unexpected state frame: %#v", frame)
		}
		state, ok := frame.data["state"].(map[string]any)
		if !ok || state["active"] != true || state["skill"] != "brainstorming" || state["requirement"] != "make sign-in easier" {
			t.Fatalf("unexpected state payload: %#v", frame.data["state"])
		}
	case err := <-scanErr:
		t.Fatalf("stream closed before state frame: %v", err)
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for state frame")
	}

	cancel()
}

// TestGatewayProjectAutoByTastetartRequiresWritableRuntimeState verifies the behavior covered
// by gateway project AutoByTaste start requires writable runtime state.
func TestGatewayProjectAutoByTastetartRequiresWritableRuntimeState(t *testing.T) {
	handler := NewHandler(Config{Submit: noopSubmit})
	req := httptest.NewRequest(http.MethodPost, "/api/gateway/projects/proj/AutoByTaste/start", strings.NewReader(`{"skill":"brainstorming"}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503: %s", rec.Code, rec.Body.String())
	}
}

// TestSettingsValidateEndpointReportsSemanticErrors verifies the behavior covered by settings
// validate endpoint reports semantic errors.
func TestSettingsValidateEndpointReportsSemanticErrors(t *testing.T) {
	handler := NewHandler(Config{Submit: noopSubmit, CWD: t.TempDir(), ConfigHome: t.TempDir()})
	req := httptest.NewRequest(http.MethodPost, "/api/settings/validate", strings.NewReader(`{"rawJson":"{\"webUI\":{\"port\":70000}}"}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var body settingsValidationResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.OK || len(body.Errors) == 0 || body.Errors[0].Field != "webUI.port" {
		t.Fatalf("unexpected validation response: %+v", body)
	}
}

// TestSettingsResetEndpointRestoresDefaultSettings verifies the behavior covered by settings
// reset endpoint restores default settings.
func TestSettingsResetEndpointRestoresDefaultSettings(t *testing.T) {
	cwd := t.TempDir()
	handler := NewHandler(Config{Submit: noopSubmit, CWD: cwd, ConfigHome: t.TempDir(), Settings: config.WebUIConfig{Host: "0.0.0.0", Port: 9999}, PermissionMode: "workspace-write"})
	req := httptest.NewRequest(http.MethodPost, "/api/settings/reset", strings.NewReader(`{}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var body settingsResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.WebUI.Host != config.DefaultWebUIHost || body.WebUI.Port != config.DefaultWebUIPort {
		t.Fatalf("webUI = %+v, want defaults", body.WebUI)
	}
	if body.PermissionMode != config.PermissionDangerFullAccess.String() {
		t.Fatalf("permissionMode = %q", body.PermissionMode)
	}
	if !strings.Contains(body.RawJSON, `"webUI"`) || !strings.Contains(body.RawJSON, `"permissionMode"`) {
		t.Fatalf("raw JSON was not default settings: %s", body.RawJSON)
	}
}

// TestSettingsEndpointReturnsStructuredWorkspaceSettings verifies the behavior covered by
// settings endpoint returns structured workspace settings.
func TestSettingsEndpointReturnsStructuredWorkspaceSettings(t *testing.T) {
	dir := t.TempDir()
	configHome := filepath.Join(dir, "user", ".tastecode")
	settingsDir := filepath.Join(dir, ".tastecode")
	if err := os.MkdirAll(settingsDir, 0755); err != nil {
		t.Fatal(err)
	}
	raw := `{"teamAgent":{"laneCount":5,"privacy":"local_only","timeoutSeconds":120},"monitor":{"token":"monitor-secret-value"}}`
	if err := os.WriteFile(filepath.Join(settingsDir, "settings.json"), []byte(raw), 0644); err != nil {
		t.Fatal(err)
	}
	handler := NewHandler(Config{Submit: noopSubmit, CWD: dir, ConfigHome: configHome})

	req := httptest.NewRequest(http.MethodGet, "/api/settings", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET status = %d body=%s", rec.Code, rec.Body.String())
	}
	bodyRaw := rec.Body.String()
	if strings.Contains(bodyRaw, "monitor-secret-value") {
		t.Fatalf("settings response leaked secret: %s", bodyRaw)
	}
	var body settingsResponse
	if err := json.NewDecoder(strings.NewReader(bodyRaw)).Decode(&body); err != nil {
		t.Fatalf("decode settings: %v", err)
	}
	if body.Settings.TeamAgent.LaneCount != 5 || body.Settings.TeamAgent.Privacy != "local_only" || body.Settings.TeamAgent.TimeoutSeconds != 120 {
		t.Fatalf("structured team settings not returned: %+v", body.Settings.TeamAgent)
	}
	if !body.Secrets["monitor.token"].Configured {
		t.Fatalf("monitor token presence missing: %+v", body.Secrets)
	}
}

// TestSettingsEndpointStructuredSavePersistsAndRequiresRestart verifies the behavior covered
// by settings endpoint structured save persists and requires restart.
func TestSettingsEndpointStructuredSavePersistsAndRequiresRestart(t *testing.T) {
	dir := t.TempDir()
	configHome := filepath.Join(dir, "user", ".tastecode")
	settingsDir := filepath.Join(dir, ".tastecode")
	if err := os.MkdirAll(settingsDir, 0755); err != nil {
		t.Fatal(err)
	}
	initial := `{"custom":true,"monitor":{"token":"secret"}}`
	if err := os.WriteFile(filepath.Join(settingsDir, "settings.json"), []byte(initial), 0644); err != nil {
		t.Fatal(err)
	}
	handler := NewHandler(Config{Submit: noopSubmit, CWD: dir, ConfigHome: configHome})

	payload := `{"settings":{"teamAgent":{"laneCount":4,"isolateWorkspace":true,"privacy":"allow_cloud","timeoutSeconds":600},"monitor":{"name":"runtime","labels":{"team":"dev"},"snapshotIntervalMs":5000,"queueSize":128}}}`
	postReq := httptest.NewRequest(http.MethodPost, "/api/settings", strings.NewReader(payload))
	postRec := httptest.NewRecorder()
	handler.ServeHTTP(postRec, postReq)
	if postRec.Code != http.StatusOK {
		t.Fatalf("POST status = %d body=%s", postRec.Code, postRec.Body.String())
	}
	var body settingsResponse
	if err := json.NewDecoder(postRec.Body).Decode(&body); err != nil {
		t.Fatalf("decode settings: %v", err)
	}
	if !body.RestartRequired {
		t.Fatalf("structured save should require restart: %+v", body)
	}
	data, err := os.ReadFile(filepath.Join(settingsDir, "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"custom": true`) || !strings.Contains(string(data), `"token": "secret"`) || !strings.Contains(string(data), `"laneCount": 4`) {
		t.Fatalf("structured save did not preserve/merge settings: %s", data)
	}
}

// TestSettingsEndpointActiveRuntimeSaveAppliesAfterPersist verifies the behavior covered by
// settings endpoint active runtime save applies after persist.
func TestSettingsEndpointActiveRuntimeSaveAppliesAfterPersist(t *testing.T) {
	dir := t.TempDir()
	settingsDir := filepath.Join(dir, ".tastecode")
	if err := os.MkdirAll(settingsDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(settingsDir, "settings.json"), []byte(`{"custom":true}`), 0644); err != nil {
		t.Fatal(err)
	}
	var switched ProviderSwitchRequest
	handler := NewHandler(Config{
		Submit:     noopSubmit,
		CWD:        dir,
		ConfigHome: filepath.Join(dir, ".tastecode"),
		SwitchProvider: func(req ProviderSwitchRequest) (ProviderSwitchResult, error) {
			switched = req
			return ProviderSwitchResult{ID: req.ID, Provider: req.ID, Model: req.Model, BaseURL: req.BaseURL}, nil
		},
	})
	payload := `{"settings":{"teamAgent":{"laneCount":3,"isolateWorkspace":true,"privacy":"allow_cloud","timeoutSeconds":600},"activeRuntime":{"defaultProvider":"deepseek","model":"deepseek-chat"},"providers":{"deepseek":{"type":"deepseek","enabled":true,"baseURL":"https://api.deepseek.com/v1","auth":"api_key","openAIAPI":"chat_completions"}},"models":{"deepseek_chat":{"provider":"deepseek","model":"deepseek-chat","enabled":true}}}}`
	req := httptest.NewRequest(http.MethodPost, "/api/settings", strings.NewReader(payload))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var body settingsResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode settings: %v", err)
	}
	if body.RestartRequired {
		t.Fatalf("successful live apply should clear restartRequired: %+v", body)
	}
	if switched.ID != "deepseek" || switched.Model != "deepseek-chat" || switched.BaseURL != "https://api.deepseek.com/v1" {
		t.Fatalf("switch not called with active runtime: %+v", switched)
	}
	data, err := os.ReadFile(filepath.Join(settingsDir, "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"custom": true`) || !strings.Contains(string(data), `"defaultProvider": "deepseek"`) {
		t.Fatalf("settings not persisted before apply: %s", data)
	}
}

// TestSettingsEndpointActiveRuntimeLiveApplyFailureReturnsWarning verifies the behavior covered
// by settings endpoint active runtime live apply failure returns warning.
func TestSettingsEndpointActiveRuntimeLiveApplyFailureReturnsWarning(t *testing.T) {
	dir := t.TempDir()
	settingsDir := filepath.Join(dir, ".tastecode")
	if err := os.MkdirAll(settingsDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(settingsDir, "settings.json"), []byte(`{"custom":true}`), 0644); err != nil {
		t.Fatal(err)
	}
	handler := NewHandler(Config{
		Submit:     noopSubmit,
		CWD:        dir,
		ConfigHome: filepath.Join(dir, ".tastecode"),
		SwitchProvider: func(req ProviderSwitchRequest) (ProviderSwitchResult, error) {
			return ProviderSwitchResult{}, fmt.Errorf("provider unavailable")
		},
	})
	payload := `{"settings":{"teamAgent":{"laneCount":3,"isolateWorkspace":true,"privacy":"allow_cloud","timeoutSeconds":600},"activeRuntime":{"defaultProvider":"deepseek","model":"deepseek-chat"},"providers":{"deepseek":{"type":"deepseek","enabled":true,"baseURL":"https://api.deepseek.com/v1","auth":"api_key","openAIAPI":"chat_completions"}},"models":{"deepseek_chat":{"provider":"deepseek","model":"deepseek-chat","enabled":true}}}}`
	req := httptest.NewRequest(http.MethodPost, "/api/settings", strings.NewReader(payload))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var body settingsResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode settings: %v", err)
	}
	if !body.RestartRequired {
		t.Fatalf("live apply failure should require restart: %+v", body)
	}
	if !strings.Contains(strings.Join(body.Warnings, "\n"), "restart may be required") {
		t.Fatalf("warnings should mention restart: %+v", body.Warnings)
	}
	data, err := os.ReadFile(filepath.Join(settingsDir, "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"defaultProvider": "deepseek"`) || !strings.Contains(string(data), `"model": "deepseek-chat"`) {
		t.Fatalf("settings should remain persisted after live apply failure: %s", data)
	}
}

// TestSettingsEndpointStructuredSaveStoresProviderAPIKeyInUserSettings verifies the behavior
// covered by provider manager API key saves.
func TestSettingsEndpointStructuredSaveStoresProviderAPIKeyInUserSettings(t *testing.T) {
	dir := t.TempDir()
	configHome := filepath.Join(dir, "user", ".tastecode")
	handler := NewHandler(Config{Submit: noopSubmit, CWD: dir, ConfigHome: configHome})

	payload := `{"settings":{"teamAgent":{"laneCount":3,"isolateWorkspace":true,"privacy":"allow_cloud","timeoutSeconds":600},"providers":{"deepseek":{"type":"deepseek","enabled":true,"baseURL":"https://api.deepseek.com/v1","auth":"api_key","apiKey":"sk-test-secret"}},"models":{}}}`
	req := httptest.NewRequest(http.MethodPost, "/api/settings", strings.NewReader(payload))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "sk-test-secret") {
		t.Fatalf("response leaked provider API key: %s", rec.Body.String())
	}
	var body settingsResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode settings: %v", err)
	}
	state := body.Secrets["providers.deepseek.apiKey"]
	if !state.Configured || state.Source != "user settings" {
		t.Fatalf("provider key secret state missing from response: %+v", body.Secrets)
	}
	if provider, ok := body.Settings.Providers["deepseek"].(map[string]any); ok {
		if _, exists := provider["apiKey"]; exists {
			t.Fatalf("structured response should not include apiKey: %+v", provider)
		}
	} else {
		t.Fatalf("deepseek provider missing from response: %+v", body.Settings.Providers)
	}

	workspaceRaw, err := os.ReadFile(filepath.Join(dir, ".tastecode", "settings.json"))
	if err != nil {
		t.Fatalf("read workspace settings: %v", err)
	}
	if strings.Contains(string(workspaceRaw), "sk-test-secret") {
		t.Fatalf("workspace settings should not contain provider API key: %s", workspaceRaw)
	}
	userRaw, err := os.ReadFile(filepath.Join(configHome, "settings.json"))
	if err != nil {
		t.Fatalf("read user settings: %v", err)
	}
	if !strings.Contains(string(userRaw), "sk-test-secret") {
		t.Fatalf("user settings missing provider API key: %s", userRaw)
	}

	getReq := httptest.NewRequest(http.MethodGet, "/api/settings", nil)
	getRec := httptest.NewRecorder()
	handler.ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusOK {
		t.Fatalf("GET status = %d body=%s", getRec.Code, getRec.Body.String())
	}
	var getBody settingsResponse
	if err := json.NewDecoder(getRec.Body).Decode(&getBody); err != nil {
		t.Fatalf("decode get settings: %v", err)
	}
	if !getBody.Secrets["providers.deepseek.apiKey"].Configured {
		t.Fatalf("GET response missing user provider key secret state: %+v", getBody.Secrets)
	}
}

// TestSettingsEndpointStructuredSaveRejectsSecretPatch verifies the behavior covered by
// settings endpoint structured save rejects secret patch.
func TestSettingsEndpointStructuredSaveRejectsSecretPatch(t *testing.T) {
	dir := t.TempDir()
	handler := NewHandler(Config{Submit: noopSubmit, CWD: dir, ConfigHome: filepath.Join(dir, "user", ".tastecode")})
	payload := `{"settings":{"teamAgent":{"laneCount":4,"isolateWorkspace":true,"privacy":"allow_cloud","timeoutSeconds":600},"providers":{"openai":{"accessToken":"secret"}}}}`
	req := httptest.NewRequest(http.MethodPost, "/api/settings", strings.NewReader(payload))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d want 400 body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "structured settings cannot write") {
		t.Fatalf("validation response missing secret message: %s", rec.Body.String())
	}
}

// TestTurnStreamWriterCoalescesRapidTextFlushes verifies the behavior covered by turn stream
// writer coalesces rapid text flushes.
func TestTurnStreamWriterCoalescesRapidTextFlushes(t *testing.T) {
	var buf bytes.Buffer
	flusher := &countingFlusher{}
	writer := &streamWriter{
		encoder:       json.NewEncoder(&buf),
		flusher:       flusher,
		flushInterval: time.Hour,
	}

	writer.Write(streamEvent{Type: "start"})
	if flusher.count != 1 {
		t.Fatalf("start event flush count = %d, want 1", flusher.count)
	}

	writer.Write(streamEvent{Type: "text", Text: "a"})
	writer.Write(streamEvent{Type: "text", Text: "b"})
	if flusher.count != 1 {
		t.Fatalf("rapid text deltas should be coalesced, flush count = %d", flusher.count)
	}

	writer.Flush()
	if flusher.count != 2 {
		t.Fatalf("explicit flush should publish pending text, flush count = %d", flusher.count)
	}

	writer.Write(streamEvent{Type: "done"})
	if flusher.count != 3 {
		t.Fatalf("done event should flush immediately, flush count = %d", flusher.count)
	}

	var got []streamEvent
	if err := scanNDJSON(strings.NewReader(buf.String()), func(event streamEvent) error {
		got = append(got, event)
		return nil
	}); err != nil {
		t.Fatalf("scan writer output: %v", err)
	}
	if len(got) != 4 || got[0].Type != "start" || got[1].Text != "a" || got[2].Text != "b" || got[3].Type != "done" {
		t.Fatalf("unexpected stream events: %#v", got)
	}
}

type countingFlusher struct {
	count int
}

// countingFlusher.Flush implements the flush operation for the countingFlusher receiver.
func (f *countingFlusher) Flush() {
	f.count++
}

// TestSkillsAPIListCreateGetUpdateCopyDelete verifies the behavior covered by skills api list
// create get update copy delete.
func TestSkillsAPIListCreateGetUpdateCopyDelete(t *testing.T) {
	cwd := t.TempDir()
	handler := NewHandler(Config{CWD: cwd})

	createBody := strings.NewReader(`{"name":"API Reviewer","description":"Review APIs","markdown":"# API Reviewer"}`)
	createReq := httptest.NewRequest(http.MethodPost, "/api/skills", createBody)
	createReq.Header.Set("Content-Type", "application/json")
	createRec := httptest.NewRecorder()
	handler.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create status = %d body = %s", createRec.Code, createRec.Body.String())
	}
	var createResp struct {
		Skill struct {
			ID string `json:"id"`
		} `json:"skill"`
	}
	if err := json.Unmarshal(createRec.Body.Bytes(), &createResp); err != nil {
		t.Fatalf("decode create: %v", err)
	}
	if createResp.Skill.ID != "project:api-reviewer" {
		t.Fatalf("skill id = %q", createResp.Skill.ID)
	}

	listReq := httptest.NewRequest(http.MethodGet, "/api/skills", nil)
	listRec := httptest.NewRecorder()
	handler.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("list status = %d body = %s", listRec.Code, listRec.Body.String())
	}
	if !strings.Contains(listRec.Body.String(), "API Reviewer") {
		t.Fatalf("list body missing skill: %s", listRec.Body.String())
	}

	getReq := httptest.NewRequest(http.MethodGet, "/api/skills/project:api-reviewer", nil)
	getRec := httptest.NewRecorder()
	handler.ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusOK || !strings.Contains(getRec.Body.String(), "# API Reviewer") {
		t.Fatalf("get status/body = %d %s", getRec.Code, getRec.Body.String())
	}

	updateReq := httptest.NewRequest(http.MethodPut, "/api/skills/project:api-reviewer", strings.NewReader(`{"markdown":"---\nname: API Reviewer\n---\n\n# Changed"}`))
	updateReq.Header.Set("Content-Type", "application/json")
	updateRec := httptest.NewRecorder()
	handler.ServeHTTP(updateRec, updateReq)
	if updateRec.Code != http.StatusOK || !strings.Contains(updateRec.Body.String(), "# Changed") {
		t.Fatalf("update status/body = %d %s", updateRec.Code, updateRec.Body.String())
	}

	copyReq := httptest.NewRequest(http.MethodPost, "/api/skills/project:api-reviewer/copy", strings.NewReader(`{"name":"API Reviewer Copy"}`))
	copyReq.Header.Set("Content-Type", "application/json")
	copyRec := httptest.NewRecorder()
	handler.ServeHTTP(copyRec, copyReq)
	if copyRec.Code != http.StatusCreated || !strings.Contains(copyRec.Body.String(), "api-reviewer-copy") {
		t.Fatalf("copy status/body = %d %s", copyRec.Code, copyRec.Body.String())
	}

	deleteReq := httptest.NewRequest(http.MethodDelete, "/api/skills/project:api-reviewer", nil)
	deleteRec := httptest.NewRecorder()
	handler.ServeHTTP(deleteRec, deleteReq)
	if deleteRec.Code != http.StatusNoContent {
		t.Fatalf("delete status/body = %d %s", deleteRec.Code, deleteRec.Body.String())
	}
}

// TestProviderModelProfilesCRUDPersistsCompactContextWindow verifies the behavior covered by
// provider model profiles crud persists compact context window.
func TestProviderModelProfilesCRUDPersistsCompactContextWindow(t *testing.T) {
	workspace := t.TempDir()
	configHome := filepath.Join(t.TempDir(), "home", ".tastecode")
	if err := os.MkdirAll(configHome, 0755); err != nil {
		t.Fatal(err)
	}
	initial := `{
  "permissionMode": "plan",
  "models": {
    "existing": {"provider": "openai", "model": "gpt-4.1", "contextWindow": 128000}
  }
}`
	userSettingsPath := filepath.Join(configHome, "settings.json")
	if err := os.WriteFile(userSettingsPath, []byte(initial), 0644); err != nil {
		t.Fatal(err)
	}
	handler := NewHandler(Config{Submit: noopSubmit, CWD: workspace, ConfigHome: configHome})

	body := strings.NewReader(`{
  "provider": "local",
  "model": "qwen/qwen3-coder",
  "capabilities": ["tools", "reasoning"],
  "contextWindow": 131072,
  "compactContextWindow": 65536,
  "maxOutputTokens": 4096,
  "enabled": true
}`)
	req := httptest.NewRequest(http.MethodPut, "/api/providers/model-profiles/local-coder", body)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("put status = %d body=%s", rec.Code, rec.Body.String())
	}

	listReq := httptest.NewRequest(http.MethodGet, "/api/providers/model-profiles", nil)
	listRec := httptest.NewRecorder()
	handler.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("list status = %d body=%s", listRec.Code, listRec.Body.String())
	}
	var listed providerModelProfilesResponse
	if err := json.Unmarshal(listRec.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	var found providerModelProfileDTO
	for _, profile := range listed.Models {
		if profile.ID == "local-coder" {
			found = profile
			break
		}
	}
	if found.ID == "" {
		t.Fatalf("local-coder missing from list: %+v", listed.Models)
	}
	if found.CompactContextWindow != 65536 {
		t.Fatalf("compactContextWindow = %d, want 65536", found.CompactContextWindow)
	}
	if found.ContextWindow != 131072 {
		t.Fatalf("contextWindow = %d, want 131072", found.ContextWindow)
	}

	data, err := os.ReadFile(userSettingsPath)
	if err != nil {
		t.Fatal(err)
	}
	var persisted map[string]any
	if err := json.Unmarshal(data, &persisted); err != nil {
		t.Fatal(err)
	}
	if persisted["permissionMode"] != "plan" {
		t.Fatalf("unrelated setting was not preserved: %+v", persisted)
	}
	models := persisted["models"].(map[string]any)
	localRaw, ok := models["local-coder"]
	if !ok {
		t.Fatalf("persisted local-coder missing: %+v", models)
	}
	local := localRaw.(map[string]any)
	if got := local["compactContextWindow"]; got != float64(65536) {
		t.Fatalf("persisted compactContextWindow = %#v", got)
	}
	if _, ok := models["existing"]; !ok {
		t.Fatalf("existing model profile was not preserved: %+v", models)
	}

	deleteReq := httptest.NewRequest(http.MethodDelete, "/api/providers/model-profiles/local-coder", nil)
	deleteRec := httptest.NewRecorder()
	handler.ServeHTTP(deleteRec, deleteReq)
	if deleteRec.Code != http.StatusOK {
		t.Fatalf("delete status = %d body=%s", deleteRec.Code, deleteRec.Body.String())
	}
	data, err = os.ReadFile(userSettingsPath)
	if err != nil {
		t.Fatal(err)
	}
	persisted = map[string]any{}
	if err := json.Unmarshal(data, &persisted); err != nil {
		t.Fatal(err)
	}
	models = persisted["models"].(map[string]any)
	if _, ok := models["local-coder"]; ok {
		t.Fatalf("deleted model profile still present: %+v", models)
	}
	if _, ok := models["existing"]; !ok {
		t.Fatalf("existing model profile was not preserved after delete: %+v", models)
	}
}

// TestProviderModelProfileRejectsCompactWindowAboveContextWindow verifies the behavior covered
// by provider model profile rejects compact window above context window.
func TestProviderModelProfileRejectsCompactWindowAboveContextWindow(t *testing.T) {
	workspace := t.TempDir()
	handler := NewHandler(Config{Submit: noopSubmit, CWD: workspace})
	body := strings.NewReader(`{"provider":"local","model":"tiny","contextWindow":4096,"compactContextWindow":8192}`)
	req := httptest.NewRequest(http.MethodPut, "/api/providers/model-profiles/tiny", body)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "compactContextWindow") {
		t.Fatalf("error should mention compactContextWindow: %s", rec.Body.String())
	}
}

func TestProviderModelsCodexRequestWithoutBaseURLReturnsOAuthGuidance(t *testing.T) {
	t.Setenv("CODEX_HOME", t.TempDir())
	handler := NewHandler(Config{Submit: noopSubmit, CWD: t.TempDir()})

	req := httptest.NewRequest(http.MethodPost, "/api/providers/models", strings.NewReader(`{"id":"codex"}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var body providerModelsResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(body.Models) != 0 {
		t.Fatalf("models = %#v, want none", body.Models)
	}
	if !strings.Contains(body.Error, "Codex OAuth is not ready") {
		t.Fatalf("error = %q, want Codex OAuth guidance", body.Error)
	}
	if strings.Contains(body.Error, "baseUrl") {
		t.Fatalf("error = %q, should not require baseUrl for Codex", body.Error)
	}
}

func TestIsCodexProviderModelRequestAliases(t *testing.T) {
	cases := []providerModelsRequest{
		{ID: "codex"},
		{ID: "chatgpt"},
		{ID: "openai-codex"},
		{ID: "openai_codex"},
		{Type: "codex"},
		{Auth: "codex"},
		{OAuthProvider: "codex"},
	}
	for _, tc := range cases {
		if !isCodexProviderModelRequest(tc) {
			t.Fatalf("isCodexProviderModelRequest(%+v) = false, want true", tc)
		}
	}
	if isCodexProviderModelRequest(providerModelsRequest{ID: "local", Type: "openai-compatible"}) {
		t.Fatal("local openai-compatible request detected as Codex")
	}
}

// TestProviderModelProfilesPersistInUserSettings verifies model profiles are saved outside the project settings scope.
func TestProviderModelProfilesPersistInUserSettings(t *testing.T) {
	workspace := t.TempDir()
	configHome := filepath.Join(t.TempDir(), "home", ".tastecode")
	handler := NewHandler(Config{Submit: noopSubmit, CWD: workspace, ConfigHome: configHome})
	body := strings.NewReader(`{"provider":"zai","model":"glm-4.5","contextWindow":128000}`)
	req := httptest.NewRequest(http.MethodPut, "/api/providers/model-profiles/zai-large", body)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("put status = %d body=%s", rec.Code, rec.Body.String())
	}
	projectSettings := filepath.Join(workspace, ".tastecode", "settings.json")
	if _, err := os.Stat(projectSettings); !os.IsNotExist(err) {
		t.Fatalf("project settings should not be written for user provider profile, stat err=%v", err)
	}
	userSettingsPath := filepath.Join(configHome, "settings.json")
	data, err := os.ReadFile(userSettingsPath)
	if err != nil {
		t.Fatalf("read user settings: %v", err)
	}
	var settings map[string]any
	if err := json.Unmarshal(data, &settings); err != nil {
		t.Fatalf("parse user settings: %v", err)
	}
	models, ok := settings["models"].(map[string]any)
	if !ok {
		t.Fatalf("models missing from user settings: %s", data)
	}
	profile, ok := models["zai-large"].(map[string]any)
	if !ok || profile["provider"] != "zai" || profile["model"] != "glm-4.5" {
		t.Fatalf("unexpected profile in user settings: %#v", profile)
	}

	getReq := httptest.NewRequest(http.MethodGet, "/api/providers/model-profiles", nil)
	getRec := httptest.NewRecorder()
	handler.ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusOK {
		t.Fatalf("get status = %d body=%s", getRec.Code, getRec.Body.String())
	}
	if !strings.Contains(getRec.Body.String(), "zai-large") {
		t.Fatalf("get profiles did not include user profile: %s", getRec.Body.String())
	}
}

// TestSettingsResponsePrefersUserSettings verifies the settings editor defaults to the user settings scope.
func TestSettingsResponsePrefersUserSettings(t *testing.T) {
	workspace := t.TempDir()
	configHome := filepath.Join(t.TempDir(), "home", ".tastecode")
	if err := os.MkdirAll(filepath.Join(workspace, ".tastecode"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, ".tastecode", "settings.json"), []byte(`{"defaultProvider":"project"}`), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(configHome, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(configHome, "settings.json"), []byte(`{"defaultProvider":"user","providers":{"zai":{"apiKey":"secret"}}}`), 0644); err != nil {
		t.Fatal(err)
	}
	handler := NewHandler(Config{Submit: noopSubmit, CWD: workspace, ConfigHome: configHome})
	req := httptest.NewRequest(http.MethodGet, "/api/settings", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var body settingsResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode settings: %v", err)
	}
	if body.SettingsPath != filepath.ToSlash(filepath.Join(configHome, "settings.json")) {
		t.Fatalf("SettingsPath = %q, want user settings", body.SettingsPath)
	}
	if !strings.Contains(body.RawJSON, `"defaultProvider":"user"`) {
		t.Fatalf("RawJSON should use user settings: %s", body.RawJSON)
	}
	if strings.Contains(body.RawJSON, "secret") || !strings.Contains(body.RawJSON, "********") {
		t.Fatalf("RawJSON should redact user API key: %s", body.RawJSON)
	}
	if body.ProjectSettingsPath != filepath.ToSlash(filepath.Join(workspace, ".tastecode", "settings.json")) {
		t.Fatalf("ProjectSettingsPath = %q", body.ProjectSettingsPath)
	}
	if body.UserSettingsPath != filepath.ToSlash(filepath.Join(configHome, "settings.json")) {
		t.Fatalf("UserSettingsPath = %q", body.UserSettingsPath)
	}
}

func TestWorkforceHubWakesOnTeamMonitorEvent(t *testing.T) {
	oldInterval := workforcePubSubInterval
	workforcePubSubInterval = time.Hour
	t.Cleanup(func() { workforcePubSubInterval = oldInterval })

	workspaceRoot := t.TempDir()
	broker := runtimepkg.NewTeamMonitorBroker(10)
	var status atomic.Value
	status.Store(&tui.BubbleREPLWorkforceEvent{})
	server := newServer(Config{
		Submit:            noopSubmit,
		CWD:               workspaceRoot,
		TeamMonitorBroker: broker,
		WorkforceStatus: func() *tui.BubbleREPLWorkforceEvent {
			if workforce, ok := status.Load().(*tui.BubbleREPLWorkforceEvent); ok {
				return workforce
			}
			return nil
		},
	})
	updates, unsubscribe := server.workforceHub.Subscribe(workspaceRoot)
	defer unsubscribe()

	status.Store(&tui.BubbleREPLWorkforceEvent{Teams: []tui.BubbleREPLTeamStatus{{TeamID: "team-live", Status: "running"}}})
	broker.Publish(runtimepkg.TeamMonitorEvent{
		Type:   runtimepkg.TeamMonitorEventAgentActivityChanged,
		TeamID: "team-live",
		Payload: map[string]any{
			"workspace_root": workspaceRoot,
		},
	})

	select {
	case got := <-updates:
		if got.Type != "workforce" || got.Workforce == nil || len(got.Workforce.Teams) != 1 || got.Workforce.Teams[0].TeamID != "team-live" {
			t.Fatalf("unexpected workforce event: %#v", got)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for monitor-triggered workforce event")
	}
}

func TestTodosEndpointReadsBadgerSessionTodosForChatID(t *testing.T) {
	workspaceRoot := t.TempDir()
	badgerPath := filepath.Join(t.TempDir(), "badger")
	t.Setenv("TASTECODE_BADGER_KV_PATH", badgerPath)
	t.Setenv("TASTECODE_BADGER_KV_DISABLE", "")

	store, err := kvstore.Open(badgerPath)
	if err != nil {
		t.Fatalf("open badger store: %v", err)
	}
	defer store.Close()

	activeTodos := []byte(`[
		{"content":"Patch todo status","activeForm":"Patching todo status","status":"completed"},
		{"content":"Verify client refresh","activeForm":"Verifying client refresh","status":"in_progress"}
	]`)
	otherTodos := []byte(`[{"content":"Wrong chat todo","status":"pending"}]`)
	if err := store.Put(kvstore.SessionTodosNamespace(workspaceRoot), kvstore.SessionTodoKey("chat-active"), activeTodos); err != nil {
		t.Fatalf("write active badger todos: %v", err)
	}
	if err := store.Put(kvstore.SessionTodosNamespace(workspaceRoot), kvstore.SessionTodoKey("other-chat"), otherTodos); err != nil {
		t.Fatalf("write other badger todos: %v", err)
	}

	legacyPath, err := sessionpkg.TodoStorePath(workspaceRoot, "chat-active", "")
	if err != nil {
		t.Fatalf("legacy todo path: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(legacyPath), 0o755); err != nil {
		t.Fatalf("mkdir legacy todo dir: %v", err)
	}
	if err := os.WriteFile(legacyPath, []byte(`[{"content":"Stale legacy todo","status":"pending"}]`), 0o644); err != nil {
		t.Fatalf("write stale legacy todo: %v", err)
	}

	handler := NewHandler(Config{Submit: noopSubmit, CWD: workspaceRoot, SessionID: "server-session"})
	req := httptest.NewRequest(http.MethodGet, "/api/todos?chatId=chat-active", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var body todosResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode todos: %v", err)
	}
	if body.Error != "" {
		t.Fatalf("unexpected error: %+v", body)
	}
	if len(body.Todos) != 2 {
		t.Fatalf("todos len = %d, want 2: %+v", len(body.Todos), body)
	}
	if body.Todos[0].Content != "Patch todo status" || body.Todos[0].Status != "completed" {
		t.Fatalf("expected badger active todo, got: %+v", body.Todos[0])
	}
	if body.Todos[1].Content != "Verify client refresh" || body.Todos[1].Status != "in_progress" {
		t.Fatalf("expected badger progress todo, got: %+v", body.Todos[1])
	}
	if strings.Contains(body.Source, legacyPath) {
		t.Fatalf("source should be badger, got legacy path %q", body.Source)
	}
}

// TestPluginMCPStatusResponseUsesDeclaredToolsWithoutDiscovery verifies the MCP plugin status
// card lists manifest-declared tools before a live MCP manager has cached runtime discovery.
func TestPluginMCPStatusResponseUsesDeclaredToolsWithoutDiscovery(t *testing.T) {
	s := &Server{}
	resp := s.pluginMCPStatusResponse(&pluginpkg.RegisteredPlugin{
		Metadata: pluginpkg.PluginMetadata{ID: "codegraph-mcp@bundled"},
		McpServers: map[string]pluginpkg.PluginMcpServerSpec{
			"codegraph": {
				Transport:  "stdio",
				Command:    "./bin/codegraph-mcp",
				SmokeTests: []pluginpkg.PluginMcpSmokeTestSpec{{Name: "status", Tool: "codegraph_status"}},
				Tools: []pluginpkg.PluginMcpToolSpec{
					{Name: "codegraph_status", Description: "Return status."},
					{Name: "codegraph_references", Description: "Retrieve repository knowledge."},
				},
			},
		},
	})
	if got, want := resp.Summary.ToolCount, 2; got != want {
		t.Fatalf("tool count = %d, want %d: %+v", got, want, resp.Summary.Tools)
	}
	if strings.Join(resp.Summary.ToolNames, ",") != "codegraph_references,codegraph_status" {
		t.Fatalf("tool names = %v", resp.Summary.ToolNames)
	}
	if len(resp.Servers) != 1 || len(resp.Servers[0].SmokeTests) != 1 {
		t.Fatalf("unexpected servers/smoke tests: %+v", resp.Servers)
	}
}

func TestVoiceTranscribePreflightAllowsMobileMultipartHeaders(t *testing.T) {
	handler := NewHandler(Config{
		Submit:             noopSubmit,
		Provider:           "local",
		ProviderHealth:     "ok",
		SessionID:          "session-voice-preflight",
		CWD:                t.TempDir(),
		PermissionMode:     "workspace-write",
		PublicBaseURL:      "https://backend.autobytaste.uk",
		RequirePairingAuth: true,
	})

	req := httptest.NewRequest(http.MethodOptions, "/api/voice/transcribe", nil)
	req.Host = "backend.autobytaste.uk"
	req.Header.Set("Origin", "https://code.autobytaste.uk")
	req.Header.Set("Access-Control-Request-Method", "POST")
	req.Header.Set("Access-Control-Request-Headers", "authorization, content-type, x-requested-with")
	req.Header.Set("Access-Control-Request-Private-Network", "true")
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d body=%s, want 204", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "https://code.autobytaste.uk" {
		t.Fatalf("Access-Control-Allow-Origin = %q", got)
	}
	if got := rec.Header().Get("Access-Control-Allow-Headers"); got != "authorization, content-type, x-requested-with" {
		t.Fatalf("Access-Control-Allow-Headers = %q", got)
	}
	if got := rec.Header().Get("Access-Control-Allow-Private-Network"); got != "true" {
		t.Fatalf("Access-Control-Allow-Private-Network = %q, want true", got)
	}
	if got := rec.Header().Get("Access-Control-Max-Age"); got != "600" {
		t.Fatalf("Access-Control-Max-Age = %q, want 600", got)
	}
}
