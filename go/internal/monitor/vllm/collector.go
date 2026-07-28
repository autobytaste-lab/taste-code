// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package vllm

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const defaultTimeout = 8 * time.Second

// Collector gathers host metrics by running read-only shell commands over OpenSSH.
type Collector struct {
	Config SSHConfig
}

// NewCollector creates a remote vLLM host metrics collector.
func NewCollector(cfg SSHConfig) *Collector {
	if cfg.Port == 0 {
		cfg.Port = 22
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = defaultTimeout
	}
	return &Collector{Config: cfg}
}

// Collect returns best-effort CPU, memory, temperature, and NVIDIA GPU metrics.
func (c *Collector) Collect(ctx context.Context) (Metrics, error) {
	cfg := c.Config
	metrics := Metrics{
		Host:        cfg.Host,
		Port:        cfg.Port,
		CollectedAt: time.Now().UTC(),
		GPUs:        []GPUInfo{},
		Raw:         map[string]string{},
	}
	if strings.TrimSpace(cfg.Host) == "" {
		metrics.Error = "host is required"
		return metrics, errors.New(metrics.Error)
	}

	ctx, cancel := context.WithTimeout(ctx, cfg.Timeout)
	defer cancel()

	output, err := c.runRemote(ctx, remoteMetricsScript())
	metrics.Raw["metrics"] = output
	if err != nil {
		metrics.Error = err.Error()
		return metrics, err
	}
	metrics.Reachable = true
	parseMetricsOutput(output, &metrics)
	if len(metrics.Raw) == 0 {
		metrics.Raw = nil
	}
	return metrics, nil
}

func (c *Collector) runRemote(ctx context.Context, script string) (string, error) {
	cfg := c.Config
	args := []string{
		"-o", "StrictHostKeyChecking=accept-new",
		"-o", "ConnectTimeout=" + strconv.Itoa(timeoutSeconds(cfg.Timeout)),
		"-p", strconv.Itoa(cfg.Port),
	}
	if strings.TrimSpace(cfg.IdentityFile) != "" {
		args = append(args, "-o", "BatchMode=yes", "-i", cfg.IdentityFile)
	} else if strings.TrimSpace(cfg.Password) == "" {
		args = append(args, "-o", "BatchMode=yes")
	}
	target := cfg.Host
	if strings.TrimSpace(cfg.User) != "" {
		target = cfg.User + "@" + target
	}
	args = append(args, target, "sh", "-s")

	executable := "ssh"
	if strings.TrimSpace(cfg.Password) != "" && strings.TrimSpace(cfg.IdentityFile) == "" {
		if _, err := exec.LookPath("sshpass"); err == nil {
			executable = "sshpass"
			args = append([]string{"-p", cfg.Password, "ssh"}, args...)
		}
	}

	cmd := exec.CommandContext(ctx, executable, args...)
	cmd.Stdin = strings.NewReader(script)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return stdout.String(), fmt.Errorf("ssh metrics collection timed out after %s", cfg.Timeout)
		}
		return stdout.String(), fmt.Errorf("ssh metrics collection failed: %s", msg)
	}
	return stdout.String(), nil
}

func timeoutSeconds(d time.Duration) int {
	sec := int(d.Round(time.Second) / time.Second)
	if sec <= 0 {
		return 1
	}
	return sec
}

func remoteMetricsScript() string {
	return `
set +e
printf 'LOAD_AVG '
awk '{print $1}' /proc/loadavg 2>/dev/null
printf 'CPU_USAGE '
# Use /proc/stat for reliable CPU usage (average since last boot).
# This is far more reliable than ` + "`top`" + `, which varies across Linux distributions and versions.
if [ -r /proc/stat ]; then
  awk 'NR==1 {
    split($0, a, " ");
    # Fields: user(2) nice(3) system(4) idle(5) iowait(6) irq(7) softirq(8) steal(9)
    idle = a[5] + a[6];      # idle + iowait
    total = 0;
    for (i = 2; i <= 9; i++) total += a[i];
    if (total > 0)
      printf "%.1f\n", 100 * (1 - idle / total)
    else
      print "0"
  }' /proc/stat
elif command -v top >/dev/null 2>&1; then
  top -bn1 2>/dev/null | awk '/Cpu\(s\)|%Cpu/ { gsub(/,/, " "); for (i=1; i<=NF; i++) if (tolower($i) == "id") { gsub(/[^0-9.]/, "", $(i-1)); printf "%.1f\n", 100 - $(i-1); exit } }'
else
  echo ""
fi
printf 'MEMORY '
free -m 2>/dev/null | awk '/^Mem:/ {print $3 " " $2}'
printf 'SYSTEM_TEMP '
if command -v sensors >/dev/null 2>&1; then
  sensors 2>/dev/null | awk '/Package id 0|Tctl|Tdie|CPU/ { if (match($0, /\+[0-9.]+°C/)) { v=substr($0,RSTART+1,RLENGTH-3); print v; exit } }'
else
  for f in /sys/class/thermal/thermal_zone*/temp; do
    if [ -r "$f" ]; then
      awk '{printf "%.2f\n", $1/1000}' "$f"
      break
    fi
  done
fi
printf 'NVIDIA_SMI_BEGIN\n'
if command -v nvidia-smi >/dev/null 2>&1; then
  nvidia-smi --query-gpu=index,name,temperature.gpu,utilization.gpu,memory.used,memory.total,power.draw,power.limit --format=csv,noheader,nounits 2>/dev/null
fi
printf 'NVIDIA_SMI_END\n'
`
}

func parseMetricsOutput(output string, metrics *Metrics) {
	lines := strings.Split(output, "\n")
	inGPU := false
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		switch {
		case line == "NVIDIA_SMI_BEGIN":
			inGPU = true
			continue
		case line == "NVIDIA_SMI_END":
			inGPU = false
			continue
		case inGPU:
			if gpu, ok := parseGPULine(line); ok {
				metrics.GPUs = append(metrics.GPUs, gpu)
			}
			continue
		case strings.HasPrefix(line, "LOAD_AVG "):
			metrics.LoadAverage1 = parseFloatPtr(strings.TrimSpace(strings.TrimPrefix(line, "LOAD_AVG ")))
		case strings.HasPrefix(line, "CPU_USAGE "):
			metrics.CPUUsagePercent = parseFloatPtr(strings.TrimSpace(strings.TrimPrefix(line, "CPU_USAGE ")))
		case strings.HasPrefix(line, "MEMORY "):
			fields := strings.Fields(strings.TrimPrefix(line, "MEMORY "))
			if len(fields) >= 2 {
				metrics.MemoryUsedMiB = parseFloatPtr(fields[0])
				metrics.MemoryTotalMiB = parseFloatPtr(fields[1])
			}
		case strings.HasPrefix(line, "SYSTEM_TEMP "):
			metrics.SystemTempC = parseFloatPtr(strings.TrimSpace(strings.TrimPrefix(line, "SYSTEM_TEMP ")))
		}
	}
	if metrics.CPUUsagePercent == nil {
		metrics.Warnings = append(metrics.Warnings, "CPU usage unavailable")
	}
	if len(metrics.GPUs) == 0 {
		metrics.Warnings = append(metrics.Warnings, "NVIDIA GPU metrics unavailable; nvidia-smi may be missing or no GPUs are present")
	}
}

func parseGPULine(line string) (GPUInfo, bool) {
	parts := strings.Split(line, ",")
	if len(parts) < 8 {
		return GPUInfo{}, false
	}
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	idx, err := strconv.Atoi(parts[0])
	if err != nil {
		return GPUInfo{}, false
	}
	return GPUInfo{
		Index:              idx,
		Name:               parts[1],
		TemperatureC:       parseFloatPtr(parts[2]),
		UtilizationPercent: parseFloatPtr(parts[3]),
		MemoryUsedMiB:      parseFloatPtr(parts[4]),
		MemoryTotalMiB:     parseFloatPtr(parts[5]),
		PowerDrawW:         parseFloatPtr(parts[6]),
		PowerLimitW:        parseFloatPtr(parts[7]),
	}, true
}

var numericRe = regexp.MustCompile(`[-+]?[0-9]*\.?[0-9]+`)

func parseFloatPtr(s string) *float64 {
	s = strings.TrimSpace(s)
	if s == "" || strings.EqualFold(s, "N/A") || strings.EqualFold(s, "[N/A]") {
		return nil
	}
	s = numericRe.FindString(s)
	if s == "" {
		return nil
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return nil
	}
	return &v
}

// GuessSSHHostFromBaseURL extracts a hostname from a provider base URL.
func GuessSSHHostFromBaseURL(baseURL string) string {
	baseURL = strings.TrimSpace(baseURL)
	if baseURL == "" {
		return ""
	}
	if strings.Contains(baseURL, "://") {
		if host, _, err := net.SplitHostPort(strings.TrimPrefix(strings.TrimPrefix(baseURL, "http://"), "https://")); err == nil {
			return host
		}
		withoutScheme := strings.TrimPrefix(strings.TrimPrefix(baseURL, "http://"), "https://")
		withoutPath := strings.SplitN(withoutScheme, "/", 2)[0]
		if h, _, err := net.SplitHostPort(withoutPath); err == nil {
			return h
		}
		return withoutPath
	}
	if h, _, err := net.SplitHostPort(baseURL); err == nil {
		return h
	}
	return strings.SplitN(baseURL, "/", 2)[0]
}