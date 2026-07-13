// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Package runtime provides REPL code execution matching the Rust tools crate.
//
// The REPL tool executes arbitrary code in a language-specific interpreter subprocess
// (Python, Node.js, or Bash). It returns structured output with stdout, stderr,
// exitCode, and durationMs — identical to the Rust ReplOutput schema.
package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// ReplInput represents the input parameters for REPL code execution.
type ReplInput struct {
	Code      string `json:"code"`
	Language  string `json:"language"`
	TimeoutMs *int64 `json:"timeout_ms,omitempty"`
}

// ReplOutput represents the result of a REPL code execution.
type ReplOutput struct {
	Language   string `json:"language"`
	Stdout     string `json:"stdout"`
	Stderr     string `json:"stderr"`
	ExitCode   int    `json:"exitCode"`
	DurationMs int64  `json:"durationMs"`
}

// replRuntime describes how to invoke a language interpreter.
type replRuntime struct {
	program string
	args    []string
}

// ExecuteREPL runs code in a language-specific interpreter subprocess, matching the Rust
// execute_repl function. It spawns a process directly (not via shell) and enforces an
// optional timeout by killing the child on context cancellation.
func ExecuteREPL(ctx context.Context, input ReplInput) (*ReplOutput, error) {
	rt, err := resolveREPLRuntime(input.Language)
	if err != nil {
		return nil, err
	}
	return executeREPLWithRuntime(ctx, input, rt)
}

// executeREPLWithRuntime implements the execute repl with runtime operation.
func executeREPLWithRuntime(ctx context.Context, input ReplInput, rt *replRuntime) (*ReplOutput, error) {
	if strings.TrimSpace(input.Code) == "" {
		return nil, errors.New("code must not be empty")
	}
	if rt == nil || strings.TrimSpace(rt.program) == "" {
		return nil, errors.New("REPL runtime not configured")
	}

	// Apply optional timeout.
	if input.TimeoutMs != nil && *input.TimeoutMs > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, time.Duration(*input.TimeoutMs)*time.Millisecond)
		defer cancel()
	}

	started := time.Now()

	cmd := exec.CommandContext(ctx, rt.program, append(rt.args, input.Code)...)

	// Detach stdin — we never feed input interactively.
	cmd.Stdin = nil

	stdoutBuf, stderrBuf := new(strings.Builder), new(strings.Builder)
	var stdoutErr, stderrErr error

	// Use io.Pipe to capture stdout/stderr concurrently (avoids deadlock on large output).
	stdOutR, stdOutW := io.Pipe()
	stdErrR, stdErrW := io.Pipe()
	cmd.Stdout = stdOutW
	cmd.Stderr = stdErrW

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, stdoutErr = io.Copy(stdoutBuf, stdOutR)
	}()
	go func() {
		defer wg.Done()
		_, stderrErr = io.Copy(stderrBuf, stdErrR)
	}()

	if err := cmd.Start(); err != nil {
		// Close writer ends to unblock goroutines.
		stdOutW.Close()
		stdErrW.Close()
		wg.Wait()
		return nil, fmt.Errorf("failed to start REPL process: %w", err)
	}

	waitErr := cmd.Wait()

	// Closing writer ends signals EOF to reader goroutines.
	stdOutW.Close()
	stdErrW.Close()
	wg.Wait()

	durationMs := time.Since(started).Milliseconds()

	// Handle timeout (context cancellation kills the child automatically via CommandContext).
	if ctx.Err() != nil {
		return nil, fmt.Errorf(
			"REPL execution exceeded timeout of %d ms",
			*input.TimeoutMs,
		)
	}

	// Handle I/O read errors.
	if stdoutErr != nil {
		return nil, fmt.Errorf("error reading REPL stdout: %w", stdoutErr)
	}
	if stderrErr != nil {
		return nil, fmt.Errorf("error reading REPL stderr: %w", stderrErr)
	}

	exitCode := 1
	if waitErr == nil {
		exitCode = 0
	} else if s, ok := waitErr.(*exec.ExitError); ok {
		exitCode = s.ExitCode()
	}

	return &ReplOutput{
		Language:   input.Language,
		Stdout:     stdoutBuf.String(),
		Stderr:     stderrBuf.String(),
		ExitCode:   exitCode,
		DurationMs: durationMs,
	}, nil
}

// resolveREPLRuntime maps a language alias to the interpreter command and arguments.
// It matches Rust's resolve_repl_runtime exactly, with fallback chains:
//
//	python | py        → python3 / python   (first found)
//	javascript | js    → node               (required)
//	sh | shell | bash  → bash / sh          (first found)
func resolveREPLRuntime(language string) (*replRuntime, error) {
	lang := strings.TrimSpace(strings.ToLower(language))

	switch lang {
	case "python", "py":
		prog := detectFirstCommand([]string{"python3", "python"})
		if prog == "" {
			return nil, errors.New("python runtime not found")
		}
		return &replRuntime{program: prog, args: []string{"-c"}}, nil

	case "javascript", "js", "node":
		prog := detectFirstCommand([]string{"node"})
		if prog == "" {
			return nil, errors.New("node runtime not found")
		}
		return &replRuntime{program: prog, args: []string{"-e"}}, nil

	case "sh", "shell", "bash":
		prog := detectFirstCommand([]string{"bash", "sh"})
		if prog == "" {
			return nil, errors.New("shell runtime not found")
		}
		return &replRuntime{program: prog, args: []string{"-lc"}}, nil

	default:
		return nil, fmt.Errorf("unsupported REPL language: %s", lang)
	}
}

// detectFirstCommand walks a list of candidate command names and returns the first one
// found in PATH. Returns an empty string if none are available.
func detectFirstCommand(commands []string) string {
	for _, c := range commands {
		if exec.Command(c, "--version").Run() == nil {
			return c
		}
		// Fallback: some interpreters don't support --version gracefully,
		// so also try looking up the binary.
		if _, err := exec.LookPath(c); err == nil {
			return c
		}
	}
	return ""
}

// MarshalJSON serializes ReplOutput to JSON matching the Rust serde schema.
func (o *ReplOutput) MarshalJSON() ([]byte, error) {
	return json.Marshal(map[string]interface{}{
		"language":   o.Language,
		"stdout":     o.Stdout,
		"stderr":     o.Stderr,
		"exitCode":   o.ExitCode,
		"durationMs": o.DurationMs,
	})
}

// ToJSON returns the JSON string representation of ReplOutput.
func (o *ReplOutput) ToJSON() (string, error) {
	b, err := json.Marshal(o)
	if err != nil {
		return "", fmt.Errorf("marshal ReplOutput: %w", err)
	}
	return string(b), nil
}
