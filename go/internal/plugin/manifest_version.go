// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package plugin

const (
	ManifestVersionLegacy = 1
	ManifestVersionV2     = 2
)

type TasteCodeCompatibility struct {
	MinVersion string `json:"minVersion,omitempty"`
	MaxVersion string `json:"maxVersion,omitempty"`
}

func (m PluginManifest) EffectiveManifestVersion() int {
	if m.ManifestVersion == 0 {
		return ManifestVersionLegacy
	}
	return m.ManifestVersion
}
