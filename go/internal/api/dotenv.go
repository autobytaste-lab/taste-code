// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// .env file parsing with env-var precedence and directory walk-up. Checks os.Getenv first, then walks from CWD to root looking for .env files.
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
		// Strip optional "export " prefix (matching Rust parse_dotenv)
		k = strings.TrimPrefix(k, "export ")
		k = strings.TrimSpace(k)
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

// ParseDotenv parses a .env file body into key/value pairs using a minimal
// KEY=VALUE grammar. Lines that are blank, start with #, or do not contain =
// are ignored. Surrounding double or single quotes are stripped from the value.
// An optional leading "export " prefix on the key is also stripped.
func ParseDotenv(content string) map[string]string {
	values := make(map[string]string)
	scanner := bufio.NewScanner(strings.NewReader(content))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue
		}
		k := strings.TrimSpace(parts[0])
		// Strip optional "export " prefix
		k = strings.TrimPrefix(k, "export ")
		k = strings.TrimSpace(k)
		if k == "" {
			continue
		}
		v := strings.TrimSpace(parts[1])
		// Remove surrounding quotes if present
		if (strings.HasPrefix(v, "\"") && strings.HasSuffix(v, "\"")) ||
			(strings.HasPrefix(v, "'") && strings.HasSuffix(v, "'")) && len(v) >= 2 {
			v = v[1 : len(v)-1]
		}
		values[k] = v
	}
	return values
}

// LoadDotenvFile loads and parses a .env file from the given path.
// Missing files yield an empty map and nil error (soft fallback, matching Rust).
func LoadDotenvFile(path string) (map[string]string, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseDotenv(string(content)), nil
}
