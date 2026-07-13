// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Schedule struct with cron expression, prompt text, and next-run tracking. CronRegistry provides ticker-driven scheduling with handler dispatch for timed prompts without user interaction.
package cron

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

// Schedule represents a recurring task schedule.
type Schedule struct {
	ID          string     `json:"id"`
	Description string     `json:"description"`
	CronExpr    string     `json:"cron_expr"` // standard cron expression
	Prompt      string     `json:"prompt"`
	NextRun     time.Time  `json:"next_run"`
	LastRun     *time.Time `json:"last_run,omitempty"`
	Enabled     bool       `json:"enabled"`
	CreatedAt   time.Time  `json:"created_at"`
}

// CronRegistry manages scheduled recurring tasks.
type CronRegistry struct {
	mu        sync.RWMutex
	schedules map[string]*Schedule
	ticker    *time.Ticker
	stopCh    chan struct{}
	stopOnce  sync.Once
	handlers  map[string]func(prompt string) error
}

// NewCronRegistry creates a new cron registry with the given tick interval.
func NewCronRegistry(tickInterval time.Duration) *CronRegistry {
	reg := &CronRegistry{
		schedules: make(map[string]*Schedule),
		handlers:  make(map[string]func(prompt string) error),
		ticker:    time.NewTicker(tickInterval),
		stopCh:    make(chan struct{}),
	}

	go reg.run()

	return reg
}

// Register adds a new scheduled task.
func (r *CronRegistry) Register(description, cronExpr, prompt string) (*Schedule, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	id := generateID()
	schedule := &Schedule{
		ID:          id,
		Description: description,
		CronExpr:    cronExpr,
		Prompt:      prompt,
		Enabled:     true,
		CreatedAt:   time.Now(),
	}

	if err := r.parseCron(cronExpr); err != nil {
		return nil, fmt.Errorf("invalid cron expression: %w", err)
	}

	schedule.NextRun = r.nextRun(schedule.CronExpr)
	r.schedules[id] = schedule

	return schedule, nil
}

// Unregister removes a scheduled task by ID.
func (r *CronRegistry) Unregister(id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, ok := r.schedules[id]; !ok {
		return fmt.Errorf("schedule not found: %s", id)
	}

	delete(r.schedules, id)
	return nil
}

// Toggle enables or disables a schedule.
func (r *CronRegistry) Toggle(id string, enabled bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	schedule, ok := r.schedules[id]
	if !ok {
		return fmt.Errorf("schedule not found: %s", id)
	}

	schedule.Enabled = enabled
	return nil
}

// List returns all registered schedules.
func (r *CronRegistry) List() []*Schedule {
	r.mu.RLock()
	defer r.mu.RUnlock()

	result := make([]*Schedule, 0, len(r.schedules))
	for _, s := range r.schedules {
		result = append(result, s)
	}
	return result
}

// Get returns a schedule by ID.
func (r *CronRegistry) Get(id string) (*Schedule, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	schedule, ok := r.schedules[id]
	if !ok {
		return nil, fmt.Errorf("schedule not found: %s", id)
	}

	return schedule, nil
}

// RegisterHandler sets a custom handler for executing scheduled prompts.
func (r *CronRegistry) RegisterHandler(handler func(prompt string) error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.handlers["default"] = handler
}

// Stop stops the cron registry ticker.
func (r *CronRegistry) Stop() {
	r.stopOnce.Do(func() {
		r.ticker.Stop()
		close(r.stopCh)
	})
}

// run is the main loop that checks schedules on each tick.
func (r *CronRegistry) run() {
	for {
		select {
		case <-r.ticker.C:
			r.checkSchedules()
		case <-r.stopCh:
			return
		}
	}
}

// checkSchedules iterates over all enabled schedules and fires those that are due.
func (r *CronRegistry) checkSchedules() {
	r.mu.RLock()
	now := time.Now()
	var toFire []*Schedule

	for _, s := range r.schedules {
		if !s.Enabled {
			continue
		}
		if now.After(s.NextRun) || now.Equal(s.NextRun) {
			toFire = append(toFire, s)
		}
	}
	r.mu.RUnlock()

	for _, schedule := range toFire {
		r.fire(schedule)
	}
}

// fire executes a single scheduled task.
func (r *CronRegistry) fire(schedule *Schedule) {
	handlerFunc := func(prompt string) error { return nil }

	r.mu.RLock()
	if h, ok := r.handlers["default"]; ok {
		handlerFunc = h
	}
	r.mu.RUnlock()

	err := handlerFunc(schedule.Prompt)

	r.mu.Lock()
	now := time.Now()
	schedule.LastRun = &now

	if err != nil {
		// Keep the same next run on failure — don't advance schedule
	} else {
		schedule.NextRun = r.nextRun(schedule.CronExpr)
	}
	r.mu.Unlock()
}

// parseCron validates a cron expression (simplified 5-field format).
func (r *CronRegistry) parseCron(expr string) error {
	parts := splitFields(expr)
	if len(parts) != 5 {
		return fmt.Errorf("expected 5 fields, got %d", len(parts))
	}

	for i, field := range parts {
		if err := validateField(field, i); err != nil {
			return fmt.Errorf("field %d (%s): %w", i, field, err)
		}
	}

	return nil
}

// nextRun calculates the next execution time from a cron expression.
func (r *CronRegistry) nextRun(expr string) time.Time {
	parts := splitFields(expr)
	minutes := parseField(parts[0], 0, 59)
	hours := parseField(parts[1], 0, 23)
	days := parseField(parts[2], 1, 31)
	months := parseField(parts[3], 1, 12)
	dow := parseField(parts[4], 0, 6)

	now := time.Now()
	candidate := time.Date(now.Year(), now.Month(), now.Day(), now.Hour(), now.Minute()+1, 0, 0, now.Location())

	for i := 0; i < 525600*2; i++ { // max 2 years of minutes
		if !hasWildcard(months) && !containsInt(months, int(candidate.Month())) {
			candidate = candidate.AddDate(0, 1, 0).AddDate(0, -int(candidate.Month()), 0)
			continue
		}
		if !hasWildcard(days) && !containsInt(days, candidate.Day()) {
			candidate = candidate.AddDate(0, 0, 1).AddDate(0, 0, -candidate.Day()+1)
			continue
		}
		if !hasWildcard(dow) && !containsInt(dow, int(candidate.Weekday())) {
			candidate = candidate.AddDate(0, 0, 1)
			continue
		}
		if !hasWildcard(hours) && !containsInt(hours, candidate.Hour()) {
			candidate = candidate.Add(time.Duration(24-candidate.Hour()) * time.Hour)
			continue
		}
		if !hasWildcard(minutes) && !containsInt(minutes, candidate.Minute()) {
			candidate = candidate.Add(time.Duration(60-candidate.Minute()) * time.Minute)
			continue
		}

		return candidate
	}

	return now.AddDate(1, 0, 0) // fallback: one year from now
}

// --- Helpers ---

func generateID() string {
	return fmt.Sprintf("cron_%d", time.Now().UnixNano())
}

// splitFields implements the split fields operation.
func splitFields(expr string) []string {
	parts := strings.Fields(expr)
	result := make([]string, 0, len(parts))
	for _, p := range parts {
		if p != "" {
			result = append(result, p)
		}
	}
	return result
}

// validateField implements the validate field operation.
func validateField(field string, index int) error {
	switch index {
	case 0: // minute
		return validateRange(field, 0, 59)
	case 1: // hour
		return validateRange(field, 0, 23)
	case 2: // day of month
		return validateRange(field, 1, 31)
	case 3: // month
		return validateRange(field, 1, 12)
	case 4: // day of week
		return validateRange(field, 0, 6)
	default:
		return fmt.Errorf("unknown field index %d", index)
	}
}

// validateRange implements the validate range operation.
func validateRange(field string, minVal, maxVal int) error {
	if field == "*" {
		return nil
	}

	parts := splitFields(field)
	for _, part := range parts {
		if strings.Contains(part, "-") {
			se := strings.Split(part, "-")
			if len(se) != 2 {
				return fmt.Errorf("invalid range: %s", part)
			}
			start := parseInt(se[0])
			end := parseInt(se[1])
			if start < minVal || end > maxVal || start > end {
				return fmt.Errorf("range out of bounds: %s", part)
			}
		} else if strings.Contains(part, "/") {
			sp := strings.Split(part, "/")
			if len(sp) != 2 {
				return fmt.Errorf("invalid step: %s", part)
			}
			step := parseInt(sp[1])
			if step <= 0 {
				return fmt.Errorf("step must be positive: %s", part)
			}
		} else {
			val := parseInt(part)
			if val < minVal || val > maxVal {
				return fmt.Errorf("value out of range (%d-%d): %d", minVal, maxVal, val)
			}
		}
	}

	return nil
}

// parseField implements the parse field operation.
func parseField(field string, minVal, maxVal int) []int {
	if field == "*" {
		result := make([]int, 0, maxVal-minVal+1)
		for i := minVal; i <= maxVal; i++ {
			result = append(result, i)
		}
		return result
	}

	var results []int
	parts := splitFields(field)
	for _, part := range parts {
		if strings.Contains(part, "-") {
			se := strings.Split(part, "-")
			if len(se) == 2 {
				start := parseInt(se[0])
				end := parseInt(se[1])
				for i := start; i <= end; i++ {
					results = append(results, i)
				}
			}
		} else if strings.Contains(part, "/") {
			sp := strings.Split(part, "/")
			if len(sp) == 2 {
				base := sp[0]
				step := parseInt(sp[1])
				start := minVal
				if base != "*" && base != "" {
					start = parseInt(base)
				}
				for i := start; i <= maxVal; i += step {
					results = append(results, i)
				}
			}
		} else {
			val := parseInt(part)
			results = append(results, val)
		}
	}

	return results
}

// containsInt implements the contains int operation.
func containsInt(slice []int, val int) bool {
	for _, v := range slice {
		if v == val {
			return true
		}
	}
	return false
}

// hasWildcard implements the has wildcard operation.
func hasWildcard(vals []int) bool {
	return len(vals) > 0 && vals[0] == -1 // sentinel for wildcard
}

// parseInt implements the parse int operation.
func parseInt(s string) int {
	result := 0
	for _, c := range s {
		if c >= '0' && c <= '9' {
			result = result*10 + int(c-'0')
		}
	}
	return result
}
