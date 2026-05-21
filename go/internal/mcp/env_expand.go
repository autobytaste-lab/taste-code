package mcp

import "os"

// expandMcpEnvRefs implements the expand mcp env refs operation.
func expandMcpEnvRefs(value string) string {
	return os.ExpandEnv(value)
}

// expandMcpEnvMap implements the expand mcp env map operation.
func expandMcpEnvMap(values map[string]string) map[string]string {
	if len(values) == 0 {
		return nil
	}
	out := make(map[string]string, len(values))
	for key, value := range values {
		out[key] = expandMcpEnvRefs(value)
	}
	return out
}
