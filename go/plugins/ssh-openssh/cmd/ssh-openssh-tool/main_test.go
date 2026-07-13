// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseSSHConfigHostsSkipsWildcards(t *testing.T) {
	config := `
Host prod-web windows-builder *.internal
    HostName example.com

Host bastion
    HostName bastion.example.com
`
	hosts := parseSSHConfigHosts(config)
	got := strings.Join(hosts, ",")
	want := "bastion,prod-web,windows-builder"
	if got != want {
		t.Fatalf("hosts = %q; want %q", got, want)
	}
}

func TestTunnelCommandQuotesPowerShellFriendlyArgs(t *testing.T) {
	out, err := handleTunnelCommand(request{
		Host:       "windows-builder",
		LocalPort:  18765,
		RemoteHost: "127.0.0.1",
		RemotePort: 8765,
	})
	if err != nil {
		t.Fatalf("handleTunnelCommand: %v", err)
	}
	command, _ := out["command"].(string)
	for _, want := range []string{"ssh", "-L", "18765:127.0.0.1:8765", "windows-builder"} {
		if !strings.Contains(command, want) {
			t.Fatalf("command = %q; missing %q", command, want)
		}
	}
}

func TestAppendSafeArgsRejectsControlCharacters(t *testing.T) {
	var args []string
	if err := appendSafeArgs(&args, []string{"-J", "bastion"}); err != nil {
		t.Fatalf("appendSafeArgs safe args: %v", err)
	}
	if err := appendSafeArgs(&args, []string{"bad\narg"}); err == nil {
		t.Fatal("expected control-character argument to be rejected")
	}
}

func TestConfigCRUDWithMetadata(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config")
	createReq := request{
		ConfigPath:     configPath,
		Alias:          "windows-builder",
		HostName:       "192.0.2.10",
		User:           "builder",
		Port:           2222,
		IdentityFile:   "~/.ssh/windows-builder",
		JumpHost:       "bastion",
		Description:    "Windows build box",
		Environment:    "ci",
		Tags:           []string{"windows", "build", "windows"},
		Location:       "lab",
		ControlMaster:  "auto",
		ControlPath:    "~/.ssh/cm-%r@%h:%p",
		ControlPersist: "10m",
	}
	if _, err := handleConfigCreate(createReq); err != nil {
		t.Fatalf("handleConfigCreate: %v", err)
	}
	got, err := handleConfigGet(request{ConfigPath: configPath, Alias: "windows-builder"})
	if err != nil {
		t.Fatalf("handleConfigGet: %v", err)
	}
	if got.HostName != "192.0.2.10" || got.User != "builder" || got.Port != 2222 || got.JumpHost != "bastion" {
		t.Fatalf("unexpected host entry: %+v", got)
	}
	if strings.Join(got.Tags, ",") != "windows,build" {
		t.Fatalf("tags = %v; want deduped tags", got.Tags)
	}
	if got.Options["ControlMaster"] != "auto" || got.Options["ControlPersist"] != "10m" {
		t.Fatalf("control options = %v; want ControlMaster/ControlPersist", got.Options)
	}
	found, err := handleConfigFind(request{ConfigPath: configPath, Query: "build"})
	if err != nil {
		t.Fatalf("handleConfigFind: %v", err)
	}
	if found["count"].(int) != 1 {
		t.Fatalf("find count = %v; want 1", found["count"])
	}
	updated, err := handleConfigUpdate(request{ConfigPath: configPath, Alias: "windows-builder", User: "tester", Tags: []string{"test"}})
	if err != nil {
		t.Fatalf("handleConfigUpdate: %v", err)
	}
	if updated.User != "tester" || strings.Join(updated.Tags, ",") != "test" {
		t.Fatalf("updated entry = %+v", updated)
	}
	if _, err := handleConfigDelete(request{ConfigPath: configPath, Alias: "windows-builder"}); err != nil {
		t.Fatalf("handleConfigDelete: %v", err)
	}
	list, err := handleConfigList(request{ConfigPath: configPath})
	if err != nil {
		t.Fatalf("handleConfigList: %v", err)
	}
	if list["count"].(int) != 0 {
		t.Fatalf("list count after delete = %v; want 0", list["count"])
	}
}

func TestTunnelStateRoundTrip(t *testing.T) {
	t.Setenv("TASTECODE_SSH_STATE_DIR", t.TempDir())
	record := tunnelRecord{ID: "test", Host: "host", PID: -1}
	if err := saveTunnels([]tunnelRecord{record}); err != nil {
		t.Fatalf("saveTunnels: %v", err)
	}
	records, err := loadTunnels()
	if err != nil {
		t.Fatalf("loadTunnels: %v", err)
	}
	if len(records) != 1 || records[0].ID != "test" {
		t.Fatalf("records = %+v", records)
	}
	path, err := tunnelStatePath()
	if err != nil {
		t.Fatalf("tunnelStatePath: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("state path not written: %v", err)
	}
}

func TestStatusUsesMockOpenSSHTools(t *testing.T) {
	setupMockOpenSSHPath(t)

	out, err := handleStatus()
	if err != nil {
		t.Fatalf("handleStatus: %v", err)
	}
	ssh := out["ssh"].(commandStatus)
	scp := out["scp"].(commandStatus)
	sftp := out["sftp"].(commandStatus)
	if !ssh.Available || !scp.Available || !sftp.Available {
		t.Fatalf("status availability ssh=%+v scp=%+v sftp=%+v", ssh, scp, sftp)
	}
	if ssh.Version != "OpenSSH_mock_9.9" {
		t.Fatalf("ssh version = %q; want mock version", ssh.Version)
	}
}

func TestMockedExecuteAndSCPTransfers(t *testing.T) {
	logPath := setupMockOpenSSHPath(t)

	execOut, err := handleExecute(request{
		Host:         "remote-test",
		Command:      "uname -a && whoami",
		ExtraSSHArgs: []string{"-J", "bastion"},
	})
	if err != nil {
		t.Fatalf("handleExecute: %v", err)
	}
	if execOut.Action != "execute" || execOut.ExitCode != 0 || !strings.Contains(execOut.Stdout, "mock-ssh") {
		t.Fatalf("execute output = %+v", execOut)
	}
	if !strings.Contains(execOut.Command, "-J bastion") || !strings.Contains(execOut.Command, "remote-test") {
		t.Fatalf("execute command = %q; missing jump host or target", execOut.Command)
	}

	uploadOut, err := handleTransfer(request{
		Host:         "remote-test",
		LocalPath:    "README.md",
		RemotePath:   "/tmp/readme.md",
		Recursive:    true,
		ExtraSCPArgs: []string{"-P", "2222"},
	}, true)
	if err != nil {
		t.Fatalf("handleTransfer upload: %v", err)
	}
	if uploadOut.Action != "upload" || !strings.Contains(uploadOut.Command, "remote-test:/tmp/readme.md") {
		t.Fatalf("upload output = %+v", uploadOut)
	}

	downloadOut, err := handleTransfer(request{
		Host:       "remote-test",
		LocalPath:  "downloaded.md",
		RemotePath: "/tmp/readme.md",
	}, false)
	if err != nil {
		t.Fatalf("handleTransfer download: %v", err)
	}
	if downloadOut.Action != "download" || !strings.Contains(downloadOut.Command, "remote-test:/tmp/readme.md") {
		t.Fatalf("download output = %+v", downloadOut)
	}

	logData, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read mock log: %v", err)
	}
	log := string(logData)
	for _, want := range []string{"ssh|-o|BatchMode=yes", "scp|-r|-P|2222|README.md|remote-test:/tmp/readme.md", "scp|remote-test:/tmp/readme.md|downloaded.md"} {
		if !strings.Contains(log, want) {
			t.Fatalf("mock log missing %q in:\n%s", want, log)
		}
	}
}

func TestExecuteBatchModeFalseOmitsBatchModeAndMarksInteractive(t *testing.T) {
	logPath := setupMockOpenSSHPath(t)
	batchMode := false

	out, err := handleExecute(request{
		Host:      "remote-test",
		Command:   "hostname",
		BatchMode: &batchMode,
	})
	if err != nil {
		t.Fatalf("handleExecute batch_mode=false: %v", err)
	}
	if strings.Contains(out.Command, "BatchMode=yes") {
		t.Fatalf("execute command = %q; should omit BatchMode=yes", out.Command)
	}
	if !strings.Contains(out.Stderr, "interactive SSH") {
		t.Fatalf("stderr = %q; missing interactive note", out.Stderr)
	}
	logData, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read mock log: %v", err)
	}
	if strings.Contains(string(logData), "BatchMode=yes") {
		t.Fatalf("mock log should omit BatchMode=yes when batch_mode=false:\n%s", string(logData))
	}
}

func TestMockedSFTPTransferCapturesBatchFile(t *testing.T) {
	setupMockOpenSSHPath(t)

	out, err := handleSFTPTransfer(request{
		Host:          "remote-test",
		LocalPath:     "local dir",
		RemotePath:    "/remote dir",
		Recursive:     true,
		ExtraSFTPArgs: []string{"-P", "2222"},
	}, true)
	if err != nil {
		t.Fatalf("handleSFTPTransfer upload: %v", err)
	}
	if out.Action != "sftp_upload" || !strings.Contains(out.Command, "sftp -b") || !strings.Contains(out.Command, "-P 2222") {
		t.Fatalf("sftp output = %+v", out)
	}
	if !strings.Contains(out.Stdout, `put -r "local dir" "/remote dir"`) {
		t.Fatalf("sftp stdout = %q; missing batch put command", out.Stdout)
	}
}

func TestMockedClusterExecuteDedupesHostsAndReportsResults(t *testing.T) {
	setupMockOpenSSHPath(t)

	out, err := handleClusterExecute(request{
		Hosts:      []string{"remote-b", "remote-a", "remote-a"},
		Command:    "hostname && whoami",
		MaxWorkers: 4,
	})
	if err != nil {
		t.Fatalf("handleClusterExecute: %v", err)
	}
	if out["requested"].(int) != 2 || out["successes"].(int) != 2 || out["failures"].(int) != 0 {
		t.Fatalf("cluster summary = %+v", out)
	}
	data, err := json.Marshal(out["results"])
	if err != nil {
		t.Fatalf("marshal cluster results: %v", err)
	}
	var results []struct {
		Host   string        `json:"host"`
		Output commandOutput `json:"output"`
		Error  string        `json:"error,omitempty"`
	}
	if err := json.Unmarshal(data, &results); err != nil {
		t.Fatalf("unmarshal cluster results: %v", err)
	}
	if len(results) != 2 || results[0].Host != "remote-a" || results[1].Host != "remote-b" {
		t.Fatalf("cluster results = %+v", results)
	}
}

func TestMockedServerTransferDeployPublicKeyAndHealthCheck(t *testing.T) {
	setupMockOpenSSHPath(t)

	transferOut, err := handleServerTransfer(request{
		SourceHost: "builder-a",
		SourcePath: "/tmp/artifact.zip",
		DestHost:   "builder-b",
		DestPath:   "/tmp/artifact.zip",
		UseRsync:   true,
		Mode:       "hybrid",
	})
	if err != nil {
		t.Fatalf("handleServerTransfer: %v", err)
	}
	if transferOut.Action != "server_transfer" || !strings.Contains(transferOut.Command, "builder-a") || !strings.Contains(transferOut.Command, "rsync -az") {
		t.Fatalf("server transfer output = %+v", transferOut)
	}

	deployOut, err := handleDeployPublicKey(request{
		Host:      "remote-test",
		PublicKey: "ssh-ed25519 AAAATEST taste@example",
	})
	if err != nil {
		t.Fatalf("handleDeployPublicKey: %v", err)
	}
	if deployOut.Action != "deploy_public_key" || !strings.Contains(deployOut.Command, "authorized_keys") {
		t.Fatalf("deploy output = %+v", deployOut)
	}

	healthOut, err := handleHealthCheck(request{Host: "remote-test"})
	if err != nil {
		t.Fatalf("handleHealthCheck: %v", err)
	}
	if healthy, _ := healthOut["healthy"].(bool); !healthy {
		t.Fatalf("health output = %+v", healthOut)
	}
	output := healthOut["output"].(commandOutput)
	if output.Action != "execute" || !strings.Contains(output.Command, "tastecode-ssh-health") {
		t.Fatalf("health command output = %+v", output)
	}
}

func TestMockedTunnelStartListStatusAndStop(t *testing.T) {
	setupMockOpenSSHPath(t)
	t.Setenv("TASTECODE_SSH_STATE_DIR", t.TempDir())

	record, err := handleTunnelStart(request{
		Host:       "remote-test",
		LocalPort:  15432,
		RemoteHost: "127.0.0.1",
		RemotePort: 5432,
		TunnelID:   "pg-test",
	})
	if err != nil {
		t.Fatalf("handleTunnelStart: %v", err)
	}
	if record.ID != "pg-test" || record.PID <= 0 || !strings.Contains(record.Command, "-L 15432:127.0.0.1:5432") {
		t.Fatalf("tunnel record = %+v", record)
	}

	list, err := handleTunnelList(request{})
	if err != nil {
		t.Fatalf("handleTunnelList: %v", err)
	}
	if list["count"].(int) != 1 {
		t.Fatalf("tunnel list = %+v", list)
	}

	status, err := handleTunnelStatus(request{TunnelID: "pg-test"})
	if err != nil {
		t.Fatalf("handleTunnelStatus: %v", err)
	}
	if status.ID != "pg-test" || !status.Alive {
		t.Fatalf("tunnel status = %+v", status)
	}

	stopped, err := handleTunnelStop(request{TunnelID: "pg-test"})
	if err != nil {
		t.Fatalf("handleTunnelStop: %v", err)
	}
	if stopped["stopped"].(string) != "pg-test" {
		t.Fatalf("tunnel stop = %+v", stopped)
	}

	list, err = handleTunnelList(request{})
	if err != nil {
		t.Fatalf("handleTunnelList after stop: %v", err)
	}
	if list["count"].(int) != 0 {
		t.Fatalf("tunnel list after stop = %+v", list)
	}
}

func setupMockOpenSSHPath(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()
	logPath := filepath.Join(dir, "calls.log")
	sshScript := `#!/bin/sh
if [ "$1" = "-V" ]; then
  echo "OpenSSH_mock_9.9" >&2
  exit 0
fi
printf 'ssh' >> "$MOCK_OPENSSH_LOG"
for arg in "$@"; do printf '|%s' "$arg" >> "$MOCK_OPENSSH_LOG"; done
printf '
' >> "$MOCK_OPENSSH_LOG"
for arg in "$@"; do
  if [ "$arg" = "-N" ]; then
    while true; do sleep 1; done
  fi
done
printf 'mock-ssh'
for arg in "$@"; do printf ' %s' "$arg"; done
printf '
'
`
	scpScript := `#!/bin/sh
printf 'scp' >> "$MOCK_OPENSSH_LOG"
for arg in "$@"; do printf '|%s' "$arg" >> "$MOCK_OPENSSH_LOG"; done
printf '
' >> "$MOCK_OPENSSH_LOG"
printf 'mock-scp'
for arg in "$@"; do printf ' %s' "$arg"; done
printf '
'
`
	sftpScript := `#!/bin/sh
printf 'sftp' >> "$MOCK_OPENSSH_LOG"
batch=""
prev=""
for arg in "$@"; do
  printf '|%s' "$arg" >> "$MOCK_OPENSSH_LOG"
  if [ "$prev" = "-b" ]; then batch="$arg"; fi
  prev="$arg"
done
printf '
' >> "$MOCK_OPENSSH_LOG"
echo "mock-sftp"
if [ -n "$batch" ]; then cat "$batch"; fi
`
	writeMockExecutable(t, filepath.Join(dir, "ssh"), sshScript)
	writeMockExecutable(t, filepath.Join(dir, "scp"), scpScript)
	writeMockExecutable(t, filepath.Join(dir, "sftp"), sftpScript)
	t.Setenv("MOCK_OPENSSH_LOG", logPath)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return logPath
}

func writeMockExecutable(t *testing.T, path string, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0700); err != nil {
		t.Fatalf("write mock executable %s: %v", path, err)
	}
}
