// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package main

import (
	"encoding/json"
	"regexp"

	"github.com/mark3labs/mcp-go/mcp"
)

var secretPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)(authorization|bearer|api[_-]?key|password)(["'\s:=]+)([^"'\s,}]+)`),
	regexp.MustCompile(`(?i)(HF_API_TOKEN\s*=\s*)([^\s]+)`),
}

type toolResponse struct {
	Success bool           `json:"success"`
	Data    map[string]any `json:"data,omitempty"`
	Error   *toolError     `json:"error,omitempty"`
}

type toolError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func okResult(data map[string]any) (*mcp.CallToolResult, error) {
	return jsonResult(toolResponse{Success: true, Data: data}, false)
}

func errorResult(code, message string) (*mcp.CallToolResult, error) {
	return jsonResult(toolResponse{Success: false, Error: &toolError{Code: code, Message: message}}, true)
}

func jsonResult(payload any, isError bool) (*mcp.CallToolResult, error) {
	body, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return mcp.NewToolResultError(redactSecrets(err.Error())), nil
	}
	result := mcp.NewToolResultText(redactSecrets(string(body)))
	result.IsError = isError
	return result, nil
}

func redactSecrets(value string) string {
	redacted := value
	for _, pattern := range secretPatterns {
		redacted = pattern.ReplaceAllString(redacted, `${1}${2}[REDACTED]`)
	}
	return redacted
}
