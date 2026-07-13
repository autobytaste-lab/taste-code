// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

type onboardingStatusResponse struct {
	Runtime         onboardingRuntimeStatus       `json:"runtime"`
	Provider        onboardingProviderStatus      `json:"provider"`
	Plugins         onboardingIntegrationStatus   `json:"plugins"`
	MCP             onboardingIntegrationStatus   `json:"mcp"`
	Workspace       onboardingWorkspaceStatus     `json:"workspace"`
	Diagnostics     []onboardingDiagnostic        `json:"diagnostics,omitempty"`
	RecommendedStep onboardingRecommendedNextStep `json:"recommendedStep"`
	Ready           bool                          `json:"ready"`
}

type onboardingRuntimeStatus struct {
	Ready          bool   `json:"ready"`
	Status         string `json:"status"`
	Version        string `json:"version,omitempty"`
	SessionID      string `json:"sessionId,omitempty"`
	CWD            string `json:"cwd,omitempty"`
	PermissionMode string `json:"permissionMode,omitempty"`
	SessionBackend string `json:"sessionBackend,omitempty"`
	SessionURI     string `json:"sessionUri,omitempty"`
	AutosavePath   string `json:"autosavePath,omitempty"`
	ContextUsed    uint32 `json:"contextUsed"`
	ContextMax     uint32 `json:"contextMax"`
}

type onboardingProviderStatus struct {
	Ready          bool   `json:"ready"`
	Status         string `json:"status"`
	Provider       string `json:"provider,omitempty"`
	ProviderID     string `json:"providerId,omitempty"`
	ProviderLabel  string `json:"providerLabel,omitempty"`
	Model          string `json:"model,omitempty"`
	ModelProfileID string `json:"modelProfileId,omitempty"`
	BaseURL        string `json:"baseUrl,omitempty"`
	Auth           string `json:"auth,omitempty"`
	Health         string `json:"health,omitempty"`
	Error          string `json:"error,omitempty"`
}

type onboardingIntegrationStatus struct {
	Ready       bool   `json:"ready"`
	Status      string `json:"status"`
	Total       int    `json:"total"`
	ReadyCount  int    `json:"readyCount"`
	NeedsAction int    `json:"needsAction"`
	Failed      int    `json:"failed"`
	Disabled    int    `json:"disabled"`
}

type onboardingWorkspaceStatus struct {
	Ready          bool   `json:"ready"`
	Status         string `json:"status"`
	CWD            string `json:"cwd,omitempty"`
	SessionID      string `json:"sessionId,omitempty"`
	SessionBackend string `json:"sessionBackend,omitempty"`
	SessionURI     string `json:"sessionUri,omitempty"`
}

type onboardingDiagnostic struct {
	Category string `json:"category"`
	Code     string `json:"code"`
	Severity string `json:"severity"`
	Summary  string `json:"summary"`
	Action   string `json:"action"`
	Details  string `json:"details,omitempty"`
}

type onboardingRecommendedNextStep struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Message string `json:"message"`
	Action  string `json:"action,omitempty"`
}
