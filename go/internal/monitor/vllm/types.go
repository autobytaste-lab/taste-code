// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package vllm

import "time"

// SSHConfig describes how to reach the machine that hosts a vLLM server.
type SSHConfig struct {
	Host         string        `json:"host"`
	Port         int           `json:"port"`
	User         string        `json:"user,omitempty"`
	Password     string        `json:"-"`
	IdentityFile string        `json:"identityFile,omitempty"`
	Timeout      time.Duration `json:"-"`
}

// GPUInfo contains metrics for a single NVIDIA GPU as reported by nvidia-smi.
type GPUInfo struct {
	Index              int      `json:"index"`
	Name               string   `json:"name,omitempty"`
	TemperatureC       *float64 `json:"temperatureC,omitempty"`
	UtilizationPercent *float64 `json:"utilizationPercent,omitempty"`
	MemoryUsedMiB      *float64 `json:"memoryUsedMiB,omitempty"`
	MemoryTotalMiB     *float64 `json:"memoryTotalMiB,omitempty"`
	PowerDrawW         *float64 `json:"powerDrawW,omitempty"`
	PowerLimitW        *float64 `json:"powerLimitW,omitempty"`
}

// Metrics is a point-in-time snapshot of system health on the vLLM host.
type Metrics struct {
	Host            string            `json:"host"`
	Port            int               `json:"port"`
	CollectedAt     time.Time         `json:"collectedAt"`
	Reachable       bool              `json:"reachable"`
	CPUUsagePercent *float64          `json:"cpuUsagePercent,omitempty"`
	LoadAverage1    *float64          `json:"loadAverage1,omitempty"`
	MemoryUsedMiB   *float64          `json:"memoryUsedMiB,omitempty"`
	MemoryTotalMiB  *float64          `json:"memoryTotalMiB,omitempty"`
	SystemTempC     *float64          `json:"systemTempC,omitempty"`
	GPUs            []GPUInfo         `json:"gpus"`
	Raw             map[string]string `json:"raw,omitempty"`
	Warnings        []string          `json:"warnings,omitempty"`
	Error           string            `json:"error,omitempty"`
}
