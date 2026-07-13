// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tastecodeapp

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/api"
)

// loadDotenvForProcess exports .env values before runtime config is read.
// Real process environment variables win over .env values; closer .env files
// win over parent .env files.
func loadDotenvForProcess() []string {
	cwd, err := os.Getwd()
	if err != nil {
		return nil
	}
	paths := discoverDotenvFiles(cwd)
	if len(paths) == 0 {
		return nil
	}
	originalEnv := processEnvKeys()
	var loaded []string
	for _, path := range paths {
		values, err := api.LoadDotenvFile(path)
		if err != nil {
			continue
		}
		loaded = append(loaded, path)
		for key, value := range values {
			key = strings.TrimSpace(key)
			if !validEnvKey(key) {
				continue
			}
			if _, exists := originalEnv[key]; exists {
				continue
			}
			if strings.TrimSpace(value) == "" {
				continue
			}
			_ = os.Setenv(key, value)
		}
	}
	return loaded
}

func discoverDotenvFiles(cwd string) []string {
	dir, err := filepath.Abs(cwd)
	if err != nil {
		dir = filepath.Clean(cwd)
	}
	var childToRoot []string
	for {
		envPath := filepath.Join(dir, ".env")
		if info, err := os.Stat(envPath); err == nil && !info.IsDir() {
			childToRoot = append(childToRoot, envPath)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	for i, j := 0, len(childToRoot)-1; i < j; i, j = i+1, j-1 {
		childToRoot[i], childToRoot[j] = childToRoot[j], childToRoot[i]
	}
	return childToRoot
}

func processEnvKeys() map[string]struct{} {
	keys := make(map[string]struct{})
	for _, item := range os.Environ() {
		key, _, ok := strings.Cut(item, "=")
		if ok {
			keys[key] = struct{}{}
		}
	}
	return keys
}

func validEnvKey(key string) bool {
	if key == "" {
		return false
	}
	for i, r := range key {
		if i == 0 {
			if r != '_' && (r < 'A' || r > 'Z') && (r < 'a' || r > 'z') {
				return false
			}
			continue
		}
		if r != '_' && (r < 'A' || r > 'Z') && (r < 'a' || r > 'z') && (r < '0' || r > '9') {
			return false
		}
	}
	return true
}
