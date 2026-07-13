// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package toolerrors

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

func appendEvent(path string, event Event) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return err
	}
	defer file.Close()
	data, err := json.Marshal(event)
	if err != nil {
		return err
	}
	_, err = file.Write(append(data, '\n'))
	return err
}

func readSummary(path string) (Summary, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return Summary{}, nil
		}
		return Summary{}, err
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return Summary{}, nil
	}
	var summary Summary
	if err := json.Unmarshal(data, &summary); err != nil {
		return Summary{}, err
	}
	return summary, nil
}

func upsertIssue(summary Summary, event Event) Summary {
	summary.SessionID = event.SessionID
	summary.WorkspaceRoot = event.WorkspaceRoot
	summary.UpdatedAt = event.Timestamp
	summary.TotalEvents++

	for i := range summary.Issues {
		if summary.Issues[i].Fingerprint == event.Fingerprint {
			issue := &summary.Issues[i]
			issue.LastSeen = event.Timestamp
			issue.Count++
			issue.LatestEventSequence = event.Sequence
			issue.LatestError = event.Error
			issue.LatestInput = event.Input
			issue.LatestOutput = latestOutput(event)
			issue.Examples = appendBoundedExamples(issue.Examples, event.Sequence)
			summary.IssueCount = len(summary.Issues)
			return summary
		}
	}

	summary.Issues = append(summary.Issues, Issue{
		Fingerprint:         event.Fingerprint,
		ToolName:            event.ToolName,
		CanonicalToolName:   event.CanonicalToolName,
		NormalizedError:     event.NormalizedError,
		FirstSeen:           event.Timestamp,
		LastSeen:            event.Timestamp,
		Count:               1,
		LatestEventSequence: event.Sequence,
		LatestError:         event.Error,
		LatestInput:         event.Input,
		LatestOutput:        latestOutput(event),
		Examples:            []uint64{event.Sequence},
	})
	summary.IssueCount = len(summary.Issues)
	return summary
}

func latestOutput(event Event) string {
	if event.FailureOutput != "" {
		return event.FailureOutput
	}
	return event.RawOutput
}

func appendBoundedExamples(examples []uint64, sequence uint64) []uint64 {
	examples = append(examples, sequence)
	if len(examples) <= 10 {
		return examples
	}
	return append([]uint64(nil), examples[len(examples)-10:]...)
}

func writeSummary(path string, summary Summary) error {
	data, err := json.MarshalIndent(summary, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp, err := os.CreateTemp(filepath.Dir(path), ".issues-*.json")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}
