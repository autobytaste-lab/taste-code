// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package monitor

import (
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"
)

var eventDurationBucketsMS = []float64{10, 50, 100, 250, 500, 1000, 2500, 5000, 10000, 30000, 60000}

// WritePrometheusMetrics writes data for prometheus metrics.
func WritePrometheusMetrics(w io.Writer, runtimes []RuntimeRecord, eventCounts []EventTypeCount, eventKindCounts []EventKindCount, eventDurations []EventDurationMeasurement, tokenUsage []TokenUsageTotal) {
	sort.SliceStable(runtimes, func(i, j int) bool {
		return runtimes[i].RuntimeID < runtimes[j].RuntimeID
	})
	sort.SliceStable(eventCounts, func(i, j int) bool {
		if eventCounts[i].RuntimeID == eventCounts[j].RuntimeID {
			return eventCounts[i].Type < eventCounts[j].Type
		}
		return eventCounts[i].RuntimeID < eventCounts[j].RuntimeID
	})
	sort.SliceStable(eventKindCounts, func(i, j int) bool {
		if eventKindCounts[i].RuntimeID != eventKindCounts[j].RuntimeID {
			return eventKindCounts[i].RuntimeID < eventKindCounts[j].RuntimeID
		}
		if eventKindCounts[i].Type != eventKindCounts[j].Type {
			return eventKindCounts[i].Type < eventKindCounts[j].Type
		}
		if eventKindCounts[i].Kind != eventKindCounts[j].Kind {
			return eventKindCounts[i].Kind < eventKindCounts[j].Kind
		}
		return eventKindCounts[i].Severity < eventKindCounts[j].Severity
	})

	writeMetricHelp(w, "tastecode_monitor_runtimes", "Number of runtimes known to the monitor, labeled by status.")
	writeMetricType(w, "tastecode_monitor_runtimes", "gauge")
	statusCounts := map[string]int{}
	for _, runtime := range runtimes {
		statusCounts[runtime.Status]++
	}
	var statuses []string
	for status := range statusCounts {
		statuses = append(statuses, status)
	}
	sort.Strings(statuses)
	for _, status := range statuses {
		fmt.Fprintf(w, "tastecode_monitor_runtimes{status=%s} %d\n", quoteLabel(status), statusCounts[status])
	}

	writeMetricHelp(w, "tastecode_runtime_info", "Static runtime identity labels. Value is always 1.")
	writeMetricType(w, "tastecode_runtime_info", "gauge")
	for _, runtime := range runtimes {
		snapshot := runtime.LatestSnapshot
		fmt.Fprintf(w, "tastecode_runtime_info{runtime_id=%s,name=%s,host=%s,workspace=%s,status=%s,provider=%s,model=%s} 1\n",
			quoteLabel(runtime.RuntimeID),
			quoteLabel(runtime.Name),
			quoteLabel(runtime.Host),
			quoteLabel(runtime.Workspace),
			quoteLabel(runtime.Status),
			quoteLabel(snapshot.Provider),
			quoteLabel(snapshot.Model),
		)
	}

	writeMetricHelp(w, "tastecode_runtime_status", "Runtime status as a per-runtime gauge. The current status label has value 1.")
	writeMetricType(w, "tastecode_runtime_status", "gauge")
	for _, runtime := range runtimes {
		fmt.Fprintf(w, "tastecode_runtime_status{runtime_id=%s,status=%s} 1\n", quoteLabel(runtime.RuntimeID), quoteLabel(runtime.Status))
	}

	writeMetricHelp(w, "tastecode_runtime_last_seen_age_seconds", "Seconds since the monitor last received a hello, snapshot, event, or shutdown from each runtime.")
	writeMetricType(w, "tastecode_runtime_last_seen_age_seconds", "gauge")
	now := time.Now().UTC()
	for _, runtime := range runtimes {
		age := runtimeLastSeenAgeSeconds(now, runtime.LastSeenAt)
		fmt.Fprintf(w, "tastecode_runtime_last_seen_age_seconds{runtime_id=%s} %s\n", quoteLabel(runtime.RuntimeID), strconv.FormatFloat(age, 'f', -1, 64))
	}

	writeRuntimeGauge(w, "tastecode_runtime_cpu_percent", "Current process CPU utilization percentage over the latest runtime snapshot interval.", runtimes, func(s RuntimeSnapshotPayload) float64 { return s.CPUPercent })
	writeRuntimeGauge(w, "tastecode_runtime_memory_bytes", "Current runtime heap allocation bytes.", runtimes, func(s RuntimeSnapshotPayload) float64 { return float64(s.MemoryBytes) })
	writeRuntimeGauge(w, "tastecode_runtime_heap_sys_bytes", "Runtime heap bytes obtained from the OS.", runtimes, func(s RuntimeSnapshotPayload) float64 { return float64(s.HeapSysBytes) })
	writeRuntimeGauge(w, "tastecode_runtime_heap_objects", "Number of allocated heap objects.", runtimes, func(s RuntimeSnapshotPayload) float64 { return float64(s.HeapObjects) })
	writeRuntimeGauge(w, "tastecode_runtime_gc_cycles_total", "Completed runtime GC cycles.", runtimes, func(s RuntimeSnapshotPayload) float64 { return float64(s.GCCycles) })
	writeRuntimeGauge(w, "tastecode_runtime_last_gc_pause_ns", "Most recent runtime GC pause in nanoseconds.", runtimes, func(s RuntimeSnapshotPayload) float64 { return float64(s.LastGCPauseNS) })
	writeRuntimeGauge(w, "tastecode_runtime_goroutines", "Current runtime goroutine count.", runtimes, func(s RuntimeSnapshotPayload) float64 { return float64(s.Goroutines) })
	writeRuntimeGauge(w, "tastecode_runtime_uptime_seconds", "Runtime uptime in seconds.", runtimes, func(s RuntimeSnapshotPayload) float64 { return float64(s.UptimeSeconds) })
	writeRuntimeGauge(w, "tastecode_runtime_active_sessions", "Active runtime sessions reported by the runtime.", runtimes, func(s RuntimeSnapshotPayload) float64 { return float64(s.ActiveSessions) })
	writeRuntimeGauge(w, "tastecode_runtime_active_turns", "Active runtime turns reported by the runtime.", runtimes, func(s RuntimeSnapshotPayload) float64 { return float64(s.ActiveTurns) })
	writeRuntimeGauge(w, "tastecode_runtime_active_tools", "Active tool executions reported by the runtime.", runtimes, func(s RuntimeSnapshotPayload) float64 { return float64(s.ActiveTools) })
	writeRuntimeGauge(w, "tastecode_runtime_dropped_monitor_events", "Monitor events dropped by the runtime-side bounded event queue.", runtimes, func(s RuntimeSnapshotPayload) float64 { return float64(s.DroppedMonitorEvents) })

	writeMetricHelp(w, "tastecode_monitor_events_total", "Total monitor events stored, labeled by runtime and event type.")
	writeMetricType(w, "tastecode_monitor_events_total", "counter")
	for _, count := range eventCounts {
		fmt.Fprintf(w, "tastecode_monitor_events_total{runtime_id=%s,type=%s} %d\n", quoteLabel(count.RuntimeID), quoteLabel(count.Type), count.Count)
	}

	writeMetricHelp(w, "tastecode_monitor_event_kinds_total", "Total monitor events stored, labeled by runtime, event type, event kind, and severity.")
	writeMetricType(w, "tastecode_monitor_event_kinds_total", "counter")
	for _, count := range eventKindCounts {
		fmt.Fprintf(w, "tastecode_monitor_event_kinds_total{runtime_id=%s,type=%s,kind=%s,severity=%s} %d\n",
			quoteLabel(count.RuntimeID),
			quoteLabel(count.Type),
			quoteLabel(count.Kind),
			quoteLabel(count.Severity),
			count.Count,
		)
	}

	writeEventDurationHistogram(w, eventDurations)
	writeLLMTokenUsage(w, tokenUsage)
}

// writeRuntimeGauge implements the write runtime gauge operation.
func writeRuntimeGauge(w io.Writer, name, help string, runtimes []RuntimeRecord, value func(RuntimeSnapshotPayload) float64) {
	writeMetricHelp(w, name, help)
	writeMetricType(w, name, "gauge")
	for _, runtime := range runtimes {
		fmt.Fprintf(w, "%s{runtime_id=%s} %s\n", name, quoteLabel(runtime.RuntimeID), strconv.FormatFloat(value(runtime.LatestSnapshot), 'f', -1, 64))
	}
}

// writeMetricHelp implements the write metric help operation.
func writeMetricHelp(w io.Writer, name, help string) {
	fmt.Fprintf(w, "# HELP %s %s\n", name, strings.ReplaceAll(help, "\n", " "))
}

// writeMetricType implements the write metric type operation.
func writeMetricType(w io.Writer, name, typ string) {
	fmt.Fprintf(w, "# TYPE %s %s\n", name, typ)
}

type durationHistogramKey struct {
	RuntimeID string
	Type      string
	Kind      string
	ToolName  string
	Status    string
}

type durationHistogramValue struct {
	Buckets []int64
	Count   int64
	Sum     float64
}

// writeEventDurationHistogram implements the write event duration histogram operation.
func writeEventDurationHistogram(w io.Writer, measurements []EventDurationMeasurement) {
	writeMetricHelp(w, "tastecode_monitor_event_duration_ms", "Duration of monitor events that report duration_ms, labeled by runtime, event type, kind, tool name, and status.")
	writeMetricType(w, "tastecode_monitor_event_duration_ms", "histogram")
	if len(measurements) == 0 {
		return
	}
	histograms := map[durationHistogramKey]*durationHistogramValue{}
	var keys []durationHistogramKey
	for _, measurement := range measurements {
		key := durationHistogramKey{
			RuntimeID: measurement.RuntimeID,
			Type:      measurement.Type,
			Kind:      measurement.Kind,
			ToolName:  measurement.ToolName,
			Status:    measurement.Status,
		}
		hist := histograms[key]
		if hist == nil {
			hist = &durationHistogramValue{Buckets: make([]int64, len(eventDurationBucketsMS))}
			histograms[key] = hist
			keys = append(keys, key)
		}
		for i, bucket := range eventDurationBucketsMS {
			if measurement.DurationMS <= bucket {
				hist.Buckets[i]++
			}
		}
		hist.Count++
		hist.Sum += measurement.DurationMS
	}
	sort.SliceStable(keys, func(i, j int) bool {
		return durationHistogramKeyLess(keys[i], keys[j])
	})
	for _, key := range keys {
		hist := histograms[key]
		baseLabels := eventDurationLabels(key)
		for i, bucket := range eventDurationBucketsMS {
			fmt.Fprintf(w, "tastecode_monitor_event_duration_ms_bucket{%s,le=%s} %d\n", baseLabels, quoteLabel(strconv.FormatFloat(bucket, 'f', -1, 64)), hist.Buckets[i])
		}
		fmt.Fprintf(w, "tastecode_monitor_event_duration_ms_bucket{%s,le=%s} %d\n", baseLabels, quoteLabel("+Inf"), hist.Count)
		fmt.Fprintf(w, "tastecode_monitor_event_duration_ms_sum{%s} %s\n", baseLabels, strconv.FormatFloat(hist.Sum, 'f', -1, 64))
		fmt.Fprintf(w, "tastecode_monitor_event_duration_ms_count{%s} %d\n", baseLabels, hist.Count)
	}
}

// writeLLMTokenUsage implements the write llm token usage operation.
func writeLLMTokenUsage(w io.Writer, totals []TokenUsageTotal) {
	writeMetricHelp(w, "tastecode_monitor_llm_tokens_total", "Retained LLM token usage reported by runtime telemetry, labeled by runtime, project, provider, model, and direction.")
	writeMetricType(w, "tastecode_monitor_llm_tokens_total", "counter")
	if len(totals) == 0 {
		writeMetricHelp(w, "tastecode_monitor_llm_tokens_all_total", "Total retained LLM token usage reported by runtime telemetry across all runtimes and projects, labeled by direction.")
		writeMetricType(w, "tastecode_monitor_llm_tokens_all_total", "counter")
		writeMetricHelp(w, "tastecode_monitor_project_llm_tokens_total", "Total retained LLM token usage reported by runtime telemetry per project, labeled by project and direction.")
		writeMetricType(w, "tastecode_monitor_project_llm_tokens_total", "counter")
		return
	}
	sort.SliceStable(totals, func(i, j int) bool {
		if totals[i].RuntimeID != totals[j].RuntimeID {
			return totals[i].RuntimeID < totals[j].RuntimeID
		}
		if totals[i].Project != totals[j].Project {
			return totals[i].Project < totals[j].Project
		}
		if totals[i].Provider != totals[j].Provider {
			return totals[i].Provider < totals[j].Provider
		}
		return totals[i].Model < totals[j].Model
	})
	all := tokenUsageAggregate{}
	projectTotals := map[string]*tokenUsageAggregate{}
	for _, total := range totals {
		writeLLMTokenMetric(w, total, "input", total.InputTokens)
		writeLLMTokenMetric(w, total, "output", total.OutputTokens)
		writeLLMTokenMetric(w, total, "cache_creation", total.CacheCreationTokens)
		writeLLMTokenMetric(w, total, "cache_read", total.CacheReadTokens)
		writeLLMTokenMetric(w, total, "total", total.TotalTokens)
		addTokenUsage(&all, total)
		project := strings.TrimSpace(total.Project)
		if project == "" {
			project = "unknown"
		}
		agg := projectTotals[project]
		if agg == nil {
			agg = &tokenUsageAggregate{}
			projectTotals[project] = agg
		}
		addTokenUsage(agg, total)
	}

	writeMetricHelp(w, "tastecode_monitor_llm_tokens_all_total", "Total retained LLM token usage reported by runtime telemetry across all runtimes and projects, labeled by direction.")
	writeMetricType(w, "tastecode_monitor_llm_tokens_all_total", "counter")
	writeLLMAggregateTokenMetric(w, "tastecode_monitor_llm_tokens_all_total", "", "input", all.InputTokens)
	writeLLMAggregateTokenMetric(w, "tastecode_monitor_llm_tokens_all_total", "", "output", all.OutputTokens)
	writeLLMAggregateTokenMetric(w, "tastecode_monitor_llm_tokens_all_total", "", "cache_creation", all.CacheCreationTokens)
	writeLLMAggregateTokenMetric(w, "tastecode_monitor_llm_tokens_all_total", "", "cache_read", all.CacheReadTokens)
	writeLLMAggregateTokenMetric(w, "tastecode_monitor_llm_tokens_all_total", "", "total", all.TotalTokens)

	writeMetricHelp(w, "tastecode_monitor_project_llm_tokens_total", "Total retained LLM token usage reported by runtime telemetry per project, labeled by project and direction.")
	writeMetricType(w, "tastecode_monitor_project_llm_tokens_total", "counter")
	projects := make([]string, 0, len(projectTotals))
	for project := range projectTotals {
		projects = append(projects, project)
	}
	sort.Strings(projects)
	for _, project := range projects {
		agg := projectTotals[project]
		writeLLMAggregateTokenMetric(w, "tastecode_monitor_project_llm_tokens_total", project, "input", agg.InputTokens)
		writeLLMAggregateTokenMetric(w, "tastecode_monitor_project_llm_tokens_total", project, "output", agg.OutputTokens)
		writeLLMAggregateTokenMetric(w, "tastecode_monitor_project_llm_tokens_total", project, "cache_creation", agg.CacheCreationTokens)
		writeLLMAggregateTokenMetric(w, "tastecode_monitor_project_llm_tokens_total", project, "cache_read", agg.CacheReadTokens)
		writeLLMAggregateTokenMetric(w, "tastecode_monitor_project_llm_tokens_total", project, "total", agg.TotalTokens)
	}
}

type tokenUsageAggregate struct {
	InputTokens         float64
	OutputTokens        float64
	CacheCreationTokens float64
	CacheReadTokens     float64
	TotalTokens         float64
}

// addTokenUsage implements the add token usage operation.
func addTokenUsage(agg *tokenUsageAggregate, total TokenUsageTotal) {
	if agg == nil {
		return
	}
	agg.InputTokens += total.InputTokens
	agg.OutputTokens += total.OutputTokens
	agg.CacheCreationTokens += total.CacheCreationTokens
	agg.CacheReadTokens += total.CacheReadTokens
	agg.TotalTokens += total.TotalTokens
}

// writeLLMTokenMetric implements the write llm token metric operation.
func writeLLMTokenMetric(w io.Writer, total TokenUsageTotal, direction string, value float64) {
	project := strings.TrimSpace(total.Project)
	if project == "" {
		project = "unknown"
	}
	fmt.Fprintf(w, "tastecode_monitor_llm_tokens_total{runtime_id=%s,project=%s,provider=%s,model=%s,direction=%s} %s\n",
		quoteLabel(total.RuntimeID),
		quoteLabel(project),
		quoteLabel(total.Provider),
		quoteLabel(total.Model),
		quoteLabel(direction),
		strconv.FormatFloat(value, 'f', -1, 64),
	)
}

// writeLLMAggregateTokenMetric implements the write llm aggregate token metric operation.
func writeLLMAggregateTokenMetric(w io.Writer, metricName string, project string, direction string, value float64) {
	if project == "" {
		fmt.Fprintf(w, "%s{direction=%s} %s\n", metricName, quoteLabel(direction), strconv.FormatFloat(value, 'f', -1, 64))
		return
	}
	fmt.Fprintf(w, "%s{project=%s,direction=%s} %s\n", metricName, quoteLabel(project), quoteLabel(direction), strconv.FormatFloat(value, 'f', -1, 64))
}

// eventDurationLabels implements the event duration labels operation.
func eventDurationLabels(key durationHistogramKey) string {
	return fmt.Sprintf("runtime_id=%s,type=%s,kind=%s,tool_name=%s,status=%s",
		quoteLabel(key.RuntimeID),
		quoteLabel(key.Type),
		quoteLabel(key.Kind),
		quoteLabel(key.ToolName),
		quoteLabel(key.Status),
	)
}

// durationHistogramKeyLess implements the duration histogram key less operation.
func durationHistogramKeyLess(a, b durationHistogramKey) bool {
	if a.RuntimeID != b.RuntimeID {
		return a.RuntimeID < b.RuntimeID
	}
	if a.Type != b.Type {
		return a.Type < b.Type
	}
	if a.Kind != b.Kind {
		return a.Kind < b.Kind
	}
	if a.ToolName != b.ToolName {
		return a.ToolName < b.ToolName
	}
	return a.Status < b.Status
}

// runtimeLastSeenAgeSeconds implements the runtime last seen age seconds operation.
func runtimeLastSeenAgeSeconds(now time.Time, lastSeenAt string) float64 {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	lastSeenAt = strings.TrimSpace(lastSeenAt)
	if lastSeenAt == "" {
		return 0
	}
	seen, err := time.Parse(time.RFC3339Nano, lastSeenAt)
	if err != nil {
		return 0
	}
	age := now.Sub(seen.UTC()).Seconds()
	if age < 0 {
		return 0
	}
	return age
}

// quoteLabel implements the quote label operation.
func quoteLabel(value string) string {
	return strconv.Quote(value)
}
