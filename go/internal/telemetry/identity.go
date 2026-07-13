// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package telemetry

import (
	"encoding/json"
	"fmt"
	"os"
)

// Telemetry and request-profile defaults matching the Rust client.
const (
	DefaultAnthropicVersion       = "2023-06-01"
	DefaultAppName                = "claude-code"
	DefaultRuntime                = "go"
	DefaultAgenticBeta            = "claude-code-20250219"
	DefaultPromptCachingScopeBeta = "prompt-caching-scope-2026-01-05"
)

// ClientIdentity identifies the client application making API requests.
type ClientIdentity struct {
	AppName    string `json:"app_name"`
	AppVersion string `json:"app_version"`
	Runtime    string `json:"runtime"`
}

// NewClientIdentity creates a new ClientIdentity with the given app name and version.
func NewClientIdentity(appName, appVersion string) ClientIdentity {
	return ClientIdentity{
		AppName:    appName,
		AppVersion: appVersion,
		Runtime:    DefaultRuntime,
	}
}

// WithRuntime returns a copy of the identity with the specified runtime.
func (c ClientIdentity) WithRuntime(runtime string) ClientIdentity {
	c.Runtime = runtime
	return c
}

// UserAgent returns the user-agent header value for this identity.
func (c ClientIdentity) UserAgent() string {
	return fmt.Sprintf("%s/%s", c.AppName, c.AppVersion)
}

// DefaultClientIdentity returns a ClientIdentity with default values.
func DefaultClientIdentity() ClientIdentity {
	version := "0.1.0"
	if v := os.Getenv("TASTECODE_VERSION"); v != "" {
		version = v
	}
	return NewClientIdentity(DefaultAppName, version)
}

// AnthropicRequestProfile holds the profile information sent with every Anthropic API request.
type AnthropicRequestProfile struct {
	AnthropicVersion string                 `json:"-"`
	ClientIdentity   ClientIdentity         `json:"client_identity"`
	Betas            []string               `json:"betas,omitempty"`
	ExtraBody        map[string]interface{} `json:"-"`
}

// NewAnthropicRequestProfile creates a profile with default values.
func NewAnthropicRequestProfile(identity ClientIdentity) AnthropicRequestProfile {
	return AnthropicRequestProfile{
		AnthropicVersion: DefaultAnthropicVersion,
		ClientIdentity:   identity,
		Betas: []string{
			DefaultAgenticBeta,
			DefaultPromptCachingScopeBeta,
		},
		ExtraBody: make(map[string]interface{}),
	}
}

// WithBeta adds a beta feature string if not already present.
func (p AnthropicRequestProfile) WithBeta(beta string) AnthropicRequestProfile {
	for _, b := range p.Betas {
		if b == beta {
			return p
		}
	}
	p.Betas = append(p.Betas, beta)
	return p
}

// WithExtraBody adds a key-value pair to the extra body fields.
func (p AnthropicRequestProfile) WithExtraBody(key string, value interface{}) AnthropicRequestProfile {
	p.ExtraBody[key] = value
	return p
}

// HeaderPairs returns the HTTP header pairs that should be set for requests using this profile.
func (p AnthropicRequestProfile) HeaderPairs() [][2]string {
	headers := [][2]string{
		{"anthropic-version", p.AnthropicVersion},
		{"user-agent", p.ClientIdentity.UserAgent()},
	}
	if len(p.Betas) > 0 {
		betaStr := ""
		for i, beta := range p.Betas {
			if i > 0 {
				betaStr += ","
			}
			betaStr += beta
		}
		headers = append(headers, [2]string{"anthropic-beta", betaStr})
	}
	return headers
}

// RenderJSONBody merges the profile's extra body and betas into a request JSON object.
func (p AnthropicRequestProfile) RenderJSONBody(request interface{}) ([]byte, error) {
	bodyMap := make(map[string]interface{})
	if reqBytes, err := json.Marshal(request); err == nil {
		_ = json.Unmarshal(reqBytes, &bodyMap)
	}
	for key, value := range p.ExtraBody {
		bodyMap[key] = value
	}
	if len(p.Betas) > 0 {
		betaStrings := make([]interface{}, len(p.Betas))
		for i, beta := range p.Betas {
			betaStrings[i] = beta
		}
		bodyMap["betas"] = betaStrings
	}
	return json.Marshal(bodyMap)
}

// DefaultAnthropicRequestProfile returns a profile with default identity.
func DefaultAnthropicRequestProfile() AnthropicRequestProfile {
	return NewAnthropicRequestProfile(DefaultClientIdentity())
}
