// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestServerReadsAndWritesProjectFilesInsideBoundary verifies the behavior covered by server
// reads and writes project files inside boundary.
func TestServerReadsAndWritesProjectFilesInsideBoundary(t *testing.T) {
	ctx := context.Background()
	repo, _, credential, server := testGatewayServerWithAuth(t)
	project, _ := NewProjectService(repo, func() time.Time { return time.Unix(1700000000, 0).UTC() }).OpenProject(ctx, t.TempDir(), "Demo")

	req := httptest.NewRequest(http.MethodPut, "/api/gateway/projects/"+string(project.ID)+"/files", bytes.NewBufferString(`{"path":"notes/hello.txt","content":"hello gateway"}`))
	req.Header.Set("Authorization", "Bearer "+credential)
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("write status = %d body=%s", rec.Code, rec.Body.String())
	}
	if got, err := os.ReadFile(filepath.Join(project.WorkspacePath, "notes", "hello.txt")); err != nil || string(got) != "hello gateway" {
		t.Fatalf("file content = %q err=%v", got, err)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/gateway/projects/"+string(project.ID)+"/files?path=notes/hello.txt", nil)
	req.Header.Set("Authorization", "Bearer "+credential)
	rec = httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("read status = %d body=%s", rec.Code, rec.Body.String())
	}
	var output map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &output); err != nil {
		t.Fatalf("decode output: %v", err)
	}
	if output["content"] != "hello gateway" || output["path"] != "notes/hello.txt" {
		t.Fatalf("unexpected output: %#v", output)
	}
}

// TestServerRejectsFilePathEscape verifies the behavior covered by server rejects file path escape.
func TestServerRejectsFilePathEscape(t *testing.T) {
	repo, _, credential, server := testGatewayServerWithAuth(t)
	project, _ := NewProjectService(repo, time.Now).OpenProject(context.Background(), t.TempDir(), "Demo")
	req := httptest.NewRequest(http.MethodPut, "/api/gateway/projects/"+string(project.ID)+"/files", bytes.NewBufferString(`{"path":"../escape.txt","content":"no"}`))
	req.Header.Set("Authorization", "Bearer "+credential)
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
}

// TestServerRejectsSymlinkFilePathEscape verifies the behavior covered by server rejects
// symlink file path escape.
func TestServerRejectsSymlinkFilePathEscape(t *testing.T) {
	repo, _, credential, server := testGatewayServerWithAuth(t)
	root := t.TempDir()
	project, _ := NewProjectService(repo, time.Now).OpenProject(context.Background(), root, "Demo")
	outsideDir := t.TempDir()
	if err := os.Symlink(outsideDir, filepath.Join(root, "escape")); err != nil {
		t.Skipf("symlink not supported: %v", err)
	}

	req := httptest.NewRequest(http.MethodPut, "/api/gateway/projects/"+string(project.ID)+"/files", bytes.NewBufferString(`{"path":"escape/created.txt","content":"no"}`))
	req.Header.Set("Authorization", "Bearer "+credential)
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(filepath.Join(outsideDir, "created.txt")); !os.IsNotExist(err) {
		t.Fatalf("outside file should not be created, err=%v", err)
	}
}

// testGatewayServerWithAuth implements the test gateway server with auth operation.
func testGatewayServerWithAuth(t *testing.T) (*MemoryRepository, *AuthService, string, *Server) {
	t.Helper()
	ctx := context.Background()
	repo := NewMemoryRepository()
	now := time.Unix(1700000000, 0).UTC()
	auth := NewAuthService(repo, func() time.Time { return now })
	owner, err := auth.BootstrapOwner(ctx)
	if err != nil {
		t.Fatalf("BootstrapOwner: %v", err)
	}
	pairing, err := auth.StartPairing(ctx, owner.ID, "test")
	if err != nil {
		t.Fatalf("StartPairing: %v", err)
	}
	credential, _, err := auth.CompletePairing(ctx, pairing.PairingID, pairing.Code)
	if err != nil {
		t.Fatalf("CompletePairing: %v", err)
	}
	server := NewServer(ServerConfig{Repository: repo, Auth: auth, Audit: NewAuditService(repo, func() time.Time { return now }, 7*24*time.Hour), Projects: NewProjectService(repo, func() time.Time { return now }), Workers: NewWorkerManager(repo, func() time.Time { return now }), Sandbox: NewDefaultSandboxAdapter(), Runtime: NewMemoryRuntimeBridge(func() time.Time { return now })})
	return repo, auth, credential, server
}
