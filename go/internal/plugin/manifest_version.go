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
