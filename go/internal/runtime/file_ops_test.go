// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"bytes"
	"encoding/json"
	"fmt"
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

// TestReadFileSoftLimitsLargeUnboundedReads verifies large full-file reads are bounded unless
// the caller asks for a specific range.
func TestReadFileSoftLimitsLargeUnboundedReads(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "large-read.txt")
	var lines []string
	for i := 0; i < defaultReadFileSoftLineLimit+25; i++ {
		lines = append(lines, fmt.Sprintf("line-%03d", i))
	}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o644); err != nil {
		t.Fatalf("write test file: %v", err)
	}

	output, err := ReadFile(path, nil, nil)
	if err != nil {
		t.Fatalf("ReadFile returned error: %v", err)
	}
	if output.File.NumLines != defaultReadFileSoftLineLimit {
		t.Fatalf("NumLines = %d, want soft limit %d", output.File.NumLines, defaultReadFileSoftLineLimit)
	}
	if output.File.TotalLines != len(lines) {
		t.Fatalf("TotalLines = %d, want %d", output.File.TotalLines, len(lines))
	}
	if output.Note == nil || !strings.Contains(*output.Note, "offset and limit") {
		t.Fatalf("missing bounded-read note: %#v", output.Note)
	}
	if strings.Contains(output.File.Content, "line-424") {
		t.Fatal("unbounded read included content past the soft line limit")
	}
}

// TestReadFileExplicitRangeBypassesSoftLimit verifies targeted reads preserve the requested
// range even for large files.
func TestReadFileExplicitRangeBypassesSoftLimit(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "large-read-range.txt")
	var lines []string
	for i := 0; i < defaultReadFileSoftLineLimit+25; i++ {
		lines = append(lines, fmt.Sprintf("line-%03d", i))
	}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o644); err != nil {
		t.Fatalf("write test file: %v", err)
	}

	output, err := ReadFile(path, intPtr(defaultReadFileSoftLineLimit), intPtr(25))
	if err != nil {
		t.Fatalf("ReadFile returned error: %v", err)
	}
	if output.File.NumLines != 25 || output.File.StartLine != defaultReadFileSoftLineLimit+1 {
		t.Fatalf("unexpected ranged output: %+v", output.File)
	}
	if output.Note != nil {
		t.Fatalf("ranged read should not carry soft-limit note: %q", *output.Note)
	}
	if !strings.Contains(output.File.Content, "line-424") {
		t.Fatal("ranged read did not include requested later content")
	}
}

func TestWriteAndEditOutputsOmitFullFileBodies(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "large-write-edit.txt")
	largeContent := strings.Repeat("alpha beta gamma\n", 500)

	writeOutput, err := WriteFile(path, largeContent)
	if err != nil {
		t.Fatalf("WriteFile returned error: %v", err)
	}
	writeJSON, err := json.Marshal(writeOutput)
	if err != nil {
		t.Fatalf("marshal write output: %v", err)
	}
	if strings.Contains(string(writeJSON), largeContent) {
		t.Fatal("write_file output should not include the full written content")
	}
	if strings.Contains(string(writeJSON), "originalFile") {
		t.Fatal("write_file output should omit originalFile")
	}
	if writeOutput.ContentBytes != len(largeContent) || writeOutput.PatchLines == 0 {
		t.Fatalf("write output missing compact metadata: %+v", writeOutput)
	}

	editOutput, err := EditFile(path, "alpha", "omega", true)
	if err != nil {
		t.Fatalf("EditFile returned error: %v", err)
	}
	editJSON, err := json.Marshal(editOutput)
	if err != nil {
		t.Fatalf("marshal edit output: %v", err)
	}
	if strings.Contains(string(editJSON), largeContent) {
		t.Fatal("edit_file output should not include the full original file")
	}
	if strings.Contains(string(editJSON), "originalFile") ||
		strings.Contains(string(editJSON), "oldString") ||
		strings.Contains(string(editJSON), "newString") {
		t.Fatalf("edit_file output should omit full edit strings and original file: %s", string(editJSON))
	}
	if editOutput.OriginalBytes != len(largeContent) || editOutput.UpdatedBytes == 0 || editOutput.PatchLines == 0 {
		t.Fatalf("edit output missing compact metadata: %+v", editOutput)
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
