// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestProvidersResponseMarksEnabledWorkspaceProviderAvailable(t *testing.T) {
	workspace := t.TempDir()
	settingsDir := filepath.Join(workspace, ".tastecode")
	if err := os.MkdirAll(settingsDir, 0o755); err != nil {
		t.Fatalf("mkdir settings dir: %v", err)
	}
	settings := `{
		"providers": {
			"viettelai": {
				"enabled": true,
				"type": "openai-compatible",
				"baseURL": "https://api.viettelai.vn/v1",
				"openAIAPI": "chat_completions",
				"auth": "api_key"
			}
		}
	}`
	if err := os.WriteFile(filepath.Join(settingsDir, "settings.json"), []byte(settings), 0o644); err != nil {
		t.Fatalf("write settings: %v", err)
	}

	handler := NewHandler(Config{
		Submit: noopSubmit,
		CWD:    workspace,
		ProviderChoices: func() []ProviderChoice {
			return []ProviderChoice{{
				ID:        "viettelai",
				Label:     "ViettelAI",
				Type:      "openai-compatible",
				Provider:  "openai-compatible",
				Model:     "configured",
				BaseURL:   "https://api.viettelai.vn/v1",
				Auth:      "api_key",
				Enabled:   true,
				Available: false,
			}}
		},
	})

	req := httptest.NewRequest(http.MethodGet, "/api/providers", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var resp providersResponse
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode providers response: %v", err)
	}
	var provider *ProviderChoice
	for i := range resp.Providers {
		if resp.Providers[i].ID == "viettelai" {
			provider = &resp.Providers[i]
			break
		}
	}
	if provider == nil {
		t.Fatalf("viettelai provider not found: %#v", resp.Providers)
	}
	if !provider.Enabled {
		t.Fatalf("provider should be enabled: %#v", *provider)
	}
	if !provider.Available {
		t.Fatalf("provider should be available/selectable: %#v", *provider)
	}
}
