package runtime

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIsBinaryFileReadsOnlyProbeWindow(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "large-text-with-late-null.txt")

	content := bytes.Repeat([]byte("a"), binaryProbeSize+1024)
	content[binaryProbeSize+128] = 0
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatalf("write test file: %v", err)
	}

	binary, err := isBinaryFile(path)
	if err != nil {
		t.Fatalf("isBinaryFile returned error: %v", err)
	}
	if binary {
		t.Fatal("null byte after the probe window should not mark file as binary")
	}
}

func TestReadFileAllowsLargeTextAfterBoundedBinaryProbe(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "large-text.txt")
	content := strings.Repeat("x", binaryProbeSize+2048) + "\nlast line"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write test file: %v", err)
	}

	output, err := ReadFile(path, nil, nil)
	if err != nil {
		t.Fatalf("ReadFile returned error: %v", err)
	}
	if output.File.TotalLines != 2 {
		t.Fatalf("TotalLines = %d; want 2", output.File.TotalLines)
	}
	if !strings.Contains(output.File.Content, "last line") {
		t.Fatalf("ReadFile content did not include expected trailing content")
	}
}

func TestIsBinaryFileDetectsNullInsideProbeWindow(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "early-null.bin")
	content := append(bytes.Repeat([]byte("a"), 32), 0, 'b')
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatalf("write test file: %v", err)
	}

	binary, err := isBinaryFile(path)
	if err != nil {
		t.Fatalf("isBinaryFile returned error: %v", err)
	}
	if !binary {
		t.Fatal("null byte inside the probe window should mark file as binary")
	}
}
