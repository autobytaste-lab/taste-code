package mcp

import "os"

func expandMcpEnvRefs(value string) string {
	return os.ExpandEnv(value)
}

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
