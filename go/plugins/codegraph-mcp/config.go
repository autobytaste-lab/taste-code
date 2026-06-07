package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func NewConfigFromEnv(version string) (Config, error) {
	dataDir := strings.TrimSpace(os.Getenv("CODEGRAPH_DATA_DIR"))
	if dataDir == "" {
		base, err := tastecodePluginsDir()
		if err != nil {
			return Config{}, err
		}
		dataDir = filepath.Join(base, "codegraph-mcp")
	}

	reposDir := strings.TrimSpace(os.Getenv("CODEGRAPH_REPOS_DIR"))
	if reposDir == "" {
		reposDir = filepath.Join(dataDir, "repositories")
	}

	maxFileBytes := int64(1_000_000)
	if raw := strings.TrimSpace(os.Getenv("CODEGRAPH_MAX_FILE_BYTES")); raw != "" {
		parsed, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			return Config{}, err
		}
		maxFileBytes = parsed
	}

	concurrency := 2
	if raw := strings.TrimSpace(os.Getenv("CODEGRAPH_INDEX_CONCURRENCY")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil {
			return Config{}, err
		}
		if parsed > 0 {
			concurrency = parsed
		}
	}

	queryTimeout := 10 * time.Second
	if raw := strings.TrimSpace(os.Getenv("CODEGRAPH_QUERY_TIMEOUT")); raw != "" {
		parsed, err := time.ParseDuration(raw)
		if err != nil {
			return Config{}, err
		}
		queryTimeout = parsed
	}

	logLevel := strings.TrimSpace(os.Getenv("CODEGRAPH_LOG_LEVEL"))
	if logLevel == "" {
		logLevel = "info"
	}

	allowedRoots := splitPathList(os.Getenv("CODEGRAPH_ALLOWED_ROOTS"))
	allowedRoots = append(allowedRoots, reposDir)

	return Config{
		Version:          version,
		DataDir:          dataDir,
		ReposDir:         reposDir,
		AllowedRoots:     allowedRoots,
		MaxFileBytes:     maxFileBytes,
		IndexConcurrency: concurrency,
		QueryTimeout:     queryTimeout,
		LogLevel:         logLevel,
	}, nil
}

func splitPathList(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := filepath.SplitList(raw)
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

func tastecodePluginsDir() (string, error) {
	home, err := os.UserHomeDir()
	if err == nil && strings.TrimSpace(home) != "" {
		return filepath.Join(home, ".tastecode", "plugins"), nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "tastecode", "plugins"), nil
}
