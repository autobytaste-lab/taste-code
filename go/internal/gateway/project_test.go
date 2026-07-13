// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package gateway

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestProjectServiceRegistersAndBlocksPathEscape verifies the behavior covered by project
// service registers and blocks path escape.
func TestProjectServiceRegistersAndBlocksPathEscape(t *testing.T) {
	ctx := context.Background()
	repo := NewMemoryRepository()
	now := time.Unix(1700000000, 0).UTC()
	service := NewProjectService(repo, func() time.Time { return now })

	root := t.TempDir()
	inside := filepath.Join(root, "README.md")
	if err := os.WriteFile(inside, []byte("hello"), 0o644); err != nil {
		t.Fatalf("write inside file: %v", err)
	}

	project, err := service.OpenProject(ctx, root, "Demo")
	if err != nil {
		t.Fatalf("OpenProject: %v", err)
	}
	if project.ID == "" || !project.Trusted {
		t.Fatalf("project = %#v", project)
	}

	resolved, err := service.ResolveProjectPath(ctx, project.ID, "README.md")
	if err != nil {
		t.Fatalf("ResolveProjectPath inside: %v", err)
	}
	if resolved != inside {
		t.Fatalf("resolved = %q want %q", resolved, inside)
	}

	if _, err := service.ResolveProjectPath(ctx, project.ID, "../outside.txt"); err == nil {
		t.Fatalf("path escape was allowed")
	}

	outsideDir := t.TempDir()
	if err := os.Symlink(outsideDir, filepath.Join(root, "escape")); err != nil {
		t.Skipf("symlink not supported: %v", err)
	}
	if _, err := service.ResolveProjectPath(ctx, project.ID, "escape/created.txt"); err == nil {
		t.Fatalf("symlink path escape was allowed")
	}
}
