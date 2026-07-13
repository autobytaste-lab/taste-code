// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package explorer

import (
	"context"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

// TestRunnerExecutesIndependentJobsInParallelAndMergesDeterministically verifies the behavior
// covered by runner executes independent jobs in parallel and merges deterministically.
func TestRunnerExecutesIndependentJobsInParallelAndMergesDeterministically(t *testing.T) {
	root := t.TempDir()
	started := make(chan struct{}, 2)
	release := make(chan struct{})
	job := func(name, path string) Job {
		return JobFunc{
			JobName:    name,
			JobTimeout: time.Second,
			RunFunction: func(ctx context.Context, root string) (PartialSnapshot, error) {
				started <- struct{}{}
				<-release
				return PartialSnapshot{Files: []FileInfo{{Path: path}}}, nil
			},
		}
	}
	runner := NewRunner(Options{
		Concurrency: 2,
		CacheTTL:    time.Millisecond,
		Jobs:        []Job{job("b", "b.go"), job("a", "a.go")},
	})

	done := make(chan *CodebaseSnapshot, 1)
	go func() {
		snapshot, err := runner.Explore(context.Background(), root)
		if err != nil {
			t.Errorf("Explore: %v", err)
		}
		done <- snapshot
	}()
	<-started
	<-started
	close(release)

	snapshot := <-done
	if len(snapshot.Files) != 2 {
		t.Fatalf("expected 2 files, got %#v", snapshot.Files)
	}
	if snapshot.Files[0].Path != "a.go" || snapshot.Files[1].Path != "b.go" {
		t.Fatalf("files should be sorted deterministically: %#v", snapshot.Files)
	}
}

// TestRunnerReturnsPartialSnapshotForNonCriticalFailure verifies the behavior covered by
// runner returns partial snapshot for non critical failure.
func TestRunnerReturnsPartialSnapshotForNonCriticalFailure(t *testing.T) {
	root := t.TempDir()
	runner := NewRunner(Options{
		Jobs: []Job{
			JobFunc{JobName: "ok", RunFunction: func(context.Context, string) (PartialSnapshot, error) {
				return PartialSnapshot{Configs: []ConfigInfo{{Path: "go.mod", Kind: "go-module"}}}, nil
			}},
			JobFunc{JobName: "warn", RunFunction: func(context.Context, string) (PartialSnapshot, error) {
				return PartialSnapshot{}, context.DeadlineExceeded
			}},
		},
	})

	snapshot, err := runner.Explore(context.Background(), root)
	if err != nil {
		t.Fatalf("non-critical failure should not fail Explore: %v", err)
	}
	if len(snapshot.Configs) != 1 {
		t.Fatalf("partial successful result missing: %#v", snapshot)
	}
	if len(snapshot.Warnings) != 1 || snapshot.Warnings[0].Job != "warn" {
		t.Fatalf("expected warning for failed job: %#v", snapshot.Warnings)
	}
}

// TestRunnerCacheAndInvalidate verifies the behavior covered by runner cache and invalidate.
func TestRunnerCacheAndInvalidate(t *testing.T) {
	root := t.TempDir()
	var calls int32
	runner := NewRunner(Options{
		CacheTTL: time.Minute,
		Jobs: []Job{JobFunc{JobName: "count", RunFunction: func(context.Context, string) (PartialSnapshot, error) {
			atomic.AddInt32(&calls, 1)
			return PartialSnapshot{Files: []FileInfo{{Path: "README.md"}}}, nil
		}}},
	})

	if _, err := runner.Explore(context.Background(), root); err != nil {
		t.Fatal(err)
	}
	if _, err := runner.Explore(context.Background(), root); err != nil {
		t.Fatal(err)
	}
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Fatalf("expected cached second call, got %d job calls", got)
	}
	runner.Invalidate(root)
	if _, err := runner.Explore(context.Background(), root); err != nil {
		t.Fatal(err)
	}
	if got := atomic.LoadInt32(&calls); got != 2 {
		t.Fatalf("expected invalidate to force rerun, got %d job calls", got)
	}
}

// TestDefaultFileInventorySkipsIgnoredDirectoriesAndCountsLanguages verifies the behavior
// covered by default file inventory skips ignored directories and counts languages.
func TestDefaultFileInventorySkipsIgnoredDirectoriesAndCountsLanguages(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".git", "config"), []byte("ignored"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "lib.rs"), []byte("fn main() {}\n"), 0644); err != nil {
		t.Fatal(err)
	}

	snapshot, err := NewRunner(Options{Jobs: []Job{FileInventoryJob{}}}).Explore(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Languages["go"] != 1 || snapshot.Languages["rust"] != 1 {
		t.Fatalf("unexpected language counts: %#v", snapshot.Languages)
	}
	for _, file := range snapshot.Files {
		if file.Path == ".git/config" {
			t.Fatalf(".git file should be skipped: %#v", snapshot.Files)
		}
	}
}
