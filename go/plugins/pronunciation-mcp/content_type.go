// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package main

import (
	"path/filepath"
	"strings"
)

func contentTypeForAudioSource(source string) string {
	if source == "audio_base64" {
		return "application/octet-stream"
	}
	switch strings.ToLower(filepath.Ext(source)) {
	case ".wav", ".wave":
		return "audio/wav"
	case ".flac":
		return "audio/flac"
	case ".mp3":
		return "audio/mpeg"
	case ".m4a":
		return "audio/m4a"
	case ".aac":
		return "audio/aac"
	case ".mp4":
		return "audio/mp4"
	default:
		return ""
	}
}
