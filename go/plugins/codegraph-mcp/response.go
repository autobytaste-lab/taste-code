package main

import (
	"encoding/json"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
)

type ErrorBody struct {
	Error StructuredError `json:"error"`
}

type StructuredError struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Details map[string]any `json:"details,omitempty"`
}

func jsonResult(payload any, isError bool) (*mcp.CallToolResult, error) {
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
	return jsonResult(ErrorBody{Error: StructuredError{Code: code, Message: message, Details: details}}, true)
}
