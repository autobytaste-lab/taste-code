// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// PythonDependencyIssue describes a missing Python module and the package(s)
// that can satisfy it in a workspace-local sandbox environment.
type PythonDependencyIssue struct {
	ModuleName     string   `json:"module_name"`
	SuggestedPip   []string `json:"suggested_pip"`
	Reason         string   `json:"reason"`
	Confidence     string   `json:"confidence"`
	OriginalStderr string   `json:"original_stderr,omitempty"`
}

// PythonSandboxPlan describes the isolated environment and install command that
// will be used for an approved dependency recovery attempt.
type PythonSandboxPlan struct {
	EnvDir         string   `json:"env_dir"`
	PythonPath     string   `json:"python_path"`
	Packages       []string `json:"packages"`
	CommandPreview string   `json:"command_preview"`
}

type pythonSandboxMetadata struct {
	CreatedAt  string            `json:"created_at"`
	LastUsedAt string            `json:"last_used_at"`
	Packages   map[string]string `json:"packages"`
}

var (
	pythonMissingModulePatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?m)ModuleNotFoundError:\s+No module named ['\"]([^'\"]+)['\"]`),
		regexp.MustCompile(`(?m)ImportError:\s+No module named ['\"]?([A-Za-z0-9_.-]+)['\"]?`),
	}
	pythonPackageNamePattern   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*([<>=!~]=?.*)?$`)
	pythonSandboxCommandRunner = runPythonSandboxCommand
)

var pythonModulePackageHints = map[string]struct {
	Packages []string
	Reason   string
}{
	"Quartz": {
		Packages: []string{"pyobjc-framework-Quartz"},
		Reason:   "Quartz is provided by PyObjC's pyobjc-framework-Quartz package on macOS.",
	},
	"AppKit": {
		Packages: []string{"pyobjc-framework-Cocoa"},
		Reason:   "AppKit is provided by PyObjC's pyobjc-framework-Cocoa package on macOS.",
	},
	"Foundation": {
		Packages: []string{"pyobjc-framework-Cocoa"},
		Reason:   "Foundation is provided by PyObjC's pyobjc-framework-Cocoa package on macOS.",
	},
	"PIL": {
		Packages: []string{"Pillow"},
		Reason:   "The PIL import is provided by the Pillow package.",
	},
	"cv2": {
		Packages: []string{"opencv-python"},
		Reason:   "The cv2 import is provided by the opencv-python package.",
	},
	"yaml": {
		Packages: []string{"PyYAML"},
		Reason:   "The yaml import is provided by the PyYAML package.",
	},
	"bs4": {
		Packages: []string{"beautifulsoup4"},
		Reason:   "The bs4 import is provided by the beautifulsoup4 package.",
	},
	"sklearn": {
		Packages: []string{"scikit-learn"},
		Reason:   "The sklearn import is provided by the scikit-learn package.",
	},
}

// detectPythonDependencyIssue implements the detect python dependency issue operation.
func detectPythonDependencyIssue(stderr string) *PythonDependencyIssue {
	stderr = strings.TrimSpace(stderr)
	if stderr == "" {
		return nil
	}
	for _, pattern := range pythonMissingModulePatterns {
		matches := pattern.FindStringSubmatch(stderr)
		if len(matches) < 2 {
			continue
		}
		module := strings.TrimSpace(matches[1])
		if module == "" {
			continue
		}
		rootModule := strings.Split(module, ".")[0]
		issue := pythonDependencyIssueForModule(rootModule)
		issue.OriginalStderr = stderr
		return issue
	}
	return nil
}

// pythonDependencyIssueForModule implements the python dependency issue for module operation.
func pythonDependencyIssueForModule(module string) *PythonDependencyIssue {
	module = strings.TrimSpace(module)
	if hint, ok := pythonModulePackageHints[module]; ok {
		return &PythonDependencyIssue{
			ModuleName:   module,
			SuggestedPip: append([]string(nil), hint.Packages...),
			Reason:       hint.Reason,
			Confidence:   "high",
		}
	}
	return &PythonDependencyIssue{
		ModuleName:   module,
		SuggestedPip: []string{module},
		Reason:       "No built-in package mapping is known; using the missing module name as the pip package candidate.",
		Confidence:   "low",
	}
}

// buildPythonSandboxPlan implements the build python sandbox plan operation.
func buildPythonSandboxPlan(workspaceRoot, envName string, packages []string) (*PythonSandboxPlan, error) {
	workspaceRoot = strings.TrimSpace(workspaceRoot)
	if workspaceRoot == "" {
		var err error
		workspaceRoot, err = os.Getwd()
		if err != nil {
			return nil, fmt.Errorf("resolve workspace root: %w", err)
		}
	}
	envName = strings.TrimSpace(envName)
	if envName == "" {
		envName = "runtime-tools"
	}
	if strings.Contains(envName, "/") || strings.Contains(envName, "\\") || envName == "." || envName == ".." {
		return nil, fmt.Errorf("invalid python sandbox name %q", envName)
	}
	packages = uniqueNonEmptyStrings(packages)
	if len(packages) == 0 {
		return nil, fmt.Errorf("no python packages requested")
	}
	if len(packages) > 5 {
		return nil, fmt.Errorf("python dependency recovery supports at most 5 packages per approval")
	}
	for _, pkg := range packages {
		if !isSafePythonPackageSpec(pkg) {
			return nil, fmt.Errorf("unsafe python package spec %q", pkg)
		}
	}
	envDir := filepath.Join(workspaceRoot, ".tastecode", "python-envs", envName)
	pythonPath := filepath.Join(envDir, "bin", "python")
	preview := fmt.Sprintf("python3 -m venv %s\n%s -m pip install --upgrade pip\n%s -m pip install %s",
		shellQuote(envDir), shellQuote(pythonPath), shellQuote(pythonPath), strings.Join(packages, " "))
	return &PythonSandboxPlan{
		EnvDir:         envDir,
		PythonPath:     pythonPath,
		Packages:       packages,
		CommandPreview: preview,
	}, nil
}

// ensurePythonSandboxPackages implements the ensure python sandbox packages operation.
func ensurePythonSandboxPackages(ctx context.Context, plan *PythonSandboxPlan) (string, error) {
	if plan == nil {
		return "", fmt.Errorf("nil python sandbox plan")
	}
	basePython := detectFirstCommand([]string{"python3", "python"})
	if basePython == "" {
		return "", fmt.Errorf("python runtime not found")
	}
	installCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()

	var combined strings.Builder
	if _, err := os.Stat(plan.PythonPath); err != nil {
		out, err := pythonSandboxCommandRunner(installCtx, basePython, []string{"-m", "venv", plan.EnvDir})
		combined.WriteString(out)
		if err != nil {
			return combined.String(), fmt.Errorf("create python sandbox: %w", err)
		}
	}
	out, err := pythonSandboxCommandRunner(installCtx, plan.PythonPath, []string{"-m", "pip", "install", "--upgrade", "pip"})
	combined.WriteString(out)
	if err != nil {
		return combined.String(), fmt.Errorf("upgrade sandbox pip: %w", err)
	}
	installArgs := append([]string{"-m", "pip", "install"}, plan.Packages...)
	out, err = pythonSandboxCommandRunner(installCtx, plan.PythonPath, installArgs)
	combined.WriteString(out)
	if err != nil {
		return combined.String(), fmt.Errorf("install python packages: %w", err)
	}
	if err := writePythonSandboxMetadata(plan); err != nil {
		combined.WriteString("\nmetadata warning: " + err.Error())
	}
	return combined.String(), nil
}

// runPythonSandboxCommand implements the run python sandbox command operation.
func runPythonSandboxCommand(ctx context.Context, program string, args []string) (string, error) {
	cmd := exec.CommandContext(ctx, program, args...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// writePythonSandboxMetadata implements the write python sandbox metadata operation.
func writePythonSandboxMetadata(plan *PythonSandboxPlan) error {
	if plan == nil {
		return nil
	}
	now := time.Now().UTC().Format(time.RFC3339)
	metaPath := filepath.Join(plan.EnvDir, "tastecode-env.json")
	meta := pythonSandboxMetadata{
		CreatedAt:  now,
		LastUsedAt: now,
		Packages:   map[string]string{},
	}
	if data, err := os.ReadFile(metaPath); err == nil {
		_ = json.Unmarshal(data, &meta)
		if meta.CreatedAt == "" {
			meta.CreatedAt = now
		}
		if meta.Packages == nil {
			meta.Packages = map[string]string{}
		}
	}
	meta.LastUsedAt = now
	for _, pkg := range plan.Packages {
		meta.Packages[pkg] = "installed"
	}
	data, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(metaPath, data, 0o644)
}

// isSafePythonPackageSpec implements the is safe python package spec operation.
func isSafePythonPackageSpec(pkg string) bool {
	pkg = strings.TrimSpace(pkg)
	if pkg == "" || strings.ContainsAny(pkg, " ;|&`$\\/\n\r\t") {
		return false
	}
	return pythonPackageNamePattern.MatchString(pkg)
}

// uniqueNonEmptyStrings implements the unique non empty strings operation.
func uniqueNonEmptyStrings(values []string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	sort.Strings(out)
	return out
}

// pythonDependencyApprovalPrompt implements the python dependency approval prompt operation.
func pythonDependencyApprovalPrompt(issue *PythonDependencyIssue, plan *PythonSandboxPlan) string {
	module := "unknown"
	if issue != nil && issue.ModuleName != "" {
		module = issue.ModuleName
	}
	reason := "A Python module required by this tool is missing."
	if issue != nil && issue.Reason != "" {
		reason = issue.Reason
	}
	packages := []string(nil)
	if plan != nil {
		packages = plan.Packages
	}
	return fmt.Sprintf(`Python dependency missing: %s

%s

Approve installing the following package(s) into an isolated workspace sandbox?

Packages:
  %s

Environment:
  %s

Command:
%s

This will not modify system Python. Reply yes/approve/allow to proceed.`,
		module,
		reason,
		strings.Join(packages, "\n  "),
		func() string {
			if plan == nil {
				return ""
			}
			return plan.EnvDir
		}(),
		func() string {
			if plan == nil {
				return ""
			}
			return plan.CommandPreview
		}())
}

// isAffirmativeApproval implements the is affirmative approval operation.
func isAffirmativeApproval(response string) bool {
	response = strings.TrimSpace(strings.ToLower(response))
	if response == "" {
		return false
	}
	switch response {
	case "y", "yes", "approve", "approved", "allow", "allowed", "ok", "okay", "proceed", "confirm", "confirmed":
		return true
	default:
		return strings.Contains(response, "\"yes\"") || strings.Contains(response, "\"approve\"") || strings.Contains(response, "\"allow\"")
	}
}
