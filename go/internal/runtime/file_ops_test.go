package runtime

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestIsBinaryFileReadsOnlyProbeWindow verifies the behavior covered by is binary file reads
// only probe window.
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

// TestReadFileAllowsLargeTextAfterBoundedBinaryProbe verifies the behavior covered by read
// file allows large text after bounded binary probe.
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

// TestReadFileClampsInvalidOffsetAndLimit verifies the behavior covered by read file clamps
// invalid offset and limit.
func TestReadFileClampsInvalidOffsetAndLimit(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "read-invalid-range.txt")
	if err := os.WriteFile(path, []byte("one\ntwo\nthree"), 0o644); err != nil {
		t.Fatalf("write test file: %v", err)
	}

	output, err := ReadFile(path, intPtr(-10), intPtr(2))
	if err != nil {
		t.Fatalf("negative offset should be clamped, got error: %v", err)
	}
	if output.File.Content != "one\ntwo" || output.File.StartLine != 1 || output.File.NumLines != 2 {
		t.Fatalf("unexpected clamped negative-offset output: %+v", output.File)
	}

	output, err = ReadFile(path, intPtr(1), intPtr(-5))
	if err != nil {
		t.Fatalf("negative limit should be clamped, got error: %v", err)
	}
	if output.File.Content != "" || output.File.StartLine != 2 || output.File.NumLines != 0 {
		t.Fatalf("unexpected clamped negative-limit output: %+v", output.File)
	}
}

// TestIsBinaryFileDetectsNullInsideProbeWindow verifies the behavior covered by is binary file
// detects null inside probe window.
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

// TestApplyLimitIntsClampsOffset verifies the behavior covered by apply limit ints clamps offset.
func TestApplyLimitIntsClampsOffset(t *testing.T) {
	result := applyLimitInts([]string{"one", "two"}, intPtr(10), intPtr(5))
	if len(result.items) != 0 {
		t.Fatalf("items = %v, want empty", result.items)
	}
	if result.aappliedOffset == nil || *result.aappliedOffset != 2 {
		t.Fatalf("applied offset = %v, want clamped offset 2", result.aappliedOffset)
	}

	result = applyLimitInts([]string{"one", "two"}, nil, intPtr(-4))
	if strings.Join(result.items, ",") != "one,two" {
		t.Fatalf("negative offset items = %v, want original items", result.items)
	}
}

func TestGrepSearchFilesModeReportsMatchCount(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "demo.go")
	if err := os.WriteFile(path, []byte("needle\nother\nneedle\n"), 0o644); err != nil {
		t.Fatalf("write test file: %v", err)
	}

	output, err := GrepSearch(&GrepSearchInput{
		Pattern: "needle",
		Path:    stringPtr(dir),
	})
	if err != nil {
		t.Fatalf("GrepSearch returned error: %v", err)
	}
	if output.NumFiles != 1 {
		t.Fatalf("NumFiles = %d; want 1", output.NumFiles)
	}
	if output.NumMatches == nil || *output.NumMatches != 2 {
		t.Fatalf("NumMatches = %v; want 2", output.NumMatches)
	}
}
