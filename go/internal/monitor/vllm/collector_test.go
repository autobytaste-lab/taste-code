// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package vllm

import (
	"testing"
)

func TestParseMetricsOutput(t *testing.T) {
	tests := []struct {
		name            string
		output          string
		expectCPU       bool
		expectLoadAvg   bool
		expectGPUCount  int
		expectWarning   bool
	}{
		{
			name: "valid /proc/stat CPU and GPU metrics",
			output: `LOAD_AVG 2.45
CPU_USAGE 15.3
MEMORY 16384 32768
SYSTEM_TEMP 45.2
NVIDIA_SMI_BEGIN
0,NVIDIA GeForce RTX 4090,65,85,12000,24000,300,450
NVIDIA_SMI_END`,
			expectCPU:     true,
			expectLoadAvg: true,
			expectGPUCount: 1,
		},
		{
			name: "CPU fallback to top when /proc/stat missing",
			output: `LOAD_AVG 1.20
CPU_USAGE 42.7
MEMORY 8192 16384
SYSTEM_TEMP 38.5
NVIDIA_SMI_BEGIN
0,NVIDIA A100,72,60,20000,40000,250,400
1,NVIDIA A100,75,65,21000,40000,260,400
NVIDIA_SMI_END`,
			expectCPU:      true,
			expectLoadAvg:  true,
			expectGPUCount: 2,
		},
		{
			name: "no GPU available",
			output: `LOAD_AVG 0.85
CPU_USAGE 25.0
MEMORY 4096 8192
SYSTEM_TEMP 42.1`,
			expectCPU:     true,
			expectLoadAvg: true,
			expectGPUCount: 0,
			expectWarning: true,
		},
		{
			name: "N/A values handled gracefully",
			output: `LOAD_AVG 3.10
CPU_USAGE 88.5
MEMORY 32000 64000
SYSTEM_TEMP 78.3
NVIDIA_SMI_BEGIN
0,NVIDIA RTX 3080,90,95,N/A,20000,N/A,320
NVIDIA_SMI_END`,
			expectCPU:     true,
			expectLoadAvg: true,
			expectGPUCount: 1,
		},
		{
			name: "empty CPU output produces warning",
			output: `LOAD_AVG 1.00
CPU_USAGE 
MEMORY 2048 4096`,
			expectCPU:     false,
			expectLoadAvg: true,
			expectWarning: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			metrics := &Metrics{
				Host:   "test-host",
				Port:   22,
				GPUs:   []GPUInfo{},
				Raw:    map[string]string{},
				Warnings: []string{},
			}
			parseMetricsOutput(tt.output, metrics)

			if tt.expectCPU && metrics.CPUUsagePercent == nil {
				t.Errorf("expected CPU usage, got nil")
			}
			if !tt.expectCPU && metrics.CPUUsagePercent != nil {
				t.Errorf("expected no CPU usage, got %.1f", *metrics.CPUUsagePercent)
			}

			if tt.expectLoadAvg && metrics.LoadAverage1 == nil {
				t.Errorf("expected load average, got nil")
			}

			if len(metrics.GPUs) != tt.expectGPUCount {
				t.Errorf("expected %d GPUs, got %d", tt.expectGPUCount, len(metrics.GPUs))
			}

			hasWarning := len(metrics.Warnings) > 0
			if tt.expectWarning && !hasWarning {
				t.Errorf("expected warning, got none")
			}
		})
	}
}

func TestParseGPULine(t *testing.T) {
	tests := []struct {
		name        string
		line        string
		expectOK    bool
		expectIndex int
	}{
		{
			name:        "standard GPU line",
			line:        "0,NVIDIA GeForce RTX 4090,65,85,12000,24000,300,450",
			expectOK:    true,
			expectIndex: 0,
		},
		{
			name:        "GPU with spaces in name",
			line:        "1,NVIDIA A100-SXM4-40GB,72,90,15000,40000,280,400",
			expectOK:    true,
			expectIndex: 1,
		},
		{
			name:     "malformed line - too few fields",
			line:     "0,NVIDIA RTX 3080,60",
			expectOK: false,
		},
		{
			name:     "invalid index",
			line:     "abc,NVIDIA RTX 3080,60,50,5000,10000,150,250",
			expectOK: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gpu, ok := parseGPULine(tt.line)
			if ok != tt.expectOK {
				t.Errorf("expected ok=%v, got ok=%v", tt.expectOK, ok)
			}
			if ok && gpu.Index != tt.expectIndex {
				t.Errorf("expected index %d, got %d", tt.expectIndex, gpu.Index)
			}
		})
	}
}

func TestParseFloatPtr(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected float64
		hasValue bool
	}{
		{"valid float", "45.2", 45.2, true},
		{"integer string", "100", 100.0, true},
		{"negative", "-5.3", -5.3, true},
		{"N/A", "N/A", 0, false},
		{"[N/A]", "[N/A]", 0, false},
		{"empty", "", 0, false},
		{"whitespace", "  3.14  ", 3.14, true},
		{"no numeric", "abc", 0, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := parseFloatPtr(tt.input)
			if tt.hasValue {
				if result == nil {
					t.Errorf("expected value, got nil")
				} else if *result != tt.expected {
					t.Errorf("expected %.2f, got %.2f", tt.expected, *result)
				}
			} else {
				if result != nil {
					t.Errorf("expected nil, got %.2f", *result)
				}
			}
		})
	}
}