// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tastecodeapp

import (
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/logger"
	monitorpkg "github.com/autobytaste-lab/tastecode-go/internal/monitor"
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

// providerUsageCallback returns a webui.ProviderUsage closure backed by the
// monitor store. Each invocation reads the latest aggregated llm_usage totals
// from SQLite and folds them into one ProviderUsageSummary per provider. When
// the store is nil (monitor not running) or the query fails, the closure
// returns an empty slice, leaving the dashboard in its "ready" placeholder
// state. This is the only place that bridges monitor.TokenUsageTotal and the
// webui DTO types.
func providerUsageCallback(store *monitorpkg.Store, log *logger.Logger) func() []webui.ProviderUsageSummary {
	return func() []webui.ProviderUsageSummary {
		if store == nil {
			return nil
		}
		rows, err := store.SumLLMTokenUsage()
		if err != nil {
			if log != nil {
				log.Debug("repl.monitor_usage_read_failed",
					"error", err.Error(),
				)
			}
			return nil
		}
		return webui.AggregateProviderUsage(fromMonitorRows(rows), time.Now())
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
