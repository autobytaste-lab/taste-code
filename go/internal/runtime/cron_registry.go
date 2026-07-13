// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// CronEntry / CronRegistry manages scheduled recurring tasks with ticker-driven execution within the runtime context, supporting enable/disable and interval-based scheduling.
package runtime

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

// CronEntry represents a scheduled recurring task.
type CronEntry struct {
	ID       string
	Schedule string // cron expression or interval
	Prompt   string
	NextRun  time.Time
	LastRun  time.Time
	Enabled  bool
	Interval time.Duration
	mu       sync.Mutex
}

// CronRegistry manages scheduled recurring tasks.
type CronRegistry struct {
	entries map[string]*CronEntry
	ticker  *time.Ticker
	stopCh  chan struct{}
	running bool
	mu      sync.RWMutex
}

// NewCronRegistry creates a new cron registry.
func NewCronRegistry() *CronRegistry {
	return &CronRegistry{
		entries: make(map[string]*CronEntry),
	}
}

// Add schedules a new recurring task.
func (cr *CronRegistry) Add(id, schedule, prompt string) (*CronEntry, error) {
	cr.mu.Lock()
	defer cr.mu.Unlock()

	if _, exists := cr.entries[id]; exists {
		return nil, fmt.Errorf("cron entry %s already exists", id)
	}

	entry := &CronEntry{
		ID:       id,
		Schedule: schedule,
		Prompt:   prompt,
		Enabled:  true,
	}

	// Parse interval from schedule (simple format: "5m", "1h", etc.)
	interval, err := parseDuration(schedule)
	if err != nil {
		return nil, fmt.Errorf("invalid schedule %q: %w", schedule, err)
	}
	entry.Interval = interval
	entry.NextRun = time.Now().Add(interval)

	cr.entries[id] = entry
	return entry, nil
}

// Remove deletes a scheduled task.
func (cr *CronRegistry) Remove(id string) error {
	cr.mu.Lock()
	defer cr.mu.Unlock()

	if _, exists := cr.entries[id]; !exists {
		return fmt.Errorf("cron entry %s not found", id)
	}

	delete(cr.entries, id)
	return nil
}

// List returns all cron entries.
func (cr *CronRegistry) List() []*CronEntry {
	cr.mu.RLock()
	defer cr.mu.RUnlock()

	result := make([]*CronEntry, 0, len(cr.entries))
	for _, entry := range cr.entries {
		result = append(result, entry)
	}
	return result
}

// Tick checks for due entries and returns prompts to execute.
func (cr *CronRegistry) Tick() []string {
	now := time.Now()
	var prompts []string

	cr.mu.Lock()
	for id, entry := range cr.entries {
		if !entry.Enabled {
			continue
		}
		if now.After(entry.NextRun) {
			prompts = append(prompts, entry.Prompt)
			entry.LastRun = now
			entry.NextRun = now.Add(entry.Interval)

			// Remove if it was a one-shot (schedule ends with "once")
			if strings.HasSuffix(entry.Schedule, "-once") {
				delete(cr.entries, id)
			}
		}
	}
	cr.mu.Unlock()

	return prompts
}

// Start begins the cron scheduler loop.
func (cr *CronRegistry) Start() {
	cr.mu.Lock()
	if cr.running {
		cr.mu.Unlock()
		return
	}
	ticker := time.NewTicker(1 * time.Second)
	stopCh := make(chan struct{})
	cr.ticker = ticker
	cr.stopCh = stopCh
	cr.running = true
	cr.mu.Unlock()

	go func(ticker *time.Ticker, stopCh <-chan struct{}) {
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				cr.Tick()
			case <-stopCh:
				return
			}
		}
	}(ticker, stopCh)
}

// Stop halts the cron scheduler.
func (cr *CronRegistry) Stop() {
	cr.mu.Lock()
	if !cr.running {
		cr.mu.Unlock()
		return
	}
	stopCh := cr.stopCh
	cr.stopCh = nil
	cr.ticker = nil
	cr.running = false
	cr.mu.Unlock()

	close(stopCh)
}

// parseDuration parses a simple duration string.
func parseDuration(s string) (time.Duration, error) {
	s = strings.TrimSuffix(s, "-once")

	// Try parsing as Go duration
	d, err := time.ParseDuration(s)
	if err == nil {
		return d, nil
	}

	// Fallback: try common formats
	switch s {
	case "1m", "minute":
		return 1 * time.Minute, nil
	case "5m":
		return 5 * time.Minute, nil
	case "10m":
		return 10 * time.Minute, nil
	case "30m":
		return 30 * time.Minute, nil
	case "1h", "hour":
		return 1 * time.Hour, nil
	case "6h":
		return 6 * time.Hour, nil
	case "12h":
		return 12 * time.Hour, nil
	case "1d", "day":
		return 24 * time.Hour, nil
	default:
		return 0, fmt.Errorf("unrecognized duration format: %s", s)
	}
}
