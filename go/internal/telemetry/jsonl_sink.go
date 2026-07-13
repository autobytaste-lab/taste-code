// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package telemetry

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const (
	jsonlTelemetrySyncEvery    = 1000
	jsonlTelemetrySyncInterval = 5 * time.Second
)

// JsonlTelemetrySink writes telemetry events as JSON lines to a file.
type JsonlTelemetrySink struct {
	mu           sync.Mutex
	path         string
	file         *os.File
	writer       *bufio.Writer
	pending      int
	lastSync     time.Time
	syncEvery    int
	syncInterval time.Duration
}

// NewJsonlTelemetrySink creates a JSONL sink and any missing parent directories.
func NewJsonlTelemetrySink(path string) (*JsonlTelemetrySink, error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, fmt.Errorf("jsonl sink: create dir %s: %w", dir, err)
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return nil, fmt.Errorf("jsonl sink: open %s: %w", path, err)
	}
	return &JsonlTelemetrySink{
		path:         path,
		file:         file,
		writer:       bufio.NewWriterSize(file, 64*1024),
		lastSync:     time.Now(),
		syncEvery:    jsonlTelemetrySyncEvery,
		syncInterval: jsonlTelemetrySyncInterval,
	}, nil
}

// Path returns the sink's file path.
func (s *JsonlTelemetrySink) Path() string {
	return s.path
}

// Record writes a telemetry event as a JSON line.
func (s *JsonlTelemetrySink) Record(event TelemetryEvent) error {
	line, err := event.MarshalJSON()
	if err != nil {
		return fmt.Errorf("jsonl sink: marshal event: %w", err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.writer == nil {
		return fmt.Errorf("jsonl sink: writer is closed")
	}
	if _, err := s.writer.Write(append(line, '\n')); err != nil {
		return fmt.Errorf("jsonl sink: write line: %w", err)
	}
	s.pending++
	if s.pending >= s.syncEvery || time.Since(s.lastSync) >= s.syncInterval {
		return s.flushLocked(true)
	}
	return nil
}

// Flush writes buffered events and synchronizes the file.
func (s *JsonlTelemetrySink) Flush() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.flushLocked(true)
}

// Close flushes and closes the underlying file.
func (s *JsonlTelemetrySink) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.file == nil {
		return nil
	}
	if err := s.flushLocked(true); err != nil {
		return err
	}
	err := s.file.Close()
	s.file = nil
	s.writer = nil
	return err
}

func (s *JsonlTelemetrySink) flushLocked(syncFile bool) error {
	if s.writer != nil {
		if err := s.writer.Flush(); err != nil {
			return fmt.Errorf("jsonl sink: flush: %w", err)
		}
	}
	if syncFile && s.file != nil {
		if err := s.file.Sync(); err != nil {
			return fmt.Errorf("jsonl sink: sync file: %w", err)
		}
	}
	s.pending = 0
	s.lastSync = time.Now()
	return nil
}

var _ TelemetrySink = (*JsonlTelemetrySink)(nil)
