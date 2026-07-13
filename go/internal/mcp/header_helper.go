// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

const headersHelperTimeout = 5 * time.Second

// RunHeadersHelper executes a configured MCP headers_helper command and parses
// dynamic HTTP headers from stdout. JSON object output is preferred; simple
// "Header: value" lines are accepted for compatibility with lightweight scripts.
func RunHeadersHelper(ctx context.Context, command string) (map[string]string, error) {
	command = strings.TrimSpace(command)
	if command == "" {
		return nil, fmt.Errorf("command is empty")
	}
	ctxWithTimeout, cancel := context.WithTimeout(ctx, headersHelperTimeout)
	defer cancel()

	shell, flag := headersHelperShell()
	cmd := exec.CommandContext(ctxWithTimeout, shell, flag, command)
	output, err := cmd.Output()
	if ctxWithTimeout.Err() == context.DeadlineExceeded {
		return nil, fmt.Errorf("command timed out after %s", headersHelperTimeout)
	}
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			stderr := strings.TrimSpace(string(exitErr.Stderr))
			if stderr != "" {
				return nil, fmt.Errorf("command exited with error: %s", stderr)
			}
		}
		return nil, fmt.Errorf("command exited with error: %w", err)
	}
	headers, err := ParseHeadersHelperOutput(output)
	if err != nil {
		return nil, err
	}
	return headers, nil
}

// headersHelperShell implements the headers helper shell operation.
func headersHelperShell() (string, string) {
	if runtime.GOOS == "windows" {
		return "cmd", "/C"
	}
	return "sh", "-c"
}

// ParseHeadersHelperOutput parses input for headers helper output.
func ParseHeadersHelperOutput(output []byte) (map[string]string, error) {
	trimmed := bytes.TrimSpace(output)
	if len(trimmed) == 0 {
		return nil, fmt.Errorf("command returned no headers")
	}
	if bytes.HasPrefix(trimmed, []byte("{")) {
		var raw map[string]interface{}
		if err := json.Unmarshal(trimmed, &raw); err != nil {
			return nil, fmt.Errorf("parse JSON headers: %w", err)
		}
		headers := make(map[string]string, len(raw))
		for key, value := range raw {
			key = strings.TrimSpace(key)
			if key == "" || value == nil {
				continue
			}
			headers[key] = strings.TrimSpace(fmt.Sprint(value))
		}
		if len(headers) == 0 {
			return nil, fmt.Errorf("command returned no valid headers")
		}
		return headers, nil
	}

	headers := map[string]string{}
	scanner := bufio.NewScanner(bytes.NewReader(trimmed))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			return nil, fmt.Errorf("parse header line %q: expected 'Name: value'", line)
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if key != "" {
			headers[key] = value
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read helper output: %w", err)
	}
	if len(headers) == 0 {
		return nil, fmt.Errorf("command returned no valid headers")
	}
	return headers, nil
}
