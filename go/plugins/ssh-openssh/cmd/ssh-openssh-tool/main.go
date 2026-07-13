// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package main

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
	"runtime"
	"sort"
	"strings"
	"time"
)

type request struct {
	Action         string   `json:"action"`
	Host           string   `json:"host,omitempty"`
	Hosts          []string `json:"hosts,omitempty"`
	Alias          string   `json:"alias,omitempty"`
	Query          string   `json:"query,omitempty"`
	Command        string   `json:"command,omitempty"`
	LocalPath      string   `json:"local_path,omitempty"`
	RemotePath     string   `json:"remote_path,omitempty"`
	SourceHost     string   `json:"source_host,omitempty"`
	SourcePath     string   `json:"source_path,omitempty"`
	DestHost       string   `json:"dest_host,omitempty"`
	DestPath       string   `json:"dest_path,omitempty"`
	Mode           string   `json:"mode,omitempty"`
	UseRsync       bool     `json:"use_rsync,omitempty"`
	Recursive      bool     `json:"recursive,omitempty"`
	TimeoutSeconds int      `json:"timeout_seconds,omitempty"`
	MaxWorkers     int      `json:"max_workers,omitempty"`
	BatchMode      *bool    `json:"batch_mode,omitempty"`
	ExtraSSHArgs   []string `json:"extra_ssh_args,omitempty"`
	ExtraSCPArgs   []string `json:"extra_scp_args,omitempty"`
	ExtraSFTPArgs  []string `json:"extra_sftp_args,omitempty"`
	LocalPort      int      `json:"local_port,omitempty"`
	RemoteHost     string   `json:"remote_host,omitempty"`
	RemotePort     int      `json:"remote_port,omitempty"`
	TunnelID       string   `json:"tunnel_id,omitempty"`
	ConfigPath     string   `json:"config_path,omitempty"`
	HostName       string   `json:"host_name,omitempty"`
	User           string   `json:"user,omitempty"`
	Port           int      `json:"port,omitempty"`
	IdentityFile   string   `json:"identity_file,omitempty"`
	JumpHost       string   `json:"jump_host,omitempty"`
	Description    string   `json:"description,omitempty"`
	Environment    string   `json:"environment,omitempty"`
	Tags           []string `json:"tags,omitempty"`
	Location       string   `json:"location,omitempty"`
	ControlMaster  string   `json:"control_master,omitempty"`
	ControlPath    string   `json:"control_path,omitempty"`
	ControlPersist string   `json:"control_persist,omitempty"`
	PublicKey      string   `json:"public_key,omitempty"`
	PublicKeyFile  string   `json:"public_key_file,omitempty"`
	Force          bool     `json:"force,omitempty"`
}

type commandStatus struct {
	Available bool   `json:"available"`
	Path      string `json:"path,omitempty"`
	Version   string `json:"version,omitempty"`
}

type commandOutput struct {
	Action     string `json:"action"`
	Command    string `json:"command,omitempty"`
	ExitCode   int    `json:"exit_code"`
	Stdout     string `json:"stdout,omitempty"`
	Stderr     string `json:"stderr,omitempty"`
	DurationMS int64  `json:"duration_ms"`
}

func main() {
	var req request
	if err := json.NewDecoder(os.Stdin).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		fail(fmt.Errorf("decode input: %w", err))
	}
	if strings.TrimSpace(req.Action) == "" {
		req.Action = "status"
	}
	var (
		out any
		err error
	)
	switch req.Action {
	case "status":
		out, err = handleStatus()
	case "list_hosts":
		out, err = handleListHosts()
	case "config_list":
		out, err = handleConfigList(req)
	case "config_get":
		out, err = handleConfigGet(req)
	case "config_find":
		out, err = handleConfigFind(req)
	case "config_create":
		out, err = handleConfigCreate(req)
	case "config_update":
		out, err = handleConfigUpdate(req)
	case "config_delete":
		out, err = handleConfigDelete(req)
	case "execute":
		out, err = handleExecute(req)
	case "cluster_execute":
		out, err = handleClusterExecute(req)
	case "upload":
		out, err = handleTransfer(req, true)
	case "download":
		out, err = handleTransfer(req, false)
	case "sftp_upload":
		out, err = handleSFTPTransfer(req, true)
	case "sftp_download":
		out, err = handleSFTPTransfer(req, false)
	case "server_transfer":
		out, err = handleServerTransfer(req)
	case "tunnel_command":
		out, err = handleTunnelCommand(req)
	case "tunnel_start":
		out, err = handleTunnelStart(req)
	case "tunnel_list":
		out, err = handleTunnelList(req)
	case "tunnel_status":
		out, err = handleTunnelStatus(req)
	case "tunnel_stop":
		out, err = handleTunnelStop(req)
	case "tunnel_stop_all":
		out, err = handleTunnelStopAll(req)
	case "deploy_public_key":
		out, err = handleDeployPublicKey(req)
	case "health_check":
		out, err = handleHealthCheck(req)
	default:
		err = fmt.Errorf("unsupported action %q", req.Action)
	}
	if err != nil {
		failWithOutput(err, out)
	}
	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		fail(err)
	}
	fmt.Println(string(data))
}

func fail(err error) {
	failWithOutput(err, nil)
}

func failWithOutput(err error, out any) {
	payload, _ := json.Marshal(map[string]any{
		"error":   true,
		"message": err.Error(),
		"output":  out,
	})
	fmt.Fprintln(os.Stderr, string(payload))
	os.Exit(1)
}

func handleStatus() (map[string]any, error) {
	return map[string]any{
		"host_os":          runtime.GOOS,
		"arch":             runtime.GOARCH,
		"ssh":              statusForCommand("ssh", "-V"),
		"scp":              availableCommand("scp"),
		"sftp":             availableCommand("sftp"),
		"ssh_agent_socket": strings.TrimSpace(os.Getenv("SSH_AUTH_SOCK")),
		"config_paths":     sshConfigPaths(),
	}, nil
}

func availableCommand(name string) commandStatus {
	path, err := exec.LookPath(name)
	if err != nil {
		return commandStatus{}
	}
	return commandStatus{Available: true, Path: path}
}

func statusForCommand(name string, versionArgs ...string) commandStatus {
	path, err := exec.LookPath(name)
	if err != nil {
		return commandStatus{}
	}
	status := commandStatus{Available: true, Path: path}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, versionArgs...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	_ = cmd.Run()
	version := strings.TrimSpace(stdout.String())
	if version == "" {
		version = strings.TrimSpace(stderr.String())
	}
	status.Version = firstLine(version)
	return status
}

func handleListHosts() (map[string]any, error) {
	hosts := map[string]struct{}{}
	for _, path := range sshConfigPaths() {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		for _, host := range parseSSHConfigHosts(string(data)) {
			hosts[host] = struct{}{}
		}
	}
	list := make([]string, 0, len(hosts))
	for host := range hosts {
		list = append(list, host)
	}
	sort.Strings(list)
	return map[string]any{"hosts": list, "count": len(list)}, nil
}

func handleExecute(req request) (commandOutput, error) {
	host := strings.TrimSpace(req.Host)
	if host == "" {
		return commandOutput{}, errors.New("host is required")
	}
	command := strings.TrimSpace(req.Command)
	if command == "" {
		return commandOutput{}, errors.New("command is required")
	}
	args, err := sshBaseArgs(req)
	if err != nil {
		return commandOutput{}, err
	}
	args = append(args, host, command)
	return runCommandWithOptions("execute", "ssh", args, timeout(req.TimeoutSeconds, 300), commandOptions{Interactive: interactiveSSH(req)})
}

func handleTransfer(req request, upload bool) (commandOutput, error) {
	host := strings.TrimSpace(req.Host)
	if host == "" {
		return commandOutput{}, errors.New("host is required")
	}
	localPath := strings.TrimSpace(req.LocalPath)
	remotePath := strings.TrimSpace(req.RemotePath)
	if localPath == "" || remotePath == "" {
		return commandOutput{}, errors.New("local_path and remote_path are required")
	}
	args := make([]string, 0)
	if req.Recursive {
		args = append(args, "-r")
	}
	if err := appendSafeArgs(&args, req.ExtraSCPArgs); err != nil {
		return commandOutput{}, err
	}
	remote := host + ":" + remotePath
	if upload {
		args = append(args, localPath, remote)
		return runCommand("upload", "scp", args, timeout(req.TimeoutSeconds, 1800))
	}
	args = append(args, remote, localPath)
	return runCommand("download", "scp", args, timeout(req.TimeoutSeconds, 1800))
}

func handleTunnelCommand(req request) (map[string]any, error) {
	host := strings.TrimSpace(req.Host)
	if host == "" {
		return nil, errors.New("host is required")
	}
	if req.LocalPort <= 0 || req.RemotePort <= 0 {
		return nil, errors.New("local_port and remote_port are required")
	}
	remoteHost := strings.TrimSpace(req.RemoteHost)
	if remoteHost == "" {
		remoteHost = "127.0.0.1"
	}
	args, err := sshBaseArgs(req)
	if err != nil {
		return nil, err
	}
	args = append(args, "-N", "-L", fmt.Sprintf("%d:%s:%d", req.LocalPort, remoteHost, req.RemotePort), host)
	parts := append([]string{"ssh"}, args...)
	return map[string]any{
		"command": strings.Join(shellQuoteArgs(parts), " "),
		"note":    "Run this command in a supervised terminal when the user explicitly wants to open the tunnel.",
	}, nil
}

func sshBaseArgs(req request) ([]string, error) {
	args := make([]string, 0)
	batchMode := true
	if req.BatchMode != nil {
		batchMode = *req.BatchMode
	}
	if batchMode {
		args = append(args, "-o", "BatchMode=yes")
	}
	args = append(args, "-o", "StrictHostKeyChecking=accept-new")
	if err := appendSafeArgs(&args, req.ExtraSSHArgs); err != nil {
		return nil, err
	}
	return args, nil
}

func interactiveSSH(req request) bool {
	return req.BatchMode != nil && !*req.BatchMode
}

func appendSafeArgs(dst *[]string, values []string) error {
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if strings.ContainsAny(value, "\x00\r\n") {
			return fmt.Errorf("unsafe argument contains control characters: %q", value)
		}
		*dst = append(*dst, value)
	}
	return nil
}

type commandOptions struct {
	Interactive bool
}

func runCommand(action, program string, args []string, d time.Duration) (commandOutput, error) {
	return runCommandWithOptions(action, program, args, d, commandOptions{})
}

func runCommandWithOptions(action, program string, args []string, d time.Duration, opts commandOptions) (commandOutput, error) {
	path, err := exec.LookPath(program)
	if err != nil {
		return commandOutput{}, fmt.Errorf("%s not found in PATH", program)
	}
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	start := time.Now()
	displayCommand := strings.Join(shellQuoteArgs(append([]string{program}, args...)), " ")
	interactiveMode := ""
	if opts.Interactive {
		if wrappedPath, wrappedArgs, ok := interactivePTYCommand(program, args); ok {
			path = wrappedPath
			args = wrappedArgs
			interactiveMode = "pty"
		} else {
			interactiveMode = "stdio"
		}
	}
	cmd := exec.CommandContext(ctx, path, args...)
	var stdout, stderr bytes.Buffer
	if opts.Interactive {
		cmd.Stdin = os.Stdin
		cmd.Stdout = io.MultiWriter(&stdout, os.Stdout)
		cmd.Stderr = io.MultiWriter(&stderr, os.Stderr)
	} else {
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
	}
	err = cmd.Run()
	elapsed := time.Since(start)
	exitCode := 0
	if err != nil {
		exitCode = 1
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			exitCode = exitErr.ExitCode()
		}
	}
	out := commandOutput{
		Action:     action,
		Command:    displayCommand,
		ExitCode:   exitCode,
		Stdout:     stdout.String(),
		Stderr:     stderr.String(),
		DurationMS: elapsed.Milliseconds(),
	}
	if opts.Interactive {
		out.Stderr = strings.TrimRight(out.Stderr, "\r\n")
		if out.Stderr != "" {
			out.Stderr += "\n"
		}
		if interactiveMode == "" {
			interactiveMode = "stdio"
		}
		out.Stderr += "interactive SSH " + interactiveMode + " enabled because batch_mode=false; password/keyboard-interactive prompts were attached to the tool terminal when available"
	}
	if ctx.Err() == context.DeadlineExceeded {
		return out, fmt.Errorf("%s timed out after %s", program, d)
	}
	if err != nil {
		return out, fmt.Errorf("%s failed with exit code %d", program, exitCode)
	}
	return out, nil
}

func interactivePTYCommand(program string, args []string) (string, []string, bool) {
	if runtime.GOOS == "windows" {
		return "", nil, false
	}
	scriptPath, err := exec.LookPath("script")
	if err != nil {
		return "", nil, false
	}
	command := strings.Join(shellQuoteArgs(append([]string{program}, args...)), " ")
	if runtime.GOOS == "darwin" {
		return scriptPath, []string{"-q", "/dev/null", "/bin/sh", "-c", command}, true
	}
	return scriptPath, []string{"-qfec", command, "/dev/null"}, true
}

func timeout(seconds int, fallback int) time.Duration {
	if seconds <= 0 {
		seconds = fallback
	}
	return time.Duration(seconds) * time.Second
}

func sshConfigPaths() []string {
	paths := make([]string, 0, 2)
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		paths = append(paths, filepath.Join(home, ".ssh", "config"))
	}
	if path := strings.TrimSpace(os.Getenv("TASTECODE_SSH_CONFIG")); path != "" {
		paths = append(paths, path)
	}
	return paths
}

func parseSSHConfigHosts(config string) []string {
	seen := map[string]struct{}{}
	for _, line := range strings.Split(config, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		fields := strings.Fields(trimmed)
		if len(fields) < 2 || !strings.EqualFold(fields[0], "Host") {
			continue
		}
		for _, host := range fields[1:] {
			if strings.ContainsAny(host, "*?") {
				continue
			}
			seen[host] = struct{}{}
		}
	}
	hosts := make([]string, 0, len(seen))
	for host := range seen {
		hosts = append(hosts, host)
	}
	sort.Strings(hosts)
	return hosts
}

func shellQuoteArgs(args []string) []string {
	out := make([]string, 0, len(args))
	for _, arg := range args {
		if arg == "" {
			out = append(out, "''")
			continue
		}
		if strings.IndexFunc(arg, func(r rune) bool {
			return !(r == '-' || r == '_' || r == '.' || r == '/' || r == ':' || r == '@' || r == '=' || (r >= '0' && r <= '9') || (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z'))
		}) == -1 {
			out = append(out, arg)
			continue
		}
		out = append(out, "'"+strings.ReplaceAll(arg, "'", "'\\''")+"'")
	}
	return out
}

func firstLine(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	line := strings.Split(value, "\n")[0]
	return strings.TrimSpace(line)
}
