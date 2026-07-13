// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package plugin

import (
	"runtime"
	"strings"
)

// PluginCommandPlatform returns the host platform token used by plugin command paths.
func PluginCommandPlatform() string {
	return runtime.GOOS + "-" + runtime.GOARCH
}

// ExpandPluginCommandPlaceholders expands safe host placeholders in plugin command paths.
// Supported placeholders:
//   - ${os} / {{os}}: runtime.GOOS
//   - ${arch} / {{arch}}: runtime.GOARCH
//   - ${platform} / {{platform}}: runtime.GOOS + "-" + runtime.GOARCH
func ExpandPluginCommandPlaceholders(command string) string {
	command = strings.TrimSpace(command)
	if command == "" {
		return ""
	}
	replacer := strings.NewReplacer(
		"${os}", runtime.GOOS,
		"{{os}}", runtime.GOOS,
		"${arch}", runtime.GOARCH,
		"{{arch}}", runtime.GOARCH,
		"${platform}", PluginCommandPlatform(),
		"{{platform}}", PluginCommandPlatform(),
	)
	return replacer.Replace(command)
}
