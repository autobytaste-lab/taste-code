// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// AgentInput/AgentOutput: spawns sub-agents with manifest tracking (outputFile, manifestFile) and status polling. Supports optional model override and named agents for task delegation.
package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/logger"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
	"github.com/autobytaste-lab/tastecode-go/internal/workledger"
)

// AgentInput is the input payload for the Agent tool.
type AgentInput struct {
	Description           string                 `json:"description"`
	TeamID                string                 `json:"team_id,omitempty"`
	Prompt                string                 `json:"prompt"`
	SubagentType          *string                `json:"subagent_type,omitempty"`
	Name                  *string                `json:"name,omitempty"`
	Model                 *string                `json:"model,omitempty"`
	Provider              *string                `json:"provider,omitempty"`
	BaseURL               *string                `json:"base_url,omitempty"`
	BaseURLCamel          *string                `json:"baseURL,omitempty"`
	OpenAIAPI             *string                `json:"openAIAPI,omitempty"`
	Auth                  *string                `json:"auth,omitempty"`
	OAuthProvider         *string                `json:"oauthProvider,omitempty"`
	OAuthTokenEnv         *string                `json:"oauthTokenEnv,omitempty"`
	OAuthTokenPath        *string                `json:"oauthTokenPath,omitempty"`
	Responsibility        *string                `json:"responsibility,omitempty"`
	Privacy               *string                `json:"privacy,omitempty"`
	ModelEntryID          *string                `json:"model_entry_id,omitempty"`
	SelectedBy            *string                `json:"selected_by,omitempty"`
	SelectionReason       *string                `json:"selection_reason,omitempty"`
	MergePolicy           *string                `json:"merge_policy,omitempty"`
	MergePolicyCamel      *string                `json:"mergePolicy,omitempty"`
	RequiredCapabilities  []string               `json:"required_capabilities,omitempty"`
	PreferredCapabilities []string               `json:"preferred_capabilities,omitempty"`
	Capabilities          []string               `json:"capabilities,omitempty"`
	FallbackChain         []string               `json:"fallback_chain,omitempty"`
	FallbackAttempts      []AgentFallbackAttempt `json:"fallback_attempts,omitempty"`
	IsolateWorkspace      *bool                  `json:"isolate_workspace,omitempty"`
	WorkspaceDir          *string                `json:"workspace_dir,omitempty"`
	TeamWorkspaceRoot     string                 `json:"team_workspace_root,omitempty"`
	BadgerPath            string                 `json:"badger_path,omitempty"`
	LaneEventPublisher    LaneEventPublisher     `json:"-"`
}

// AgentOutput is the manifest written for each spawned agent.
type AgentOutput struct {
	AgentID               string                 `json:"agentId"`
	TeamID                string                 `json:"team_id,omitempty"`
	Name                  string                 `json:"name"`
	Description           string                 `json:"description"`
	SubagentType          *string                `json:"subagent_type,omitempty"`
	Model                 *string                `json:"model,omitempty"`
	Provider              *string                `json:"provider,omitempty"`
	BaseURL               *string                `json:"base_url,omitempty"`
	OpenAIAPI             *string                `json:"openAIAPI,omitempty"`
	Auth                  *string                `json:"auth,omitempty"`
	OAuthProvider         *string                `json:"oauthProvider,omitempty"`
	OAuthTokenEnv         *string                `json:"oauthTokenEnv,omitempty"`
	OAuthTokenPath        *string                `json:"oauthTokenPath,omitempty"`
	Responsibility        *string                `json:"responsibility,omitempty"`
	Privacy               *string                `json:"privacy,omitempty"`
	ModelEntryID          *string                `json:"model_entry_id,omitempty"`
	SelectedBy            *string                `json:"selected_by,omitempty"`
	SelectionReason       *string                `json:"selection_reason,omitempty"`
	MergePolicy           *string                `json:"merge_policy,omitempty"`
	RequiredCapabilities  []string               `json:"required_capabilities,omitempty"`
	PreferredCapabilities []string               `json:"preferred_capabilities,omitempty"`
	Capabilities          []string               `json:"capabilities,omitempty"`
	FallbackChain         []string               `json:"fallback_chain,omitempty"`
	FallbackAttempts      []AgentFallbackAttempt `json:"fallback_attempts,omitempty"`
	WorkspaceDir          string                 `json:"workspace_dir,omitempty"`
	WorkspaceMode         string                 `json:"workspace_mode,omitempty"`
	WorkspaceRepo         string                 `json:"workspace_repo,omitempty"`
	WorkspaceBranch       string                 `json:"workspace_branch,omitempty"`
	WorkspaceManaged      bool                   `json:"workspace_managed,omitempty"`
	WorkspaceNote         *string                `json:"workspace_note,omitempty"`
	TeamWorkspaceRoot     string                 `json:"team_workspace_root,omitempty"`
	BadgerPath            string                 `json:"badger_path,omitempty"`
	Status                string                 `json:"status"`
	OutputFile            string                 `json:"outputFile"`
	ManifestFile          string                 `json:"manifestFile"`
	CreatedAt             string                 `json:"createdAt"`
	StartedAt             *string                `json:"startedAt,omitempty"`
	CompletedAt           *string                `json:"completedAt,omitempty"`
	Usage                 *types.TokenUsage      `json:"usage,omitempty"`
	CurrentActivity       string                 `json:"current_activity,omitempty"`
	// LaneEvents is the durable activity log for this agent lane. It captures
	// startup, routing, runner, blocker, and terminal events so team status can
	// explain why a lane appears stuck instead of only showing the latest state.
	LaneEvents         []LaneEvent        `json:"lane_events,omitempty"`
	CurrentBlocker     *LaneEventBlocker  `json:"current_blocker,omitempty"`
	DerivedState       string             `json:"derivedState"`
	Error              *string            `json:"error,omitempty"`
	HeartbeatAt        *string            `json:"heartbeat_at,omitempty"`
	LaneEventPublisher LaneEventPublisher `json:"-"`
}

// AgentFallbackAttempt records a safe pre-work model fallback attempt.
type AgentFallbackAttempt struct {
	ModelEntryID string `json:"model_entry_id,omitempty"`
	Provider     string `json:"provider,omitempty"`
	Model        string `json:"model,omitempty"`
	BaseURL      string `json:"base_url,omitempty"`
	Reason       string `json:"reason"`
	At           string `json:"at"`
}

// LaneEventPublisher observes durable lane events as they are recorded. It is
// intentionally generic so the tools package can notify runtime-owned live
// monitor brokers without importing runtime and creating a package cycle.
type LaneEventPublisher func(manifest AgentOutput, event LaneEvent)

// LaneEvent represents a lifecycle event on an agent lane.
type LaneEvent struct {
	Name   string                 `json:"name"`
	At     string                 `json:"at"`
	Detail *string                `json:"detail,omitempty"`
	Data   map[string]interface{} `json:"data,omitempty"`
}

// LaneEventBlocker classifies a lane-blocking condition.
type LaneEventBlocker struct {
	Class   string `json:"class"`
	Message string `json:"message"`
}

// AgentJob is the internal job descriptor for spawning an agent goroutine.
type AgentJob struct {
	Manifest     AgentOutput
	Context      context.Context
	Prompt       string
	SystemPrompt []string
	AllowedTools map[string]struct{}
	WorkspaceDir string
	Result       string
}

// AgentJobRunner performs the work for a spawned agent lane.
type AgentJobRunner func(*AgentStore, *AgentJob) error

var agentRunnerMu sync.RWMutex
var agentJobRunner AgentJobRunner = runAgentStore
var agentCancelRegistry = struct {
	sync.Mutex
	cancel map[string]context.CancelFunc
}{cancel: map[string]context.CancelFunc{}}

var agentManifestWriteMu sync.Mutex

// currentAgentJobRunner implements the current agent job runner operation.
func currentAgentJobRunner() AgentJobRunner {
	agentRunnerMu.RLock()
	defer agentRunnerMu.RUnlock()
	return agentJobRunner
}

// setAgentJobRunnerForTest implements the set agent job runner for test operation.
func setAgentJobRunnerForTest(runner AgentJobRunner) func() {
	return InstallAgentJobRunner(runner)
}

// InstallAgentJobRunner replaces the process-wide agent runner and returns a restore function.
func InstallAgentJobRunner(runner AgentJobRunner) func() {
	if runner == nil {
		runner = runAgentStore
	}
	agentRunnerMu.Lock()
	previous := agentJobRunner
	agentJobRunner = runner
	agentRunnerMu.Unlock()

	return func() {
		agentRunnerMu.Lock()
		agentJobRunner = previous
		agentRunnerMu.Unlock()
	}
}

// CancelAgent requests cancellation for a running agent job.
func CancelAgent(agentID string) bool {
	agentID = strings.TrimSpace(agentID)
	if agentID == "" {
		return false
	}
	agentCancelRegistry.Lock()
	cancel, ok := agentCancelRegistry.cancel[agentID]
	agentCancelRegistry.Unlock()
	if ok && cancel != nil {
		cancel()
	}
	return ok
}

// CancelAgents requests cancellation for multiple running agent jobs.
func CancelAgents(agentIDs []string) int {
	count := 0
	for _, agentID := range agentIDs {
		if CancelAgent(agentID) {
			count++
		}
	}
	return count
}

// AgentRunning reports whether this process has an active cancel hook for the
// agent's background runner, or whether a recent heartbeat on disk indicates a
// live runner in another process. Persisted manifests can outlive the process
// that spawned them; callers use this to avoid displaying stale "running/thinking"
// lanes forever after a restart or runner crash.
func AgentRunning(agentID string) bool {
	agentID = strings.TrimSpace(agentID)
	if agentID == "" {
		return false
	}
	agentCancelRegistry.Lock()
	cancel, ok := agentCancelRegistry.cancel[agentID]
	agentCancelRegistry.Unlock()
	if ok && cancel != nil {
		return true
	}
	// Cross-process fallback: check the persisted heartbeat.
	return agentHeartbeatIsFresh(agentID)
}

const (
	defaultAgentModel            = "gpt-5.5"
	agentRunTimeoutEnvVar        = "TASTECODE_AGENT_RUN_TIMEOUT_SECONDS"
	defaultAgentRunTimeout       = 30 * time.Minute
	agentHeartbeatInterval       = 10 * time.Second
	agentHeartbeatStaleThreshold = 35 * time.Second
)

// agentRunTimeout returns the maximum wall-clock duration for a background
// sub-agent lane. It prevents provider streams or tool loops from leaving team
// agents permanently in running state. Set TASTECODE_AGENT_RUN_TIMEOUT_SECONDS=0
// to disable the guard for local debugging.
func agentRunTimeout() time.Duration {
	raw := strings.TrimSpace(os.Getenv(agentRunTimeoutEnvVar))
	if raw == "" {
		return defaultAgentRunTimeout
	}
	seconds, err := strconv.Atoi(raw)
	if err != nil || seconds < 0 {
		return defaultAgentRunTimeout
	}
	if seconds == 0 {
		return 0
	}
	return time.Duration(seconds) * time.Second
}

// agentHeartbeatIsFresh reports whether the persisted heartbeat timestamp for
// the given agent ID indicates a runner that is still alive. It is used as a
// cross-process fallback so team status does not mark lanes stale after a
// process restart when the runner is still active in a different process.
func agentHeartbeatIsFresh(agentID string) bool {
	manifest, err := LoadAgentManifest(agentID)
	if err != nil || manifest == nil || manifest.HeartbeatAt == nil {
		return false
	}
	t, err := time.Parse(time.RFC3339, *manifest.HeartbeatAt)
	if err != nil {
		return false
	}
	return time.Since(t) < agentHeartbeatStaleThreshold
}

// agentContextTerminalMessage converts background context termination into a
// visible lane failure message. Without this, a provider stream that stops
// responding after emitting message_start leaves team status on the last
// activity, usually "thinking", until the runner happens to return.
func agentContextTerminalMessage(err error) string {
	if err == nil {
		return "agent context finished"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return fmt.Sprintf("agent run timed out after %s", agentRunTimeout())
	}
	if errors.Is(err, context.Canceled) {
		return "agent run canceled"
	}
	return err.Error()
}

var reNonAlphanumeric = regexp.MustCompile(`[^a-zA-Z0-9]+`)

// agentStoreDir returns the directory for persisting agent manifests.
func agentStoreDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("get home dir: %w", err)
	}
	path := filepath.Join(home, ".tastecode", "agents")
	os.MkdirAll(path, 0755)
	return path, nil
}

// agentIDCounter provides a monotonic increment for unique agent IDs.
var agentIDCounter uint64

// makeAgentID generates a unique agent identifier by combining nanosecond timestamp with a counter.
func makeAgentID() string {
	ts := time.Now().UnixNano()
	counter := atomic.AddUint64(&agentIDCounter, 1)
	return fmt.Sprintf("agent-%d-%02d", ts, counter%1000)
}

// slugifyAgentName converts a human-readable name to a URL-safe slug.
func slugifyAgentName(name string) string {
	slug := strings.ToLower(strings.TrimSpace(name))
	slug = reNonAlphanumeric.ReplaceAllString(slug, "-")
	for strings.Contains(slug, "--") {
		slug = strings.ReplaceAll(slug, "--", "-")
	}
	slug = strings.Trim(slug, "-")
	if len(slug) > 32 {
		slug = slug[:32]
	}
	return slug
}

// normalizeSubagentType maps common subagent type aliases to canonical names.
func normalizeSubagentType(subagentType *string) string {
	trimmed := ""
	if subagentType != nil {
		trimmed = strings.TrimSpace(*subagentType)
	}
	if trimmed == "" {
		return "general-purpose"
	}

	token := canonicalToolToken(trimmed)
	switch token {
	case "general", "generalpurpose", "generalpurposeagent":
		return "general-purpose"
	case "explore", "explorer", "exploreagent":
		return "Explore"
	case "plan", "planagent":
		return "Plan"
	case "verification", "verificationagent", "verify", "verifier":
		return "Verification"
	case "clawguide", "clawguideagent", "guide":
		return "claw-guide"
	case "statusline", "statuslinesetup":
		return "statusline-setup"
	default:
		return trimmed
	}
}

// canonicalToolToken normalizes a string to a comparison key.
func canonicalToolToken(s string) string {
	lower := strings.ToLower(strings.TrimSpace(s))
	return strings.NewReplacer(" ", "", "-", "", "_", "", ".", "", "/", "").Replace(lower)
}

// resolveAgentModel resolves the model name for a subagent.
func resolveAgentModel(model *string) string {
	if model != nil && strings.TrimSpace(*model) != "" {
		return strings.TrimSpace(*model)
	}
	return defaultAgentModel
}

// allowedToolsForSubagent returns the tool allowlist for a given subagent type.
func allowedToolsForSubagent(subagentType string) map[string]struct{} {
	var tools []string
	switch subagentType {
	case "Explore":
		tools = []string{
			"read_file", "glob_search", "grep_search",
			"WebFetch", "WebSearch", "ToolSearch", "CodebaseExplore",
		}
	case "Plan":
		tools = []string{
			"read_file", "glob_search", "grep_search",
			"WebFetch", "WebSearch", "ToolSearch", "CodebaseExplore",
			"Skill", "StructuredOutput",
		}
	case "Verification":
		tools = []string{
			"bash", "read_file", "glob_search", "grep_search",
			"WebFetch", "WebSearch", "ToolSearch", "CodebaseExplore",
			"Skill", "StructuredOutput", "SendUserMessage",
		}
	case "claw-guide":
		tools = []string{
			"read_file", "glob_search", "grep_search",
			"WebFetch", "WebSearch", "ToolSearch", "CodebaseExplore",
			"Skill", "StructuredOutput", "SendUserMessage",
		}
	case "statusline-setup":
		tools = []string{
			"bash", "read_file", "write_file", "edit_file",
			"glob_search", "grep_search", "ToolSearch",
		}
	default: // general-purpose
		tools = []string{
			"bash", "read_file", "write_file", "edit_file",
			"glob_search", "grep_search", "WebFetch", "WebSearch",
			"TodoWrite", "Skill", "ToolSearch", "CodebaseExplore", "NotebookEdit",
			"Sleep", "SendUserMessage", "Config", "StructuredOutput",
			"REPL", "PowerShell",
		}
	}

	m := make(map[string]struct{}, len(tools))
	for _, t := range tools {
		m[t] = struct{}{}
	}
	return m
}

// buildAgentSystemPrompt builds the system prompt for a subagent.
func buildAgentSystemPrompt(workspaceDir, subagentType string) ([]string, error) {
	if strings.TrimSpace(workspaceDir) == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return nil, fmt.Errorf("get cwd: %w", err)
		}
		workspaceDir = cwd
	}

	prompt := []string{}

	// Load project-level system prompt if available.
	clawInstructions := filepath.Join(workspaceDir, ".tastecode", "instructions.md")
	if data, err := os.ReadFile(clawInstructions); err == nil && len(data) > 0 {
		prompt = append(prompt, string(data))
	}

	// Append subagent-specific instruction.
	sysPrompt := fmt.Sprintf(
		"You are a background sub-agent of type `%s`. Work only on the delegated task, use only the tools available to you, do not ask the user questions, and finish with a concise result.",
		subagentType,
	)
	prompt = append(prompt, sysPrompt)

	return prompt, nil
}

// writeAgentManifest persists an AgentOutput manifest to disk as pretty JSON.
func writeAgentManifest(manifest *AgentOutput) error {
	agentManifestWriteMu.Lock()
	defer agentManifestWriteMu.Unlock()
	return writeAgentManifestLocked(manifest)
}

func writeAgentManifestLocked(manifest *AgentOutput) error {
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal agent manifest: %w", err)
	}
	dir := filepath.Dir(manifest.ManifestFile)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("create agent manifest dir: %w", err)
	}
	tmp, err := os.CreateTemp(dir, filepath.Base(manifest.ManifestFile)+".*.tmp")
	if err != nil {
		return fmt.Errorf("create temp agent manifest: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp agent manifest: %w", err)
	}
	if err := tmp.Chmod(0644); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("chmod temp agent manifest: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp agent manifest: %w", err)
	}
	if err := os.Rename(tmpName, manifest.ManifestFile); err != nil {
		return fmt.Errorf("replace agent manifest: %w", err)
	}
	return nil
}

// SaveAgentManifest persists a manifest after runtime-owned metadata changes.
func SaveAgentManifest(manifest *AgentOutput) error {
	return writeAgentManifest(manifest)
}

func MarkAgentStaleRunnerFailed(agentID, message string) (*AgentOutput, bool, error) {
	agentID = strings.TrimSpace(agentID)
	if agentID == "" {
		return nil, false, fmt.Errorf("agent ID must not be empty")
	}
	message = strings.TrimSpace(message)
	if message == "" {
		message = fmt.Sprintf("agent %s is marked running but no active runner is registered in this process", agentID)
	}
	path, err := AgentManifestPath(agentID)
	if err != nil {
		return nil, false, err
	}
	agentManifestWriteMu.Lock()
	defer agentManifestWriteMu.Unlock()
	manifest, err := LoadAgentManifestFile(path)
	if err != nil {
		return nil, false, err
	}
	if manifest.CompletedAt != nil || !agentStatusAllowsHeartbeat(manifest.Status) {
		return manifest, false, nil
	}
	now := iso8601Now()
	blocker := LaneEventBlocker{Class: "stale_runner", Message: message}
	manifest.Status = "failed"
	manifest.DerivedState = "failed"
	manifest.CurrentActivity = "failed: stale_runner"
	manifest.CurrentBlocker = &blocker
	manifest.Error = &message
	manifest.CompletedAt = &now
	manifest.HeartbeatAt = nil
	manifest.LaneEvents = append(manifest.LaneEvents,
		LaneEvent{Name: "blocked", At: now, Detail: &blocker.Message, Data: map[string]interface{}{"class": "stale_runner"}},
		LaneEvent{Name: "failed", At: now, Detail: &blocker.Message, Data: map[string]interface{}{"class": "stale_runner"}},
	)
	if err := writeAgentManifestLocked(manifest); err != nil {
		return nil, false, err
	}
	return manifest, true, nil
}

// AgentManifestPath returns the default manifest path for an agent ID.
func AgentManifestPath(agentID string) (string, error) {
	agentID = strings.TrimSpace(agentID)
	if agentID == "" {
		return "", fmt.Errorf("agent ID must not be empty")
	}
	dir, err := agentStoreDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, fmt.Sprintf("%s.json", agentID)), nil
}

// AssignAgentToTeam persists team ownership on an existing agent manifest.
func AssignAgentToTeam(agentID, teamID string) (*AgentOutput, error) {
	agentID = strings.TrimSpace(agentID)
	teamID = strings.TrimSpace(teamID)
	if agentID == "" {
		return nil, fmt.Errorf("agent ID must not be empty")
	}
	manifest, err := LoadAgentManifest(agentID)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(manifest.TeamID) == teamID {
		return manifest, nil
	}
	manifest.TeamID = teamID
	if err := writeAgentManifest(manifest); err != nil {
		return nil, err
	}
	return manifest, nil
}

// LoadAgentManifest loads an agent manifest from the default agent store.
func LoadAgentManifest(agentID string) (*AgentOutput, error) {
	path, err := AgentManifestPath(agentID)
	if err != nil {
		return nil, err
	}
	return LoadAgentManifestFile(path)
}

// LoadAgentManifestFile loads an agent manifest from a specific path.
func LoadAgentManifestFile(path string) (*AgentOutput, error) {
	if strings.TrimSpace(path) == "" {
		return nil, fmt.Errorf("manifest path must not be empty")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read agent manifest: %w", err)
	}
	var manifest AgentOutput
	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil, fmt.Errorf("decode agent manifest: %w", err)
	}
	return &manifest, nil
}

// persistAgentHeartbeat writes the current time into the agent manifest's
// HeartbeatAt field so cross-process callers can determine whether the runner
// goroutine is still alive. It is best-effort and must not return errors that
// would interfere with the runner's control flow.
func persistAgentHeartbeat(ctx context.Context, manifest *AgentOutput, done <-chan struct{}) {
	ticker := time.NewTicker(agentHeartbeatInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-done:
			return
		case <-ticker.C:
		}
		now := iso8601Now()
		agentManifestWriteMu.Lock()
		latest, err := LoadAgentManifestFile(manifest.ManifestFile)
		if err != nil {
			latest = manifest
		}
		if latest == nil || latest.CompletedAt != nil || !agentStatusAllowsHeartbeat(latest.Status) {
			agentManifestWriteMu.Unlock()
			return
		}
		latest.HeartbeatAt = &now
		if err := writeAgentManifestLocked(latest); err == nil {
			manifest.HeartbeatAt = &now
		}
		agentManifestWriteMu.Unlock()
	}
}

func agentStatusAllowsHeartbeat(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "", "running", "working", "created", "pending", "queued", "in_progress", "active":
		return true
	default:
		return false
	}
}

// persistAgentTerminalState updates an AgentOutput with terminal status and persists it.
func persistAgentTerminalStatus(output *AgentOutput, status string, result *string, errMsg *string) error {
	if output == nil {
		return nil
	}
	agentManifestWriteMu.Lock()
	defer agentManifestWriteMu.Unlock()

	target := output
	if strings.TrimSpace(output.ManifestFile) != "" {
		if latest, err := LoadAgentManifestFile(output.ManifestFile); err == nil && latest != nil {
			target = latest
			target.LaneEventPublisher = output.LaneEventPublisher
		}
	}
	if output != target {
		output.LaneEvents = append([]LaneEvent(nil), target.LaneEvents...)
		output.Usage = target.Usage
		output.CurrentActivity = target.CurrentActivity
		output.CurrentBlocker = target.CurrentBlocker
		output.Error = target.Error
		output.Status = target.Status
		output.DerivedState = target.DerivedState
		output.HeartbeatAt = target.HeartbeatAt
	}
	if errMsg == nil && !terminalStatusCanOverwriteExistingFailure(target) {
		if target.CompletedAt == nil || strings.TrimSpace(*target.CompletedAt) == "" {
			now := iso8601Now()
			target.CompletedAt = &now
		}
		if target.CurrentBlocker != nil && strings.TrimSpace(target.CurrentActivity) == "" {
			target.CurrentActivity = "failed: " + target.CurrentBlocker.Class
		}
		syncAgentOutputFromLatest(output, target)
		return writeAgentManifestLocked(target)
	}
	if errMsg != nil && !terminalFailureCanOverwriteExistingFailure(target) {
		if target.CompletedAt == nil || strings.TrimSpace(*target.CompletedAt) == "" {
			now := iso8601Now()
			target.CompletedAt = &now
		}
		if target.CurrentBlocker != nil && strings.TrimSpace(target.CurrentActivity) == "" {
			target.CurrentActivity = "failed: " + target.CurrentBlocker.Class
		}
		syncAgentOutputFromLatest(output, target)
		return writeAgentManifestLocked(target)
	}
	target.HeartbeatAt = nil // Clear heartbeat since runner is entering a terminal state.
	now := iso8601Now()
	target.Status = status
	target.CompletedAt = &now

	if errMsg != nil {
		blocker := classifyLaneBlocker(*errMsg)
		target.CurrentActivity = "failed: " + blocker.Class
		target.CurrentBlocker = &blocker
		target.LaneEvents = append(target.LaneEvents,
			LaneEvent{Name: "blocked", At: now, Detail: &blocker.Message, Data: map[string]interface{}{"class": blocker.Class, "error": *errMsg}},
			LaneEvent{Name: "failed", At: now, Detail: &blocker.Message, Data: map[string]interface{}{"class": blocker.Class, "error": *errMsg}},
		)
		target.Error = errMsg
	} else {
		target.CurrentActivity = "completed"
		target.CurrentBlocker = nil
		target.Error = nil
		target.DerivedState = "completed"
		finishedSummary := buildLaneFinishedSummary(target, result)
		summaryData := map[string]interface{}{
			"qualityFloorApplied": false,
		}
		if finishedSummary != "" {
			summaryData["detail"] = finishedSummary
		}
		ev := LaneEvent{Name: "finished", At: now, Data: summaryData}
		target.LaneEvents = append(target.LaneEvents, ev)
	}

	if err := writeAgentManifestLocked(target); err != nil {
		return err
	}
	syncAgentOutputFromLatest(output, target)
	recordAgentWorkLedgerEvent(target, status, result, errMsg)
	return nil
}

func terminalStatusCanOverwriteExistingFailure(output *AgentOutput) bool {
	if output == nil || !strings.EqualFold(strings.TrimSpace(output.Status), "failed") {
		return true
	}
	if output.CurrentBlocker != nil && strings.TrimSpace(output.CurrentBlocker.Class) == "stale_runner" {
		return true
	}
	return output.Error == nil || strings.TrimSpace(*output.Error) == ""
}

func terminalFailureCanOverwriteExistingFailure(output *AgentOutput) bool {
	if output == nil || !strings.EqualFold(strings.TrimSpace(output.Status), "failed") {
		return true
	}
	if output.CurrentBlocker != nil && strings.TrimSpace(output.CurrentBlocker.Class) == "stale_runner" {
		return true
	}
	return output.Error == nil || strings.TrimSpace(*output.Error) == ""
}

func syncAgentOutputFromLatest(output, latest *AgentOutput) {
	if output == nil || latest == nil || output == latest {
		return
	}
	publisher := output.LaneEventPublisher
	*output = *latest
	output.LaneEventPublisher = publisher
}

// recordAgentWorkLedgerEvent implements the record agent work ledger event operation.
func recordAgentWorkLedgerEvent(output *AgentOutput, status string, result *string, errMsg *string) {
	if output == nil {
		return
	}
	eventType := "lane.completed"
	message := "agent lane completed"
	if errMsg != nil && strings.TrimSpace(*errMsg) != "" {
		eventType = "lane.failed"
		message = strings.TrimSpace(*errMsg)
	}
	data := map[string]any{
		"name":                output.Name,
		"description":         output.Description,
		"workspace_mode":      output.WorkspaceMode,
		"workspace_dir":       output.WorkspaceDir,
		"team_workspace_root": output.TeamWorkspaceRoot,
		"manifest_file":       output.ManifestFile,
		"output_file":         output.OutputFile,
	}
	if result != nil && strings.TrimSpace(*result) != "" {
		data["result_summary"] = compressSummaryText(strings.TrimSpace(*result))
	}
	if output.CurrentBlocker != nil {
		data["blocker_class"] = output.CurrentBlocker.Class
	}
	_, _ = workledger.Append(workledger.Event{
		Type:          eventType,
		WorkspaceRoot: agentWorkLedgerWorkspaceRoot(output),
		TeamID:        output.TeamID,
		AgentID:       output.AgentID,
		Status:        status,
		Message:       message,
		Data:          data,
	})
}

func agentWorkLedgerWorkspaceRoot(output *AgentOutput) string {
	if output == nil {
		return ""
	}
	if root := strings.TrimSpace(output.TeamWorkspaceRoot); root != "" {
		return root
	}
	return strings.TrimSpace(output.WorkspaceDir)
}

// classifyLaneBlocker classifies an error message into a blocker category.
func classifyLaneBlocker(errMsg string) LaneEventBlocker {
	return ClassifyLaneBlockerForRuntime(errMsg)
}

// ClassifyLaneBlockerForRuntime exposes lane blocker classification to runtime
// code that needs to persist an agent failure before the runner goroutine exits.
func ClassifyLaneBlockerForRuntime(errMsg string) LaneEventBlocker {
	lower := strings.ToLower(errMsg)
	switch {
	case strings.Contains(lower, "oauth") || strings.Contains(lower, "unauthorized") || strings.Contains(lower, "authentication") || strings.Contains(lower, "auth") || strings.Contains(lower, "api key") || strings.Contains(lower, "401"):
		return LaneEventBlocker{Class: "auth", Message: errMsg}
	case strings.Contains(lower, "rate limit") || strings.Contains(lower, "too many requests") || strings.Contains(lower, "429"):
		return LaneEventBlocker{Class: "rate_limit", Message: errMsg}
	case strings.Contains(lower, "model") || strings.Contains(lower, "provider") || strings.Contains(lower, "base_url") || strings.Contains(lower, "base url") || strings.Contains(lower, "not found") || strings.Contains(lower, "404"):
		return LaneEventBlocker{Class: "provider", Message: errMsg}
	case strings.Contains(lower, "context") && (strings.Contains(lower, "window") || strings.Contains(lower, "length") || strings.Contains(lower, "tokens")):
		return LaneEventBlocker{Class: "context_window", Message: errMsg}
	}
	if strings.Contains(lower, "permission") || strings.Contains(lower, "access denied") {
		return LaneEventBlocker{Class: "permission", Message: errMsg}
	}
	if strings.Contains(lower, "timeout") || strings.Contains(lower, "timed out") || strings.Contains(lower, "deadline exceeded") {
		return LaneEventBlocker{Class: "timeout", Message: errMsg}
	}
	if strings.Contains(lower, "network") || strings.Contains(lower, "connection") {
		return LaneEventBlocker{Class: "network", Message: errMsg}
	}
	return LaneEventBlocker{Class: "other", Message: errMsg}
}

// buildLaneFinishedSummary builds a concise summary for the finished lane event.
func buildLaneFinishedSummary(output *AgentOutput, result *string) string {
	if result != nil && strings.TrimSpace(*result) != "" {
		summary := strings.TrimSpace(*result)
		words := strings.Fields(summary)
		if len(words) >= 7 {
			return compressSummaryText(summary)
		}
	}

	parts := []string{
		fmt.Sprintf("Agent %q", output.Name),
		"completed task:",
		output.Description,
	}
	if result != nil && strings.TrimSpace(*result) != "" {
		parts = append(parts, strings.TrimSpace(*result))
	}
	return strings.Join(parts, " ")
}

// compressSummaryText truncates a summary to a reasonable length.
func compressSummaryText(summary string) string {
	const maxLen = 280
	if len(summary) <= maxLen {
		return summary
	}
	truncated := strings.TrimSpace(summary[:maxLen])
	// Avoid splitting in the middle of a word.
	lastSpace := strings.LastIndex(truncated, " ")
	if lastSpace > maxLen/2 {
		truncated = truncated[:lastSpace]
	}
	return truncated + "..."
}

// iso8601Now returns the current time as an ISO 8601 string.
func iso8601Now() string {
	return time.Now().UTC().Format(time.RFC3339)
}

// laneEventStarted creates a LaneEvent for the "started" lifecycle event.
func laneEventStarted() LaneEvent {
	detail := "agent manifest created; runner goroutine scheduled"
	return LaneEvent{Name: "queued", At: iso8601Now(), Detail: &detail}
}

// laneEventRouteSelected implements the lane event route selected operation.
func laneEventRouteSelected(input AgentInput) *LaneEvent {
	if input.ModelEntryID == nil && input.SelectedBy == nil && input.SelectionReason == nil {
		return nil
	}
	data := map[string]interface{}{}
	addString := func(key string, value *string) {
		if value != nil && strings.TrimSpace(*value) != "" {
			data[key] = strings.TrimSpace(*value)
		}
	}
	addString("responsibility", input.Responsibility)
	addString("privacy", input.Privacy)
	addString("model_entry_id", input.ModelEntryID)
	addString("selected_by", input.SelectedBy)
	addString("selection_reason", input.SelectionReason)
	addString("model", input.Model)
	addString("provider", input.Provider)
	addString("base_url", normalizeAgentBaseURL(input))
	if len(input.FallbackChain) > 0 {
		data["fallback_chain"] = append([]string(nil), input.FallbackChain...)
	}
	return &LaneEvent{Name: "route_selected", At: iso8601Now(), Data: data}
}

// agentLaneTrace logs and records a durable lane lifecycle event for debugging agent teams.
func agentLaneTrace(output *AgentOutput, name string, detail *string, data map[string]interface{}) {
	if output == nil {
		return
	}
	if detail == nil {
		if generated := defaultLaneEventDetail(name, data); generated != "" {
			detail = &generated
		}
	}
	event := LaneEvent{Name: name, At: iso8601Now(), Detail: detail, Data: data}
	output.LaneEvents = append(output.LaneEvents, event)
	if strings.TrimSpace(name) == "runner_failed" {
		errText := stringPtrValue(detail)
		if errText == "" && data != nil {
			if value, ok := data["error"].(string); ok {
				errText = strings.TrimSpace(value)
			}
		}
		if errText != "" {
			blocker := classifyLaneBlocker(errText)
			now := iso8601Now()
			output.Status = "failed"
			output.DerivedState = "failed"
			output.Error = &errText
			output.CurrentBlocker = &blocker
			if output.CompletedAt == nil || strings.TrimSpace(*output.CompletedAt) == "" {
				output.CompletedAt = &now
			}
			output.HeartbeatAt = nil
		}
	}
	if activity := activityForLaneEvent(name, detail); activity != "" {
		output.CurrentActivity = activity
	}
	_ = writeAgentManifest(output)
	publishAgentLaneEvent(output, event)
	args := []any{"agent_id", output.AgentID, "name", output.Name, "event", name, "status", output.Status, "activity", output.CurrentActivity, "workspace_mode", output.WorkspaceMode, "workspace_dir", output.WorkspaceDir, "manifest_file", output.ManifestFile}
	if detail != nil {
		args = append(args, "detail", *detail)
	}
	if data != nil {
		args = append(args, "data", data)
	}
	logger.Default().Debug("agent lane event", args...)
	_, _ = workledger.Append(workledger.Event{
		Type:          "lane." + strings.ReplaceAll(strings.TrimSpace(name), "_", "."),
		WorkspaceRoot: agentWorkLedgerWorkspaceRoot(output),
		TeamID:        output.TeamID,
		AgentID:       output.AgentID,
		Status:        output.Status,
		Message:       stringPtrValue(detail),
		Data: map[string]any{
			"name":                output.Name,
			"activity":            output.CurrentActivity,
			"workspace_mode":      output.WorkspaceMode,
			"workspace_dir":       output.WorkspaceDir,
			"team_workspace_root": output.TeamWorkspaceRoot,
			"manifest_file":       output.ManifestFile,
			"lane_event_data":     data,
			"responsibility":      stringPtrValue(output.Responsibility),
		},
	})
}

func publishAgentLaneEvent(output *AgentOutput, event LaneEvent) {
	if output == nil || output.LaneEventPublisher == nil {
		return
	}
	output.LaneEventPublisher(*output, event)
}

// defaultLaneEventDetail returns a human-readable detail string for lifecycle
// events that would otherwise only have structured data. This makes persisted
// activity logs useful in UI/status views and in failure diagnostics.
func defaultLaneEventDetail(name string, data map[string]interface{}) string {
	switch strings.TrimSpace(name) {
	case "runner_started":
		parts := []string{"runner goroutine started"}
		if data != nil {
			if workspace, ok := data["workspace_dir"].(string); ok && strings.TrimSpace(workspace) != "" {
				parts = append(parts, "workspace="+strings.TrimSpace(workspace))
			}
			if tools, ok := data["allowed_tool_count"].(int); ok {
				parts = append(parts, fmt.Sprintf("allowed_tools=%d", tools))
			}
		}
		return strings.Join(parts, "; ")
	case "blocked", "failed":
		if data != nil {
			if errText, ok := data["error"].(string); ok && strings.TrimSpace(errText) != "" {
				return strings.TrimSpace(errText)
			}
		}
	}
	return ""
}

// activityForLaneEvent derives the latest visible activity from a lifecycle
// event while preserving concise terminal labels such as failed:<class>.
func activityForLaneEvent(name string, detail *string) string {
	switch strings.TrimSpace(name) {
	case "queued":
		if detail != nil && strings.TrimSpace(*detail) != "" {
			return "queued: " + compressSummaryText(strings.TrimSpace(*detail))
		}
		return "queued: runner goroutine scheduled"
	case "runner_started":
		return "running: runner started"
	case "blocked":
		if detail != nil && strings.TrimSpace(*detail) != "" {
			return "blocked: " + compressSummaryText(strings.TrimSpace(*detail))
		}
		return "blocked"
	case "runner_failed", "failed":
		if detail != nil && strings.TrimSpace(*detail) != "" {
			return "failed: " + compressSummaryText(strings.TrimSpace(*detail))
		}
		return "failed"
	}
	return ""
}

// stringPtrValue implements the string ptr value operation.
func stringPtrValue(value *string) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(*value)
}

// agentLaneLog implements the agent lane log operation.
func agentLaneLog(output *AgentOutput, msg string, args ...any) {
	if output == nil {
		logger.Default().Debug(msg, args...)
		return
	}
	base := []any{"agent_id", output.AgentID, "name", output.Name, "status", output.Status, "activity", output.CurrentActivity, "workspace_mode", output.WorkspaceMode, "workspace_dir", output.WorkspaceDir, "manifest_file", output.ManifestFile, "output_file", output.OutputFile}
	base = append(base, args...)
	logger.Default().Debug(msg, base...)
}

// prepareAgentWorkspace implements the prepare agent workspace operation.
func prepareAgentWorkspace(agentID, outputDir string, input AgentInput) (workspaceDir string, mode string, repo string, branch string, managed bool, note *string) {
	isolate := input.IsolateWorkspace != nil && *input.IsolateWorkspace
	providedWorkspace := ""
	if input.WorkspaceDir != nil && strings.TrimSpace(*input.WorkspaceDir) != "" {
		abs, err := filepath.Abs(strings.TrimSpace(*input.WorkspaceDir))
		if err != nil {
			msg := fmt.Sprintf("workspace_dir could not be resolved: %v", err)
			return strings.TrimSpace(*input.WorkspaceDir), "provided", "", "", false, &msg
		}
		providedWorkspace = abs
		if !isolate {
			return abs, "provided", "", "", false, nil
		}
	}

	cwd, err := os.Getwd()
	if err != nil {
		msg := fmt.Sprintf("current workspace could not be resolved: %v", err)
		if providedWorkspace != "" {
			return providedWorkspace, "provided", "", "", false, &msg
		}
		return ".", "shared", "", "", false, &msg
	}
	workspaceSource := cwd
	fallbackMode := "shared"
	if providedWorkspace != "" {
		workspaceSource = providedWorkspace
		fallbackMode = "provided"
	}
	if !isolate {
		return cwd, "shared", "", "", false, nil
	}
	if strings.EqualFold(os.Getenv("TASTECODE_AGENT_WORKTREE"), "off") {
		msg := "workspace isolation disabled: TASTECODE_AGENT_WORKTREE=off"
		return workspaceSource, fallbackMode, "", "", false, &msg
	}

	repoRoot, err := gitTopLevel(workspaceSource)
	if err != nil {
		msg := fmt.Sprintf("workspace isolation disabled: %v", err)
		return workspaceSource, fallbackMode, "", "", false, &msg
	}
	if providedWorkspace != "" && pathsResolveSame(repoRoot, providedWorkspace) {
		repoRoot = providedWorkspace
	}
	parent := filepath.Join(filepath.Dir(outputDir), "worktrees")
	worktreeDir := filepath.Join(parent, agentID)
	if err := os.MkdirAll(parent, 0755); err != nil {
		msg := fmt.Sprintf("workspace isolation disabled: create worktree parent: %v", err)
		return workspaceSource, fallbackMode, repoRoot, "", false, &msg
	}
	branch = "tastecode/agent-" + agentID
	cmd := exec.Command("git", "worktree", "add", "-b", branch, worktreeDir, "HEAD")
	cmd.Dir = repoRoot
	if output, err := cmd.CombinedOutput(); err != nil {
		msg := fmt.Sprintf("workspace isolation disabled: git worktree add failed: %v: %s", err, strings.TrimSpace(string(output)))
		return workspaceSource, fallbackMode, repoRoot, branch, false, &msg
	}
	if snapshotNote, err := snapshotDirtyWorkspaceIntoWorktree(repoRoot, worktreeDir); err != nil {
		cleanupCmd := exec.Command("git", "worktree", "remove", "--force", worktreeDir)
		cleanupCmd.Dir = repoRoot
		_ = cleanupCmd.Run()
		msg := fmt.Sprintf("workspace isolation disabled: copy dirty workspace into worktree failed: %v", err)
		return workspaceSource, fallbackMode, repoRoot, branch, false, &msg
	} else if strings.TrimSpace(snapshotNote) != "" {
		return worktreeDir, "git_worktree", repoRoot, branch, true, &snapshotNote
	}
	return worktreeDir, "git_worktree", repoRoot, branch, true, nil
}

// snapshotDirtyWorkspaceIntoWorktree copies the source repository's current dirty
// working tree into a newly-created agent worktree. Git worktrees are created from
// HEAD, so without this step review lanes that inspect uncommitted changes would
// see a clean tree and incorrectly complete with no findings.
func snapshotDirtyWorkspaceIntoWorktree(repoRoot, worktreeDir string) (string, error) {
	statusCmd := exec.Command("git", "status", "--porcelain=v1", "-z")
	statusCmd.Dir = repoRoot
	statusOutput, err := statusCmd.Output()
	if err != nil {
		return "", fmt.Errorf("git status: %w", err)
	}
	entries := parseGitPorcelainZ(statusOutput)
	if len(entries) == 0 {
		return "", nil
	}
	copied := 0
	removed := 0
	for _, entry := range entries {
		for _, path := range entry.Paths {
			if strings.TrimSpace(path) == "" {
				continue
			}
			if shouldSkipDirtyWorkspaceSnapshotPath(path) {
				continue
			}
			sourcePath := filepath.Join(repoRoot, path)
			targetPath := filepath.Join(worktreeDir, path)
			if entry.Deleted || pathIsMissing(sourcePath) {
				if err := os.RemoveAll(targetPath); err != nil {
					return "", fmt.Errorf("remove %s: %w", path, err)
				}
				removed++
				continue
			}
			if err := copyDirtyWorkspacePath(sourcePath, targetPath); err != nil {
				return "", fmt.Errorf("copy %s: %w", path, err)
			}
			copied++
		}
	}
	note := fmt.Sprintf("workspace isolation copied dirty source snapshot into worktree: %d path(s) copied, %d path(s) removed", copied, removed)
	return note, nil
}

type dirtyWorkspaceEntry struct {
	Paths   []string
	Deleted bool
}

func parseGitPorcelainZ(output []byte) []dirtyWorkspaceEntry {
	parts := bytes.Split(output, []byte{0})
	entries := make([]dirtyWorkspaceEntry, 0, len(parts))
	for i := 0; i < len(parts); i++ {
		part := string(parts[i])
		if strings.TrimSpace(part) == "" || len(part) < 4 {
			continue
		}
		status := part[:2]
		path := strings.TrimSpace(part[3:])
		if path == "" {
			continue
		}
		entry := dirtyWorkspaceEntry{Paths: []string{path}, Deleted: strings.Contains(status, "D")}
		if status[0] == 'R' || status[0] == 'C' {
			if i+1 < len(parts) {
				oldPath := strings.TrimSpace(string(parts[i+1]))
				if oldPath != "" {
					entry.Paths = append(entry.Paths, oldPath)
				}
				i++
			}
			entry.Deleted = false
		}
		entries = append(entries, entry)
	}
	return entries
}

func shouldSkipDirtyWorkspaceSnapshotPath(path string) bool {
	clean := filepath.Clean(strings.TrimSpace(path))
	if clean == "." || clean == "" || strings.HasPrefix(clean, "..") || filepath.IsAbs(clean) {
		return true
	}
	return clean == ".git" || strings.HasPrefix(clean, ".git"+string(filepath.Separator))
}

func pathIsMissing(path string) bool {
	_, err := os.Lstat(path)
	return errors.Is(err, os.ErrNotExist)
}

func copyDirtyWorkspacePath(sourcePath, targetPath string) error {
	info, err := os.Lstat(sourcePath)
	if err != nil {
		return err
	}
	if info.IsDir() {
		return copyDirtyWorkspaceDir(sourcePath, targetPath)
	}
	return copyDirtyWorkspaceFile(sourcePath, targetPath, info)
}

func copyDirtyWorkspaceDir(sourceDir, targetDir string) error {
	return filepath.WalkDir(sourceDir, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(sourceDir, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return os.MkdirAll(targetDir, 0755)
		}
		if shouldSkipDirtyWorkspaceSnapshotPath(rel) {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		targetPath := filepath.Join(targetDir, rel)
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return os.MkdirAll(targetPath, info.Mode().Perm())
		}
		return copyDirtyWorkspaceFile(path, targetPath, info)
	})
}

func copyDirtyWorkspaceFile(sourcePath, targetPath string, info os.FileInfo) error {
	if err := os.MkdirAll(filepath.Dir(targetPath), 0755); err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		linkTarget, err := os.Readlink(sourcePath)
		if err != nil {
			return err
		}
		_ = os.RemoveAll(targetPath)
		return os.Symlink(linkTarget, targetPath)
	}
	input, err := os.Open(sourcePath)
	if err != nil {
		return err
	}
	defer input.Close()
	output, err := os.OpenFile(targetPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode().Perm())
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(output, input)
	closeErr := output.Close()
	if copyErr != nil {
		return copyErr
	}
	return closeErr
}

// gitTopLevel implements the git top level operation.
func gitTopLevel(cwd string) (string, error) {
	cmd := exec.Command("git", "rev-parse", "--show-toplevel")
	cmd.Dir = cwd
	output, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("not a git repository")
	}
	root := strings.TrimSpace(string(output))
	if root == "" {
		return "", fmt.Errorf("git repository root is empty")
	}
	return root, nil
}

// pathsResolveSame implements the paths resolve same operation.
func pathsResolveSame(left, right string) bool {
	left = strings.TrimSpace(left)
	right = strings.TrimSpace(right)
	if left == "" || right == "" {
		return false
	}
	leftAbs, leftErr := filepath.Abs(left)
	rightAbs, rightErr := filepath.Abs(right)
	if leftErr != nil || rightErr != nil {
		return false
	}
	if leftAbs == rightAbs {
		return true
	}
	leftResolved, leftErr := filepath.EvalSymlinks(leftAbs)
	rightResolved, rightErr := filepath.EvalSymlinks(rightAbs)
	return leftErr == nil && rightErr == nil && leftResolved == rightResolved
}

// agentStore manages in-memory state of spawned agents.
type AgentStore struct {
	mu       sync.RWMutex
	agents   map[string]*AgentOutput
	storeDir string
}

// NewAgentStore creates a new agent store with the given directory for persistence.
func NewAgentStore(storeDir string) *AgentStore {
	return &AgentStore{
		agents:   make(map[string]*AgentOutput),
		storeDir: storeDir,
	}
}

// ExecuteAgent validates input, creates manifest files, spawns the agent goroutine, and returns immediately.
func (s *AgentStore) ExecuteAgent(input AgentInput) (*AgentOutput, error) {
	if strings.TrimSpace(input.Description) == "" {
		return nil, fmt.Errorf("description must not be empty")
	}
	if strings.TrimSpace(input.Prompt) == "" {
		return nil, fmt.Errorf("prompt must not be empty")
	}

	agentID := makeAgentID()
	outputDir := strings.TrimSpace(s.storeDir)
	if outputDir == "" {
		var err error
		outputDir, err = agentStoreDir()
		if err != nil {
			return nil, fmt.Errorf("get agent store dir: %w", err)
		}
	}
	if err := os.MkdirAll(outputDir, 0755); err != nil {
		return nil, fmt.Errorf("create agent store dir: %w", err)
	}

	outputFile := filepath.Join(outputDir, fmt.Sprintf("%s.md", agentID))
	manifestFile := filepath.Join(outputDir, fmt.Sprintf("%s.json", agentID))
	workspaceDir, workspaceMode, workspaceRepo, workspaceBranch, workspaceManaged, workspaceNote := prepareAgentWorkspace(agentID, outputDir, input)
	logger.Default().Debug("agent workspace prepared",
		"agent_id", agentID,
		"workspace_dir", workspaceDir,
		"workspace_mode", workspaceMode,
		"workspace_repo", workspaceRepo,
		"workspace_branch", workspaceBranch,
		"workspace_managed", workspaceManaged,
		"workspace_note", agentInputString(workspaceNote),
		"store_dir", outputDir,
	)

	normalizedSubagentType := normalizeSubagentType(input.SubagentType)
	model := normalizeOptionalString(input.Model)
	provider := normalizeOptionalString(input.Provider)
	baseURL := normalizeAgentBaseURL(input)
	mergePolicy := normalizeAgentMergePolicy(input)

	agentName := ""
	if input.Name != nil {
		slugified := slugifyAgentName(*input.Name)
		if slugified != "" {
			agentName = slugified
		}
	}
	if agentName == "" {
		agentName = slugifyAgentName(input.Description)
	}

	badgerPath := strings.TrimSpace(input.BadgerPath)
	if badgerPath == "" {
		badgerPath = agentBadgerPath(workspaceDir, agentName, agentID)
	}
	createdAt := iso8601Now()
	sysPrompt, err := buildAgentSystemPrompt(workspaceDir, normalizedSubagentType)
	if err != nil {
		return nil, fmt.Errorf("build system prompt: %w", err)
	}
	allowedTools := allowedToolsForSubagent(normalizedSubagentType)

	// Write output file.
	outputContents := fmt.Sprintf(
		"# Agent Task\n\n- id: %s\n- name: %s\n- description: %s\n- subagent_type: %s\n- responsibility: %s\n- privacy: %s\n- merge_policy: %s\n- model_entry_id: %s\n- selected_by: %s\n- created_at: %s\n\n## Prompt\n\n%s\n",
		agentID, agentName, input.Description, normalizedSubagentType, agentInputString(input.Responsibility), agentInputString(input.Privacy), agentInputString(mergePolicy), agentInputString(input.ModelEntryID), agentInputString(input.SelectedBy), createdAt, input.Prompt,
	)
	if err := os.WriteFile(outputFile, []byte(outputContents), 0644); err != nil {
		return nil, fmt.Errorf("write output file: %w", err)
	}

	// Build and persist initial manifest.
	createdAtStr := createdAt
	laneEvents := []LaneEvent{laneEventStarted()}
	if routeEvent := laneEventRouteSelected(input); routeEvent != nil {
		laneEvents = append(laneEvents, *routeEvent)
	}
	output := AgentOutput{
		AgentID:               agentID,
		TeamID:                strings.TrimSpace(input.TeamID),
		Name:                  agentName,
		Description:           input.Description,
		SubagentType:          &normalizedSubagentType,
		Model:                 model,
		Provider:              provider,
		BaseURL:               baseURL,
		OpenAIAPI:             normalizeOptionalString(input.OpenAIAPI),
		Auth:                  normalizeOptionalString(input.Auth),
		OAuthProvider:         normalizeOptionalString(input.OAuthProvider),
		OAuthTokenEnv:         normalizeOptionalString(input.OAuthTokenEnv),
		OAuthTokenPath:        normalizeOptionalString(input.OAuthTokenPath),
		Responsibility:        normalizeOptionalString(input.Responsibility),
		Privacy:               normalizeOptionalString(input.Privacy),
		ModelEntryID:          normalizeOptionalString(input.ModelEntryID),
		SelectedBy:            normalizeOptionalString(input.SelectedBy),
		SelectionReason:       normalizeOptionalString(input.SelectionReason),
		MergePolicy:           mergePolicy,
		RequiredCapabilities:  append([]string(nil), input.RequiredCapabilities...),
		PreferredCapabilities: append([]string(nil), input.PreferredCapabilities...),
		Capabilities:          append([]string(nil), input.Capabilities...),
		FallbackChain:         append([]string(nil), input.FallbackChain...),
		FallbackAttempts:      append([]AgentFallbackAttempt(nil), input.FallbackAttempts...),
		WorkspaceDir:          workspaceDir,
		WorkspaceMode:         workspaceMode,
		WorkspaceRepo:         workspaceRepo,
		WorkspaceBranch:       workspaceBranch,
		WorkspaceManaged:      workspaceManaged,
		WorkspaceNote:         workspaceNote,
		TeamWorkspaceRoot:     strings.TrimSpace(input.TeamWorkspaceRoot),
		BadgerPath:            badgerPath,
		Status:                "running",
		OutputFile:            outputFile,
		ManifestFile:          manifestFile,
		CreatedAt:             createdAtStr,
		StartedAt:             &createdAtStr,
		CompletedAt:           nil,
		CurrentActivity:       "queued: runner goroutine scheduled",
		LaneEvents:            laneEvents,
		CurrentBlocker:        nil,
		DerivedState:          "working",
		Error:                 nil,
		LaneEventPublisher:    input.LaneEventPublisher,
	}
	if err := writeAgentManifest(&output); err != nil {
		return nil, fmt.Errorf("write initial manifest: %w", err)
	}
	agentLaneLog(&output, "agent manifest created",
		"subagent_type", normalizedSubagentType,
		"model", model,
		"provider", agentInputString(provider),
		"base_url", agentInputString(baseURL),
		"responsibility", agentInputString(input.Responsibility),
		"privacy", agentInputString(input.Privacy),
		"allowed_tool_count", len(allowedTools),
	)

	// Store in-memory.
	s.mu.Lock()
	s.agents[agentID] = &output
	s.mu.Unlock()

	baseCtx := context.Background()
	var ctx context.Context
	var cancel context.CancelFunc
	if timeout := agentRunTimeout(); timeout > 0 {
		ctx, cancel = context.WithTimeout(baseCtx, timeout)
	} else {
		ctx, cancel = context.WithCancel(baseCtx)
	}
	job := AgentJob{
		Manifest:     output,
		Context:      ctx,
		Prompt:       input.Prompt,
		SystemPrompt: sysPrompt,
		AllowedTools: allowedTools,
		WorkspaceDir: workspaceDir,
	}
	agentCancelRegistry.Lock()
	agentCancelRegistry.cancel[agentID] = cancel
	agentCancelRegistry.Unlock()

	// Spawn agent in a goroutine.
	var terminalOnce sync.Once
	persistTerminal := func(status string, result *string, errMsg *string) {
		terminalOnce.Do(func() {
			if err := persistAgentTerminalStatus(&job.Manifest, status, result, errMsg); err != nil {
				agentLaneLog(&job.Manifest, "agent terminal status persist failed", "status", status, "error", err.Error())
			}
		})
	}
	go func() {
		<-ctx.Done()
		if ctx.Err() == nil {
			return
		}
		message := agentContextTerminalMessage(ctx.Err())
		agentLaneLog(&job.Manifest, "agent context finished before runner returned", "error", message)
		persistTerminal("failed", nil, &message)
	}()
	heartbeatDone := make(chan struct{})
	go func() {
		defer func() {
			cancel()
			agentCancelRegistry.Lock()
			delete(agentCancelRegistry.cancel, agentID)
			agentCancelRegistry.Unlock()
		}()
		done := make(chan struct{})
		go func() {
			defer close(heartbeatDone)
			persistAgentHeartbeat(ctx, &job.Manifest, done)
		}()
		defer func() {
			close(done)
			<-heartbeatDone
		}()
		agentLaneTrace(&job.Manifest, "runner_started", nil, map[string]interface{}{
			"workspace_dir":       job.WorkspaceDir,
			"badger_path":         job.Manifest.BadgerPath,
			"allowed_tool_count":  len(job.AllowedTools),
			"system_prompt_count": len(job.SystemPrompt),
		})
		result := runAgentJob(s, &job)
		if result == nil && job.Context != nil && job.Context.Err() != nil {
			result = job.Context.Err()
		}
		if result != nil {
			errMsg := fmt.Sprintf("sub-agent failed: %v", result)
			agentLaneLog(&job.Manifest, "agent runner failed", "error", errMsg)
			agentLaneTrace(&job.Manifest, "runner_failed", &errMsg, map[string]interface{}{"error": errMsg})
			persistTerminal("failed", nil, &errMsg)
		} else {
			summary := strings.TrimSpace(job.Result)
			if summary == "" {
				summary = fmt.Sprintf("Completed task: %s", input.Description)
			}
			agentLaneLog(&job.Manifest, "agent runner completed", "result_chars", len(summary))
			persistTerminal("completed", &summary, nil)
		}
	}()

	return &output, nil
}

// agentBadgerPath returns the per-agent Badger KV/session directory under the
// agent workspace. Keeping each lane on a unique Badger directory prevents file
// lock conflicts when multiple team-agent processes or worktrees run in
// parallel.
func agentBadgerPath(workspaceDir, agentName, agentID string) string {
	workspaceDir = strings.TrimSpace(workspaceDir)
	if workspaceDir == "" {
		workspaceDir = "."
	}
	if abs, err := filepath.Abs(workspaceDir); err == nil {
		workspaceDir = abs
	}
	slug := slugifyAgentName(agentName)
	if slug == "" {
		slug = slugifyAgentName(agentID)
	}
	if slug == "" {
		slug = "agent"
	}
	// Append a short unique suffix so repeated lanes with the same display name do
	// not share a Badger directory. The layout remains:
	//   .tastecode/agents/<agent>/badger-kv
	shortID := strings.TrimSpace(agentID)
	if len(shortID) > 12 {
		shortID = shortID[len(shortID)-12:]
	}
	if shortID != "" && !strings.Contains(slug, shortID) {
		slug = slug + "-" + slugifyAgentName(shortID)
	}
	return filepath.Join(workspaceDir, ".tastecode", "agents", slug, "badger-kv")
}

// normalizeOptionalString implements the normalize optional string operation.
func normalizeOptionalString(value *string) *string {
	if value == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*value)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

// agentInputString implements the agent input string operation.
func agentInputString(value *string) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(*value)
}

// normalizeAgentBaseURL implements the normalize agent base url operation.
func normalizeAgentBaseURL(input AgentInput) *string {
	if normalized := normalizeOptionalString(input.BaseURL); normalized != nil {
		return normalized
	}
	return normalizeOptionalString(input.BaseURLCamel)
}

// normalizeAgentMergePolicy implements the normalize agent merge policy operation.
func normalizeAgentMergePolicy(input AgentInput) *string {
	value := normalizeOptionalString(input.MergePolicy)
	if value == nil {
		value = normalizeOptionalString(input.MergePolicyCamel)
	}
	if value == nil {
		return nil
	}
	normalized := strings.ToLower(strings.TrimSpace(*value))
	normalized = strings.ReplaceAll(normalized, "-", "_")
	switch normalized {
	case "none", "no_merge", "readonly", "read_only", "summary_only":
		normalized = "none"
	case "auto", "automatic":
		normalized = "auto"
	case "required", "require", "must_merge", "merge":
		normalized = "required"
	default:
		return nil
	}
	return &normalized
}

// GetAgent retrieves an agent by ID.
func (s *AgentStore) GetAgent(id string) (*AgentOutput, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out, ok := s.agents[id]
	if !ok {
		return nil, fmt.Errorf("agent %s not found", id)
	}
	return out, nil
}

// ListAgents returns all tracked agents.
func (s *AgentStore) ListAgents() []*AgentOutput {
	s.mu.RLock()
	defer s.mu.RUnlock()

	result := make([]*AgentOutput, 0, len(s.agents))
	for _, a := range s.agents {
		result = append(result, a)
	}
	return result
}

// DeleteAgent removes an agent from the store.
func (s *AgentStore) DeleteAgent(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.agents[id]; !ok {
		return fmt.Errorf("agent %s not found", id)
	}
	delete(s.agents, id)
	return nil
}

// runAgentJob executes the agent work in a goroutine.
func runAgentStore(_ *AgentStore, job *AgentJob) error {
	_ = job.SystemPrompt // In a full implementation, this would build a ConversationRuntime and call RunTurn.
	_ = job.AllowedTools // The allowed tools restrict which tool handlers the subagent can invoke.
	// For now, we simulate agent execution by acknowledging the prompt.
	return nil
}

// runAgentJob is the entry point for an agent goroutine. It calls runAgentStore and handles panics.
func runAgentJob(s *AgentStore, job *AgentJob) (err error) {
	defer func() {
		if r := recover(); r != nil {
			errMsg := fmt.Sprintf("sub-agent panicked: %v", r)
			agentLaneLog(&job.Manifest, "agent runner panicked", "panic", fmt.Sprintf("%v", r))
			persistAgentTerminalStatus(&job.Manifest, "failed", nil, &errMsg)
			err = fmt.Errorf("%s", errMsg)
		}
	}()

	err = currentAgentJobRunner()(s, job)
	if err != nil {
		agentLaneLog(&job.Manifest, "agent runner returned error", "error", err.Error())
	}
	return err
}

// AgentRegistry provides global access to agent operations.
type AgentRegistry struct {
	store *AgentStore
}

// NewAgentRegistry creates a new AgentRegistry with the given store directory.
func NewAgentRegistry(storeDir string) *AgentRegistry {
	dir := strings.TrimSpace(storeDir)
	if dir == "" {
		var err error
		dir, err = agentStoreDir()
		if err != nil {
			return &AgentRegistry{store: NewAgentStore(storeDir)}
		}
	}
	return &AgentRegistry{store: NewAgentStore(dir)}
}

// ExecuteAgent is a package-level convenience function that creates a default AgentRegistry
// and executes the given agent input.
func ExecuteAgent(input AgentInput) (*AgentOutput, error) {
	reg := NewAgentRegistry("")
	return reg.Execute(input)
}

// Execute runs an agent and returns the manifest.
func (r *AgentRegistry) Execute(input AgentInput) (*AgentOutput, error) {
	return r.store.ExecuteAgent(input)
}

// Get retrieves an agent by ID.
func (r *AgentRegistry) Get(id string) (*AgentOutput, error) {
	return r.store.GetAgent(id)
}

// List returns all tracked agents.
func (r *AgentRegistry) List() []*AgentOutput {
	return r.store.ListAgents()
}

// Delete removes an agent from tracking.
func (r *AgentRegistry) Delete(id string) error {
	return r.store.DeleteAgent(id)
}
