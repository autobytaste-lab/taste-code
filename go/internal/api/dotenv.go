package api

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
)

// DotEnvValue reads a variable from the nearest .env file in the project tree.
// It first checks environment variables, then falls back to parsing .env files
// starting from the current working directory and walking up to root.
func DotEnvValue(key string) (string, error) {
	// First check actual env var
	if val := os.Getenv(key); val != "" {
		return val, nil
	}

	// Walk up from CWD looking for .env files
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}

	for {
		envPath := filepath.Join(dir, ".env")
		if val, ok := readEnvFile(envPath, key); ok {
			return val, nil
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			break // reached root
		}
		dir = parent
	}

	return "", os.ErrNotExist
}

// readEnvFile parses a .env file and returns the value for key if found.
func readEnvFile(path, key string) (string, bool) {
	f, err := os.Open(path)
	if err != nil {
		return "", false
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		// Skip comments and empty lines
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		// Parse KEY=VALUE (handle optional quotes)
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue
		}
		k := strings.TrimSpace(parts[0])
		v := strings.TrimSpace(parts[1])

		// Remove surrounding quotes if present
		if (strings.HasPrefix(v, "\"") && strings.HasSuffix(v, "\"")) ||
			(strings.HasPrefix(v, "'") && strings.HasSuffix(v, "'")) {
			v = v[1 : len(v)-1]
		}

		if k == key {
			return v, true
		}
	}

	return "", false
}
