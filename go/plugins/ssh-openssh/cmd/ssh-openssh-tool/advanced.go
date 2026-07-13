// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

type sshHostEntry struct {
	Alias        string            `json:"alias"`
	HostName     string            `json:"host_name,omitempty"`
	User         string            `json:"user,omitempty"`
	Port         int               `json:"port,omitempty"`
	IdentityFile string            `json:"identity_file,omitempty"`
	JumpHost     string            `json:"jump_host,omitempty"`
	Description  string            `json:"description,omitempty"`
	Environment  string            `json:"environment,omitempty"`
	Tags         []string          `json:"tags,omitempty"`
	Location     string            `json:"location,omitempty"`
	Options      map[string]string `json:"options,omitempty"`
}

type tunnelRecord struct {
	ID         string   `json:"id"`
	Host       string   `json:"host"`
	LocalPort  int      `json:"local_port"`
	RemoteHost string   `json:"remote_host"`
	RemotePort int      `json:"remote_port"`
	PID        int      `json:"pid"`
	Command    string   `json:"command"`
	StartedAt  string   `json:"started_at"`
	Alive      bool     `json:"alive"`
	LogPath    string   `json:"log_path,omitempty"`
	ExtraArgs  []string `json:"extra_ssh_args,omitempty"`
}

func handleConfigList(req request) (map[string]any, error) {
	entries, err := readConfigEntries(req)
	if err != nil {
		return nil, err
	}
	return map[string]any{"hosts": entries, "count": len(entries), "config_path": resolveConfigPath(req)}, nil
}

func handleConfigGet(req request) (sshHostEntry, error) {
	alias := requestAlias(req)
	if alias == "" {
		return sshHostEntry{}, errors.New("alias or host is required")
	}
	entries, err := readConfigEntries(req)
	if err != nil {
		return sshHostEntry{}, err
	}
	for _, entry := range entries {
		if entry.Alias == alias {
			return entry, nil
		}
	}
	return sshHostEntry{}, fmt.Errorf("host alias %q not found", alias)
}

func handleConfigFind(req request) (map[string]any, error) {
	query := strings.ToLower(strings.TrimSpace(req.Query))
	if query == "" {
		query = strings.ToLower(strings.TrimSpace(req.Alias))
	}
	if query == "" {
		return nil, errors.New("query is required")
	}
	entries, err := readConfigEntries(req)
	if err != nil {
		return nil, err
	}
	matches := make([]sshHostEntry, 0)
	for _, entry := range entries {
		if entryMatches(entry, query) {
			matches = append(matches, entry)
		}
	}
	return map[string]any{"hosts": matches, "count": len(matches), "query": query}, nil
}

func handleConfigCreate(req request) (sshHostEntry, error) {
	entry, err := entryFromRequest(req, true)
	if err != nil {
		return sshHostEntry{}, err
	}
	path := resolveConfigPath(req)
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return sshHostEntry{}, err
	}
	entries := parseConfigEntries(string(data))
	for _, existing := range entries {
		if existing.Alias == entry.Alias && !req.Force {
			return sshHostEntry{}, fmt.Errorf("host alias %q already exists; set force=true to replace", entry.Alias)
		}
	}
	updated := removeHostBlock(string(data), entry.Alias)
	if strings.TrimSpace(updated) != "" {
		updated = strings.TrimRight(updated, "\n") + "\n\n"
	}
	updated += renderHostBlock(entry)
	if err := writeConfig(path, updated); err != nil {
		return sshHostEntry{}, err
	}
	return entry, nil
}

func handleConfigUpdate(req request) (sshHostEntry, error) {
	alias := requestAlias(req)
	if alias == "" {
		return sshHostEntry{}, errors.New("alias or host is required")
	}
	path := resolveConfigPath(req)
	data, err := os.ReadFile(path)
	if err != nil {
		return sshHostEntry{}, err
	}
	entries := parseConfigEntries(string(data))
	var found *sshHostEntry
	for i := range entries {
		if entries[i].Alias == alias {
			found = &entries[i]
			break
		}
	}
	if found == nil {
		return sshHostEntry{}, fmt.Errorf("host alias %q not found", alias)
	}
	updated := mergeEntry(*found, req)
	config := removeHostBlock(string(data), alias)
	if strings.TrimSpace(config) != "" {
		config = strings.TrimRight(config, "\n") + "\n\n"
	}
	config += renderHostBlock(updated)
	if err := writeConfig(path, config); err != nil {
		return sshHostEntry{}, err
	}
	return updated, nil
}

func handleConfigDelete(req request) (map[string]any, error) {
	alias := requestAlias(req)
	if alias == "" {
		return nil, errors.New("alias or host is required")
	}
	path := resolveConfigPath(req)
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	updated := removeHostBlock(string(data), alias)
	if updated == string(data) {
		return nil, fmt.Errorf("host alias %q not found", alias)
	}
	if err := writeConfig(path, updated); err != nil {
		return nil, err
	}
	return map[string]any{"deleted": alias, "config_path": path}, nil
}

func handleClusterExecute(req request) (map[string]any, error) {
	if strings.TrimSpace(req.Command) == "" {
		return nil, errors.New("command is required")
	}
	hosts := normalizedHosts(req.Hosts)
	if len(hosts) == 0 && strings.TrimSpace(req.Host) != "" {
		hosts = []string{strings.TrimSpace(req.Host)}
	}
	if len(hosts) == 0 {
		return nil, errors.New("hosts or host is required")
	}
	workers := req.MaxWorkers
	if workers <= 0 {
		workers = 8
	}
	if workers > len(hosts) {
		workers = len(hosts)
	}
	type result struct {
		Host   string        `json:"host"`
		Output commandOutput `json:"output"`
		Error  string        `json:"error,omitempty"`
	}
	jobs := make(chan string)
	results := make(chan result, len(hosts))
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for host := range jobs {
				hostReq := req
				hostReq.Host = host
				out, err := handleExecute(hostReq)
				item := result{Host: host, Output: out}
				if err != nil {
					item.Error = err.Error()
				}
				results <- item
			}
		}()
	}
	for _, host := range hosts {
		jobs <- host
	}
	close(jobs)
	wg.Wait()
	close(results)
	items := make([]result, 0, len(hosts))
	successes := 0
	for item := range results {
		if item.Error == "" && item.Output.ExitCode == 0 {
			successes++
		}
		items = append(items, item)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Host < items[j].Host })
	return map[string]any{
		"action":      "cluster_execute",
		"requested":   len(hosts),
		"successes":   successes,
		"failures":    len(hosts) - successes,
		"max_workers": workers,
		"results":     items,
	}, nil
}

func handleSFTPTransfer(req request, upload bool) (commandOutput, error) {
	host := strings.TrimSpace(req.Host)
	if host == "" {
		return commandOutput{}, errors.New("host is required")
	}
	localPath := strings.TrimSpace(req.LocalPath)
	remotePath := strings.TrimSpace(req.RemotePath)
	if localPath == "" || remotePath == "" {
		return commandOutput{}, errors.New("local_path and remote_path are required")
	}
	batch, err := os.CreateTemp("", "tastecode-sftp-*.batch")
	if err != nil {
		return commandOutput{}, err
	}
	defer func() { _ = os.Remove(batch.Name()) }()
	command := "get"
	action := "sftp_download"
	first := remotePath
	second := localPath
	if upload {
		command = "put"
		action = "sftp_upload"
		first = localPath
		second = remotePath
	}
	if req.Recursive {
		command += " -r"
	}
	if _, err := fmt.Fprintf(batch, "%s %s %s\n", command, sftpQuote(first), sftpQuote(second)); err != nil {
		_ = batch.Close()
		return commandOutput{}, err
	}
	if err := batch.Close(); err != nil {
		return commandOutput{}, err
	}
	args := []string{"-b", batch.Name()}
	if err := appendSafeArgs(&args, req.ExtraSFTPArgs); err != nil {
		return commandOutput{}, err
	}
	args = append(args, host)
	return runCommand(action, "sftp", args, timeout(req.TimeoutSeconds, 3600))
}

func handleServerTransfer(req request) (commandOutput, error) {
	sourceHost := strings.TrimSpace(req.SourceHost)
	sourcePath := strings.TrimSpace(req.SourcePath)
	destHost := strings.TrimSpace(req.DestHost)
	destPath := strings.TrimSpace(req.DestPath)
	if sourceHost == "" || sourcePath == "" || destHost == "" || destPath == "" {
		return commandOutput{}, errors.New("source_host, source_path, dest_host, and dest_path are required")
	}
	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	if mode == "" {
		mode = "direct"
	}
	remoteCommand := buildServerTransferCommand(req, mode)
	hostReq := req
	hostReq.Host = sourceHost
	hostReq.Command = remoteCommand
	out, err := handleExecute(hostReq)
	out.Action = "server_transfer"
	return out, err
}

func handleTunnelStart(req request) (tunnelRecord, error) {
	host := strings.TrimSpace(req.Host)
	if host == "" {
		return tunnelRecord{}, errors.New("host is required")
	}
	if req.LocalPort <= 0 || req.RemotePort <= 0 {
		return tunnelRecord{}, errors.New("local_port and remote_port are required")
	}
	remoteHost := strings.TrimSpace(req.RemoteHost)
	if remoteHost == "" {
		remoteHost = "127.0.0.1"
	}
	args, err := sshBaseArgs(req)
	if err != nil {
		return tunnelRecord{}, err
	}
	args = append(args, "-o", "ExitOnForwardFailure=yes", "-N", "-L", fmt.Sprintf("%d:%s:%d", req.LocalPort, remoteHost, req.RemotePort), host)
	stateDir, err := sshStateDir()
	if err != nil {
		return tunnelRecord{}, err
	}
	logPath := filepath.Join(stateDir, "tunnel-"+safeID(tunnelID(req, host, remoteHost))+".log")
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return tunnelRecord{}, err
	}
	defer logFile.Close()
	path, err := exec.LookPath("ssh")
	if err != nil {
		return tunnelRecord{}, errors.New("ssh not found in PATH")
	}
	cmd := exec.Command(path, args...)
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	if err := cmd.Start(); err != nil {
		return tunnelRecord{}, err
	}
	record := tunnelRecord{
		ID:         tunnelID(req, host, remoteHost),
		Host:       host,
		LocalPort:  req.LocalPort,
		RemoteHost: remoteHost,
		RemotePort: req.RemotePort,
		PID:        cmd.Process.Pid,
		Command:    strings.Join(shellQuoteArgs(append([]string{"ssh"}, args...)), " "),
		StartedAt:  time.Now().UTC().Format(time.RFC3339),
		Alive:      true,
		LogPath:    logPath,
		ExtraArgs:  req.ExtraSSHArgs,
	}
	records, _ := loadTunnels()
	records = upsertTunnel(records, record)
	if err := saveTunnels(records); err != nil {
		_ = cmd.Process.Kill()
		return tunnelRecord{}, err
	}
	return record, nil
}

func handleTunnelList(request) (map[string]any, error) {
	records, err := loadTunnels()
	if err != nil {
		return nil, err
	}
	records = refreshTunnels(records)
	_ = saveTunnels(records)
	return map[string]any{"tunnels": records, "count": len(records)}, nil
}

func handleTunnelStatus(req request) (tunnelRecord, error) {
	id := strings.TrimSpace(req.TunnelID)
	if id == "" {
		return tunnelRecord{}, errors.New("tunnel_id is required")
	}
	records, err := loadTunnels()
	if err != nil {
		return tunnelRecord{}, err
	}
	for _, record := range refreshTunnels(records) {
		if record.ID == id {
			return record, nil
		}
	}
	return tunnelRecord{}, fmt.Errorf("tunnel %q not found", id)
}

func handleTunnelStop(req request) (map[string]any, error) {
	id := strings.TrimSpace(req.TunnelID)
	if id == "" {
		return nil, errors.New("tunnel_id is required")
	}
	records, err := loadTunnels()
	if err != nil {
		return nil, err
	}
	stopped := false
	kept := make([]tunnelRecord, 0, len(records))
	for _, record := range records {
		if record.ID != id {
			kept = append(kept, record)
			continue
		}
		stopped = true
		stopPID(record.PID)
	}
	if !stopped {
		return nil, fmt.Errorf("tunnel %q not found", id)
	}
	if err := saveTunnels(kept); err != nil {
		return nil, err
	}
	return map[string]any{"stopped": id}, nil
}

func handleTunnelStopAll(request) (map[string]any, error) {
	records, err := loadTunnels()
	if err != nil {
		return nil, err
	}
	stopped := 0
	for _, record := range records {
		if stopPID(record.PID) {
			stopped++
		}
	}
	if err := saveTunnels(nil); err != nil {
		return nil, err
	}
	return map[string]any{"stopped": stopped}, nil
}

func handleDeployPublicKey(req request) (commandOutput, error) {
	host := strings.TrimSpace(req.Host)
	if host == "" {
		return commandOutput{}, errors.New("host is required")
	}
	key := strings.TrimSpace(req.PublicKey)
	if key == "" && strings.TrimSpace(req.PublicKeyFile) != "" {
		data, err := os.ReadFile(req.PublicKeyFile)
		if err != nil {
			return commandOutput{}, err
		}
		key = strings.TrimSpace(string(data))
	}
	if key == "" {
		return commandOutput{}, errors.New("public_key or public_key_file is required")
	}
	remote := "umask 077; mkdir -p ~/.ssh; touch ~/.ssh/authorized_keys; " +
		"grep -qxF " + shellQuote(key) + " ~/.ssh/authorized_keys || printf '%s\n' " + shellQuote(key) + " >> ~/.ssh/authorized_keys; " +
		"chmod 700 ~/.ssh; chmod 600 ~/.ssh/authorized_keys"
	hostReq := req
	hostReq.Command = remote
	out, err := handleExecute(hostReq)
	out.Action = "deploy_public_key"
	return out, err
}

func handleHealthCheck(req request) (map[string]any, error) {
	host := strings.TrimSpace(req.Host)
	if host == "" {
		return nil, errors.New("host is required")
	}
	commands := []string{
		"printf 'tastecode-ssh-health\\n'",
		"(uname -a 2>/dev/null || ver 2>/dev/null || true)",
		"(whoami 2>/dev/null || echo unknown)",
		"(pwd 2>/dev/null || cd)",
		"(command -v powershell.exe >/dev/null 2>&1 && echo powershell.exe=available || true)",
		"(command -v pwsh >/dev/null 2>&1 && echo pwsh=available || true)",
		"(command -v go >/dev/null 2>&1 && go version || true)",
	}
	hostReq := req
	hostReq.Command = strings.Join(commands, "; ")
	out, err := handleExecute(hostReq)
	return map[string]any{
		"host":    host,
		"healthy": err == nil && out.ExitCode == 0,
		"output":  out,
	}, err
}

func readConfigEntries(req request) ([]sshHostEntry, error) {
	data, err := os.ReadFile(resolveConfigPath(req))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []sshHostEntry{}, nil
		}
		return nil, err
	}
	return parseConfigEntries(string(data)), nil
}

func parseConfigEntries(config string) []sshHostEntry {
	var entries []sshHostEntry
	var current *sshHostEntry
	pendingMeta := map[string]string{}
	flush := func() {
		if current != nil {
			entries = append(entries, *current)
		}
		current = nil
	}
	for _, line := range strings.Split(config, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if strings.HasPrefix(trimmed, "#") {
			key, value, ok := parseMetadataComment(trimmed)
			if ok {
				pendingMeta[key] = value
			}
			continue
		}
		fields := strings.Fields(trimmed)
		if len(fields) == 0 {
			continue
		}
		key := fields[0]
		if strings.EqualFold(key, "Host") {
			flush()
			if len(fields) < 2 || strings.ContainsAny(fields[1], "*?") {
				current = nil
				continue
			}
			current = &sshHostEntry{
				Alias:       fields[1],
				Description: pendingMeta["description"],
				Environment: pendingMeta["environment"],
				Location:    pendingMeta["location"],
				Tags:        splitTags(pendingMeta["tags"]),
				Options:     map[string]string{},
			}
			pendingMeta = map[string]string{}
			continue
		}
		if current == nil || len(fields) < 2 {
			continue
		}
		value := strings.Join(fields[1:], " ")
		switch strings.ToLower(key) {
		case "hostname":
			current.HostName = value
		case "user":
			current.User = value
		case "port":
			if port, err := strconv.Atoi(value); err == nil {
				current.Port = port
			}
		case "identityfile":
			current.IdentityFile = value
		case "proxyjump":
			current.JumpHost = value
		default:
			current.Options[key] = value
		}
	}
	flush()
	sort.Slice(entries, func(i, j int) bool { return entries[i].Alias < entries[j].Alias })
	return entries
}

func renderHostBlock(entry sshHostEntry) string {
	lines := []string{}
	if entry.Description != "" {
		lines = append(lines, "# TasteCode Description: "+entry.Description)
	}
	if entry.Environment != "" {
		lines = append(lines, "# TasteCode Environment: "+entry.Environment)
	}
	if len(entry.Tags) > 0 {
		lines = append(lines, "# TasteCode Tags: "+strings.Join(entry.Tags, ","))
	}
	if entry.Location != "" {
		lines = append(lines, "# TasteCode Location: "+entry.Location)
	}
	lines = append(lines, "Host "+entry.Alias)
	if entry.HostName != "" {
		lines = append(lines, "    HostName "+entry.HostName)
	}
	if entry.User != "" {
		lines = append(lines, "    User "+entry.User)
	}
	if entry.Port > 0 {
		lines = append(lines, "    Port "+strconv.Itoa(entry.Port))
	}
	if entry.IdentityFile != "" {
		lines = append(lines, "    IdentityFile "+entry.IdentityFile)
	}
	if entry.JumpHost != "" {
		lines = append(lines, "    ProxyJump "+entry.JumpHost)
	}
	keys := make([]string, 0, len(entry.Options))
	for key := range entry.Options {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if strings.TrimSpace(entry.Options[key]) != "" {
			lines = append(lines, "    "+key+" "+entry.Options[key])
		}
	}
	return strings.Join(lines, "\n") + "\n"
}

func removeHostBlock(config, alias string) string {
	lines := strings.Split(config, "\n")
	out := make([]string, 0, len(lines))
	pendingComments := []string{}
	skipping := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "# TasteCode ") && !skipping {
			pendingComments = append(pendingComments, line)
			continue
		}
		fields := strings.Fields(trimmed)
		if len(fields) >= 2 && strings.EqualFold(fields[0], "Host") {
			if fields[1] == alias {
				pendingComments = nil
				skipping = true
				continue
			}
			if !skipping {
				out = append(out, pendingComments...)
			}
			pendingComments = nil
			skipping = false
		}
		if skipping {
			continue
		}
		if len(pendingComments) > 0 {
			out = append(out, pendingComments...)
			pendingComments = nil
		}
		out = append(out, line)
	}
	if !skipping && len(pendingComments) > 0 {
		out = append(out, pendingComments...)
	}
	return strings.TrimRight(strings.Join(out, "\n"), "\n") + "\n"
}

func entryFromRequest(req request, requireTarget bool) (sshHostEntry, error) {
	alias := requestAlias(req)
	if alias == "" {
		return sshHostEntry{}, errors.New("alias or host is required")
	}
	if strings.ContainsAny(alias, " \t\r\n*?") {
		return sshHostEntry{}, fmt.Errorf("invalid host alias %q", alias)
	}
	hostName := strings.TrimSpace(req.HostName)
	if requireTarget && hostName == "" {
		hostName = strings.TrimSpace(req.Host)
	}
	if requireTarget && hostName == "" {
		return sshHostEntry{}, errors.New("host_name is required")
	}
	return sshHostEntry{
		Alias:        alias,
		HostName:     hostName,
		User:         strings.TrimSpace(req.User),
		Port:         req.Port,
		IdentityFile: strings.TrimSpace(req.IdentityFile),
		JumpHost:     strings.TrimSpace(req.JumpHost),
		Description:  strings.TrimSpace(req.Description),
		Environment:  strings.TrimSpace(req.Environment),
		Tags:         cleanTags(req.Tags),
		Location:     strings.TrimSpace(req.Location),
		Options:      controlOptions(req),
	}, nil
}

func mergeEntry(entry sshHostEntry, req request) sshHostEntry {
	if strings.TrimSpace(req.HostName) != "" {
		entry.HostName = strings.TrimSpace(req.HostName)
	}
	if strings.TrimSpace(req.User) != "" {
		entry.User = strings.TrimSpace(req.User)
	}
	if req.Port > 0 {
		entry.Port = req.Port
	}
	if strings.TrimSpace(req.IdentityFile) != "" {
		entry.IdentityFile = strings.TrimSpace(req.IdentityFile)
	}
	if strings.TrimSpace(req.JumpHost) != "" {
		entry.JumpHost = strings.TrimSpace(req.JumpHost)
	}
	if strings.TrimSpace(req.Description) != "" {
		entry.Description = strings.TrimSpace(req.Description)
	}
	if strings.TrimSpace(req.Environment) != "" {
		entry.Environment = strings.TrimSpace(req.Environment)
	}
	if len(req.Tags) > 0 {
		entry.Tags = cleanTags(req.Tags)
	}
	if strings.TrimSpace(req.Location) != "" {
		entry.Location = strings.TrimSpace(req.Location)
	}
	for key, value := range controlOptions(req) {
		if entry.Options == nil {
			entry.Options = map[string]string{}
		}
		entry.Options[key] = value
	}
	return entry
}

func controlOptions(req request) map[string]string {
	options := map[string]string{}
	if strings.TrimSpace(req.ControlMaster) != "" {
		options["ControlMaster"] = strings.TrimSpace(req.ControlMaster)
	}
	if strings.TrimSpace(req.ControlPath) != "" {
		options["ControlPath"] = strings.TrimSpace(req.ControlPath)
	}
	if strings.TrimSpace(req.ControlPersist) != "" {
		options["ControlPersist"] = strings.TrimSpace(req.ControlPersist)
	}
	return options
}

func writeConfig(path, data string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(data), 0600)
}

func resolveConfigPath(req request) string {
	if strings.TrimSpace(req.ConfigPath) != "" {
		return req.ConfigPath
	}
	if path := strings.TrimSpace(os.Getenv("TASTECODE_SSH_CONFIG")); path != "" {
		return path
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, ".ssh", "config")
	}
	return "ssh_config"
}

func requestAlias(req request) string {
	if strings.TrimSpace(req.Alias) != "" {
		return strings.TrimSpace(req.Alias)
	}
	return strings.TrimSpace(req.Host)
}

func entryMatches(entry sshHostEntry, query string) bool {
	haystack := strings.ToLower(strings.Join([]string{
		entry.Alias,
		entry.HostName,
		entry.User,
		entry.JumpHost,
		entry.Description,
		entry.Environment,
		strings.Join(entry.Tags, ","),
		entry.Location,
	}, " "))
	return strings.Contains(haystack, query)
}

func parseMetadataComment(line string) (string, string, bool) {
	line = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "#"))
	if !strings.HasPrefix(line, "TasteCode ") {
		return "", "", false
	}
	parts := strings.SplitN(strings.TrimPrefix(line, "TasteCode "), ":", 2)
	if len(parts) != 2 {
		return "", "", false
	}
	return strings.ToLower(strings.TrimSpace(parts[0])), strings.TrimSpace(parts[1]), true
}

func splitTags(value string) []string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return cleanTags(strings.Split(value, ","))
}

func cleanTags(values []string) []string {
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
	return out
}

func normalizedHosts(values []string) []string {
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
	return out
}

func sftpQuote(value string) string {
	return "\"" + strings.ReplaceAll(value, "\"", "\\\"") + "\""
}

func shellQuote(value string) string {
	return shellQuoteArgs([]string{value})[0]
}

func buildServerTransferCommand(req request, mode string) string {
	copyProgram := "scp"
	flags := []string{}
	if req.Recursive {
		flags = append(flags, "-r")
	}
	if req.UseRsync {
		copyProgram = "rsync"
		flags = append(flags, "-az")
	}
	target := req.DestHost + ":" + req.DestPath
	parts := []string{copyProgram}
	parts = append(parts, flags...)
	parts = append(parts, req.SourcePath, target)
	command := strings.Join(shellQuoteArgs(parts), " ")
	if mode == "hybrid" {
		return command + " || " + strings.Join(shellQuoteArgs([]string{"scp", req.SourcePath, target}), " ")
	}
	return command
}

func sshStateDir() (string, error) {
	if path := strings.TrimSpace(os.Getenv("TASTECODE_SSH_STATE_DIR")); path != "" {
		if err := os.MkdirAll(path, 0700); err != nil {
			return "", err
		}
		return path, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	path := filepath.Join(home, ".tastecode", "ssh-openssh")
	if err := os.MkdirAll(path, 0700); err != nil {
		return "", err
	}
	return path, nil
}

func tunnelStatePath() (string, error) {
	dir, err := sshStateDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "tunnels.json"), nil
}

func loadTunnels() ([]tunnelRecord, error) {
	path, err := tunnelStatePath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []tunnelRecord{}, nil
		}
		return nil, err
	}
	var records []tunnelRecord
	if err := json.Unmarshal(data, &records); err != nil {
		return nil, err
	}
	return records, nil
}

func saveTunnels(records []tunnelRecord) error {
	path, err := tunnelStatePath()
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(records, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0600)
}

func refreshTunnels(records []tunnelRecord) []tunnelRecord {
	out := make([]tunnelRecord, 0, len(records))
	for _, record := range records {
		record.Alive = pidAlive(record.PID)
		out = append(out, record)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func upsertTunnel(records []tunnelRecord, record tunnelRecord) []tunnelRecord {
	out := make([]tunnelRecord, 0, len(records)+1)
	replaced := false
	for _, existing := range records {
		if existing.ID == record.ID {
			stopPID(existing.PID)
			out = append(out, record)
			replaced = true
			continue
		}
		out = append(out, existing)
	}
	if !replaced {
		out = append(out, record)
	}
	return out
}

func tunnelID(req request, host, remoteHost string) string {
	if strings.TrimSpace(req.TunnelID) != "" {
		return strings.TrimSpace(req.TunnelID)
	}
	return fmt.Sprintf("%s-%d-%s-%d", host, req.LocalPort, remoteHost, req.RemotePort)
}

func safeID(value string) string {
	var b strings.Builder
	for _, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	if b.Len() == 0 {
		return "tunnel"
	}
	return b.String()
}

func pidAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	process, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	return process.Signal(syscall.Signal(0)) == nil
}

func stopPID(pid int) bool {
	if pid <= 0 {
		return false
	}
	process, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	if process.Signal(syscall.Signal(0)) != nil {
		return false
	}
	_ = process.Signal(os.Interrupt)
	time.Sleep(150 * time.Millisecond)
	if process.Signal(syscall.Signal(0)) == nil {
		_ = process.Kill()
	}
	return true
}
