// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// PermissionMode enum (ReadOnly/WorkspaceWrite/DangerFull) and ValidationResult validates bash commands against active permission policy, checking for path traversal, dangerous patterns, and workspace boundary violations.
package tools

import (
	"path/filepath"
	"strings"
)

// PermissionMode defines the level of access granted to bash commands.
type PermissionMode string

const (
	PermissionReadOnly       PermissionMode = "readonly"
	PermissionWorkspaceWrite PermissionMode = "workspace_write"
	PermissionDangerFull     PermissionMode = "danger_full_access"
)

// ValidationResult represents the outcome of validating a bash command.
type ValidationResult struct {
	Action  ValidationAction // Allow, Block, or Warn
	Message string           // Reason for block/warn, empty for Allow
}

// ValidationAction indicates what should happen with the validated command.
type ValidationAction int

const (
	ValidateAllow ValidationAction = iota
	ValidateBlock
	ValidateWarn
)

// ValidationResult.IsAllowed reports whether allowed for the ValidationResult receiver.
func (v ValidationResult) IsAllowed() bool { return v.Action == ValidateAllow }

// ValidationResult.IsBlocked reports whether blocked for the ValidationResult receiver.
func (v ValidationResult) IsBlocked() bool { return v.Action == ValidateBlock }

// ValidationResult.IsWarned reports whether warned for the ValidationResult receiver.
func (v ValidationResult) IsWarned() bool { return v.Action == ValidateWarn }

// ---------------------------------------------------------------------------
// readOnlyValidation — block write-like commands in read-only mode
// ---------------------------------------------------------------------------

var writeCommands = []string{
	"cp", "mv", "rm", "mkdir", "rmdir", "touch", "chmod", "chown", "chgrp",
	"ln", "install", "tee", "truncate", "shred", "mkfifo", "mknod", "dd",
}

var stateModifyingCommands = []string{
	"apt", "apt-get", "yum", "dnf", "pacman", "brew", "pip", "pip3",
	"npm", "yarn", "pnpm", "bun", "cargo", "gem", "go", "rustup",
	"docker", "systemctl", "service", "mount", "umount",
	"kill", "pkill", "killall", "reboot", "shutdown", "halt", "poweroff",
	"useradd", "userdel", "usermod", "groupadd", "groupdel",
	"crontab", "at",
}

var writeRedirections = []string{">", ">>", ">&"}

// gitReadOnlySubcommands lists git subcommands that are safe in read-only mode.
var gitReadOnlySubcommands = map[string]bool{
	"status": true, "log": true, "diff": true, "show": true, "branch": true,
	"tag": true, "stash": true, "remote": true, "fetch": true, "ls-files": true,
	"ls-tree": true, "cat-file": true, "rev-parse": true, "describe": true,
	"shortlog": true, "blame": true, "bisect": true, "reflog": true, "config": true,
}

// validateReadOnly implements the validate read only operation.
func validateReadOnly(command string, mode PermissionMode) ValidationResult {
	if mode != PermissionReadOnly {
		return ValidationResult{Action: ValidateAllow}
	}

	first := extractFirstCommand(command)

	for _, cmd := range writeCommands {
		if first == cmd {
			return ValidationResult{
				Action:  ValidateBlock,
				Message: "Command '" + cmd + "' modifies the filesystem and is not allowed in read-only mode",
			}
		}
	}

	for _, cmd := range stateModifyingCommands {
		if first == cmd {
			return ValidationResult{
				Action:  ValidateBlock,
				Message: "Command '" + cmd + "' modifies system state and is not allowed in read-only mode",
			}
		}
	}

	// Check sudo-wrapped write commands.
	if first == "sudo" {
		inner := extractSudoInner(command)
		if inner != "" {
			innerResult := validateReadOnly(inner, mode)
			if !innerResult.IsAllowed() {
				return innerResult
			}
		}
	}

	for _, redir := range writeRedirections {
		if strings.Contains(command, redir) {
			return ValidationResult{
				Action:  ValidateBlock,
				Message: "Command contains write redirection '" + redir + "' which is not allowed in read-only mode",
			}
		}
	}

	// Check git commands.
	if first == "git" {
		return validateGitReadOnly(command)
	}

	return ValidationResult{Action: ValidateAllow}
}

// validateGitReadOnly implements the validate git read only operation.
func validateGitReadOnly(command string) ValidationResult {
	parts := strings.Fields(command)
	for i := 1; i < len(parts); i++ {
		if !strings.HasPrefix(parts[i], "-") {
			sub := parts[i]
			if gitReadOnlySubcommands[sub] {
				return ValidationResult{Action: ValidateAllow}
			}
			return ValidationResult{
				Action:  ValidateBlock,
				Message: "Git subcommand '" + sub + "' modifies repository state and is not allowed in read-only mode",
			}
		}
	}
	return ValidationResult{Action: ValidateAllow} // bare "git" is fine
}

// ---------------------------------------------------------------------------
// destructiveCommandWarning — flag dangerous destructive commands
// ---------------------------------------------------------------------------

type destructivePattern struct {
	pattern string
	warning string
}

var destructivePatterns = []destructivePattern{
	{"rm -rf /", "Recursive forced deletion at root — this will destroy the system"},
	{"rm -rf ~", "Recursive forced deletion of home directory"},
	{"rm -rf *", "Recursive forced deletion of all files in current directory"},
	{"rm -rf .", "Recursive forced deletion of current directory"},
	{"mkfs", "Filesystem creation will destroy existing data on the device"},
	{"dd if=", "Direct disk write — can overwrite partitions or devices"},
	{"> /dev/sd", "Writing to raw disk device"},
	{"chmod -R 777", "Recursively setting world-writable permissions"},
	{"chmod -R 000", "Recursively removing all permissions"},
	{":(){ :|:& };:", "Fork bomb — will crash the system"},
}

var alwaysDestructiveCommands = []string{"shred", "wipefs"}

// checkDestructive implements the check destructive operation.
func checkDestructive(command string) ValidationResult {
	for _, dp := range destructivePatterns {
		if strings.Contains(command, dp.pattern) {
			return ValidationResult{
				Action:  ValidateWarn,
				Message: "Destructive command detected: " + dp.warning,
			}
		}
	}

	first := extractFirstCommand(command)
	for _, cmd := range alwaysDestructiveCommands {
		if first == cmd {
			return ValidationResult{
				Action:  ValidateWarn,
				Message: "Command '" + cmd + "' is inherently destructive and may cause data loss",
			}
		}
	}

	// Check for "rm -rf" with broad targets.
	if strings.Contains(command, "rm ") && strings.Contains(command, "-r") && strings.Contains(command, "-f") {
		return ValidationResult{
			Action:  ValidateWarn,
			Message: "Recursive forced deletion detected — verify the target path is correct",
		}
	}

	return ValidationResult{Action: ValidateAllow}
}

// ---------------------------------------------------------------------------
// modeValidation — enforce permission mode constraints on commands
// ---------------------------------------------------------------------------

var systemPaths = []string{"/etc/", "/usr/", "/var/", "/boot/", "/sys/", "/proc/", "/dev/", "/sbin/", "/lib/", "/opt/"}

// validateMode implements the validate mode operation.
func validateMode(command string, mode PermissionMode) ValidationResult {
	switch mode {
	case PermissionReadOnly:
		return validateReadOnly(command, mode)
	case PermissionWorkspaceWrite:
		if commandTargetsOutsideWorkspace(command) {
			return ValidationResult{
				Action:  ValidateWarn,
				Message: "Command appears to target files outside the workspace — requires elevated permission",
			}
		}
		return ValidationResult{Action: ValidateAllow}
	default: // DangerFullAccess or others
		return ValidationResult{Action: ValidateAllow}
	}
}

// commandTargetsOutsideWorkspace implements the command targets outside workspace operation.
func commandTargetsOutsideWorkspace(command string) bool {
	first := extractFirstCommand(command)
	isWriteCmd := false
	for _, cmd := range writeCommands {
		if first == cmd {
			isWriteCmd = true
			break
		}
	}
	if !isWriteCmd {
		for _, cmd := range stateModifyingCommands {
			if first == cmd {
				isWriteCmd = true
				break
			}
		}
	}

	if !isWriteCmd {
		return false
	}

	for _, sysPath := range systemPaths {
		if strings.Contains(command, sysPath) {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// sedValidation — validate sed expressions before execution
// ---------------------------------------------------------------------------

func validateSed(command string, mode PermissionMode) ValidationResult {
	first := extractFirstCommand(command)
	if first != "sed" {
		return ValidationResult{Action: ValidateAllow}
	}

	if mode == PermissionReadOnly && strings.Contains(command, " -i") {
		return ValidationResult{
			Action:  ValidateBlock,
			Message: "sed -i (in-place editing) is not allowed in read-only mode",
		}
	}

	return ValidationResult{Action: ValidateAllow}
}

// ---------------------------------------------------------------------------
// pathValidation — detect suspicious path patterns
// ---------------------------------------------------------------------------

func validatePaths(command string, workspace string) ValidationResult {
	workspaceAbs := filepath.Clean(workspace)

	if strings.Contains(command, "../") {
		if !strings.Contains(command, workspaceAbs) && !strings.HasPrefix(command, ".") {
			return ValidationResult{
				Action:  ValidateWarn,
				Message: "Command contains directory traversal pattern '../' — verify the target path resolves within the workspace",
			}
		}
	}

	if strings.Contains(command, "~/") || strings.Contains(command, "$HOME") {
		return ValidationResult{
			Action:  ValidateWarn,
			Message: "Command references home directory — verify it stays within the workspace scope",
		}
	}

	return ValidationResult{Action: ValidateAllow}
}

// ---------------------------------------------------------------------------
// commandSemantics — classify command intent
// ---------------------------------------------------------------------------

// CommandIntent classifies a bash command's semantic purpose.
type CommandIntent int

const (
	IntentReadOnly CommandIntent = iota
	IntentWrite
	IntentDestructive
	IntentNetwork
	IntentProcessManagement
	IntentPackageManagement
	IntentSystemAdmin
	IntentUnknown
)

// CommandIntent.String returns the string representation used for display and logging.
func (i CommandIntent) String() string {
	switch i {
	case IntentReadOnly:
		return "read_only"
	case IntentWrite:
		return "write"
	case IntentDestructive:
		return "destructive"
	case IntentNetwork:
		return "network"
	case IntentProcessManagement:
		return "process_management"
	case IntentPackageManagement:
		return "package_management"
	case IntentSystemAdmin:
		return "system_admin"
	default:
		return "unknown"
	}
}

var semanticReadOnlyCommands = map[string]struct{}{
	"ls": {}, "cat": {}, "head": {}, "tail": {}, "less": {}, "more": {}, "wc": {}, "sort": {}, "uniq": {},
	"grep": {}, "egrep": {}, "fgrep": {}, "find": {}, "which": {}, "whereis": {}, "whatis": {},
	"man": {}, "info": {}, "file": {}, "stat": {}, "du": {}, "df": {}, "free": {}, "uptime": {},
	"uname": {}, "hostname": {}, "whoami": {}, "id": {}, "groups": {}, "env": {}, "printenv": {},
	"echo": {}, "printf": {}, "date": {}, "cal": {}, "bc": {}, "expr": {}, "test": {}, "true": {},
	"false": {}, "pwd": {}, "tree": {}, "diff": {}, "cmp": {}, "md5sum": {}, "sha256sum": {},
	"sha1sum": {}, "xxd": {}, "od": {}, "hexdump": {}, "strings": {}, "readlink": {},
	"realpath": {}, "basename": {}, "dirname": {}, "seq": {}, "yes": {}, "tput": {},
	"column": {}, "jq": {}, "yq": {}, "xargs": {}, "tr": {}, "cut": {}, "paste": {}, "awk": {}, "sed": {},
}

// isReadOnlyCommand implements the is read only command operation.
func isReadOnlyCommand(cmd string) bool {
	_, ok := semanticReadOnlyCommands[cmd]
	return ok
}

var networkCommands = []string{
	"curl", "wget", "ssh", "scp", "rsync", "ftp", "sftp", "nc", "ncat",
	"telnet", "ping", "traceroute", "dig", "nslookup", "host", "whois",
	"ifconfig", "ip", "netstat", "ss", "nmap",
}

var processCommands = []string{
	"kill", "pkill", "killall", "ps", "top", "htop", "bg", "fg", "jobs",
	"nohup", "disown", "wait", "nice", "renice",
}

var packageCommands = []string{
	"apt", "apt-get", "yum", "dnf", "pacman", "brew", "pip", "pip3",
	"npm", "yarn", "pnpm", "bun", "cargo", "gem", "go", "rustup",
	"snap", "flatpak",
}

var systemAdminCommands = []string{
	"sudo", "su", "chroot", "mount", "umount", "fdisk", "parted",
	"lsblk", "blkid", "systemctl", "service", "journalctl", "dmesg",
	"modprobe", "insmod", "rmmod", "iptables", "ufw", "firewall-cmd",
	"sysctl", "crontab", "at", "useradd", "userdel", "usermod",
	"groupadd", "groupdel", "passwd", "visudo",
}

// ClassifyCommand classifies the semantic intent of a bash command.
func ClassifyCommand(command string) CommandIntent {
	first := extractFirstCommand(command)
	return classifyByFirst(first, command)
}

// classifyByFirst implements the classify by first operation.
func classifyByFirst(first, command string) CommandIntent {
	if isReadOnlyCommand(first) {
		if first == "sed" && strings.Contains(command, " -i") {
			return IntentWrite
		}
		return IntentReadOnly
	}

	for _, cmd := range alwaysDestructiveCommands {
		if first == cmd || first == "rm" {
			return IntentDestructive
		}
	}

	for _, cmd := range writeCommands {
		if first == cmd {
			return IntentWrite
		}
	}

	for _, cmd := range networkCommands {
		if first == cmd {
			return IntentNetwork
		}
	}

	for _, cmd := range processCommands {
		if first == cmd {
			return IntentProcessManagement
		}
	}

	for _, cmd := range packageCommands {
		if first == cmd {
			return IntentPackageManagement
		}
	}

	for _, cmd := range systemAdminCommands {
		if first == cmd {
			return IntentSystemAdmin
		}
	}

	if first == "git" {
		parts := strings.Fields(command)
		for i := 1; i < len(parts); i++ {
			if !strings.HasPrefix(parts[i], "-") {
				sub := parts[i]
				if gitReadOnlySubcommands[sub] {
					return IntentReadOnly
				}
				return IntentWrite
			}
		}
		return IntentReadOnly // bare "git" is fine
	}

	return IntentUnknown
}

// ---------------------------------------------------------------------------
// Pipeline: run all validations
// ---------------------------------------------------------------------------

// ValidateCommand runs the full validation pipeline on a bash command.
func ValidateCommand(command string, mode PermissionMode, workspace string) ValidationResult {
	result := validateMode(command, mode)
	if !result.IsAllowed() {
		return result
	}

	result = validateSed(command, mode)
	if !result.IsAllowed() {
		return result
	}

	result = checkDestructive(command)
	if !result.IsAllowed() {
		return result
	}

	return validatePaths(command, workspace)
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func extractFirstCommand(command string) string {
	trimmed := strings.TrimSpace(command)

	// Skip leading environment variable assignments (KEY=val cmd ...).
	remaining := trimmed
	for {
		next := strings.TrimLeft(remaining, " \t")
		if len(next) == 0 {
			break
		}
		if eqPos := strings.IndexByte(next, '='); eqPos >= 0 {
			beforeEq := next[:eqPos]
			validEnvVar := true
			for _, c := range beforeEq {
				if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_') {
					validEnvVar = false
					break
				}
			}
			if validEnvVar && len(beforeEq) > 0 {
				afterEq := next[eqPos+1:]
				spaceIdx := findEndOfValue(afterEq)
				if spaceIdx >= 0 {
					remaining = afterEq[spaceIdx:]
					continue
				}
				return "" // no actual command found
			}
		}
		break
	}

	fields := strings.Fields(remaining)
	if len(fields) == 0 {
		return ""
	}
	return fields[0]
}

// extractSudoInner implements the extract sudo inner operation.
func extractSudoInner(command string) string {
	parts := strings.Fields(command)
	for i, p := range parts {
		if p == "sudo" && i+1 < len(parts) {
			rest := parts[i+1:]
			for _, part := range rest {
				if !strings.HasPrefix(part, "-") {
					idx := strings.Index(command, part)
					if idx >= 0 {
						return command[idx:]
					}
					return part
				}
			}
			return ""
		}
	}
	return ""
}

// findEndOfValue implements the find end of value operation.
func findEndOfValue(s string) int {
	s = strings.TrimLeft(s, " \t")
	if len(s) == 0 {
		return -1
	}

	first := s[0]
	if first == '"' || first == '\'' {
		i := 1
		for i < len(s) {
			if s[i] == first && (i > 0 && s[i-1] != '\\') {
				i++
				for i < len(s) && !isWhitespaceByte(s[i]) {
					i++
				}
				if i < len(s) {
					return i
				}
				return -1
			}
			i++
		}
		return -1
	}

	for i, c := range s {
		if isWhitespace(c) {
			return i
		}
	}
	return -1
}

// isWhitespaceByte implements the is whitespace byte operation.
func isWhitespaceByte(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r'
}

// isWhitespace implements the is whitespace operation.
func isWhitespace(c rune) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r'
}
