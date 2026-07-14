// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type exampleTaskPacketDoc struct {
	Objective             string   `json:"objective"`
	Scope                 string   `json:"scope"`
	ScopePath             string   `json:"scope_path"`
	Repo                  string   `json:"repo"`
	BranchPolicy          string   `json:"branch_policy"`
	AcceptanceTests       []string `json:"acceptance_tests"`
	CommitPolicy          string   `json:"commit_policy"`
	ReportingContract     string   `json:"reporting_contract"`
	EscalationPolicy      string   `json:"escalation_policy"`
	Responsibility        string   `json:"responsibility"`
	Privacy               string   `json:"privacy"`
	Complexity            string   `json:"complexity"`
	ModelEntryID          string   `json:"model_entry_id"`
	Provider              string   `json:"provider"`
	Model                 string   `json:"model"`
	BaseURL               string   `json:"base_url"`
	RequiredCapabilities  []string `json:"required_capabilities"`
	PreferredCapabilities []string `json:"preferred_capabilities"`
	Capabilities          []string `json:"capabilities"`
	FallbackChain         []string `json:"fallback_chain"`
}

func TestVLLMAntiLoopExampleTaskPacketIsValid(t *testing.T) {
	examplePath := filepath.Clean(filepath.Join("..", "..", "docs", "examples", "vllm-provider-anti-loop-task.md"))
	content, err := os.ReadFile(examplePath)
	if err != nil {
		t.Fatalf("read example task packet %s: %v", examplePath, err)
	}

	jsonBlock, ok := fencedBlock(string(content), "json")
	if !ok {
		t.Fatal("example task packet is missing a fenced json block")
	}
	var packet exampleTaskPacketDoc
	if err := json.Unmarshal([]byte(jsonBlock), &packet); err != nil {
		t.Fatalf("parse example task packet JSON: %v", err)
	}

	if packet.Provider != "vllm" {
		t.Fatalf("provider = %q, want vllm", packet.Provider)
	}
	if packet.Scope != "module" || packet.ScopePath != "go/internal/api" {
		t.Fatalf("scope = %q/%q, want module/go/internal/api", packet.Scope, packet.ScopePath)
	}
	if !containsExampleString(packet.Capabilities, "reasoning_content") {
		t.Fatalf("capabilities %v missing reasoning_content", packet.Capabilities)
	}
	if !containsExampleString(packet.FallbackChain, "openai_compatible") {
		t.Fatalf("fallback_chain %v missing openai_compatible", packet.FallbackChain)
	}
	joinedTests := strings.Join(packet.AcceptanceTests, "\n")
	if !strings.Contains(joinedTests, "TestVLLMIntegration_MockThinkingLoopIsInterrupted") {
		t.Fatalf("acceptance tests %q do not include mock anti-loop test", joinedTests)
	}
	if !strings.Contains(joinedTests, "TestOpenAICompatVLLMAntiLoop") {
		t.Fatalf("acceptance tests %q do not include OpenAI-compatible vLLM anti-loop test", joinedTests)
	}
}

func fencedBlock(markdown, language string) (string, bool) {
	startFence := "```" + language
	start := strings.Index(markdown, startFence)
	if start < 0 {
		return "", false
	}
	start += len(startFence)
	if start < len(markdown) && markdown[start] == '\r' {
		start++
	}
	if start < len(markdown) && markdown[start] == '\n' {
		start++
	}
	end := strings.Index(markdown[start:], "```")
	if end < 0 {
		return "", false
	}
	return strings.TrimSpace(markdown[start : start+end]), true
}

func containsExampleString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
