// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package main

import (
	"encoding/json"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
)

type ResultEnvelope struct {
	OK     bool             `json:"ok"`
	Result any              `json:"result,omitempty"`
	Error  *StructuredError `json:"error,omitempty"`
}

type StructuredError struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Details map[string]any `json:"details,omitempty"`
}

func jsonResult(payload any, isError bool) (*mcp.CallToolResult, error) {
	if !isError {
		payload = ResultEnvelope{OK: true, Result: payload}
	}
	body, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	result := mcp.NewToolResultText(string(body))
	result.IsError = isError
	return result, nil
}

func errorResult(code, message string, details map[string]any) (*mcp.CallToolResult, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		code = "error"
	}
	err := StructuredError{Code: code, Message: message, Details: details}
	return jsonResult(ResultEnvelope{OK: false, Error: &err}, true)
}
