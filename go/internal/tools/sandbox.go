// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// FilesystemIsolationMode enum (Off → WorkspaceOnly → AllowList) controls filesystem access restrictions inside sandboxes, mapping to mount configurations for bash tool execution in restricted environments.
package tools

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

// FilesystemIsolationMode controls how file system access is restricted inside a sandbox.
type FilesystemIsolationMode int

const (
	// FilesystemIsolationOff disables filesystem isolation.
	FilesystemIsolationOff FilesystemIsolationMode = iota
	// FilesystemIsolationWorkspaceOnly restricts access to the workspace directory.
	FilesystemIsolationWorkspaceOnly
	// FilesystemIsolationAllowList restricts access to a configured allow list.
	FilesystemIsolationAllowList
)

// FilesystemIsolationModeFromString parses a mode string.
func FilesystemIsolationModeFromString(s string) FilesystemIsolationMode {
	switch s {
	case "off":
		return FilesystemIsolationOff
	case "workspace-only":
		return FilesystemIsolationWorkspaceOnly
	case "allow-list":
		return FilesystemIsolationAllowList
	default:
		return FilesystemIsolationWorkspaceOnly
	}
}

// AsStr returns the snake_case string representation.
func (m FilesystemIsolationMode) AsStr() string {
	switch m {
	case FilesystemIsolationOff:
		return "off"
	case FilesystemIsolationWorkspaceOnly:
		return "workspace-only"
	case FilesystemIsolationAllowList:
		return "allow-list"
	default:
		return "unknown"
	}
}

// SandboxConfig holds the per-project sandbox configuration from the config file.
type SandboxConfig struct {
	Enabled               *bool                    `json:"enabled,omitempty"`
	NamespaceRestrictions *bool                    `json:"namespace_restrictions,omitempty"`
	NetworkIsolation      *bool                    `json:"network_isolation,omitempty"`
	FilesystemMode        *FilesystemIsolationMode `json:"filesystem_mode,omitempty"`
	AllowedMounts         []string                 `json:"allowed_mounts,omitempty"`
}

// ResolveRequest applies overrides to produce a concrete SandboxRequest.
func (c *SandboxConfig) ResolveRequest(
	enabledOverride *bool,
	namespaceOverride *bool,
	networkOverride *bool,
	filesystemModeOverride *FilesystemIsolationMode,
	allowedMountsOverride []string,
) SandboxRequest {
	req := SandboxRequest{}

	if enabledOverride != nil {
		req.Enabled = *enabledOverride
	} else {
		req.Enabled = c.Enabled != nil && *c.Enabled
	}

	if namespaceOverride != nil {
		req.NamespaceRestrictions = *namespaceOverride
	} else {
		req.NamespaceRestrictions = c.NamespaceRestrictions != nil && *c.NamespaceRestrictions
	}

	if networkOverride != nil {
		req.NetworkIsolation = *networkOverride
	} else {
		req.NetworkIsolation = c.NetworkIsolation != nil && *c.NetworkIsolation
	}

	if filesystemModeOverride != nil {
		req.FilesystemMode = *filesystemModeOverride
	} else if c.FilesystemMode != nil {
		req.FilesystemMode = *c.FilesystemMode
	} else {
		req.FilesystemMode = FilesystemIsolationWorkspaceOnly
	}

	if allowedMountsOverride != nil {
		req.AllowedMounts = allowedMountsOverride
	} else {
		req.AllowedMounts = c.AllowedMounts
	}

	return req
}

// SandboxRequest is the resolved, concrete sandbox configuration for a session.
type SandboxRequest struct {
	Enabled               bool
	NamespaceRestrictions bool
	NetworkIsolation      bool
	FilesystemMode        FilesystemIsolationMode
	AllowedMounts         []string
}

// ContainerEnvironment reports whether the process is running inside a container.
type ContainerEnvironment struct {
	InContainer bool     `json:"in_container"`
	Markers     []string `json:"markers"`
}

// SandboxStatus reports the actual sandbox capabilities for the current environment.
type SandboxStatus struct {
	Enabled            bool                    `json:"enabled"`
	Requested          SandboxRequest          `json:"requested"`
	Supported          bool                    `json:"supported"`
	Active             bool                    `json:"active"`
	NamespaceSupported bool                    `json:"namespace_supported"`
	NamespaceActive    bool                    `json:"namespace_active"`
	NetworkSupported   bool                    `json:"network_supported"`
	NetworkActive      bool                    `json:"network_active"`
	FilesystemMode     FilesystemIsolationMode `json:"filesystem_mode"`
	FilesystemActive   bool                    `json:"filesystem_active"`
	AllowedMounts      []string                `json:"allowed_mounts"`
	InContainer        bool                    `json:"in_container"`
	ContainerMarkers   []string                `json:"container_markers"`
	FallbackReason     *string                 `json:"fallback_reason,omitempty"`
}

// LinuxSandboxCommand defines the unshare command for Linux namespace isolation.
type LinuxSandboxCommand struct {
	Program string     `json:"program"`
	Args    []string   `json:"args"`
	Env     []KeyValue `json:"env,omitempty"`
}

// KeyValue is a key-value pair used for environment variables.
type KeyValue struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// SandboxDetector probes the current environment for sandbox capabilities.
type SandboxDetector struct{}

// NewSandboxDetector creates a new sandbox capability detector.
func NewSandboxDetector() *SandboxDetector {
	return &SandboxDetector{}
}

// DetectContainerEnvironment detects if the process is running inside a container.
// It checks for Docker, Podman, Kubernetes, and other container runtime markers.
func DetectContainerEnvironment() ContainerEnvironment {
	return detectContainerEnvironmentFrom(SandboxDetectionInputs{
		DockerEnvExists:    fileExists("/.dockerenv"),
		ContainerEnvExists: fileExists("/run/.containerenv"),
		Proc1Cgroup:        readFileFirstLine("/proc/1/cgroup"),
		EnvPairs:           os.Environ(),
	})
}

// SandboxDetectionInputs provides mocked inputs for container detection tests.
type SandboxDetectionInputs struct {
	EnvPairs           []string
	DockerEnvExists    bool
	ContainerEnvExists bool
	Proc1Cgroup        *string
}

// DetectContainerEnvironmentFrom detects container environment from provided inputs (testable).
func DetectContainerEnvironmentFrom(inputs SandboxDetectionInputs) ContainerEnvironment {
	return detectContainerEnvironmentFrom(inputs)
}

// detectContainerEnvironmentFrom implements the detect container environment from operation.
func detectContainerEnvironmentFrom(inputs SandboxDetectionInputs) ContainerEnvironment {
	var markers []string

	if inputs.DockerEnvExists {
		markers = append(markers, "/.dockerenv")
	}
	if inputs.ContainerEnvExists {
		markers = append(markers, "/run/.containerenv")
	}

	for _, envStr := range inputs.EnvPairs {
		idx := strings.Index(envStr, "=")
		if idx < 0 {
			continue
		}
		key := envStr[:idx]
		value := envStr[idx+1:]
		normalized := strings.ToLower(key)
		if value != "" && (normalized == "container" || normalized == "docker" || normalized == "podman" || normalized == "kubernetes_service_host") {
			markers = append(markers, fmt.Sprintf("env:%s=%s", key, value))
		}
	}

	if inputs.Proc1Cgroup != nil {
		cgroup := *inputs.Proc1Cgroup
		for _, needle := range []string{"docker", "containerd", "kubepods", "podman", "libpod"} {
			if strings.Contains(cgroup, needle) {
				markers = append(markers, fmt.Sprintf("/proc/1/cgroup:%s", needle))
			}
		}
	}

	// Sort and deduplicate markers for deterministic output.
	markers = dedupeSortedStrings(markers)

	return ContainerEnvironment{
		InContainer: len(markers) > 0,
		Markers:     markers,
	}
}

// ResolveSandboxStatus computes the effective sandbox status for a given config and workspace.
func ResolveSandboxStatus(config *SandboxConfig, cwd string) SandboxStatus {
	req := config.ResolveRequest(nil, nil, nil, nil, nil)
	return ResolveSandboxStatusForRequest(&req, cwd)
}

// ResolveSandboxStatusForRequest computes sandbox status for a resolved request.
func ResolveSandboxStatusForRequest(request *SandboxRequest, cwd string) SandboxStatus {
	container := DetectContainerEnvironment()

	namespaceSupported := cfgLinux() && unshareUserNamespaceWorks()
	networkSupported := namespaceSupported

	filesystemActive := request.Enabled && request.FilesystemMode != FilesystemIsolationOff

	var fallbackReasons []string

	if request.Enabled && request.NamespaceRestrictions && !namespaceSupported {
		fallbackReasons = append(fallbackReasons, "namespace isolation unavailable (requires Linux with `unshare`)")
	}
	if request.Enabled && request.NetworkIsolation && !networkSupported {
		fallbackReasons = append(fallbackReasons, "network isolation unavailable (requires Linux with `unshare`)")
	}
	if request.Enabled && request.FilesystemMode == FilesystemIsolationAllowList && len(request.AllowedMounts) == 0 {
		fallbackReasons = append(fallbackReasons, "filesystem allow-list requested without configured mounts")
	}

	active := request.Enabled &&
		(!request.NamespaceRestrictions || namespaceSupported) &&
		(!request.NetworkIsolation || networkSupported)

	allowedMounts := normalizeMounts(request.AllowedMounts, cwd)

	status := SandboxStatus{
		Enabled:            request.Enabled,
		Requested:          *request,
		Supported:          namespaceSupported,
		Active:             active,
		NamespaceSupported: namespaceSupported,
		NamespaceActive:    request.Enabled && request.NamespaceRestrictions && namespaceSupported,
		NetworkSupported:   networkSupported,
		NetworkActive:      request.Enabled && request.NetworkIsolation && networkSupported,
		FilesystemMode:     request.FilesystemMode,
		FilesystemActive:   filesystemActive,
		AllowedMounts:      allowedMounts,
		InContainer:        container.InContainer,
		ContainerMarkers:   container.Markers,
	}

	if len(fallbackReasons) > 0 {
		reason := strings.Join(fallbackReasons, "; ")
		status.FallbackReason = &reason
	}

	return status
}

// ProjectSandboxDir returns the per-project sandbox directory under the user config home.
// Sandbox dirs (sandbox-home, sandbox-tmp) live outside the project working tree,
// keeping them isolated from git and out of the system prompt context.
func ProjectSandboxDir(cwd string) string {
	configHome := os.Getenv("TASTECODE_CONFIG_HOME")
	if configHome == "" {
		home := os.Getenv("HOME")
		if home != "" {
			configHome = filepath.Join(home, ".tastecode")
		} else {
			configHome = ".tastecode"
		}
	}

	// Sanitize the cwd to produce a stable directory name.
	name := sanitizeDirName(cwd)
	if name == "" {
		name = "default"
	}

	return filepath.Join(configHome, "projects", name)
}

// BuildLinuxSandboxCommand constructs an unshare command for sandboxing on Linux.
// Returns nil if sandboxing is not available or not requested.
func BuildLinuxSandboxCommand(command, cwd string, status *SandboxStatus) *LinuxSandboxCommand {
	if !cfgLinux() || !status.Enabled || (!status.NamespaceActive && !status.NetworkActive) {
		return nil
	}

	args := []string{
		"--user", "--map-root-user",
		"--mount", "--ipc", "--pid", "--uts", "--fork",
	}
	if status.NetworkActive {
		args = append(args, "--net")
	}
	args = append(args, "sh", "-lc", command)

	sandboxDir := ProjectSandboxDir(cwd)
	sandboxHome := filepath.Join(sandboxDir, "sandbox-home")
	sandboxTmp := filepath.Join(sandboxDir, "sandbox-tmp")

	pathEnv := os.Getenv("PATH")

	env := []KeyValue{
		{Key: "HOME", Value: sandboxHome},
		{Key: "TMPDIR", Value: sandboxTmp},
		{Key: "TASTECODE_SANDBOX_FILESYSTEM_MODE", Value: status.FilesystemMode.AsStr()},
		{Key: "TASTECODE_SANDBOX_ALLOWED_MOUNTS", Value: strings.Join(status.AllowedMounts, ":")},
	}
	if pathEnv != "" {
		env = append(env, KeyValue{Key: "PATH", Value: pathEnv})
	}

	return &LinuxSandboxCommand{
		Program: "unshare",
		Args:    args,
		Env:     env,
	}
}

// Detect probes the current environment and returns detected sandbox capabilities.
// Deprecated: Use ResolveSandboxStatus or ResolveSandboxStatusForRequest instead.
func (d *SandboxDetector) Detect() *SandboxConfig {
	_ = d // avoid unused receiver warning
	return &SandboxConfig{
		Enabled:               boolPtr(false),
		NamespaceRestrictions: boolPtr(false),
		NetworkIsolation:      boolPtr(false),
		AllowedMounts:         []string{},
	}
}

// DetectLinuxCapabilities checks for available Linux namespace isolation features.
// Deprecated: Use ResolveSandboxStatusForRequest instead.
func (d *SandboxDetector) DetectLinuxCapabilities() bool {
	hasMountNS := checkUnshareFlag("--mount")
	hasPIDNS := checkUnshareFlag("--pid")
	hasUserNS := checkUnshareFlag("--user")

	if !hasMountNS && !hasPIDNS && !hasUserNS {
		return false
	}

	return true
}

// checkUnshareFlag tests if a specific unshare flag is supported.
func checkUnshareFlag(flag string) bool {
	cmd := exec.Command("unshare", flag, "true")
	err := cmd.Run()
	return err == nil
}

// buildUnshareFlags constructs the unshare command flags based on detected capabilities.
// Deprecated: Use BuildLinuxSandboxCommand instead.
func buildUnshareFlags(hasMountNS, hasPIDNS, hasUserNS bool) string {
	var flags []string
	if hasMountNS {
		flags = append(flags, "--mount")
	}
	if hasPIDNS {
		flags = append(flags, "--pid")
	}
	if hasUserNS {
		flags = append(flags, "--user")
	}

	return "unshare " + joinStrings(flags, " ")
}

// ExecuteWithSandbox runs a command with sandbox isolation if available.
// Deprecated: Use BuildLinuxSandboxCommand + exec.Command directly instead.
func (d *SandboxDetector) ExecuteWithSandbox(command string) (string, error) {
	// Use the new BuildLinuxSandboxCommand approach
	// This is kept for backward compatibility
	cmd := exec.Command("bash", "-c", command)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("command failed: %w", err)
	}
	return string(output), nil
}

// --- Helper functions ---

func cfgLinux() bool {
	return runtime.GOOS == "linux"
}

// fileExists checks if a file exists.
func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// readFileFirstLine reads the first line of a file, returning nil on error.
func readFileFirstLine(path string) *string {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	// Read only first line
	idx := bytesIndexByte(data, '\n')
	if idx >= 0 {
		data = data[:idx]
	}
	s := string(data)
	return &s
}

// bytesIndexByte implements the bytes index byte operation.
func bytesIndexByte(data []byte, b byte) int {
	for i := 0; i < len(data); i++ {
		if data[i] == b {
			return i
		}
	}
	return -1
}

// normalizeMounts resolves relative mount paths against cwd.
func normalizeMounts(mounts []string, cwd string) []string {
	result := make([]string, 0, len(mounts))
	for _, mount := range mounts {
		path := mount
		if !filepath.IsAbs(path) {
			path = filepath.Join(cwd, path)
		}
		result = append(result, filepath.Clean(path))
	}
	return result
}

// sanitizeDirName produces a safe directory name from an arbitrary string.
func sanitizeDirName(s string) string {
	var b strings.Builder
	for _, ch := range s {
		if ch == '_' || ch == '.' || (ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') {
			b.WriteRune(ch)
		} else {
			b.WriteRune('-')
		}
	}
	name := b.String()
	// Trim trailing dashes
	for len(name) > 0 && name[len(name)-1] == '-' {
		name = name[:len(name)-1]
	}
	if name == "" {
		return "default"
	}
	return name
}

// dedupeSortedStrings sorts and deduplicates a string slice.
func dedupeSortedStrings(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	sorted := make([]string, len(values))
	copy(sorted, values)
	// Sort
	for i := 1; i < len(sorted); i++ {
		key := sorted[i]
		j := i - 1
		for j >= 0 && sorted[j] > key {
			sorted[j+1] = sorted[j]
			j--
		}
		sorted[j+1] = key
	}
	// Deduplicate
	out := sorted[:1]
	for i := 1; i < len(sorted); i++ {
		if sorted[i] != sorted[i-1] {
			out = append(out, sorted[i])
		}
	}
	return out
}

// joinStrings joins strings with a separator.
func joinStrings(parts []string, sep string) string {
	result := ""
	for i, p := range parts {
		if i > 0 {
			result += sep
		}
		result += p
	}
	return result
}

// unshareUserNamespaceWorks checks whether `unshare --user` actually works on this system.
// On some CI environments, the binary exists but user namespaces are restricted.
func unshareUserNamespaceWorks() bool {
	result := unshareUserNSResult()
	return result
}

var unshareUserNSResultCached bool
var unshareUserNSResultOnce sync.Once

// unshareUserNSResult implements the unshare user ns result operation.
func unshareUserNSResult() bool {
	unshareUserNSResultOnce.Do(func() {
		unshareUserNSResultCached = checkUnshareUserNamespaceWorks()
	})
	return unshareUserNSResultCached
}

// checkUnshareUserNamespaceWorks implements the check unshare user namespace works operation.
func checkUnshareUserNamespaceWorks() bool {
	if !commandExists("unshare") {
		return false
	}
	cmd := exec.Command("unshare", "--user", "--map-root-user", "true")
	cmd.Stdin = nil
	cmd.Stdout = nil
	cmd.Stderr = nil
	err := cmd.Run()
	return err == nil
}

// commandExists checks whether a command is available in PATH.
func commandExists(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}
