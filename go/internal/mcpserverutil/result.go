package mcpserverutil

import (
	"encoding/json"
	"regexp"

	"github.com/mark3labs/mcp-go/mcp"
)

var secretPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)(api[_-]?key|token|secret|password)(["'\s:=]+)([^"'\s,}]+)`),
}

func ClampMaxResults(value, fallback int) int {
	if value <= 0 {
		value = fallback
	}
	if value < 1 {
		return 1
	}
	if value > 50 {
		return 50
	}
	return value
}

func JSONTextResult(payload any) (*mcp.CallToolResult, error) {
	body, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	return mcp.NewToolResultText(RedactSecrets(string(body))), nil
}

func ToolErrorResult(err error) (*mcp.CallToolResult, error) {
	if err == nil {
		return mcp.NewToolResultError("unknown error"), nil
	}
	return mcp.NewToolResultError(RedactSecrets(err.Error())), nil
}

func RedactSecrets(value string) string {
	redacted := value
	for _, pattern := range secretPatterns {
		redacted = pattern.ReplaceAllString(redacted, `${1}${2}[REDACTED]`)
	}
	return redacted
}
