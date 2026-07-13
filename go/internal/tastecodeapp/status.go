// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tastecodeapp

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/cli"
	"github.com/autobytaste-lab/tastecode-go/internal/config"
	toolspkg "github.com/autobytaste-lab/tastecode-go/internal/tools"
)

// printVersion implements the print version operation.
func printVersion(format cli.OutputFormat) {
	if format == cli.OutputJSON {
		fmt.Printf(`{"kind":"version","message":"tastecode-go 0.1.2","version":"0.1.2"}` + "
")
	} else {
		fmt.Println("tastecode-go 0.1.2")
	}
}

// printStatus implements the print status operation.
func printStatus(model string, mode config.PermissionMode, format cli.OutputFormat) {
	if format == cli.OutputJSON {
		fmt.Printf(`{"kind":"status","model":%s,"permission_mode":"%s"}`+"
",
			jsonString(model), mode.String())
	} else {
		fmt.Printf("Status
  Model            %s
  Permission mode  %s
", model, mode.String())
	}
}

// printSandboxStatus implements the print sandbox status operation.
func printSandboxStatus(format cli.OutputFormat) {
	status, err := currentSandboxStatus()
	if err != nil {
		if format == cli.OutputJSON {
			fmt.Printf(`{"kind":"sandbox","error":%s}`+"
", jsonString(err.Error()))
		} else {
			fmt.Printf("Sandbox
  Error            %s
", err)
		}
		return
	}
	output := sandboxStatusOutputFromTools(status)
	if format == cli.OutputJSON {
		data, err := json.Marshal(output)
		if err != nil {
			fmt.Printf(`{"kind":"sandbox","error":%s}`+"
", jsonString(err.Error()))
			return
		}
		fmt.Println(string(data))
	} else {
		fmt.Printf("Sandbox
")
		fmt.Printf("  Enabled          %t
", output.Enabled)
		fmt.Printf("  Active           %t
", output.Active)
		fmt.Printf("  Supported        %t
", output.Supported)
		fmt.Printf("  Namespace        requested=%t supported=%t active=%t
", output.NamespaceRequested, output.NamespaceSupported, output.NamespaceActive)
		fmt.Printf("  Network          requested=%t supported=%t active=%t
", output.NetworkRequested, output.NetworkSupported, output.NetworkActive)
		fmt.Printf("  Filesystem       mode=%s active=%t
", output.FilesystemMode, output.FilesystemActive)
		if len(output.AllowedMounts) > 0 {
			fmt.Printf("  Allowed mounts   %s
", strings.Join(output.AllowedMounts, ", "))
		}
		if output.InContainer {
			fmt.Printf("  Container        true (%s)
", strings.Join(output.ContainerMarkers, ", "))
		} else {
			fmt.Printf("  Container        false
")
		}
		if output.FallbackReason != "" {
			fmt.Printf("  Fallback         %s
", output.FallbackReason)
		}
	}
}

type sandboxStatusOutput struct {
	Kind               string   `json:"kind"`
	Enabled            bool     `json:"enabled"`
	Active             bool     `json:"active"`
	Supported          bool     `json:"supported"`
	NamespaceRequested bool     `json:"namespace_requested"`
	NamespaceSupported bool     `json:"namespace_supported"`
	NamespaceActive    bool     `json:"namespace_active"`
	NetworkRequested   bool     `json:"network_requested"`
	NetworkSupported   bool     `json:"network_supported"`
	NetworkActive      bool     `json:"network_active"`
	FilesystemMode     string   `json:"filesystem_mode"`
	FilesystemActive   bool     `json:"filesystem_active"`
	AllowedMounts      []string `json:"allowed_mounts"`
	InContainer        bool     `json:"in_container"`
	ContainerMarkers   []string `json:"container_markers"`
	FallbackReason     string   `json:"fallback_reason,omitempty"`
}

// currentSandboxStatus implements the current sandbox status operation.
func currentSandboxStatus() (toolspkg.SandboxStatus, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return toolspkg.SandboxStatus{}, err
	}
	cfg, err := config.LoadFromDir(cwd)
	if err != nil {
		return toolspkg.SandboxStatus{}, err
	}
	toolConfig := sandboxConfigFromFeature(cfg.FeatureConfig.Sandbox)
	return toolspkg.ResolveSandboxStatus(&toolConfig, cwd), nil
}

// sandboxConfigFromFeature implements the sandbox config from feature operation.
func sandboxConfigFromFeature(cfg config.SandboxConfig) toolspkg.SandboxConfig {
	var mode *toolspkg.FilesystemIsolationMode
	if cfg.FilesystemMode != nil {
		parsed := toolspkg.FilesystemIsolationModeFromString(*cfg.FilesystemMode)
		mode = &parsed
	}
	return toolspkg.SandboxConfig{
		Enabled:               cfg.Enabled,
		NamespaceRestrictions: cfg.NamespaceRestrictions,
		NetworkIsolation:      cfg.NetworkIsolation,
		FilesystemMode:        mode,
		AllowedMounts:         append([]string{}, cfg.AllowedMounts...),
	}
}

// sandboxStatusOutputFromTools implements the sandbox status output from tools operation.
func sandboxStatusOutputFromTools(status toolspkg.SandboxStatus) sandboxStatusOutput {
	fallback := ""
	if status.FallbackReason != nil {
		fallback = *status.FallbackReason
	}
	return sandboxStatusOutput{
		Kind:               "sandbox",
		Enabled:            status.Enabled,
		Active:             status.Active,
		Supported:          status.Supported,
		NamespaceRequested: status.Requested.NamespaceRestrictions,
		NamespaceSupported: status.NamespaceSupported,
		NamespaceActive:    status.NamespaceActive,
		NetworkRequested:   status.Requested.NetworkIsolation,
		NetworkSupported:   status.NetworkSupported,
		NetworkActive:      status.NetworkActive,
		FilesystemMode:     status.FilesystemMode.AsStr(),
		FilesystemActive:   status.FilesystemActive,
		AllowedMounts:      append([]string{}, status.AllowedMounts...),
		InContainer:        status.InContainer,
		ContainerMarkers:   append([]string{}, status.ContainerMarkers...),
		FallbackReason:     fallback,
	}
}

// printAcpStatus implements the print acp status operation.
func printAcpStatus(format cli.OutputFormat) {
	if format == cli.OutputJSON {
		fmt.Println(`{"kind":"acp","status":"acpx_client_available","supported":true,"client":"tastecode acpx","reference":"https://github.com/openclaw/acpx"}`)
	} else {
		fmt.Println("ACP / Zed
  Status           client support via tastecode acpx
  Reference        https://github.com/openclaw/acpx")
	}
}
