// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tastecodeapp

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
	runtimepkg "github.com/autobytaste-lab/tastecode-go/internal/runtime"
)

var directCreateFilePattern = regexp.MustCompile(`(?i)^\s*(?:create|write|make)\s+(.+?)\s+(?:with\s+content|content)\s+([\s\S]+?)\s*$`)

// handleDirectFileRequest implements the handle direct file request operation.
func handleDirectFileRequest(ctx context.Context, cwd string, mode config.PermissionMode, input string) (bool, string, error) {
	matches := directCreateFilePattern.FindStringSubmatch(input)
	if matches == nil {
		return false, "", nil
	}
	if mode == config.PermissionReadOnly {
		return true, "", fmt.Errorf("write_file requires workspace-write permission")
	}

	path := cleanDirectFilePath(matches[1])
	content := cleanDirectFileContent(matches[2])
	if path == "" {
		return true, "", fmt.Errorf("write_file requires a path")
	}

	payload, err := json.Marshal(map[string]string{
		"path":    path,
		"content": content,
	})
	if err != nil {
		return true, "", err
	}
	if _, err := runtimepkg.NewToolExecutor(cwd).Execute(ctx, "write_file", string(payload)); err != nil {
		return true, "", err
	}
	return true, fmt.Sprintf("Created %s", path), nil
}

// cleanDirectFilePath implements the clean direct file path operation.
func cleanDirectFilePath(path string) string {
	path = strings.TrimSpace(path)
	path = strings.Trim(path, "`\"'")
	path = strings.TrimSpace(path)
	path = strings.TrimSuffix(path, " file")
	return strings.TrimSpace(path)
}

// cleanDirectFileContent implements the clean direct file content operation.
func cleanDirectFileContent(content string) string {
	content = strings.TrimSpace(content)
	return strings.Trim(content, "`\"'")
}
