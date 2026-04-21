package tools

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
)

// SandboxConfig holds the detected sandbox capabilities for command execution.
type SandboxConfig struct {
	Available        bool            `json:"available"`
	Platform         string          `json:"platform"` // "linux", "macos", "windows"
	Capabilities     []string        `json:"capabilities"`
	LinuxSandboxCmd  *LinuxSandboxCommand `json:"linux_sandbox_command,omitempty"`
}

// LinuxSandboxCommand defines the unshare flags for Linux namespace isolation.
type LinuxSandboxCommand struct {
	UnshareFlags string   `json:"unshare_flags"` // e.g., "--mount --pid --fork"
	Capabilities []string `json:"capabilities"`  // detected capabilities
}

// SandboxDetector probes the current environment for sandbox capabilities.
type SandboxDetector struct{}

// NewSandboxDetector creates a new sandbox capability detector.
func NewSandboxDetector() *SandboxDetector {
	return &SandboxDetector{}
}

// Detect probes the current environment and returns detected sandbox capabilities.
func (d *SandboxDetector) Detect() *SandboxConfig {
	config := &SandboxConfig{
		Platform: runtime.GOOS,
		Capabilities: make([]string, 0),
	}

	switch runtime.GOOS {
	case "linux":
		config.Available = d.detectLinuxCapabilities()
	case "darwin", "windows":
		config.Available = false // Sandbox not supported on these platforms
	default:
		config.Available = false
	}

	return config
}

// detectLinuxCapabilities checks for available Linux namespace isolation features.
func (d *SandboxDetector) detectLinuxCapabilities() bool {
	hasMountNS := d.checkUnshareFlag("--mount")
	hasPIDNS := d.checkUnshareFlag("--pid")
	hasUserNS := d.checkUnshareFlag("--user")

	if !hasMountNS && !hasPIDNS && !hasUserNS {
		return false
	}

	config := &SandboxConfig{
		Available:  true,
		Platform:   "linux",
		Capabilities: make([]string, 0),
	}

	if hasMountNS {
		config.Capabilities = append(config.Capabilities, "mount_namespace")
	}
	if hasPIDNS {
		config.Capabilities = append(config.Capabilities, "pid_namespace")
	}
	if hasUserNS {
		config.Capabilities = append(config.Capabilities, "user_namespace")
	}

	config.LinuxSandboxCmd = &LinuxSandboxCommand{
		UnshareFlags: d.buildUnshareFlags(hasMountNS, hasPIDNS, hasUserNS),
		Capabilities: config.Capabilities,
	}

	return true
}

// checkUnshareFlag tests if a specific unshare flag is supported.
func (d *SandboxDetector) checkUnshareFlag(flag string) bool {
	cmd := exec.Command("unshare", flag, "true")
	err := cmd.Run()
	return err == nil
}

// buildUnshareFlags constructs the unshare command flags based on detected capabilities.
func (d *SandboxDetector) buildUnshareFlags(hasMountNS, hasPIDNS, hasUserNS bool) string {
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

// IsContainerEnvironment detects if the code is running inside a container.
func (d *SandboxDetector) IsContainerEnvironment() bool {
	// Check for common container markers
	if _, err := os.Stat("/.dockerenv"); err == nil {
		return true
	}

	// Check cgroup for container info
	data, err := os.ReadFile("/proc/1/cgroup")
	if err == nil && len(data) > 0 {
		content := string(data)
		for _, marker := range []string{"docker", "containerd", "kubepods", "lxc"} {
			if contains(content, marker) {
				return true
			}
		}
	}

	return false
}

// ExecuteWithSandbox runs a command with sandbox isolation if available.
func (d *SandboxDetector) ExecuteWithSandbox(command string) (string, error) {
	config := d.Detect()

	if !config.Available {
		return "", fmt.Errorf("sandbox not available on %s", config.Platform)
	}

	cmd := exec.Command("bash", "-c", command)

	// Apply sandbox flags if Linux
	if config.LinuxSandboxCmd != nil {
		sandboxCmd := exec.Command(
			"unshare",
			config.LinuxSandboxCmd.UnshareFlags,
			"bash", "-c", command,
		)
		output, err := sandboxCmd.CombinedOutput()
		if err == nil {
			return string(output), nil
		}
		// Fall back to unsandboxed execution
	}

	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("command failed: %w", err)
	}

	return string(output), nil
}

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

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > len(substr) && findSubstring(s, substr))
}

func findSubstring(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
