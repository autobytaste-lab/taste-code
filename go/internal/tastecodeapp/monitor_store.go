// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tastecodeapp

import (
	"sync"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/logger"
	monitorpkg "github.com/autobytaste-lab/tastecode-go/internal/monitor"
	runtimepkg "github.com/autobytaste-lab/tastecode-go/internal/runtime"
	"github.com/autobytaste-lab/tastecode-go/internal/webui"
)

// openReadOnlyMonitorStore opens the monitor SQLite database at the conventional
// per-CWD path (.tastecode/monitor.sqlite) for read-only access. It returns nil
// when the database does not exist yet (e.g. the standalone `tastecode monitor`
// coordinator has never run for this workspace) so callers can treat the missing
// store as "no usage data available" rather than an error. Any other open error
// is logged and also yields nil.
func openReadOnlyMonitorStore(cwd string, log *logger.Logger) *monitorpkg.Store {
	path := monitorpkg.DefaultStorePath(cwd)
	store, err := monitorpkg.OpenStoreReadOnly(path)
	if err != nil {
		if log != nil {
			log.Debug("repl.monitor_store_open_skipped",
				"path", path,
				"error", err.Error(),
			)
		}
		return nil
	}
	return store
}

// lazyReadOnlyMonitorStore owns a read-only monitor SQLite connection that can
// be opened after web startup. This matters for fresh workspaces where the web
// UI starts before .tastecode/monitor.sqlite has been created by the monitor
// coordinator; provider usage polling should begin returning data as soon as
// the file appears instead of staying nil for the lifetime of the process.
type lazyReadOnlyMonitorStore struct {
	cwd string
	log *logger.Logger

	mu    sync.Mutex
	store *monitorpkg.Store
}

func newLazyReadOnlyMonitorStore(cwd string, log *logger.Logger) *lazyReadOnlyMonitorStore {
	return &lazyReadOnlyMonitorStore{cwd: cwd, log: log}
}

func (s *lazyReadOnlyMonitorStore) Store() *monitorpkg.Store {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.store == nil {
		s.store = openReadOnlyMonitorStore(s.cwd, s.log)
	}
	return s.store
}

func (s *lazyReadOnlyMonitorStore) Close() error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.store == nil {
		return nil
	}
	err := s.store.Close()
	s.store = nil
	return err
}

// liveProviderUsageAggregator records llm_usage telemetry observed by this web
// process. It fills the provider panel immediately even when the external
// monitor SQLite coordinator is not running, has not created its DB yet, or has
// not flushed the latest turn.
type liveProviderUsageAggregator struct {
	mu   sync.Mutex
	rows map[string]webui.ProviderUsageRow
}

func newLiveProviderUsageAggregator() *liveProviderUsageAggregator {
	return &liveProviderUsageAggregator{rows: map[string]webui.ProviderUsageRow{}}
}

// Record implements runtime.TelemetrySink for liveProviderUsageAggregator.
func (a *liveProviderUsageAggregator) Record(event runtimepkg.TelemetryEvent) error {
	if a == nil || event.SessionTraceRecord == nil || event.SessionTraceRecord.Name != "llm_usage" {
		return nil
	}
	attrs := event.SessionTraceRecord.Attributes
	provider, _ := stringAttribute(attrs, "provider")
	model, _ := stringAttribute(attrs, "model")
	if provider == "" {
		return nil
	}
	inputTokens := uint64Attribute(attrs, "input_tokens")
	outputTokens := uint64Attribute(attrs, "output_tokens")
	totalTokens := uint64Attribute(attrs, "total_tokens")
	if totalTokens == 0 {
		totalTokens = inputTokens + outputTokens + uint64Attribute(attrs, "cache_creation_tokens") + uint64Attribute(attrs, "cache_read_input_tokens")
	}
	key := provider + "\x00" + model
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.rows == nil {
		a.rows = map[string]webui.ProviderUsageRow{}
	}
	row := a.rows[key]
	row.Provider = provider
	row.Model = model
	row.InputTokens += inputTokens
	row.OutputTokens += outputTokens
	row.TotalTokens += totalTokens
	row.Requests++
	a.rows[key] = row
	return nil
}

func (a *liveProviderUsageAggregator) Rows() []webui.ProviderUsageRow {
	if a == nil {
		return nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]webui.ProviderUsageRow, 0, len(a.rows))
	for _, row := range a.rows {
		out = append(out, row)
	}
	return out
}

// providerUsageCallback returns a webui.ProviderUsage closure backed by both
// the live in-process telemetry sink and the monitor store. Each invocation
// folds available rows into one ProviderUsageSummary per provider. Live rows
// make the dashboard update immediately for web/chat turns; monitor-store rows
// preserve persisted usage gathered by the standalone coordinator.
func providerUsageCallback(store *lazyReadOnlyMonitorStore, live *liveProviderUsageAggregator, log *logger.Logger) func() []webui.ProviderUsageSummary {
	return func() []webui.ProviderUsageSummary {
		rows := live.Rows()
		if store != nil {
			currentStore := store.Store()
			if currentStore != nil {
				monitorRows, err := currentStore.SumLLMTokenUsage()
				if err != nil {
					if log != nil {
						log.Debug("repl.monitor_usage_read_failed",
							"error", err.Error(),
						)
					}
				} else {
					rows = append(rows, fromMonitorRows(monitorRows)...)
				}
			}
		}
		if len(rows) == 0 {
			return nil
		}
		return webui.AggregateProviderUsage(rows, time.Now())
	}
}

// fromMonitorRows converts monitor.TokenUsageTotal rows into webui's internal
// providerUsageRow view. Each monitor row represents one (runtime, project,
// provider, model) aggregate; we count it as a single request contribution so
// the dashboard's "Requests" card reflects the number of recorded usage events.
func fromMonitorRows(rows []monitorpkg.TokenUsageTotal) []webui.ProviderUsageRow {
	out := make([]webui.ProviderUsageRow, 0, len(rows))
	for _, row := range rows {
		out = append(out, webui.ProviderUsageRow{
			Provider:     row.Provider,
			Model:        row.Model,
			InputTokens:  uint64(row.InputTokens),
			OutputTokens: uint64(row.OutputTokens),
			TotalTokens:  uint64(row.TotalTokens),
			Requests:     monitorUsageRequestCount(row),
		})
	}
	return out
}

func monitorUsageRequestCount(row monitorpkg.TokenUsageTotal) uint64 {
	if row.Requests == 0 {
		return 1
	}
	return row.Requests
}

func uint64Attribute(attrs map[string]interface{}, key string) uint64 {
	if len(attrs) == 0 {
		return 0
	}
	switch value := attrs[key].(type) {
	case uint64:
		return value
	case uint32:
		return uint64(value)
	case uint:
		return uint64(value)
	case int64:
		if value > 0 {
			return uint64(value)
		}
	case int32:
		if value > 0 {
			return uint64(value)
		}
	case int:
		if value > 0 {
			return uint64(value)
		}
	case float64:
		if value > 0 {
			return uint64(value)
		}
	case float32:
		if value > 0 {
			return uint64(value)
		}
	}
	return 0
}
