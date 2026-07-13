// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func NewConfigFromEnv(version string) (Config, error) {
	pluginDir, err := codegraphPluginDir()
	if err != nil {
		return Config{}, err
	}
	if err := loadPluginDotEnv(pluginDir); err != nil {
		return Config{}, err
	}

	dataDir := strings.TrimSpace(os.Getenv("CODEGRAPH_DATA_DIR"))
	if dataDir == "" {
		dataDir = pluginDir
	} else {
		dataDir = resolvePluginPath(pluginDir, dataDir)
	}

	reposDir := strings.TrimSpace(os.Getenv("CODEGRAPH_REPOS_DIR"))
	if reposDir == "" {
		reposDir = filepath.Join(pluginDir, "repositories")
	} else {
		reposDir = resolvePluginPath(pluginDir, reposDir)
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

func resolvePluginPath(pluginDir, path string) string {
	if filepath.IsAbs(path) || pluginDir == "" {
		return path
	}
	return filepath.Join(pluginDir, path)
}

func codegraphPluginDir() (string, error) {
	if dir := strings.TrimSpace(os.Getenv("CODEGRAPH_PLUGIN_DIR")); dir != "" {
		return filepath.Abs(dir)
	}

	configHome := strings.TrimSpace(os.Getenv("TASTECODE_CONFIG_HOME"))
	if configHome == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		configHome = filepath.Join(home, ".tastecode")
	}
	return filepath.Abs(filepath.Join(configHome, "plugins", ServerName))
}
