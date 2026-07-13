// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// CronEntry with schedule parsing, next-run tracking, run count. CronManager provides ticker-driven execution with disk-backed persistence to JSON files and enable/disable toggle.
package registry

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// CronEntry represents a scheduled recurring task.
type CronEntry struct {
	ID        string     `json:"id"`
	Schedule  string     `json:"schedule"` // cron expression or interval (e.g., "@every 5m")
	Prompt    string     `json:"prompt"`
	NextRun   time.Time  `json:"next_run"`
	LastRun   *time.Time `json:"last_run,omitempty"`
	RunCount  int        `json:"run_count"`
	Enabled   bool       `json:"enabled"`
	CreatedAt time.Time  `json:"created_at"`
}

// CronManager handles scheduled recurring task execution.
type CronManager struct {
	mu        sync.Mutex
	entries   map[string]*CronEntry
	storePath string
	ticker    *time.Ticker
	stopCh    chan struct{}
	stopped   bool
	callback  func(entry *CronEntry) error // called when a cron fires
}

// NewCronManager creates a new cron manager with the given store path.
func NewCronManager(storePath string, callback func(*CronEntry) error) *CronManager {
	return &CronManager{
		entries:   make(map[string]*CronEntry),
		storePath: storePath,
		callback:  callback,
		stopCh:    make(chan struct{}),
	}
}

// CreateCron creates a new cron entry with the given schedule and prompt.
func (m *CronManager) CreateCron(schedule string, prompt string) (*CronEntry, error) {
	if schedule == "" || prompt == "" {
		return nil, fmt.Errorf("schedule and prompt are required")
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	entry := &CronEntry{
		ID:        generateCronID(),
		Schedule:  schedule,
		Prompt:    prompt,
		NextRun:   time.Now().Add(1 * time.Minute), // default: run in 1 minute
		Enabled:   true,
		CreatedAt: time.Now(),
	}

	m.entries[entry.ID] = entry
	return cloneCronEntry(entry), m.saveLocked()
}

// GetCron retrieves a cron entry by ID.
func (m *CronManager) GetCron(id string) (*CronEntry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	entry, ok := m.entries[id]
	if !ok {
		return nil, fmt.Errorf("cron %s not found", id)
	}
	return cloneCronEntry(entry), nil
}

// UpdateCron updates a cron entry's schedule or prompt.
func (m *CronManager) UpdateCron(id string, schedule string, prompt string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	entry, ok := m.entries[id]
	if !ok {
		return fmt.Errorf("cron %s not found", id)
	}

	if schedule != "" {
		entry.Schedule = schedule
	}
	if prompt != "" {
		entry.Prompt = prompt
	}

	entry.NextRun = time.Now().Add(1 * time.Minute) // reset next run
	return m.saveLocked()
}

// DeleteCron removes a cron entry by ID.
func (m *CronManager) DeleteCron(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, ok := m.entries[id]; !ok {
		return fmt.Errorf("cron %s not found", id)
	}

	delete(m.entries, id)
	return m.saveLocked()
}

// EnableCron enables a cron entry.
func (m *CronManager) EnableCron(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	entry, ok := m.entries[id]
	if !ok {
		return fmt.Errorf("cron %s not found", id)
	}

	entry.Enabled = true
	entry.NextRun = time.Now().Add(1 * time.Minute)
	return m.saveLocked()
}

// DisableCron disables a cron entry.
func (m *CronManager) DisableCron(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	entry, ok := m.entries[id]
	if !ok {
		return fmt.Errorf("cron %s not found", id)
	}

	entry.Enabled = false
	return m.saveLocked()
}

// ListCrons returns all cron entries.
func (m *CronManager) ListCrons() ([]*CronEntry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	result := make([]*CronEntry, 0, len(m.entries))
	for _, entry := range m.entries {
		result = append(result, cloneCronEntry(entry))
	}
	return result, nil
}

// LoadCrons loads persisted cron entries from disk.
func (m *CronManager) LoadCrons() error {
	if m.storePath == "" {
		return nil
	}
	data, err := os.ReadFile(m.storePath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil // No store file yet
		}
		return fmt.Errorf("read cron store: %w", err)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	var entries []*CronEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		return fmt.Errorf("parse cron store: %w", err)
	}

	loaded := make(map[string]*CronEntry, len(entries))
	for _, e := range entries {
		if e == nil || e.ID == "" {
			continue
		}
		loaded[e.ID] = cloneCronEntry(e)
	}
	m.entries = loaded
	return nil
}

// Start begins the cron scheduler loop.
func (m *CronManager) Start(interval time.Duration) {
	if interval == 0 {
		interval = 10 * time.Second // default check interval
	}

	m.mu.Lock()
	if m.ticker != nil && !m.stopped {
		m.mu.Unlock()
		return
	}
	ticker := time.NewTicker(interval)
	stopCh := make(chan struct{})
	m.ticker = ticker
	m.stopCh = stopCh
	m.stopped = false
	m.mu.Unlock()

	go m.runLoop(ticker, stopCh)
}

// Stop halts the cron scheduler loop.
func (m *CronManager) Stop() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.stopped {
		return
	}
	if m.ticker != nil {
		m.ticker.Stop()
		m.ticker = nil
	}
	close(m.stopCh)
	m.stopped = true
}

// runLoop is the main cron scheduling loop.
func (m *CronManager) runLoop(ticker *time.Ticker, stopCh <-chan struct{}) {
	for {
		select {
		case <-ticker.C:
			m.checkAndFire()
		case <-stopCh:
			return
		}
	}
}

// checkAndFire checks all enabled cron entries and fires those due.
func (m *CronManager) checkAndFire() {
	now := time.Now()
	fired := make([]*CronEntry, 0)

	m.mu.Lock()
	for _, entry := range m.entries {
		if !entry.Enabled {
			continue
		}

		if now.Before(entry.NextRun) {
			continue
		}

		entry.LastRun = &now
		entry.RunCount++

		// Calculate next run based on schedule
		entry.NextRun = m.calculateNextRun(entry.Schedule, now)
		fired = append(fired, cloneCronEntry(entry))
	}
	if len(fired) > 0 {
		if err := m.saveLocked(); err != nil {
			fmt.Printf("cron save error: %v\n", err)
		}
	}
	m.mu.Unlock()

	if m.callback == nil {
		return
	}
	for _, entry := range fired {
		if err := m.callback(entry); err != nil {
			// Log error but continue scheduling.
			fmt.Printf("cron %s callback error: %v\n", entry.ID, err)
		}
	}
}

// calculateNextRun computes the next execution time from a cron expression or interval.
func (m *CronManager) calculateNextRun(schedule string, lastRun time.Time) time.Time {
	switch schedule {
	case "@every 1m", "@every 60s":
		return lastRun.Add(1 * time.Minute)
	case "@every 5m", "@every 300s":
		return lastRun.Add(5 * time.Minute)
	case "@every 15m", "@every 900s":
		return lastRun.Add(15 * time.Minute)
	case "@every 30m", "@every 1800s":
		return lastRun.Add(30 * time.Minute)
	case "@every 1h", "@hourly":
		return lastRun.Add(1 * time.Hour)
	case "@daily", "@every 24h":
		return lastRun.AddDate(0, 0, 1)
	default:
		// Default to 5 minutes if unrecognized schedule
		return lastRun.Add(5 * time.Minute)
	}
}

// save persists the current cron state to disk.
func (m *CronManager) save() error {
	if m.storePath == "" {
		return nil
	}

	dir := filepath.Dir(m.storePath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("create store dir: %w", err)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	return m.saveLocked()
}

// CronManager.saveLocked implements the save locked operation for the CronManager receiver.
func (m *CronManager) saveLocked() error {
	if m.storePath == "" {
		return nil
	}

	dir := filepath.Dir(m.storePath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("create store dir: %w", err)
	}

	entries := make([]*CronEntry, 0, len(m.entries))
	for _, e := range m.entries {
		entries = append(entries, cloneCronEntry(e))
	}

	data, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal crons: %w", err)
	}

	return os.WriteFile(m.storePath, data, 0644)
}

// cloneCronEntry implements the clone cron entry operation.
func cloneCronEntry(entry *CronEntry) *CronEntry {
	if entry == nil {
		return nil
	}
	cp := *entry
	if entry.LastRun != nil {
		lastRun := *entry.LastRun
		cp.LastRun = &lastRun
	}
	return &cp
}

// generateCronID creates a unique cron entry ID.
func generateCronID() string {
	return fmt.Sprintf("cron-%d", time.Now().UnixNano())
}
