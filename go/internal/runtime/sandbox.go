// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// projectSandboxDir returns the per-project sandbox directory under the user config home, creating it if necessary. Used by bash tool when namespace restrictions are enabled.
package runtime

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
)

// projectSandboxDir returns the per-project sandbox directory under the user config home.
func projectSandboxDir(cwd string) string {
	configHome := os.Getenv("TASTECODE_CONFIG_HOME")
	if configHome == "" {
		home := os.Getenv("HOME")
		if home != "" {
			configHome = filepath.Join(home, ".tastecode")
		} else {
			configHome = ".tastecode"
		}
	}

	// Derive a stable name from cwd.
	name := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') ||
			(r >= '0' && r <= '9') || r == '_' || r == '.' {
			return r
		}
		return '-'
	}, cwd)
	name = strings.Trim(name, "-")
	if name == "" {
		name = "default"
	}

	return filepath.Join(configHome, "projects", name)
}

// FilesystemIsolationMode represents the filesystem isolation mode for sandboxing.
type FilesystemIsolationMode int

const (
	FilesystemOff           FilesystemIsolationMode = iota // Off
	FilesystemWorkspaceOnly                                // WorkspaceOnly (default)
	FilesystemAllowList                                    // AllowList
)

// FilesystemIsolationMode.String returns the string representation used for display and logging.
func (m FilesystemIsolationMode) String() string {
	switch m {
	case FilesystemOff:
		return "off"
	case FilesystemWorkspaceOnly:
		return "workspace-only"
	case FilesystemAllowList:
		return "allow-list"
	default:
		return "off"
	}
}

// SandboxConfig holds sandbox settings with optional overrides.
type SandboxConfig struct {
	Enabled               *bool                    `json:"enabled,omitempty"`
	NamespaceRestrictions *bool                    `json:"namespace_restrictions,omitempty"`
	NetworkIsolation      *bool                    `json:"network_isolation,omitempty"`
	FilesystemMode        *FilesystemIsolationMode `json:"filesystem_mode,omitempty"`
	AllowedMounts         []string                 `json:"allowed_mounts,omitempty"`
}

// SandboxRequest is the resolved request after applying overrides.
type SandboxRequest struct {
	Enabled               bool                    `json:"enabled"`
	NamespaceRestrictions bool                    `json:"namespace_restrictions"`
	NetworkIsolation      bool                    `json:"network_isolation"`
	FilesystemMode        FilesystemIsolationMode `json:"filesystem_mode"`
	AllowedMounts         []string                `json:"allowed_mounts"`
}

// ContainerEnvironment describes whether the process is running inside a container.
type ContainerEnvironment struct {
	InContainer bool     `json:"in_container"`
	Markers     []string `json:"markers"`
}

// SandboxStatus captures the resolved sandbox status after detection.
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

// SandboxDetectionInputs provides inputs for container detection.
type SandboxDetectionInputs struct {
	EnvPairs           [][2]string
	DockerenvExists    bool
	ContainerenvExists bool
	Proc1Cgroup        string
}

// LinuxSandboxCommand represents a command to be executed in a Linux sandbox.
type LinuxSandboxCommand struct {
	Program string      `json:"program"`
	Args    []string    `json:"args"`
	Env     [][2]string `json:"env"`
}

// boolPtr implements the bool ptr operation.
func boolPtr(b bool) *bool { return &b }

// ResolveRequest resolves a SandboxConfig into a SandboxRequest with optional overrides.
func (c *SandboxConfig) ResolveRequest(
	enabledOverride, namespaceOverride, networkOverride *bool,
	filesystemModeOverride *FilesystemIsolationMode,
	allowedMountsOverride []string,
) SandboxRequest {
	request := SandboxRequest{
		Enabled:               enabledOverride != nil && *enabledOverride || c.Enabled != nil && *c.Enabled,
		NamespaceRestrictions: namespaceOverride != nil && *namespaceOverride || c.NamespaceRestrictions != nil && *c.NamespaceRestrictions,
		NetworkIsolation:      networkOverride != nil && *networkOverride || (c.NetworkIsolation != nil && *c.NetworkIsolation),
	}

	// Default enabled/namespace to true if not explicitly set.
	if enabledOverride == nil {
		request.Enabled = c.Enabled != nil && *c.Enabled
		if !request.Enabled && c.Enabled == nil {
			request.Enabled = true // default
		}
	}
	if namespaceOverride == nil {
		request.NamespaceRestrictions = c.NamespaceRestrictions != nil && *c.NamespaceRestrictions
		if !request.NamespaceRestrictions && c.NamespaceRestrictions == nil {
			request.NamespaceRestrictions = true // default
		}
	}
	// Default network_isolation to false.
	if networkOverride == nil {
		request.NetworkIsolation = c.NetworkIsolation != nil && *c.NetworkIsolation
		if !request.NetworkIsolation && c.NetworkIsolation == nil {
			request.NetworkIsolation = false // default
		}
	}

	// Filesystem mode.
	if filesystemModeOverride != nil {
		request.FilesystemMode = *filesystemModeOverride
	} else if c.FilesystemMode != nil {
		request.FilesystemMode = *c.FilesystemMode
	} else {
		request.FilesystemMode = FilesystemWorkspaceOnly // default
	}

	// Allowed mounts.
	if allowedMountsOverride != nil {
		request.AllowedMounts = append([]string{}, allowedMountsOverride...)
	} else {
		request.AllowedMounts = append([]string{}, c.AllowedMounts...)
	}

	return request
}

// detectContainerEnvironment detects if running inside a container.
func detectContainerEnvironment() ContainerEnvironment {
	proc1Cgroup := ""
	if data, err := os.ReadFile("/proc/1/cgroup"); err == nil {
		proc1Cgroup = string(data)
	}

	envPairs := make([][2]string, 0, len(os.Environ()))
	for _, pair := range os.Environ() {
		idx := strings.Index(pair, "=")
		if idx == -1 {
			continue
		}
		envPairs = append(envPairs, [2]string{pair[:idx], pair[idx+1:]})
	}

	return detectContainerEnvironmentFrom(SandboxDetectionInputs{
		EnvPairs:           envPairs,
		DockerenvExists:    fileExists("/.dockerenv"),
		ContainerenvExists: fileExists("/run/.containerenv"),
		Proc1Cgroup:        proc1Cgroup,
	})
}

// fileExists implements the file exists operation.
func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// detectContainerEnvironmentFrom detects container environment from provided inputs.
func detectContainerEnvironmentFrom(inputs SandboxDetectionInputs) ContainerEnvironment {
	var markers []string

	if inputs.DockerenvExists {
		markers = append(markers, "/.dockerenv")
	}
	if inputs.ContainerenvExists {
		markers = append(markers, "/run/.containerenv")
	}

	for _, pair := range inputs.EnvPairs {
		key, value := pair[0], pair[1]
		normalized := strings.ToLower(key)
		switch normalized {
		case "container", "docker", "podman", "kubernetes_service_host":
			if value != "" {
				markers = append(markers, fmt.Sprintf("env:%s=%s", key, value))
			}
		}
	}

	if inputs.Proc1Cgroup != "" {
		for _, needle := range []string{"docker", "containerd", "kubepods", "podman", "libpod"} {
			if strings.Contains(inputs.Proc1Cgroup, needle) {
				markers = append(markers, fmt.Sprintf("/proc/1/cgroup:%s", needle))
			}
		}
	}

	// Deduplicate and sort.
	seen := make(map[string]bool)
	var deduped []string
	for _, m := range markers {
		if !seen[m] {
			seen[m] = true
			deduped = append(deduped, m)
		}
	}
	markers = deduped
	// Simple sort by string.
	for i := 0; i < len(markers); i++ {
		for j := i + 1; j < len(markers); j++ {
			if markers[i] > markers[j] {
				markers[i], markers[j] = markers[j], markers[i]
			}
		}
	}

	return ContainerEnvironment{
		InContainer: len(markers) > 0,
		Markers:     markers,
	}
}

// ResolveSandboxStatus resolves sandbox status from config.
func resolveSandboxStatus(config *SandboxConfig, cwd string) SandboxStatus {
	request := config.ResolveRequest(nil, nil, nil, nil, nil)
	return resolveSandboxStatusForRequest(&request, cwd)
}

// ResolveSandboxStatusForRequest resolves sandbox status for a given request.
func resolveSandboxStatusForRequest(request *SandboxRequest, cwd string) SandboxStatus {
	container := detectContainerEnvironment()
	namespaceSupported := isLinux() && unshareUserNamespaceWorks()
	networkSupported := namespaceSupported
	filesystemActive := request.Enabled && request.FilesystemMode != FilesystemOff

	var fallbackReasons []string

	if request.Enabled && request.NamespaceRestrictions && !namespaceSupported {
		fallbackReasons = append(fallbackReasons, "namespace isolation unavailable (requires Linux with `unshare`)")
	}
	if request.Enabled && request.NetworkIsolation && !networkSupported {
		fallbackReasons = append(fallbackReasons, "network isolation unavailable (requires Linux with `unshare`)")
	}
	if request.Enabled && request.FilesystemMode == FilesystemAllowList && len(request.AllowedMounts) == 0 {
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
		s := strings.Join(fallbackReasons, "; ")
		status.FallbackReason = &s
	}

	return status
}

// BuildLinuxSandboxCommand builds a Linux sandbox command if conditions are met.
func BuildLinuxSandboxCommand(command string, cwd string, status *SandboxStatus) *LinuxSandboxCommand {
	if !isLinux() || !status.Enabled || (!status.NamespaceActive && !status.NetworkActive) {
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

	sandbox := projectSandboxDir(cwd)
	sandboxHome := filepath.Join(sandbox, "sandbox-home")
	sandboxTmp := filepath.Join(sandbox, "sandbox-tmp")

	env := [][2]string{
		{"HOME", sandboxHome},
		{"TMPDIR", sandboxTmp},
		{"TASTECODE_SANDBOX_FILESYSTEM_MODE", status.FilesystemMode.String()},
		{"TASTECODE_SANDBOX_ALLOWED_MOUNTS", strings.Join(status.AllowedMounts, ":")},
	}

	if path := os.Getenv("PATH"); path != "" {
		env = append(env, [2]string{"PATH", path})
	}

	return &LinuxSandboxCommand{
		Program: "unshare",
		Args:    args,
		Env:     env,
	}
}

// normalizeMounts implements the normalize mounts operation.
func normalizeMounts(mounts []string, cwd string) []string {
	result := make([]string, 0, len(mounts))
	for _, mount := range mounts {
		var path string
		if filepath.IsAbs(mount) {
			path = mount
		} else {
			path = filepath.Join(cwd, mount)
		}
		result = append(result, filepath.Clean(path))
	}
	return result
}

// isLinux implements the is linux operation.
func isLinux() bool {
	return os.Getenv("GOOS") == "linux" || runtimeIsLinux()
}

// runtimeIsLinux implements the runtime is linux operation.
func runtimeIsLinux() bool {
	// Check by trying to read /proc/1/cgroup as a heuristic.
	_, err := os.ReadFile("/proc/1/cgroup")
	return err == nil
}

var unshareCache sync.Once
var unshareCachedVal bool

// unshareUserNamespaceWorks checks whether `unshare --user` actually works on this system.
func unshareUserNamespaceWorks() bool {
	unshareCache.Do(func() {
		path, err := exec.LookPath("unshare")
		if err != nil || path == "" {
			return
		}
		cmd := exec.Command("unshare", "--user", "--map-root-user", "true")
		cmd.Stdin = nil
		cmd.Stdout = nil
		cmd.Stderr = nil
		unshareCachedVal = cmd.Run() == nil
	})
	return unshareCachedVal
}
