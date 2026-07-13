// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package knowledgegraph

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// TestBuildSyntheticWorkspaceSmoke verifies the behavior covered by build synthetic workspace smoke.
func TestBuildSyntheticWorkspaceSmoke(t *testing.T) {
	root := t.TempDir()
	for i := 0; i < 80; i++ {
		writeTestFile(t, filepath.Join(root, fmt.Sprintf("pkg%02d", i%8), fmt.Sprintf("file%02d.go", i)), fmt.Sprintf(`package pkg%02d

func Feature%02d() {}
`, i%8, i))
	}
	graph, result, err := Build(root)
	if err != nil {
		t.Fatalf("Build synthetic workspace failed: %v", err)
	}
	if result.FileCount != 80 || len(graph.Nodes) < 160 {
		t.Fatalf("unexpected synthetic graph size: result=%+v nodes=%d", result, len(graph.Nodes))
	}
}

// BenchmarkBuildSyntheticGoWorkspace measures the performance of build synthetic go workspace.
func BenchmarkBuildSyntheticGoWorkspace(b *testing.B) {
	root := b.TempDir()
	for i := 0; i < 200; i++ {
		writeBenchmarkFile(b, filepath.Join(root, fmt.Sprintf("pkg%02d", i%10), fmt.Sprintf("file%03d.go", i)), fmt.Sprintf(`package pkg%02d

type Service%03d struct{}

func (s *Service%03d) Run() {
	helper%03d()
}

func helper%03d() {}
`, i%10, i, i, i, i))
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, _, err := Build(root); err != nil {
			b.Fatalf("Build failed: %v", err)
		}
	}
}

// writeBenchmarkFile implements the write benchmark file operation.
func writeBenchmarkFile(b *testing.B, path, content string) {
	b.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		b.Fatalf("mkdir failed: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		b.Fatalf("write file failed: %v", err)
	}
}
