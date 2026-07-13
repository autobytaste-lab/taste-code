// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Worker state persistence and terminal-output detection helpers.
package runtime

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// emitStateFile writes the worker state to disk for external observability.
func emitStateFile(worker *Worker) {
	stateDir := filepath.Join(worker.CWD, ".tastecode")
	if err := os.MkdirAll(stateDir, 0755); err != nil {
		return
	}

	now := timeNowUnixSecs()
	snapshot := StateSnapshot{
		WorkerID:           worker.WorkerID,
		Status:             worker.Status,
		IsReady:            worker.Status == WorkerReadyForPrompt,
		TrustGateCleared:   worker.TrustGateCleared,
		PromptInFlight:     worker.PromptInFlight,
		Route:              cloneWorkerModelRoute(worker.Route),
		UpdatedAt:          worker.UpdatedAt,
		SecondsSinceUpdate: now - worker.UpdatedAt,
	}
	if len(worker.Events) > 0 {
		last := worker.Events[len(worker.Events)-1]
		snapshot.LastEvent = &last
	}

	data, err := json.MarshalIndent(snapshot, "", "  ")
	if err != nil {
		return
	}

	statePath := filepath.Join(stateDir, "worker-state.json")
	tmpPath := statePath + ".tmp"

	if err := os.WriteFile(tmpPath, data, 0644); err == nil {
		os.Rename(tmpPath, statePath) // ignore rename errors
	}
}

// pathMatchesAllowlist checks if cwd matches a trusted root.
func pathMatchesAllowlist(cwd string, trustedRoot string) bool {
	cwd = normalizePath(cwd)
	trustedRoot = normalizePath(trustedRoot)
	return cwd == trustedRoot || strings.HasPrefix(cwd, trustedRoot)
}

// detectTrustPrompt checks if the screen text contains a trust prompt.
func detectTrustPrompt(lowered string) bool {
	patterns := []string{
		"do you trust the files in this folder",
		"trust the files in this folder",
		"trust this folder",
		"allow and continue",
		"yes, proceed",
	}
	for _, p := range patterns {
		if strings.Contains(lowered, p) {
			return true
		}
	}
	return false
}

// detectReadyForPrompt checks if the screen text indicates readiness.
func detectReadyForPrompt(screenText string, lowered string) bool {
	patterns := []string{
		"ready for input",
		"ready for your input",
		"ready for prompt",
		"send a message",
	}
	for _, p := range patterns {
		if strings.Contains(lowered, p) {
			return true
		}
	}

	lines := strings.Split(screenText, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if line == "" {
			continue
		}
		if isShellPrompt(line) {
			return false
		}

		prompts := []string{">", "›", "❯"}
		for _, p := range prompts {
			if line == p || strings.HasPrefix(line, p+" ") {
				return true
			}
		}
		if strings.Contains(line, "│ >") || strings.Contains(line, "│ ›") || strings.Contains(line, "│ ❯") {
			return true
		}
		break // only check the last non-empty line
	}

	return false
}

// detectRunningCue checks for running indicators.
func detectRunningCue(lowered string) bool {
	patterns := []string{
		"thinking",
		"working",
		"running tests",
		"inspecting",
		"analyzing",
	}
	for _, p := range patterns {
		if strings.Contains(lowered, p) {
			return true
		}
	}
	return false
}

// isShellPrompt checks if a line looks like a shell prompt.
func isShellPrompt(trimmed string) bool {
	lastChar := ""
	if len(trimmed) > 0 {
		lastChar = trimmed[len(trimmed)-1:]
	}
	firstChar := ""
	if len(trimmed) > 0 {
		firstChar = trimmed[:1]
	}

	for _, c := range []string{"$", "%", "#"} {
		if lastChar == c || firstChar == c {
			return true
		}
	}
	return false
}

// promptDeliveryObservation captures what happened during a prompt delivery.
type promptDeliveryObservation struct {
	target                WorkerPromptTarget
	observedCWD           string
	observedPromptPreview string
}

// detectPromptMisdelivery checks if a prompt was delivered to the wrong place.
func detectPromptMisdelivery(screenText, lowered, prompt, expectedCWD string, expectedReceipt *WorkerTaskReceipt) *promptDeliveryObservation {
	if prompt == "" {
		return nil
	}

	promptSnippet := ""
	for _, line := range strings.Split(prompt, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			promptSnippet = strings.ToLower(line)
			break
		}
	}
	if promptSnippet == "" {
		return nil
	}

	promptVisible := strings.Contains(lowered, promptSnippet)
	observedPromptPreview := detectPromptEcho(screenText)

	// Check for wrong task receipt mismatch
	if expectedReceipt != nil {
		receiptVisible := taskReceiptVisible(lowered, expectedReceipt)
		mismatched := observedPromptPreview != "" && !strings.Contains(strings.ToLower(observedPromptPreview), promptSnippet)

		if (promptVisible || mismatched) && !receiptVisible {
			return &promptDeliveryObservation{
				target:                WorkerPromptWrongTask,
				observedCWD:           detectObservedShellCWD(screenText),
				observedPromptPreview: observedPromptPreview,
			}
		}
	}

	// Check for wrong target
	if observedCWD := detectObservedShellCWD(screenText); observedCWD != "" {
		if promptVisible && !cwdMatchesTarget(expectedCWD, observedCWD) {
			return &promptDeliveryObservation{
				target:                WorkerPromptWrongTarget,
				observedCWD:           observedCWD,
				observedPromptPreview: observedPromptPreview,
			}
		}
	}

	// Check for shell misdelivery
	shellErrors := []string{
		"command not found",
		"syntax error near unexpected token",
		"parse error near",
		"no such file or directory",
		"unknown command",
	}
	for _, err := range shellErrors {
		if strings.Contains(lowered, err) && promptVisible {
			return &promptDeliveryObservation{
				target:                WorkerPromptShell,
				observedCWD:           "",
				observedPromptPreview: observedPromptPreview,
			}
		}
	}

	return nil
}

// promptPreview returns a truncated preview of a prompt.
func promptPreview(prompt string) string {
	trimmed := strings.TrimSpace(prompt)
	if len(trimmed) <= 48 {
		return trimmed
	}
	return trimmed[:48] + "…"
}

// detectPromptEcho looks for echoed prompts in terminal output.
func detectPromptEcho(screenText string) string {
	for _, line := range strings.Split(screenText, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "›") {
			content := strings.TrimSpace(trimmed[1:])
			if content != "" {
				return content
			}
		}
	}
	return ""
}

// taskReceiptVisible checks if a task receipt is visible in the screen text.
func taskReceiptVisible(loweredScreen string, receipt *WorkerTaskReceipt) bool {
	tokens := []string{
		strings.ToLower(receipt.Repo),
		strings.ToLower(receipt.TaskKind),
		strings.ToLower(receipt.SourceSurface),
		strings.ToLower(receipt.ObjectivePreview),
	}

	for _, token := range tokens {
		if !strings.Contains(loweredScreen, token) {
			return false
		}
	}

	for _, artifact := range receipt.ExpectedArtifacts {
		if !strings.Contains(loweredScreen, strings.ToLower(artifact)) {
			return false
		}
	}

	return true
}

// detectObservedShellCWD extracts the working directory from a shell prompt line.
func detectObservedShellCWD(screenText string) string {
	for _, line := range strings.Split(screenText, "\n") {
		tokens := strings.Fields(line)
		for i, token := range tokens {
			if isShellPromptToken(token) && i > 0 {
				candidate := tokens[i-1]
				if looksLikeCWD(candidate) {
					return candidate
				}
			}
		}
	}
	return ""
}

// isShellPromptToken checks if a token is a shell prompt character.
func isShellPromptToken(token string) bool {
	return token == "$" || token == "%" || token == "#" || token == ">" || token == "›" || token == "❯"
}

// looksLikeCWD checks if a candidate looks like a working directory path.
func looksLikeCWD(candidate string) bool {
	return strings.HasPrefix(candidate, "/") ||
		strings.HasPrefix(candidate, "~") ||
		strings.HasPrefix(candidate, ".") ||
		strings.Contains(candidate, "/")
}

// cwdMatchesTarget checks if the expected CWD matches the observed target.
func cwdMatchesTarget(expectedCWD, observedCWD string) bool {
	expected := normalizePath(expectedCWD)
	expectedBase := filepath.Base(expected)
	observedBase := strings.TrimSuffix(observedCWD, ":")
	observedBase = filepath.Base(observedBase)

	return strings.HasSuffix(expected, observedCWD) ||
		strings.Contains(observedCWD, expected) ||
		expectedBase == observedBase
}

// misdeliveryMessage generates a human-readable message for prompt misdelivery.
func misdeliveryMessage(target WorkerPromptTarget, promptPreview, cwd string) string {
	switch target {
	case WorkerPromptShell:
		return fmt.Sprintf("worker prompt landed in shell instead of coding agent: %s", promptPreview)
	case WorkerPromptWrongTarget:
		return fmt.Sprintf("worker prompt landed in the wrong target instead of %s: %s", cwd, promptPreview)
	case WorkerPromptWrongTask:
		return fmt.Sprintf("worker prompt receipt mismatched the expected task context for %s: %s", cwd, promptPreview)
	default:
		return fmt.Sprintf("worker prompt delivery failed before reaching coding agent: %s", promptPreview)
	}
}

// promptMisdeliveryDetail returns a short detail string for misdelivery events.
func promptMisdeliveryDetail(target WorkerPromptTarget) string {
	switch target {
	case WorkerPromptShell:
		return "shell misdelivery detected"
	case WorkerPromptWrongTarget:
		return "prompt landed in wrong target"
	case WorkerPromptWrongTask:
		return "prompt receipt mismatched expected task context"
	default:
		return "prompt delivery failure detected"
	}
}

// timeNowUnixSecs returns the current Unix timestamp in seconds.
func timeNowUnixSecs() int64 {
	return time.Now().Unix()
}
