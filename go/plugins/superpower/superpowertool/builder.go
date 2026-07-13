// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package AutoByTastetool

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

var builderActions = map[string]bool{
	"plugin_mcp_analyze_repo":    true,
	"plugin_mcp_generate_bundle": true,
	"plugin_mcp_acceptance":      true,
	"plugin_mcp_build":           true,
	"plugin_mcp_status":          true,
}

type Builder struct {
	Workspace string
}

type layerReport struct {
	State    string   `json:"state"`
	Checks   []string `json:"checks"`
	Errors   []string `json:"errors"`
	Recovery []string `json:"recovery"`
}

func (r Runner) handleBuilder(action string, req Request) response {
	builder := Builder{Workspace: r.Workspace}
	result, err := builder.Handle(action, req)
	if err != nil {
		return response{"ok": false, "error": err.Error()}
	}
	return response{"ok": true, "builder": result}
}

func (b Builder) Handle(action string, req Request) (map[string]any, error) {
	switch action {
	case "plugin_mcp_status":
		return b.status(), nil
	case "plugin_mcp_analyze_repo":
		return b.analyzeRepo(req)
	case "plugin_mcp_generate_bundle":
		return b.generateBundle(req)
	case "plugin_mcp_acceptance":
		return b.acceptance(req)
	case "plugin_mcp_build":
		return b.build(req)
	default:
		return nil, fmt.Errorf("unknown Plugin MCP Builder action: %s", action)
	}
}

func (b Builder) root() string {
	workspace := strings.TrimSpace(b.Workspace)
	if workspace == "" {
		workspace = mustGetwd()
	}
	return filepath.Join(workspace, ".tastecode", "plugin-mcp-builder")
}

func (b Builder) ensureDirs() error {
	for _, child := range []string{"runs", "repos", "generated"} {
		if err := os.MkdirAll(filepath.Join(b.root(), child), 0o755); err != nil {
			return err
		}
	}
	return nil
}

func (b Builder) status() map[string]any {
	_ = b.ensureDirs()
	return map[string]any{
		"state":   "ready",
		"root":    b.root(),
		"runs":    b.recentRuns(),
		"actions": []string{"plugin_mcp_analyze_repo", "plugin_mcp_generate_bundle", "plugin_mcp_acceptance", "plugin_mcp_build", "plugin_mcp_status"},
	}
}

func (b Builder) recentRuns() []map[string]any {
	runsDir := filepath.Join(b.root(), "runs")
	entries, err := os.ReadDir(runsDir)
	if err != nil {
		return nil
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() > entries[j].Name() })
	var runs []map[string]any
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		path := filepath.Join(runsDir, entry.Name(), "summary.json")
		payload, err := readJSONMap(path)
		if err != nil {
			continue
		}
		runs = append(runs, payload)
		if len(runs) >= 20 {
			break
		}
	}
	return runs
}

func (b Builder) analyzeRepo(req Request) (map[string]any, error) {
	repoURL := strings.TrimSpace(req.RepoURL)
	if repoURL == "" {
		return nil, fmt.Errorf("repo_url is required")
	}
	if !supportedRepoURL(repoURL) {
		return nil, fmt.Errorf("unsupported repository URL; use https://github.com/owner/repo or a file:// fixture repo")
	}
	if err := b.ensureDirs(); err != nil {
		return nil, err
	}
	clonePath, commitSHA, err := b.cloneOrUpdate(repoURL)
	if err != nil {
		return nil, fmt.Errorf("clone failed: %w", err)
	}
	runID := strings.TrimSpace(req.RunID)
	if runID == "" {
		runID = fmt.Sprintf("run-%d-%s", time.Now().UnixMilli(), shortHash(repoURL, 8))
	}
	analysis := b.analyzeSourceTree(clonePath)
	analysis["run_id"] = runID
	analysis["repo_url"] = repoURL
	analysis["commit_sha"] = commitSHA
	analysis["clone_path"] = clonePath
	analysis["analysis_timestamp"] = time.Now().Unix()
	analysisPath := filepath.Join(b.root(), "runs", runID, "analysis.json")
	if err := writeJSONFile(analysisPath, analysis); err != nil {
		return nil, err
	}
	return map[string]any{"analysis": analysis, "analysis_path": analysisPath, "run_id": runID}, nil
}

func (b Builder) generateBundle(req Request) (map[string]any, error) {
	analysisPath := strings.TrimSpace(req.AnalysisPath)
	if analysisPath == "" {
		return nil, fmt.Errorf("analysis_path is required")
	}
	analysis, err := readJSONMap(analysisPath)
	if err != nil {
		return nil, fmt.Errorf("could not read analysis_path: %w", err)
	}
	return b.generateBundleFromAnalysis(analysis, req.OutputDir)
}

func (b Builder) build(req Request) (map[string]any, error) {
	analyzed, err := b.analyzeRepo(req)
	if err != nil {
		return nil, err
	}
	analysis := analyzed["analysis"].(map[string]any)
	runID := analyzed["run_id"].(string)
	analysisPath := analyzed["analysis_path"].(string)
	strategy, _ := analysis["strategy"].(string)
	if strategy == "native_mcp" && !req.Bundle {
		summary, err := b.providerReportSummary(runID, analysis, analysisPath, req.Live)
		if err != nil {
			return nil, err
		}
		return summary, nil
	}
	summary, err := b.pluginBundleSummary(runID, analysis, analysisPath, req)
	if err != nil {
		return nil, err
	}
	return summary, nil
}

func (b Builder) acceptance(req Request) (map[string]any, error) {
	pluginPath := strings.TrimSpace(req.PluginPath)
	if pluginPath == "" {
		return nil, fmt.Errorf("plugin_path is required")
	}
	abs, err := filepath.Abs(pluginPath)
	if err != nil {
		return nil, err
	}
	runID := strings.TrimSpace(req.RunID)
	if runID == "" {
		runID = fmt.Sprintf("accept-%d", time.Now().UnixMilli())
	}
	manifest := map[string]any{}
	manifestPath := filepath.Join(abs, "plugin.json")
	if _, err := os.Stat(manifestPath); err == nil {
		manifest, _ = readJSONMap(manifestPath)
	}
	report := map[string]any{
		"run_id":      runID,
		"plugin_path": abs,
		"layers": map[string]any{
			"static":            b.staticAcceptance(abs),
			"raw_protocol":      b.rawProtocolAcceptance(abs, manifest, req.Live),
			"tastecode_runtime": layer("skipped", nil, nil, []string{"Run TasteCode runtime acceptance from a live app session in a later workflow."}),
		},
	}
	report["state"] = stateFromLayers(report["layers"].(map[string]any))
	redacted := redactAny(report).(map[string]any)
	acceptancePath := filepath.Join(b.root(), "runs", runID, "acceptance.json")
	if err := writeJSONFile(acceptancePath, redacted); err != nil {
		return nil, err
	}
	return map[string]any{"acceptance": redacted, "acceptance_path": acceptancePath, "run_id": runID}, nil
}

func (b Builder) cloneOrUpdate(repoURL string) (string, string, error) {
	dest := filepath.Join(b.root(), "repos", safeID(repoURL))
	if st, err := os.Stat(dest); err == nil && st.IsDir() {
		if _, err := os.Stat(filepath.Join(dest, ".git")); err == nil {
			if err := runGit(dest, "fetch", "--all", "--prune"); err != nil {
				return "", "", err
			}
		} else if strings.HasPrefix(repoURL, "file://") {
			if err := os.RemoveAll(dest); err != nil {
				return "", "", err
			}
			if err := copyDir(strings.TrimPrefix(repoURL, "file://"), dest); err != nil {
				return "", "", err
			}
		} else {
			if err := os.RemoveAll(dest); err != nil {
				return "", "", err
			}
			if err := runGit("", "clone", "--", repoURL, dest); err != nil {
				return "", "", err
			}
		}
	} else if strings.HasPrefix(repoURL, "file://") {
		if err := copyDir(strings.TrimPrefix(repoURL, "file://"), dest); err != nil {
			return "", "", err
		}
	} else if err := runGit("", "clone", "--", repoURL, dest); err != nil {
		return "", "", err
	}
	sha := shortHash(repoURL+time.Now().String(), 12)
	if _, err := os.Stat(filepath.Join(dest, ".git")); err == nil {
		out, err := runGitOutput(dest, "rev-parse", "HEAD")
		if err != nil {
			return "", "", err
		}
		sha = strings.TrimSpace(out)
	}
	return dest, sha, nil
}

func (b Builder) analyzeSourceTree(root string) map[string]any {
	runtime := detectRuntime(root)
	files := iterSourceFiles(root)
	mcpScore, wrapperScore := 0, 0
	var evidence []map[string]string
	secrets := map[string]map[string]string{}
	secretRE := regexp.MustCompile(`\b[A-Z][A-Z0-9_]*(?:TOKEN|KEY|SECRET|API_KEY)\b`)
	for _, path := range files {
		text := readLimited(path, 12000)
		lower := strings.ToLower(text)
		snippet := filepath.Base(path)
		if lines := strings.Split(text, "\n"); len(lines) > 0 && strings.TrimSpace(lines[0]) != "" {
			snippet = strings.TrimSpace(lines[0])
		}
		if containsAny(lower, []string{"@modelcontextprotocol", "fastmcp", "tools/list", "mcp.server", "json-rpc"}) {
			mcpScore += 2
			evidence = append(evidence, evidenceItem(root, path, "mcp_signal", snippet))
		}
		if containsAny(lower, []string{"cli", "command line", "api", "endpoint", "http", "client"}) {
			wrapperScore++
			evidence = append(evidence, evidenceItem(root, path, "wrapper_signal", snippet))
		}
		for _, match := range secretRE.FindAllString(text, -1) {
			secrets[match] = map[string]string{"name": match, "prompt": match}
		}
	}
	strategy, confidence := "unsupported", "low"
	var command []string
	if mcpScore >= 2 {
		strategy, confidence = "native_mcp", "high"
		command = recommendedCommand(root, runtime, true)
	} else if wrapperScore >= 1 && runtime != "unknown" {
		strategy, confidence = "wrapper_candidate", "high"
		command = recommendedCommand(root, runtime, false)
	}
	smoke := []map[string]any{}
	if strategy == "native_mcp" {
		smoke = append(smoke, map[string]any{"name": "list-tools", "tool": "__list_tools", "input": map[string]any{}})
	}
	secretNames := make([]string, 0, len(secrets))
	for name := range secrets {
		secretNames = append(secretNames, name)
	}
	sort.Strings(secretNames)
	var requiredSecrets []map[string]string
	for _, name := range secretNames {
		requiredSecrets = append(requiredSecrets, secrets[name])
	}
	if len(evidence) > 20 {
		evidence = evidence[:20]
	}
	return map[string]any{
		"strategy":                strategy,
		"confidence":              confidence,
		"detected_runtime":        runtime,
		"evidence":                evidence,
		"recommended_command":     command,
		"required_secrets":        requiredSecrets,
		"recommended_smoke_tests": smoke,
	}
}

func (b Builder) generateBundleFromAnalysis(analysis map[string]any, outputDir string) (map[string]any, error) {
	if stringField(analysis, "confidence") == "low" {
		return nil, fmt.Errorf("low confidence analysis cannot generate a plugin bundle")
	}
	strategy := stringField(analysis, "strategy")
	if strategy != "native_mcp" && strategy != "wrapper_candidate" {
		return nil, fmt.Errorf("unsupported strategy for generation: %s", strategy)
	}
	pluginName := pluginNameFromAnalysis(analysis)
	base := filepath.Join(b.root(), "generated")
	if strings.TrimSpace(outputDir) != "" {
		abs, err := filepath.Abs(outputDir)
		if err != nil {
			return nil, err
		}
		base = abs
	}
	pluginDir := filepath.Join(base, pluginName)
	toolsDir := filepath.Join(pluginDir, "tools")
	if err := os.MkdirAll(toolsDir, 0o755); err != nil {
		return nil, err
	}
	driverName := strings.ReplaceAll(pluginName, "-", "_") + "-tool.sh"
	manifest := map[string]any{
		"name":           pluginName,
		"version":        "0.1.0",
		"description":    fmt.Sprintf("Generated Plugin MCP setup/status wrapper for %s; MCP-provided tools come from declared mcpServers.", stringField(analysis, "repo_url")),
		"defaultEnabled": true,
		"permissions":    []string{"read", "write"},
		"tools": []map[string]any{{
			"name":        pluginName,
			"description": "Local setup/status helper; the external MCP server provides the actual MCP tools declared in mcpServers.",
			"inputSchema": map[string]any{
				"type":                 "object",
				"additionalProperties": false,
				"properties": map[string]any{
					"action": map[string]any{
						"type": "string",
						"enum": []string{"status", "mcp_setup", "verify"},
					},
				},
			},
			"command":            "./tools/" + driverName,
			"requiredPermission": "workspace-write",
		}},
		"mcpServers": map[string]any{},
	}
	if strategy == "native_mcp" {
		manifest["mcpServers"].(map[string]any)[mcpServerNameForAnalysis(analysis)] = mcpServerConfigForAnalysis(analysis)
	} else {
		manifest["description"] = manifest["description"].(string) + " (wrapper candidate draft)"
	}
	if err := writeJSONFile(filepath.Join(pluginDir, "plugin.json"), manifest); err != nil {
		return nil, err
	}
	driver := setupDriverContent(pluginName)
	driverPath := filepath.Join(toolsDir, driverName)
	if err := os.WriteFile(driverPath, []byte(driver), 0o755); err != nil {
		return nil, err
	}
	if err := writeJSONFile(filepath.Join(pluginDir, "builder-analysis.json"), analysis); err != nil {
		return nil, err
	}
	return map[string]any{"plugin_path": pluginDir, "plugin_name": pluginName, "state": "generated"}, nil
}

func (b Builder) pluginBundleSummary(runID string, analysis map[string]any, analysisPath string, req Request) (map[string]any, error) {
	generated, err := b.generateBundleFromAnalysis(analysis, req.OutputDir)
	if err != nil {
		return b.failedSummary(runID, analysis, analysisPath, err.Error())
	}
	accepted, err := b.acceptance(Request{PluginPath: generated["plugin_path"].(string), RunID: runID, Live: req.Live})
	if err != nil {
		return nil, err
	}
	acceptance := accepted["acceptance"].(map[string]any)
	state := stringField(acceptance, "state")
	artifactRole := "tastecode_setup_wrapper"
	if stringField(analysis, "strategy") != "native_mcp" {
		artifactRole = "tastecode_wrapper_candidate"
	}
	nextSteps := []string{}
	layers := acceptance["layers"].(map[string]any)
	if layerState(layers, "raw_protocol") == "skipped" {
		nextSteps = append(nextSteps, "Run with live=true after dependencies and secrets are available to verify raw MCP protocol behavior.")
	}
	if layerState(layers, "tastecode_runtime") == "skipped" {
		nextSteps = append(nextSteps, "Run TasteCode runtime acceptance from a live app session before declaring end-to-end readiness.")
	}
	summary := map[string]any{"run_id": runID, "state": state, "strategy": stringField(analysis, "strategy"), "artifact_role": artifactRole, "plugin_path": generated["plugin_path"], "analysis_path": analysisPath, "acceptance_path": accepted["acceptance_path"], "next_steps": nextSteps}
	if err := writeJSONFile(filepath.Join(b.root(), "runs", runID, "summary.json"), summary); err != nil {
		return nil, err
	}
	return summary, nil
}

func (b Builder) providerReportSummary(runID string, analysis map[string]any, analysisPath string, live bool) (map[string]any, error) {
	report := b.providerReportFromAnalysis(analysis, live)
	reportPath := filepath.Join(b.root(), "runs", runID, "provider-report.json")
	guidePath := filepath.Join(b.root(), "runs", runID, "provider-guide.md")
	if err := writeJSONFile(reportPath, report); err != nil {
		return nil, err
	}
	if err := os.WriteFile(guidePath, []byte(providerGuideContent(report)), 0o644); err != nil {
		return nil, err
	}
	summary := map[string]any{"run_id": runID, "state": stringField(report, "state"), "strategy": stringField(analysis, "strategy"), "artifact_role": "mcp_provider_report", "analysis_path": analysisPath, "provider_report_path": reportPath, "provider_guide_path": guidePath, "next_steps": []string{"Register the MCP server as a provider in TasteCode using the provider guide.", "Run with live=true after dependencies and secrets are available to verify raw MCP protocol behavior.", "Use bundle=true only if you also need optional TasteCode setup/status plugin UX."}}
	if err := writeJSONFile(filepath.Join(b.root(), "runs", runID, "summary.json"), summary); err != nil {
		return nil, err
	}
	return summary, nil
}

func (b Builder) failedSummary(runID string, analysis map[string]any, analysisPath string, msg string) (map[string]any, error) {
	summary := map[string]any{"run_id": runID, "state": "failed", "strategy": stringField(analysis, "strategy"), "artifact_role": "none", "analysis_path": analysisPath, "error": msg, "next_steps": []string{"Review analysis evidence and provide a repo with native MCP or clear API/CLI wrapper signals."}}
	if err := writeJSONFile(filepath.Join(b.root(), "runs", runID, "summary.json"), summary); err != nil {
		return nil, err
	}
	return summary, nil
}

func (b Builder) providerReportFromAnalysis(analysis map[string]any, live bool) map[string]any {
	serverName := mcpServerNameForAnalysis(analysis)
	server := mcpServerConfigForAnalysis(analysis)
	report := map[string]any{
		"run_id":     stringField(analysis, "run_id"),
		"repo_url":   stringField(analysis, "repo_url"),
		"commit_sha": stringField(analysis, "commit_sha"),
		"provider":   map[string]any{"name": pluginNameFromAnalysis(analysis), "server_name": serverName, "strategy": stringField(analysis, "strategy"), "confidence": stringField(analysis, "confidence"), "discovery": discoverySnippets(analysis)},
		"mcp_server": server,
	}
	rawRecovery := []string{"Pass live=true after required dependencies and secrets are available."}
	if live {
		rawRecovery = []string{"Live provider protocol checks are not run from cloned provider reports yet."}
	}
	report["layers"] = map[string]any{"static": providerStaticAcceptance(report), "raw_protocol": layer("skipped", nil, nil, rawRecovery), "tastecode_runtime": layer("skipped", nil, nil, []string{"Register this MCP server as a provider in TasteCode and run runtime acceptance from a live app session."})}
	report["state"] = stateFromLayers(report["layers"].(map[string]any))
	return redactAny(report).(map[string]any)
}

func (b Builder) staticAcceptance(pluginPath string) layerReport {
	manifestPath := filepath.Join(pluginPath, "plugin.json")
	manifest, err := readJSONMap(manifestPath)
	if err != nil {
		return layer("failed", nil, []string{"plugin.json is missing or invalid: " + err.Error()}, []string{"Generate or provide a TasteCode plugin bundle path."})
	}
	checks := []string{"plugin.json parses"}
	var errs []string
	for _, tool := range anySlice(manifest["tools"]) {
		m, _ := tool.(map[string]any)
		command := stringField(m, "command")
		if strings.HasPrefix(command, "./") {
			if _, err := os.Stat(filepath.Join(pluginPath, strings.TrimPrefix(command, "./"))); err != nil {
				errs = append(errs, "tool command does not exist: "+command)
			} else {
				checks = append(checks, "tool command exists: "+command)
			}
		}
	}
	for name, serverAny := range mapField(manifest, "mcpServers") {
		server, _ := serverAny.(map[string]any)
		if len(anySlice(server["smokeTests"])) == 0 {
			errs = append(errs, fmt.Sprintf("mcp server %s has no smokeTests", name))
		} else {
			checks = append(checks, fmt.Sprintf("mcp server %s declares smokeTests", name))
		}
		checkEmbeddedSecrets(server, &errs)
	}
	if len(errs) > 0 {
		return layer("failed", checks, errs, []string{"Remove embedded secret values and keep only secret names/prompts.", "Ensure relative commands and smokeTests are present."})
	}
	return layer("ready", checks, nil, nil)
}

func (b Builder) rawProtocolAcceptance(pluginPath string, manifest map[string]any, live bool) layerReport {
	if !live {
		return layer("skipped", nil, nil, []string{"Pass live=true after required dependencies and secrets are available."})
	}
	servers := mapField(manifest, "mcpServers")
	checks := []string{}
	errs := []string{}
	for serverName, serverAny := range servers {
		server, _ := serverAny.(map[string]any)
		if stringField(server, "transport") != "" && stringField(server, "transport") != "stdio" {
			return layer("skipped", nil, nil, []string{fmt.Sprintf("raw protocol test only supports stdio in this implementation; %s is not stdio", serverName)})
		}
		if len(mapField(server, "env")) > 0 {
			return layer("blocked", nil, nil, []string{fmt.Sprintf("Provide required secrets for %s before live raw protocol acceptance.", serverName)})
		}
		command := stringField(server, "command")
		if command == "" {
			errs = append(errs, "mcp server command is missing")
			continue
		}
		executable := command
		if strings.HasPrefix(command, "./") {
			executable = filepath.Join(pluginPath, strings.TrimPrefix(command, "./"))
		}
		args := stringSlice(server["args"])
		if err := b.rawMCPCheck(executable, args, pluginPath, stringField(server, "stdio_framing"), anySlice(server["smokeTests"])); err != nil {
			errs = append(errs, err.Error())
		} else {
			checks = append(checks, "initialize succeeded", "tools/list returned tools")
			for _, smoke := range anySlice(server["smokeTests"]) {
				smokeMap, _ := smoke.(map[string]any)
				tool := stringField(smokeMap, "tool")
				if tool != "" && tool != "__list_tools" && tool != "list_tools" {
					checks = append(checks, "smoke call succeeded: "+tool)
				}
			}
		}
	}
	if len(errs) > 0 {
		return layer("failed", checks, errs, []string{"Fix the MCP server command, framing, startup, or smoke test declaration."})
	}
	return layer("ready", checks, nil, nil)
}

func (b Builder) rawMCPCheck(executable string, args []string, cwd string, framing string, smokeTests []any) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, executable, args...)
	cmd.Dir = cwd
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return err
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	if err := writeMCPRequest(stdin, framing, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": map[string]any{}}); err != nil {
		return err
	}
	if _, err := readMCPResponse(stdout); err != nil {
		return fmt.Errorf("initialize failed: %w stderr=%s", err, stderr.String())
	}
	if err := writeMCPRequest(stdin, framing, map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized", "params": map[string]any{}}); err != nil {
		return err
	}
	if err := writeMCPRequest(stdin, framing, map[string]any{"jsonrpc": "2.0", "id": 2, "method": "tools/list", "params": map[string]any{}}); err != nil {
		return err
	}
	resp, err := readMCPResponse(stdout)
	if err != nil {
		return fmt.Errorf("tools/list failed: %w stderr=%s", err, stderr.String())
	}
	if _, ok := resp["error"]; ok {
		return fmt.Errorf("tools/list returned error: %v", resp["error"])
	}
	nextID := 3
	for _, smoke := range smokeTests {
		smokeMap, _ := smoke.(map[string]any)
		tool := stringField(smokeMap, "tool")
		if tool == "" || tool == "__list_tools" || tool == "list_tools" {
			continue
		}
		args, _ := smokeMap["input"].(map[string]any)
		if args == nil {
			args = map[string]any{}
		}
		if err := writeMCPRequest(stdin, framing, map[string]any{"jsonrpc": "2.0", "id": nextID, "method": "tools/call", "params": map[string]any{"name": tool, "arguments": args}}); err != nil {
			return err
		}
		nextID++
		callResp, err := readMCPResponse(stdout)
		if err != nil {
			return fmt.Errorf("smoke call %s failed: %w stderr=%s", tool, err, stderr.String())
		}
		if _, ok := callResp["error"]; ok {
			return fmt.Errorf("smoke call %s returned error: %v", tool, callResp["error"])
		}
	}
	return nil
}

func supportedRepoURL(raw string) bool {
	parsed, err := url.Parse(raw)
	if err != nil {
		return false
	}
	if parsed.Scheme == "file" {
		return parsed.Path != ""
	}
	if parsed.Scheme != "https" {
		return false
	}
	host := strings.ToLower(parsed.Host)
	return (host == "github.com" || host == "www.github.com") && strings.Count(parsed.Path, "/") >= 2
}

func safeID(value string) string {
	slug := regexp.MustCompile(`[^a-zA-Z0-9_.-]+`).ReplaceAllString(strings.ToLower(strings.TrimSpace(value)), "-")
	slug = strings.Trim(slug, "-.")
	if slug == "" {
		slug = "repo"
	}
	if len(slug) > 48 {
		slug = slug[:48]
	}
	return slug + "-" + shortHash(value, 12)
}

func shortHash(value string, n int) string {
	sum := sha256.Sum256([]byte(value))
	out := hex.EncodeToString(sum[:])
	if n > len(out) {
		n = len(out)
	}
	return out[:n]
}

func runGit(cwd string, args ...string) error {
	_, err := runGitOutput(cwd, args...)
	return err
}
func runGitOutput(cwd string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	if cwd != "" {
		cmd.Dir = cwd
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("%s", strings.TrimSpace(stderr.String()))
	}
	return string(out), nil
}

func copyDir(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return os.MkdirAll(dst, 0o755)
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, info.Mode())
	})
}

func detectRuntime(root string) string {
	if fileExists(filepath.Join(root, "package.json")) {
		return "node"
	}
	if fileExists(filepath.Join(root, "pyproject.toml")) || len(glob(filepath.Join(root, "*.py"))) > 0 {
		return "python"
	}
	if fileExists(filepath.Join(root, "go.mod")) {
		return "go"
	}
	if fileExists(filepath.Join(root, "Cargo.toml")) {
		return "rust"
	}
	return "unknown"
}
func glob(pattern string) []string { matches, _ := filepath.Glob(pattern); return matches }
func fileExists(path string) bool  { st, err := os.Stat(path); return err == nil && !st.IsDir() }

func iterSourceFiles(root string) []string {
	allowed := map[string]bool{".md": true, ".txt": true, ".json": true, ".toml": true, ".py": true, ".js": true, ".ts": true, ".yaml": true, ".yml": true, ".env": true, ".example": true}
	special := map[string]bool{"package.json": true, "pyproject.toml": true, "go.mod": true, "Cargo.toml": true, "Dockerfile": true, "docker-compose.yml": true}
	var files []string
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || len(files) >= 300 {
			return nil
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		if special[d.Name()] || allowed[filepath.Ext(path)] {
			files = append(files, path)
		}
		return nil
	})
	return files
}
func readLimited(path string, limit int) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	if len(data) > limit {
		data = data[:limit]
	}
	return string(data)
}
func containsAny(text string, tokens []string) bool {
	for _, token := range tokens {
		if strings.Contains(text, token) {
			return true
		}
	}
	return false
}
func evidenceItem(root, path, kind, snippet string) map[string]string {
	rel, _ := filepath.Rel(root, path)
	if len(snippet) > 240 {
		snippet = snippet[:240]
	}
	return map[string]string{"kind": kind, "path": rel, "snippet": strings.TrimSpace(snippet)}
}

func recommendedCommand(root, runtime string, native bool) []string {
	switch runtime {
	case "node":
		if native && fileExists(filepath.Join(root, "server.js")) {
			return []string{"node", "server.js"}
		}
		if strings.Contains(readLimited(filepath.Join(root, "package.json"), 12000), `"start"`) {
			return []string{"npm", "start"}
		}
		if fileExists(filepath.Join(root, "server.js")) {
			return []string{"node", "server.js"}
		}
		return []string{"npm", "run", "start"}
	case "python":
		if native {
			for _, c := range []string{"server.py", "main.py", "mcp_server.py"} {
				if fileExists(filepath.Join(root, c)) {
					return []string{"python3", c}
				}
			}
		}
		return []string{"python3", "-m", "pip", "install", "-e", "."}
	case "go":
		return []string{"go", "run", "."}
	}
	return []string{}
}

func pluginNameFromAnalysis(analysis map[string]any) string {
	name := filepath.Base(stringField(analysis, "clone_path"))
	if parsed, err := url.Parse(stringField(analysis, "repo_url")); err == nil && parsed.Path != "" {
		name = strings.TrimSuffix(filepath.Base(parsed.Path), ".git")
	}
	name = regexp.MustCompile(`[^a-z0-9-]+`).ReplaceAllString(strings.ReplaceAll(strings.ToLower(name), "_", "-"), "-")
	name = strings.Trim(name, "-")
	if name == "" {
		return "plugin-mcp"
	}
	return name
}
func mcpServerNameForAnalysis(a map[string]any) string { return pluginNameFromAnalysis(a) + "-mcp" }
func serverCommandForAnalysis(a map[string]any) (string, []string) {
	cmd := stringSlice(a["recommended_command"])
	if len(cmd) == 0 {
		return "", nil
	}
	return cmd[0], cmd[1:]
}
func mcpServerConfigForAnalysis(a map[string]any) map[string]any {
	cmd, args := serverCommandForAnalysis(a)
	smoke := anySlice(a["recommended_smoke_tests"])
	if len(smoke) == 0 {
		smoke = []any{map[string]any{"name": "list-tools", "tool": "__list_tools", "input": map[string]any{}, "expect": map[string]any{"success": true, "nonEmpty": true}}}
	}
	return map[string]any{"transport": "stdio", "command": cmd, "args": args, "smokeTests": smoke}
}
func setupDriverContent(pluginName string) string {
	quoted, _ := json.Marshal(pluginName)
	return fmt.Sprintf(`#!/usr/bin/env sh
set -eu

cat <<'JSON'
{
  "ok": true,
  "plugin": %s,
  "message": "Generated Plugin MCP bundle. This local helper only reports setup/status; MCP-provided tools are exposed by the declared mcpServers."
}
JSON
`, string(quoted))
}

func layer(state string, checks, errs, recovery []string) layerReport {
	if checks == nil {
		checks = []string{}
	}
	if errs == nil {
		errs = []string{}
	}
	if recovery == nil {
		recovery = []string{}
	}
	return layerReport{state, checks, errs, recovery}
}
func stateFromLayers(layers map[string]any) string {
	state := "ready"
	for _, v := range layers {
		var s string
		switch x := v.(type) {
		case layerReport:
			s = x.State
		case map[string]any:
			s = stringField(x, "state")
		}
		if s == "failed" {
			return "failed"
		}
		if s == "blocked" {
			state = "blocked"
		} else if (s == "degraded" || s == "skipped") && state == "ready" {
			state = "degraded"
		}
	}
	return state
}
func layerState(layers map[string]any, name string) string {
	if l, ok := layers[name].(layerReport); ok {
		return l.State
	}
	if m, ok := layers[name].(map[string]any); ok {
		return stringField(m, "state")
	}
	return ""
}

func providerStaticAcceptance(report map[string]any) layerReport {
	server := mapField(report, "mcp_server")
	checks := []string{}
	errs := []string{}
	if mapField(report, "provider")["strategy"] != "native_mcp" {
		errs = append(errs, "provider report is only valid for native_mcp strategy")
	} else {
		checks = append(checks, "provider strategy is native_mcp")
	}
	if stringField(server, "transport") == "" {
		errs = append(errs, "mcp server transport is missing")
	} else {
		checks = append(checks, "mcp server transport is declared")
	}
	if stringField(server, "command") == "" {
		errs = append(errs, "mcp server command is missing")
	} else {
		checks = append(checks, "mcp server command is declared")
	}
	if len(anySlice(server["smokeTests"])) == 0 {
		errs = append(errs, "mcp server smokeTests are missing")
	} else {
		checks = append(checks, "mcp server smokeTests are declared")
	}
	checkEmbeddedSecrets(server, &errs)
	if len(errs) > 0 {
		return layer("blocked", checks, errs, []string{"Fix the provider report command, transport, smoke tests, or secret specs."})
	}
	return layer("ready", checks, nil, nil)
}
func checkEmbeddedSecrets(server map[string]any, errs *[]string) {
	for _, scope := range []string{"env", "headers"} {
		for key, specAny := range mapField(server, scope) {
			spec := mapField(map[string]any{"x": specAny}, "x")
			if truthy(spec["secret"]) && stringField(spec, "value") != "" {
				*errs = append(*errs, fmt.Sprintf("embedded secret value for %s.%s", scope, key))
			}
		}
	}
}
func providerGuideContent(report map[string]any) string {
	provider := mapField(report, "provider")
	server := mapField(report, "mcp_server")
	cfg, _ := json.MarshalIndent(map[string]any{stringField(provider, "server_name"): server}, "", "  ")
	return fmt.Sprintf("# MCP Provider Report: %s\n\nThis repository already appears to expose a native MCP server. Treat the server as the tool provider.\n\n## Suggested MCP server configuration\n\n```json\n%s\n```\n\n## Acceptance\n\nState: `%s`\n", stringField(provider, "name"), string(cfg), stringField(report, "state"))
}
func discoverySnippets(a map[string]any) []string {
	var out []string
	for _, e := range anySlice(a["evidence"]) {
		if m, ok := e.(map[string]any); ok {
			out = append(out, stringField(m, "snippet"))
		} else if m, ok := e.(map[string]string); ok {
			out = append(out, m["snippet"])
		}
	}
	return out
}

func redactAny(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := map[string]any{}
		for k, val := range x {
			lk := strings.ToLower(k)
			if lk == "value" || lk == "token" || lk == "secret" || lk == "authorization" {
				out[k] = "[REDACTED]"
			} else {
				out[k] = redactAny(val)
			}
		}
		return out
	case []any:
		for i, val := range x {
			x[i] = redactAny(val)
		}
		return x
	case string:
		return regexp.MustCompile(`(?:sk|ghp|pat|tok|key|secret)[-_][A-Za-z0-9_-]{8,}|[A-Za-z0-9_=-]{24,}`).ReplaceAllString(x, "[REDACTED]")
	default:
		return v
	}
}

func writeMCPRequest(w io.Writer, framing string, payload map[string]any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	if framing == "line" {
		_, err = w.Write(append(body, '\n'))
		return err
	}
	_, err = w.Write(append([]byte(fmt.Sprintf("Content-Length: %d\r\n\r\n", len(body))), body...))
	return err
}
func readMCPResponse(r io.Reader) (map[string]any, error) {
	br := bufio.NewReader(r)
	header, err := br.ReadString('\n')
	if err != nil {
		return nil, err
	}
	if !strings.HasPrefix(header, "Content-Length:") {
		var out map[string]any
		if err := json.Unmarshal([]byte(header), &out); err != nil {
			return nil, fmt.Errorf("missing Content-Length response header: %s", strings.TrimSpace(header))
		}
		return out, nil
	}
	lengthStr := strings.TrimSpace(strings.TrimPrefix(header, "Content-Length:"))
	var n int
	_, err = fmt.Sscanf(lengthStr, "%d", &n)
	if err != nil {
		return nil, err
	}
	_, _ = br.ReadString('\n')
	body := make([]byte, n)
	if _, err := io.ReadFull(br, body); err != nil {
		return nil, err
	}
	var out map[string]any
	err = json.Unmarshal(body, &out)
	return out, err
}

func readJSONMap(path string) (map[string]any, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var out map[string]any
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	return out, nil
}
func writeJSONFile(path string, payload any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}
func stringField(m map[string]any, key string) string {
	if v, ok := m[key]; ok {
		switch x := v.(type) {
		case string:
			return x
		case fmt.Stringer:
			return x.String()
		}
	}
	return ""
}
func mapField(m map[string]any, key string) map[string]any {
	if v, ok := m[key]; ok {
		if mm, ok := v.(map[string]any); ok {
			return mm
		}
	}
	return map[string]any{}
}
func anySlice(v any) []any {
	switch x := v.(type) {
	case []any:
		return x
	case []map[string]any:
		out := make([]any, len(x))
		for i := range x {
			out[i] = x[i]
		}
		return out
	}
	return nil
}
func stringSlice(v any) []string {
	switch x := v.(type) {
	case []string:
		return x
	case []any:
		out := []string{}
		for _, item := range x {
			out = append(out, fmt.Sprint(item))
		}
		return out
	}
	return nil
}
func truthy(v any) bool { b, ok := v.(bool); return ok && b }

var _ = errors.Is
