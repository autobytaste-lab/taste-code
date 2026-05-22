# Interactive Chat Turn Economy Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add a configurable Turn Economy policy that reduces LLM API turns in the interactive chat/tool loop while preserving quality.

**Architecture:** Add a small runtime policy layer that injects mode-specific prompt guidance, tracks per-turn tool/model request counts, classifies tool rounds, and adds a safe final-answer nudge after useful read-only evidence. Wire the policy from `performance.turnEconomy.mode` through REPL runtime construction without changing autonomous agent/team behavior.

**Tech Stack:** Go runtime/config code, existing `testing` package tests, TasteCode session/runtime types.

---

## File structure

- Create `go/internal/runtime/turn_economy.go`
  - Defines modes, config, policy, turn state, diagnostics, guidance, nudge decisions, and tool classification.
- Create `go/internal/runtime/turn_economy_test.go`
  - Unit tests for mode parsing, guidance, classification, useful evidence, nudges, and diagnostics privacy.
- Modify `go/internal/config/types.go`
  - Add `TurnEconomyConfig` under `PerformanceConfig` and parse `performance.turnEconomy.mode`.
- Modify `go/internal/config/validate.go`
  - Add `turnEconomy` and `turnEconomy.mode` to known schema validation.
- Modify `go/internal/config/config_test.go`
  - Add parsing and semantic validation coverage for `performance.turnEconomy.mode`.
- Modify `go/internal/runtime/conversation.go`
  - Add runtime option and per-turn integration points for policy guidance, state tracking, final-answer nudges, and diagnostics logging.
- Modify `go/internal/runtime/conversation_test.go`
  - Add runtime behavior tests using existing fake provider patterns.
- Modify `go/internal/tastecodeapp/repl_runtime.go`
  - Accept Turn Economy config and pass `runtimepkg.WithTurnEconomyConfig(...)`.
- Modify REPL runtime construction call sites:
  - `go/internal/tastecodeapp/repl.go`
  - `go/internal/tastecodeapp/repl_command_registry.go`
  - `go/internal/tastecodeapp/repl_provider_switch.go`
- Create no UI files in this first version.

---

### Task 1: Add config model and parser

**Files:**
- Modify: `go/internal/config/types.go`
- Modify: `go/internal/config/config_test.go`

- [x] **Step 1: Write failing config parsing test**

Add this assertion to `TestLoadFromDir` in `go/internal/config/config_test.go` after the existing performance assertions. First update the JSON fixture line from:

```json
"performance": {"auto": true, "toolReadParallelism": 4, "searchParallelism": 12},
```

to:

```json
"performance": {"auto": true, "toolReadParallelism": 4, "searchParallelism": 12, "turnEconomy": {"mode": "aggressive"}},
```

Then add:

```go
if cfg.FeatureConfig.Performance.TurnEconomy.Mode != "aggressive" {
	t.Errorf("expected performance.turnEconomy.mode aggressive, got %q", cfg.FeatureConfig.Performance.TurnEconomy.Mode)
}
```

- [x] **Step 2: Run test to verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/config -run TestLoadFromDir -count=1
```

Expected: FAIL because `PerformanceConfig` does not have `TurnEconomy`.

- [x] **Step 3: Add config structs**

In `go/internal/config/types.go`, replace the existing `PerformanceConfig` definition with:

```go
// TurnEconomyConfig controls interactive chat model-turn reduction behavior.
type TurnEconomyConfig struct {
	Mode string `json:"mode,omitempty"`
}

// PerformanceConfig holds hardware-aware parallelism and runtime efficiency settings.
type PerformanceConfig struct {
	Auto                    *bool             `json:"auto,omitempty"`
	ToolReadParallelism     int               `json:"toolReadParallelism,omitempty"`
	ToolWriteParallelism    int               `json:"toolWriteParallelism,omitempty"`
	SearchParallelism       int               `json:"searchParallelism,omitempty"`
	ExplorerParallelism     int               `json:"explorerParallelism,omitempty"`
	AgentLaneParallelism    int               `json:"agentLaneParallelism,omitempty"`
	MCPParallelismPerServer int               `json:"mcpParallelismPerServer,omitempty"`
	TurnEconomy             TurnEconomyConfig `json:"turnEconomy,omitempty"`
}
```

- [x] **Step 4: Parse `performance.turnEconomy.mode`**

In `go/internal/config/types.go`, inside the existing `if perfRaw, ok := merged["performance"]` block, after `mcpParallelismPerServer` parsing, add:

```go
if turnEconomyRaw, ok := perf["turnEconomy"]; ok {
	if turnEconomy, ok := turnEconomyRaw.(map[string]interface{}); ok {
		if mode, ok := turnEconomy["mode"].(string); ok {
			cfg.TurnEconomy.Mode = strings.TrimSpace(mode)
		}
	}
}
```

`types.go` already imports `strings`; if the compiler shows it is not imported in this file version, add it to the import list.

- [x] **Step 5: Run config test to verify it passes**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/config -run TestLoadFromDir -count=1
```

Expected: PASS.

- [x] **Step 6: Commit config parser**

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/go/internal/config/types.go /Users/dev/autobytaste/taste-code/go/internal/config/config_test.go
git commit -m "feat(config): parse turn economy performance mode"
```

---

### Task 2: Add config schema and semantic validation

**Files:**
- Modify: `go/internal/config/validate.go`
- Modify: `go/internal/config/config_test.go`

- [x] **Step 1: Write failing validation tests**

In `go/internal/config/config_test.go`, add this test near `TestValidateSettingsJSONSemanticErrors`:

```go
func TestValidateSettingsJSONAcceptsTurnEconomyMode(t *testing.T) {
	result := ValidateSettingsJSON(`{
		"performance": {
			"turnEconomy": {"mode": "balanced"}
		}
	}`)
	if len(result) != 0 {
		t.Fatalf("ValidateSettingsJSON errors = %+v, want none", result)
	}
}

func TestRuntimeConfigValidateRejectsInvalidTurnEconomyMode(t *testing.T) {
	cfg := &RuntimeConfig{FeatureConfig: RuntimeFeatureConfig{
		Performance: PerformanceConfig{TurnEconomy: TurnEconomyConfig{Mode: "reckless"}},
	}}
	err := cfg.Validate()
	if err == nil {
		t.Fatal("Validate() error = nil, want turn economy mode error")
	}
	if !strings.Contains(err.Error(), "performance.turnEconomy.mode") || !strings.Contains(err.Error(), "off, conservative, balanced, aggressive") {
		t.Fatalf("Validate() error = %q, want turn economy mode detail", err.Error())
	}
}
```

- [x] **Step 2: Run tests to verify failure**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/config -run 'TestValidateSettingsJSONAcceptsTurnEconomyMode|TestRuntimeConfigValidateRejectsInvalidTurnEconomyMode' -count=1
```

Expected: FAIL because `turnEconomy` is an unknown key and invalid mode is not checked.

- [x] **Step 3: Add schema fields**

In `go/internal/config/validate.go`, update `performanceFields` to include:

```go
{"turnEconomy", FieldTypeObject},
```

Add a new field list below `performanceFields`:

```go
var turnEconomyFields = []fieldSpec{
	{"mode", FieldTypeString},
}
```

In the recursive validation logic where nested objects are validated, add handling so `performance.turnEconomy` uses `turnEconomyFields`. Follow the existing pattern used for other nested objects in `validate.go`. The expected field path in diagnostics should be `performance.turnEconomy.mode`.

- [x] **Step 4: Add semantic validation in `RuntimeConfig.Validate`**

In `go/internal/config/types.go`, inside `func (c *RuntimeConfig) Validate() error`, add this validation after existing performance/parallelism-related validation or near other feature validation:

```go
mode := strings.ToLower(strings.TrimSpace(c.FeatureConfig.Performance.TurnEconomy.Mode))
if mode != "" {
	switch mode {
	case "off", "conservative", "balanced", "aggressive":
		c.FeatureConfig.Performance.TurnEconomy.Mode = mode
	default:
		return fmt.Errorf("performance.turnEconomy.mode must be one of: off, conservative, balanced, aggressive")
	}
}
```

Ensure `fmt` and `strings` imports are present; both are already commonly used in this file, but let the compiler decide.

- [x] **Step 5: Run validation tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/config -run 'TestValidateSettingsJSONAcceptsTurnEconomyMode|TestRuntimeConfigValidateRejectsInvalidTurnEconomyMode|TestValidateSettingsJSONSemanticErrors' -count=1
```

Expected: PASS.

- [x] **Step 6: Commit validation**

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/go/internal/config/validate.go /Users/dev/autobytaste/taste-code/go/internal/config/types.go /Users/dev/autobytaste/taste-code/go/internal/config/config_test.go
git commit -m "feat(config): validate turn economy mode"
```

---

### Task 3: Add Turn Economy runtime policy unit

**Files:**
- Create: `go/internal/runtime/turn_economy.go`
- Create: `go/internal/runtime/turn_economy_test.go`

- [x] **Step 1: Write failing mode and guidance tests**

Create `go/internal/runtime/turn_economy_test.go` with:

```go
package runtime

import (
	"strings"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
)

func TestNormalizeTurnEconomyModeDefaultsToBalanced(t *testing.T) {
	if got := normalizeTurnEconomyMode(""); got != TurnEconomyBalanced {
		t.Fatalf("normalizeTurnEconomyMode(empty) = %q, want %q", got, TurnEconomyBalanced)
	}
}

func TestTurnEconomyGuidanceByMode(t *testing.T) {
	if got := NewTurnEconomyPolicy(config.TurnEconomyConfig{Mode: "off"}).InitialGuidance(); got != "" {
		t.Fatalf("off guidance = %q, want empty", got)
	}
	balanced := NewTurnEconomyPolicy(config.TurnEconomyConfig{Mode: "balanced"}).InitialGuidance()
	for _, want := range []string{"Gather evidence efficiently", "Batch independent read-only", "After one useful evidence"} {
		if !strings.Contains(balanced, want) {
			t.Fatalf("balanced guidance missing %q:\n%s", want, balanced)
		}
	}
	aggressive := NewTurnEconomyPolicy(config.TurnEconomyConfig{Mode: "aggressive"}).InitialGuidance()
	if !strings.Contains(aggressive, "strongly prefer a final answer") {
		t.Fatalf("aggressive guidance missing final-answer pressure:\n%s", aggressive)
	}
}
```

- [x] **Step 2: Run test to verify failure**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/runtime -run 'TestNormalizeTurnEconomyModeDefaultsToBalanced|TestTurnEconomyGuidanceByMode' -count=1
```

Expected: FAIL because the policy does not exist.

- [x] **Step 3: Implement modes and guidance**

Create `go/internal/runtime/turn_economy.go` with:

```go
package runtime

import (
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
)

type TurnEconomyMode string

const (
	TurnEconomyOff          TurnEconomyMode = "off"
	TurnEconomyConservative TurnEconomyMode = "conservative"
	TurnEconomyBalanced     TurnEconomyMode = "balanced"
	TurnEconomyAggressive   TurnEconomyMode = "aggressive"
)

type TurnEconomyPolicy struct {
	mode TurnEconomyMode
}

func NewTurnEconomyPolicy(cfg config.TurnEconomyConfig) TurnEconomyPolicy {
	return TurnEconomyPolicy{mode: normalizeTurnEconomyMode(cfg.Mode)}
}

func normalizeTurnEconomyMode(mode string) TurnEconomyMode {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "off":
		return TurnEconomyOff
	case "conservative":
		return TurnEconomyConservative
	case "aggressive":
		return TurnEconomyAggressive
	case "", "balanced":
		return TurnEconomyBalanced
	default:
		return TurnEconomyBalanced
	}
}

func (p TurnEconomyPolicy) Mode() TurnEconomyMode {
	return p.mode
}

func (p TurnEconomyPolicy) Enabled() bool {
	return p.mode != TurnEconomyOff
}

func (p TurnEconomyPolicy) InitialGuidance() string {
	switch p.mode {
	case TurnEconomyOff:
		return ""
	case TurnEconomyConservative:
		return strings.TrimSpace(`Turn economy guidance: Gather evidence efficiently. Batch independent read-only lookups when safe. Preserve quality over speed, and only synthesize when evidence is sufficient.`)
	case TurnEconomyAggressive:
		return strings.TrimSpace(`Turn economy guidance: Gather evidence efficiently. Batch independent read-only lookups in one tool round when possible. After one useful evidence round, strongly prefer a final answer. Do not call more tools unless you can name the specific missing fact. If blocked, ask one focused follow-up.`)
	default:
		return strings.TrimSpace(`Turn economy guidance: Gather evidence efficiently. Batch independent read-only lookups when possible instead of inspecting one file at a time. After one useful evidence-gathering round, synthesize the answer unless a specific blocker remains. Do not call more tools unless you can name the specific missing fact. If blocked, ask one focused follow-up.`)
	}
}
```

- [x] **Step 4: Run tests to verify pass**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/runtime -run 'TestNormalizeTurnEconomyModeDefaultsToBalanced|TestTurnEconomyGuidanceByMode' -count=1
```

Expected: PASS.

- [x] **Step 5: Commit policy skeleton**

```bash
cd /Users/dev/autobytaste/taste-code
git add go/internal/runtime/turn_economy.go go/internal/runtime/turn_economy_test.go
git commit -m "feat(runtime): add turn economy policy guidance"
```

---

### Task 4: Add tool classification, turn state, and nudge decisions

**Files:**
- Modify: `go/internal/runtime/turn_economy.go`
- Modify: `go/internal/runtime/turn_economy_test.go`

- [ ] **Step 1: Add failing tests for classification and nudges**

Append to `go/internal/runtime/turn_economy_test.go`:

```go
func TestClassifyTurnEconomyTool(t *testing.T) {
	cases := map[string]TurnEconomyToolKind{
		"read_file":                TurnEconomyToolRead,
		"grep_search":              TurnEconomyToolRead,
		"glob_search":              TurnEconomyToolRead,
		"knowledge_graph_search":   TurnEconomyToolRead,
		"lsp":                      TurnEconomyToolRead,
		"write_file":               TurnEconomyToolWrite,
		"edit_file":                TurnEconomyToolWrite,
		"bash":                     TurnEconomyToolUnknown,
		"web_fetch":                TurnEconomyToolExternal,
		"browser_navigate":         TurnEconomyToolExternal,
		"mcp":                      TurnEconomyToolExternal,
		"plugin_specific_tool_name": TurnEconomyToolUnknown,
	}
	for name, want := range cases {
		if got := classifyTurnEconomyTool(name); got != want {
			t.Fatalf("classifyTurnEconomyTool(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestTurnEconomyUsefulEvidenceAndNudgeDecision(t *testing.T) {
	state := NewTurnEconomyTurnState()
	state.RecordModelRequest()
	state.RecordToolRound([]TurnEconomyToolObservation{
		{ToolName: "read_file", Kind: TurnEconomyToolRead, Success: true, Empty: false},
	})
	if !state.UsefulEvidenceObserved {
		t.Fatal("UsefulEvidenceObserved = false, want true")
	}
	policy := NewTurnEconomyPolicy(config.TurnEconomyConfig{Mode: "balanced"})
	nudge := policy.FinalAnswerNudge(state)
	if !strings.Contains(nudge, "synthesize the final answer") {
		t.Fatalf("balanced nudge = %q, want final-answer synthesis", nudge)
	}
	if !state.FinalAnswerNudgeSent {
		t.Fatal("FinalAnswerNudgeSent = false, want true after nudge")
	}
}

func TestTurnEconomyDoesNotNudgeForUnknownOrEmptyResults(t *testing.T) {
	for _, obs := range [][]TurnEconomyToolObservation{
		{{ToolName: "unknown_tool", Kind: TurnEconomyToolUnknown, Success: true, Empty: false}},
		{{ToolName: "read_file", Kind: TurnEconomyToolRead, Success: true, Empty: true}},
		{{ToolName: "read_file", Kind: TurnEconomyToolRead, Success: false, Empty: false}},
	} {
		state := NewTurnEconomyTurnState()
		state.RecordToolRound(obs)
		policy := NewTurnEconomyPolicy(config.TurnEconomyConfig{Mode: "balanced"})
		if got := policy.FinalAnswerNudge(state); got != "" {
			t.Fatalf("FinalAnswerNudge(%+v) = %q, want empty", obs, got)
		}
	}
}
```

- [x] **Step 2: Run tests to verify failure**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/runtime -run 'TestClassifyTurnEconomyTool|TestTurnEconomyUsefulEvidenceAndNudgeDecision|TestTurnEconomyDoesNotNudgeForUnknownOrEmptyResults' -count=1
```

Expected: FAIL because state/classification do not exist.

- [ ] **Step 3: Implement classification and state**

Append to `go/internal/runtime/turn_economy.go`:

```go
type TurnEconomyToolKind string

const (
	TurnEconomyToolRead     TurnEconomyToolKind = "read"
	TurnEconomyToolWrite    TurnEconomyToolKind = "write"
	TurnEconomyToolExternal TurnEconomyToolKind = "external"
	TurnEconomyToolUnknown  TurnEconomyToolKind = "unknown"
)

type TurnEconomyToolObservation struct {
	ToolName string
	Kind     TurnEconomyToolKind
	Success  bool
	Empty    bool
}

type TurnEconomyDiagnostics struct {
	Mode                   string
	ModelRequests          int
	ToolRounds             int
	ToolCalls              int
	ReadToolCalls          int
	WriteToolCalls         int
	ExternalToolCalls      int
	UnknownToolCalls       int
	UsefulEvidenceObserved bool
	FinalAnswerNudgeSent   bool
	TerminalOutcome        string
}

type TurnEconomyTurnState struct {
	ModelRequests          int
	ToolRounds             int
	ToolCalls              int
	ReadToolCalls          int
	WriteToolCalls         int
	ExternalToolCalls      int
	UnknownToolCalls       int
	UsefulEvidenceObserved bool
	FinalAnswerNudgeSent   bool
	TerminalOutcome        string
}

func NewTurnEconomyTurnState() *TurnEconomyTurnState {
	return &TurnEconomyTurnState{}
}

func (s *TurnEconomyTurnState) RecordModelRequest() {
	if s == nil {
		return
	}
	s.ModelRequests++
}

func (s *TurnEconomyTurnState) RecordToolRound(observations []TurnEconomyToolObservation) {
	if s == nil {
		return
	}
	s.ToolRounds++
	usefulRead := false
	unsafe := false
	for _, obs := range observations {
		s.ToolCalls++
		switch obs.Kind {
		case TurnEconomyToolRead:
			s.ReadToolCalls++
			if obs.Success && !obs.Empty {
				usefulRead = true
			}
		case TurnEconomyToolWrite:
			s.WriteToolCalls++
			unsafe = true
		case TurnEconomyToolExternal:
			s.ExternalToolCalls++
			unsafe = true
		default:
			s.UnknownToolCalls++
			unsafe = true
		}
		if !obs.Success {
			unsafe = true
		}
	}
	if usefulRead && !unsafe {
		s.UsefulEvidenceObserved = true
	}
}

func (s *TurnEconomyTurnState) Diagnostics(mode TurnEconomyMode) TurnEconomyDiagnostics {
	if s == nil {
		return TurnEconomyDiagnostics{Mode: string(mode)}
	}
	return TurnEconomyDiagnostics{
		Mode:                   string(mode),
		ModelRequests:          s.ModelRequests,
		ToolRounds:             s.ToolRounds,
		ToolCalls:              s.ToolCalls,
		ReadToolCalls:          s.ReadToolCalls,
		WriteToolCalls:         s.WriteToolCalls,
		ExternalToolCalls:      s.ExternalToolCalls,
		UnknownToolCalls:       s.UnknownToolCalls,
		UsefulEvidenceObserved: s.UsefulEvidenceObserved,
		FinalAnswerNudgeSent:   s.FinalAnswerNudgeSent,
		TerminalOutcome:        s.TerminalOutcome,
	}
}

func classifyTurnEconomyTool(toolName string) TurnEconomyToolKind {
	switch strings.TrimSpace(toolName) {
	case "read_file", "grep_search", "rg", "glob_search", "codebase_explore", "knowledge_graph_search", "knowledge_graph_query", "knowledge_graph_status", "knowledge_graph_related_context", "knowledge_graph_architecture", "lsp", "model_registry_status", "model_route_preview":
		return TurnEconomyToolRead
	case "write_file", "edit_file", "notebook_edit", "config", "remote_trigger":
		return TurnEconomyToolWrite
	case "web_fetch", "web_search", "browser_start", "browser_navigate", "browser_click", "browser_type", "browser_press", "mcp", "list_mcp_resources", "read_mcp_resource", "mcp_auth":
		return TurnEconomyToolExternal
	default:
		return TurnEconomyToolUnknown
	}
}
```

- [ ] **Step 4: Implement final-answer nudge**

Append to `go/internal/runtime/turn_economy.go`:

```go
func (p TurnEconomyPolicy) FinalAnswerNudge(state *TurnEconomyTurnState) string {
	if state == nil || state.FinalAnswerNudgeSent || !state.UsefulEvidenceObserved {
		return ""
	}
	var nudge string
	switch p.mode {
	case TurnEconomyOff:
		return ""
	case TurnEconomyConservative:
		nudge = "Turn economy: If the evidence is sufficient, synthesize the final answer now. If a specific fact is missing, ask one focused follow-up instead of broad exploration."
	case TurnEconomyAggressive:
		nudge = "Turn economy: You have completed a useful safe evidence round. Strongly prefer to synthesize the final answer now. Do not call more tools unless you can name the exact missing fact. Mention uncertainty when evidence is incomplete."
	default:
		nudge = "Turn economy: You have completed a useful safe evidence round. If the evidence is sufficient, synthesize the final answer now. Do not call more tools unless you can name the specific missing fact. Mention uncertainty when evidence is incomplete."
	}
	state.FinalAnswerNudgeSent = true
	return nudge
}
```

- [ ] **Step 5: Run runtime policy tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/runtime -run 'TestTurnEconomy|TestClassifyTurnEconomyTool' -count=1
```

Expected: PASS.

- [ ] **Step 6: Commit policy decisions**

```bash
cd /Users/dev/autobytaste/taste-code
git add go/internal/runtime/turn_economy.go go/internal/runtime/turn_economy_test.go
git commit -m "feat(runtime): classify turn economy tool rounds"
```

---

### Task 5: Wire policy into `ConversationRuntime`

**Files:**
- Modify: `go/internal/runtime/conversation.go`
- Modify: `go/internal/runtime/turn_economy_test.go`

- [ ] **Step 1: Write failing option test**

Append to `go/internal/runtime/turn_economy_test.go`:

```go
func TestWithTurnEconomyConfigSetsRuntimePolicy(t *testing.T) {
	sess := session.New("test", t.TempDir())
	rt := New(sess, nil, WithTurnEconomyConfig(config.TurnEconomyConfig{Mode: "aggressive"}))
	if rt.turnEconomyPolicy.Mode() != TurnEconomyAggressive {
		t.Fatalf("runtime turn economy mode = %q, want aggressive", rt.turnEconomyPolicy.Mode())
	}
}
```

Add the missing import to the existing import block:

```go
"github.com/autobytaste-lab/tastecode-go/internal/session"
```

- [x] **Step 2: Run test to verify failure**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/runtime -run TestWithTurnEconomyConfigSetsRuntimePolicy -count=1
```

Expected: FAIL because `WithTurnEconomyConfig` and runtime field do not exist.

- [ ] **Step 3: Add runtime field and option**

In `go/internal/runtime/conversation.go`, add a field to `ConversationRuntime`:

```go
turnEconomyPolicy TurnEconomyPolicy
```

Initialize it in `New`:

```go
turnEconomyPolicy: NewTurnEconomyPolicy(config.TurnEconomyConfig{}),
```

This requires importing `github.com/autobytaste-lab/tastecode-go/internal/config` in `conversation.go` if not already present.

Add an option near other `With...` functions:

```go
// WithTurnEconomyConfig sets the interactive chat turn economy policy.
func WithTurnEconomyConfig(cfg config.TurnEconomyConfig) Option {
	return func(r *ConversationRuntime) {
		r.turnEconomyPolicy = NewTurnEconomyPolicy(cfg)
	}
}
```

- [ ] **Step 4: Add helper to compose prompt guidance**

In `go/internal/runtime/conversation.go`, add:

```go
func appendTurnEconomyPrompt(base, guidance string) string {
	guidance = strings.TrimSpace(guidance)
	if guidance == "" {
		return base
	}
	base = strings.TrimSpace(base)
	if base == "" {
		return guidance
	}
	return base + "\n\n" + guidance
}
```

- [ ] **Step 5: Run option test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/runtime -run TestWithTurnEconomyConfigSetsRuntimePolicy -count=1
```

Expected: PASS.

- [ ] **Step 6: Commit runtime option**

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/go/internal/runtime/conversation.go go/internal/runtime/turn_economy_test.go
git commit -m "feat(runtime): wire turn economy policy option"
```

---

### Task 6: Integrate guidance, state tracking, nudges, and diagnostics in the turn loop

**Files:**
- Modify: `go/internal/runtime/conversation.go`
- Modify: `go/internal/runtime/conversation_test.go`

- [ ] **Step 1: Add failing runtime request-count behavior test**

In `go/internal/runtime/conversation_test.go`, add a test near other `RunTurn` tests. Use an HTTP test server that records request bodies and returns an assistant tool call first, then final text after the nudge.

```go
func TestRunTurnAppliesBalancedTurnEconomyNudgeAfterReadOnlyToolRound(t *testing.T) {
	var requests []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		requests = append(requests, string(body))
		w.Header().Set("Content-Type", "text/event-stream")
		if len(requests) == 1 {
			writeSSE(t, w,
				`{"type":"message_start","message":{"id":"msg_1","type":"message","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","stop_reason":null,"usage":{"input_tokens":1,"output_tokens":1}}}`,
				`{"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"toolu_1","name":"read_file","input":{"path":"/tmp/example.txt"}}}`,
				`{"type":"content_block_stop","index":0}`,
				`{"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{"output_tokens":1}}`,
				`{"type":"message_stop"}`,
			)
			return
		}
		writeSSE(t, w,
			`{"type":"message_start","message":{"id":"msg_2","type":"message","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","stop_reason":null,"usage":{"input_tokens":1,"output_tokens":1}}}`,
			`{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Final answer from evidence."}}`,
			`{"type":"content_block_stop","index":0}`,
			`{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":1}}`,
			`{"type":"message_stop"}`,
		)
	}))
	defer server.Close()

	tmp := t.TempDir()
	if err := os.WriteFile(filepath.Join(tmp, "example.txt"), []byte("evidence"), 0644); err != nil {
		t.Fatal(err)
	}
	sess := session.New("test", tmp)
	rt := New(sess, newConversationTestClient(t, server.URL),
		WithToolExecutor(NewToolExecutor(tmp)),
		WithTurnEconomyConfig(config.TurnEconomyConfig{Mode: "balanced"}),
	)
	summary, err := rt.RunTurn(context.Background(), "inspect example")
	if err != nil {
		t.Fatalf("RunTurn error: %v", err)
	}
	if summary.Iterations != 2 {
		t.Fatalf("summary.Iterations = %d, want 2", summary.Iterations)
	}
	if len(requests) != 2 {
		t.Fatalf("requests = %d, want 2", len(requests))
	}
	if !strings.Contains(requests[0], "Gather evidence efficiently") {
		t.Fatalf("first request missing initial turn economy guidance:\n%s", requests[0])
	}
	if !strings.Contains(requests[1], "synthesize the final answer now") {
		t.Fatalf("second request missing final-answer nudge:\n%s", requests[1])
	}
}
```

- [x] **Step 2: Run test to verify failure**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/runtime -run TestRunTurnAppliesBalancedTurnEconomyNudgeAfterReadOnlyToolRound -count=1
```

Expected: FAIL because guidance/nudges are not used in `RunTurn`.

- [ ] **Step 3: Create turn state at start of `RunTurn`**

In `RunTurn`, after `var summary types.TurnSummary`, add:

```go
turnEconomyState := NewTurnEconomyTurnState()
baseRunSystemPrompt := runOpts.SystemPrompt
```

Before the loop, initialize the first request prompt:

```go
runOpts.SystemPrompt = appendTurnEconomyPrompt(baseRunSystemPrompt, r.turnEconomyPolicy.InitialGuidance())
```

- [ ] **Step 4: Count model requests**

Immediately before calling `r.sendStreamMessage(...)`, add:

```go
turnEconomyState.RecordModelRequest()
```

- [ ] **Step 5: Observe tool rounds after execution**

After `toolResults, err := r.executeToolUses(...)` succeeds and before pushing tool results to the session, build observations:

```go
observations := make([]TurnEconomyToolObservation, 0, len(pendingToolUses))
for i, toolUse := range pendingToolUses {
	obs := TurnEconomyToolObservation{
		ToolName: toolUse.Name,
		Kind:     classifyTurnEconomyTool(toolUse.Name),
		Success:  true,
	}
	if i < len(toolResults) {
		text := strings.TrimSpace(toolResults[i].TextContent())
		obs.Empty = text == ""
	}
	observations = append(observations, obs)
}
turnEconomyState.RecordToolRound(observations)
```

If the actual `types.ToolUse` field names differ, inspect `types` and use the existing name field used by `executeToolUses`.

- [ ] **Step 6: Add final-answer nudge before next iteration**

After tool results are appended and `userInput = toolContext.String()` is set, add:

```go
if nudge := r.turnEconomyPolicy.FinalAnswerNudge(turnEconomyState); nudge != "" {
	transientProviderMessages = []types.ConversationMessage{types.NewUserText(nudge)}
} else {
	transientProviderMessages = nil
}
runOpts.SystemPrompt = appendTurnEconomyPrompt(baseRunSystemPrompt, r.turnEconomyPolicy.InitialGuidance())
```

Do not set `forceRequiredToolChoice` for this nudge. The purpose is to encourage an answer, not require another tool.

- [ ] **Step 7: Record terminal outcome and log diagnostics**

Before every early return for send/build/tool errors in `RunTurn`, set:

```go
turnEconomyState.TerminalOutcome = "error"
```

Before returning `ctx.Err()`, set:

```go
turnEconomyState.TerminalOutcome = "cancel"
```

Before normal completion logging, set:

```go
if turnEconomyState.TerminalOutcome == "" {
	turnEconomyState.TerminalOutcome = "answer"
}
diag := turnEconomyState.Diagnostics(r.turnEconomyPolicy.Mode())
r.logInfo("turn.economy",
	"session_id", r.session.SessionID,
	"mode", diag.Mode,
	"model_requests", diag.ModelRequests,
	"tool_rounds", diag.ToolRounds,
	"tool_calls", diag.ToolCalls,
	"read_tool_calls", diag.ReadToolCalls,
	"write_tool_calls", diag.WriteToolCalls,
	"external_tool_calls", diag.ExternalToolCalls,
	"unknown_tool_calls", diag.UnknownToolCalls,
	"useful_evidence", diag.UsefulEvidenceObserved,
	"final_answer_nudge", diag.FinalAnswerNudgeSent,
	"terminal_outcome", diag.TerminalOutcome,
)
```

- [ ] **Step 8: Run focused runtime test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/runtime -run TestRunTurnAppliesBalancedTurnEconomyNudgeAfterReadOnlyToolRound -count=1
```

Expected: PASS.

- [ ] **Step 9: Commit runtime loop integration**

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/go/internal/runtime/conversation.go /Users/dev/autobytaste/taste-code/go/internal/runtime/conversation_test.go
git commit -m "feat(runtime): nudge final answers after useful tool rounds"
```

---

### Task 7: Wire config through REPL runtime construction

**Files:**
- Modify: `go/internal/tastecodeapp/repl_runtime.go`
- Modify: `go/internal/tastecodeapp/repl.go`
- Modify: `go/internal/tastecodeapp/repl_command_registry.go`
- Modify: `go/internal/tastecodeapp/repl_provider_switch.go`

- [ ] **Step 1: Add failing compile check by changing `replRuntimeOptions` signature**

Modify `replRuntimeOptions` in `go/internal/tastecodeapp/repl_runtime.go` to accept a new parameter after `parallelism`:

```go
turnEconomy config.TurnEconomyConfig,
```

Add this option to the options list:

```go
runtimepkg.WithTurnEconomyConfig(turnEconomy),
```

- [ ] **Step 2: Run compile test to find all call sites**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/tastecodeapp -run TestNonExistent -count=0
```

Expected: FAIL with compile errors at each old `replRuntimeOptions` call site.

- [ ] **Step 3: Update all call sites**

At each `replRuntimeOptions(...)` call in these files, pass:

```go
cfg.FeatureConfig.Performance.TurnEconomy
```

or for receiver-based config:

```go
o.Config.FeatureConfig.Performance.TurnEconomy
```

or:

```go
s.Config.FeatureConfig.Performance.TurnEconomy
```

Use the local variable names in the file. The affected files are:

- `go/internal/tastecodeapp/repl.go`
- `go/internal/tastecodeapp/repl_command_registry.go`
- `go/internal/tastecodeapp/repl_provider_switch.go`

- [ ] **Step 4: Run compile test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/tastecodeapp -run TestNonExistent -count=0
```

Expected: PASS compile.

- [ ] **Step 5: Commit REPL wiring**

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/go/internal/tastecodeapp/repl_runtime.go /Users/dev/autobytaste/taste-code/go/internal/tastecodeapp/repl.go /Users/dev/autobytaste/taste-code/go/internal/tastecodeapp/repl_command_registry.go /Users/dev/autobytaste/taste-code/go/internal/tastecodeapp/repl_provider_switch.go
git commit -m "feat(app): pass turn economy config to chat runtime"
```

---

### Task 8: Add negative runtime coverage and full verification

**Files:**
- Modify: `go/internal/runtime/conversation_test.go`
- Modify: `go/internal/runtime/turn_economy_test.go`

- [ ] **Step 1: Add runtime test for `off` preserving prompts**

Add to `go/internal/runtime/conversation_test.go`:

```go
func TestRunTurnTurnEconomyOffOmitsGuidance(t *testing.T) {
	var request string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		request = string(body)
		writeSSE(t, w,
			`{"type":"message_start","message":{"id":"msg_1","type":"message","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","stop_reason":null,"usage":{"input_tokens":1,"output_tokens":1}}}`,
			`{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Done."}}`,
			`{"type":"content_block_stop","index":0}`,
			`{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":1}}`,
			`{"type":"message_stop"}`,
		)
	}))
	defer server.Close()

	sess := session.New("test", t.TempDir())
	rt := New(sess, newConversationTestClient(t, server.URL), WithTurnEconomyConfig(config.TurnEconomyConfig{Mode: "off"}))
	if _, err := rt.RunTurn(context.Background(), "hello"); err != nil {
		t.Fatalf("RunTurn error: %v", err)
	}
	if strings.Contains(request, "Turn economy guidance") || strings.Contains(request, "Gather evidence efficiently") {
		t.Fatalf("off mode request contains turn economy guidance:\n%s", request)
	}
}
```

- [ ] **Step 2: Add diagnostics privacy test**

Add to `go/internal/runtime/turn_economy_test.go`:

```go
func TestTurnEconomyDiagnosticsContainOnlyCounts(t *testing.T) {
	state := NewTurnEconomyTurnState()
	state.RecordModelRequest()
	state.RecordToolRound([]TurnEconomyToolObservation{{ToolName: "read_file", Kind: TurnEconomyToolRead, Success: true, Empty: false}})
	diag := state.Diagnostics(TurnEconomyBalanced)
	formatted := fmt.Sprintf("%+v", diag)
	if strings.Contains(formatted, "read_file") || strings.Contains(formatted, "evidence") || strings.Contains(formatted, "prompt") {
		t.Fatalf("diagnostics leaked content or tool names: %s", formatted)
	}
	if diag.ModelRequests != 1 || diag.ToolCalls != 1 || diag.ReadToolCalls != 1 {
		t.Fatalf("unexpected diagnostics counts: %+v", diag)
	}
}
```

Add `fmt` to the test imports.

- [ ] **Step 3: Run focused tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/runtime -run 'TestTurnEconomy|TestRunTurnTurnEconomyOffOmitsGuidance|TestRunTurnAppliesBalancedTurnEconomyNudgeAfterReadOnlyToolRound' -count=1
```

Expected: PASS.

- [ ] **Step 4: Run full Go verification for touched packages**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/config ./internal/runtime ./internal/tastecodeapp
```

Expected: PASS.

- [ ] **Step 5: Run formatting**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && gofmt -w internal/config/types.go internal/config/validate.go internal/config/config_test.go internal/runtime/conversation.go internal/runtime/conversation_test.go internal/runtime/turn_economy.go internal/runtime/turn_economy_test.go internal/tastecodeapp/repl_runtime.go internal/tastecodeapp/repl.go internal/tastecodeapp/repl_command_registry.go internal/tastecodeapp/repl_provider_switch.go
```

Expected: no output.

- [ ] **Step 6: Re-run verification after formatting**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/config ./internal/runtime ./internal/tastecodeapp
```

Expected: PASS.

- [ ] **Step 7: Commit final tests and formatting**

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/go/internal/config/types.go /Users/dev/autobytaste/taste-code/go/internal/config/validate.go /Users/dev/autobytaste/taste-code/go/internal/config/config_test.go /Users/dev/autobytaste/taste-code/go/internal/runtime/conversation.go /Users/dev/autobytaste/taste-code/go/internal/runtime/conversation_test.go go/internal/runtime/turn_economy.go go/internal/runtime/turn_economy_test.go /Users/dev/autobytaste/taste-code/go/internal/tastecodeapp/repl_runtime.go /Users/dev/autobytaste/taste-code/go/internal/tastecodeapp/repl.go /Users/dev/autobytaste/taste-code/go/internal/tastecodeapp/repl_command_registry.go /Users/dev/autobytaste/taste-code/go/internal/tastecodeapp/repl_provider_switch.go
git commit -m "test(runtime): cover turn economy chat behavior"
```

---

## Self-review checklist

- Spec coverage: tasks cover config, validation, policy, state, tool classification, prompt guidance, final-answer nudge, diagnostics privacy, runtime integration, and REPL wiring.
- Scope control: the plan intentionally excludes autonomous teams/workers, slash/plugin workflows, UI changes, provider-native batch APIs, and broad tool executor rewrites.
- Type consistency: the plan consistently uses `config.TurnEconomyConfig`, `runtime.TurnEconomyPolicy`, `TurnEconomyTurnState`, `TurnEconomyToolObservation`, and `TurnEconomyDiagnostics`.
- Validation: invalid config modes fail in `RuntimeConfig.Validate`; unknown schema keys are handled by `ValidateSettingsJSON`.
- Privacy: diagnostics store counts and decisions only, not prompt text, tool names, or result bodies.
