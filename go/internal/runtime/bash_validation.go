// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// BashValidationResult enum (Allow/Block/Warn) validates shell commands against permission mode before execution, checking for dangerous patterns and workspace boundaries.
package runtime

import (
	"fmt"
	"strings"
)

// BashValidationResult represents the outcome of validating a bash command.
type BashValidationResult int

const (
	BashValidationAllow BashValidationResult = iota
	BashValidationBlock
	BashValidationWarn
)

// BashValidationResult.String returns the string representation used for display and logging.
func (r BashValidationResult) String() string {
	switch r {
	case BashValidationAllow:
		return "allow"
	case BashValidationBlock:
		return "block"
	case BashValidationWarn:
		return "warn"
	default:
		return "unknown"
	}
}

// BashValidationResultData carries a validation result with an optional message.
type BashValidationResultData struct {
	Result  BashValidationResult `json:"result"`
	Message string               `json:"message,omitempty"`
}

// bashAllow implements the bash allow operation.
func bashAllow() BashValidationResultData {
	return BashValidationResultData{Result: BashValidationAllow}
}

// bashBlock implements the bash block operation.
func bashBlock(reason string) BashValidationResultData {
	return BashValidationResultData{Result: BashValidationBlock, Message: reason}
}

// bashWarn implements the bash warn operation.
func bashWarn(message string) BashValidationResultData {
	return BashValidationResultData{Result: BashValidationWarn, Message: message}
}

// CommandIntent classifies the intent of a bash command.
type CommandIntent int

const (
	IntentReadOnly          CommandIntent = iota // Read-only operations
	IntentWrite                                  // File system writes
	IntentDestructive                            // Destructive operations
	IntentNetwork                                // Network operations
	IntentProcessManagement                      // Process management
	IntentPackageManagement                      // Package management
	IntentSystemAdmin                            // System administration
	IntentUnknown                                // Unknown command
)

// CommandIntent.String returns the string representation used for display and logging.
func (c CommandIntent) String() string {
	switch c {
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

var writeCommands = map[string]bool{
	"cp": true, "mv": true, "rm": true, "mkdir": true, "rmdir": true,
	"touch": true, "chmod": true, "chown": true, "chgrp": true, "ln": true,
	"install": true, "tee": true, "truncate": true, "shred": true,
	"mkfifo": true, "mknod": true, "dd": true,
}

var stateModifyingCommands = map[string]bool{
	"apt": true, "apt-get": true, "yum": true, "dnf": true, "pacman": true,
	"brew": true, "pip": true, "pip3": true, "npm": true, "yarn": true,
	"pnpm": true, "bun": true, "cargo": true, "gem": true, "go": true,
	"rustup": true, "docker": true, "systemctl": true, "service": true,
	"mount": true, "umount": true, "kill": true, "pkill": true, "killall": true,
	"reboot": true, "shutdown": true, "halt": true, "poweroff": true,
	"useradd": true, "userdel": true, "usermod": true, "groupadd": true,
	"groupdel": true, "crontab": true, "at": true,
}

var writeRedirections = []string{">", ">>", ">&"}

var gitReadOnlySubcommands = map[string]bool{
	"status": true, "log": true, "diff": true, "show": true,
	"branch": true, "tag": true, "stash": true, "remote": true,
	"fetch": true, "ls-files": true, "ls-tree": true, "cat-file": true,
	"rev-parse": true, "describe": true, "shortlog": true, "blame": true,
	"bisect": true, "reflog": true, "config": true,
}

var destructivePatterns = []struct {
	pattern string
	message string
}{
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

var alwaysDestructiveCommands = map[string]bool{"shred": true, "wipefs": true}

var semanticReadOnlyCommands = map[string]bool{
	"ls": true, "cat": true, "head": true, "tail": true, "less": true,
	"more": true, "wc": true, "sort": true, "uniq": true, "grep": true,
	"egrep": true, "fgrep": true, "find": true, "which": true, "whereis": true,
	"whatis": true, "man": true, "info": true, "file": true, "stat": true,
	"du": true, "df": true, "free": true, "uptime": true, "uname": true,
	"hostname": true, "whoami": true, "id": true, "groups": true, "env": true,
	"printenv": true, "echo": true, "printf": true, "date": true, "cal": true,
	"bc": true, "expr": true, "test": true, "true": true, "false": true,
	"pwd": true, "tree": true, "diff": true, "cmp": true, "md5sum": true,
	"sha256sum": true, "sha1sum": true, "xxd": true, "od": true, "hexdump": true,
	"strings": true, "readlink": true, "realpath": true, "basename": true,
	"dirname": true, "seq": true, "yes": true, "tput": true, "column": true,
	"jq": true, "yq": true, "xargs": true, "tr": true, "cut": true,
	"paste": true, "awk": true, "sed": true,
}

var networkCommands = map[string]bool{
	"curl": true, "wget": true, "ssh": true, "scp": true, "rsync": true,
	"ftp": true, "sftp": true, "nc": true, "ncat": true, "telnet": true,
	"ping": true, "traceroute": true, "dig": true, "nslookup": true,
	"host": true, "whois": true, "ifconfig": true, "ip": true, "netstat": true,
	"ss": true, "nmap": true,
}

var processCommands = map[string]bool{
	"kill": true, "pkill": true, "killall": true, "ps": true, "top": true,
	"htop": true, "bg": true, "fg": true, "jobs": true, "nohup": true,
	"disown": true, "wait": true, "nice": true, "renice": true,
}

var packageCommands = map[string]bool{
	"apt": true, "apt-get": true, "yum": true, "dnf": true, "pacman": true,
	"brew": true, "pip": true, "pip3": true, "npm": true, "yarn": true,
	"pnpm": true, "bun": true, "cargo": true, "gem": true, "go": true,
	"rustup": true, "snap": true, "flatpak": true,
}

var systemAdminCommands = map[string]bool{
	"sudo": true, "su": true, "chroot": true, "mount": true, "umount": true,
	"fdisk": true, "parted": true, "lsblk": true, "blkid": true,
	"systemctl": true, "service": true, "journalctl": true, "dmesg": true,
	"modprobe": true, "insmod": true, "rmmod": true, "iptables": true,
	"ufw": true, "firewall-cmd": true, "sysctl": true, "crontab": true,
	"at": true, "useradd": true, "userdel": true, "usermod": true,
	"groupadd": true, "groupdel": true, "passwd": true, "visudo": true,
}

// ValidateReadOnly checks if a command is allowed in read-only mode.
func ValidateReadOnly(command string, mode PermissionMode) BashValidationResultData {
	if mode != PermissionReadOnly {
		return bashAllow()
	}

	firstCommand := extractFirstCommand(command)

	if writeCommands[firstCommand] {
		return bashBlock(fmt.Sprintf("Command '%s' modifies the filesystem and is not allowed in read-only mode", firstCommand))
	}

	if stateModifyingCommands[firstCommand] {
		return bashBlock(fmt.Sprintf("Command '%s' modifies system state and is not allowed in read-only mode", firstCommand))
	}

	// Check for sudo wrapping write commands.
	if firstCommand == "sudo" {
		inner := extractSudoInner(command)
		if inner != "" {
			result := ValidateReadOnly(inner, mode)
			if result.Result != BashValidationAllow {
				return result
			}
		}
	}

	// Check for write redirections.
	for _, redir := range writeRedirections {
		if strings.Contains(command, redir) {
			return bashBlock(fmt.Sprintf("Command contains write redirection '%s' which is not allowed in read-only mode", redir))
		}
	}

	// Check for git commands that modify state.
	if firstCommand == "git" {
		return validateGitReadOnly(command)
	}

	return bashAllow()
}

// validateGitReadOnly implements the validate git read only operation.
func validateGitReadOnly(command string) BashValidationResultData {
	parts := strings.Fields(command)
	for i, p := range parts[1:] {
		if !strings.HasPrefix(p, "-") {
			subcommand := parts[i+1]
			if gitReadOnlySubcommands[subcommand] {
				return bashAllow()
			}
			return bashBlock(fmt.Sprintf("Git subcommand '%s' modifies repository state and is not allowed in read-only mode", subcommand))
		}
	}
	return bashAllow() // bare "git" is fine
}

// CheckDestructive warns if a command looks destructive.
func CheckDestructive(command string) BashValidationResultData {
	for _, dp := range destructivePatterns {
		if strings.Contains(command, dp.pattern) {
			return bashWarn(fmt.Sprintf("Destructive command detected: %s", dp.message))
		}
	}

	firstCommand := extractFirstCommand(command)
	if alwaysDestructiveCommands[firstCommand] {
		return bashWarn(fmt.Sprintf("Command '%s' is inherently destructive and may cause data loss", firstCommand))
	}

	// Check for "rm -rf" with broad targets.
	if strings.Contains(command, "rm ") && strings.Contains(command, "-r") && strings.Contains(command, "-f") {
		return bashWarn("Recursive forced deletion detected — verify the target path is correct")
	}

	return bashAllow()
}

// ValidateMode checks if a command is consistent with the given permission mode.
func ValidateBashMode(command string, mode PermissionMode) BashValidationResultData {
	switch mode {
	case PermissionReadOnly:
		return ValidateReadOnly(command, mode)
	case PermissionWorkspaceWrite:
		if commandTargetsOutsideWorkspace(command) {
			return bashWarn("Command appears to target files outside the workspace — requires elevated permission")
		}
		return bashAllow()
	default:
		return bashAllow()
	}
}

// commandTargetsOutsideWorkspace implements the command targets outside workspace operation.
func commandTargetsOutsideWorkspace(command string) bool {
	systemPaths := []string{
		"/etc/", "/usr/", "/var/", "/boot/", "/sys/", "/proc/",
		"/dev/", "/sbin/", "/lib/", "/opt/",
	}

	firstCommand := extractFirstCommand(command)
	isWriteCmd := writeCommands[firstCommand] || stateModifyingCommands[firstCommand]

	if !isWriteCmd {
		return false
	}

	for _, sp := range systemPaths {
		if strings.Contains(command, sp) {
			return true
		}
	}

	return false
}

// ValidateSed validates sed expressions for safety.
func ValidateSed(command string, mode PermissionMode) BashValidationResultData {
	firstCommand := extractFirstCommand(command)
	if firstCommand != "sed" {
		return bashAllow()
	}

	if mode == PermissionReadOnly && strings.Contains(command, " -i") {
		return bashBlock("sed -i (in-place editing) is not allowed in read-only mode")
	}

	return bashAllow()
}

// ValidatePaths validates that command paths don't include suspicious traversal patterns.
func ValidateBashPaths(command string, workspace string) BashValidationResultData {
	if strings.Contains(command, "../") {
		if !strings.Contains(command, workspace) {
			return bashWarn("Command contains directory traversal pattern '../' — verify the target path resolves within the workspace")
		}
	}

	if strings.Contains(command, "~/") || strings.Contains(command, "$HOME") {
		return bashWarn("Command references home directory — verify it stays within the workspace scope")
	}

	return bashAllow()
}

// ClassifyCommand classifies the semantic intent of a bash command.
func ClassifyBashCommand(command string) CommandIntent {
	firstCommand := extractFirstCommand(command)
	return classifyByFirstCommand(firstCommand, command)
}

// classifyByFirstCommand implements the classify by first command operation.
func classifyByFirstCommand(firstCommand, command string) CommandIntent {
	if semanticReadOnlyCommands[firstCommand] {
		if firstCommand == "sed" && strings.Contains(command, " -i") {
			return IntentWrite
		}
		return IntentReadOnly
	}

	if alwaysDestructiveCommands[firstCommand] || firstCommand == "rm" {
		return IntentDestructive
	}

	if writeCommands[firstCommand] {
		return IntentWrite
	}

	if networkCommands[firstCommand] {
		return IntentNetwork
	}

	if processCommands[firstCommand] {
		return IntentProcessManagement
	}

	if packageCommands[firstCommand] {
		return IntentPackageManagement
	}

	if systemAdminCommands[firstCommand] {
		return IntentSystemAdmin
	}

	if firstCommand == "git" {
		return classifyGitCommand(command)
	}

	return IntentUnknown
}

// classifyGitCommand implements the classify git command operation.
func classifyGitCommand(command string) CommandIntent {
	parts := strings.Fields(command)
	for i, p := range parts[1:] {
		if !strings.HasPrefix(p, "-") {
			subcommand := parts[i+1]
			if gitReadOnlySubcommands[subcommand] {
				return IntentReadOnly
			}
			return IntentWrite
		}
	}
	return IntentWrite
}

// ValidateBashCommand runs the full validation pipeline on a bash command.
func ValidateBashCommand(command string, mode PermissionMode, workspace string) BashValidationResultData {
	result := ValidateBashMode(command, mode)
	if result.Result != BashValidationAllow {
		return result
	}

	result = ValidateSed(command, mode)
	if result.Result != BashValidationAllow {
		return result
	}

	result = CheckDestructive(command)
	if result.Result != BashValidationAllow {
		return result
	}

	return ValidateBashPaths(command, workspace)
}

// extractFirstCommand extracts the first bare command from a pipeline/chain.
func extractFirstCommand(command string) string {
	remaining := strings.TrimSpace(command)

	// Skip leading environment variable assignments (KEY=val cmd ...).
	for {
		next := strings.TrimLeft(remaining, " \t")
		eqPos := strings.Index(next, "=")
		if eqPos <= 0 {
			break
		}
		beforeEq := next[:eqPos]
		if len(beforeEq) > 0 && isBashEnvVarName(beforeEq) {
			afterEq := next[eqPos+1:]
			endIdx := findEndOfValue(afterEq)
			if endIdx != -1 {
				remaining = afterEq[endIdx:]
				continue
			}
			return ""
		}
		break
	}

	parts := strings.Fields(remaining)
	if len(parts) == 0 {
		return ""
	}
	return parts[0]
}

// isBashEnvVarName implements the is bash env var name operation.
func isBashEnvVarName(s string) bool {
	for _, c := range s {
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_') {
			return false
		}
	}
	return true
}

// extractSudoInner extracts the command following "sudo".
func extractSudoInner(command string) string {
	parts := strings.Fields(command)
	for i, p := range parts {
		if p == "sudo" && i+1 < len(parts) {
			// Skip flags after sudo.
			for j := i + 1; j < len(parts); j++ {
				if !strings.HasPrefix(parts[j], "-") {
					offset := strings.Index(command, parts[j])
					if offset >= 0 {
						return command[offset:]
					}
					break
				}
			}
		}
	}
	return ""
}

// findEndOfValue finds the end of a value in `KEY=value rest`.
func findEndOfValue(s string) int {
	s = strings.TrimLeft(s, " \t")
	if len(s) == 0 {
		return -1
	}

	first := s[0]
	if first == '"' || first == '\'' {
		quote := first
		i := 1
		for i < len(s) {
			if s[i] == quote && (i == 0 || s[i-1] != '\\') {
				i++
				for i < len(s) && !isBashWhitespace(byte(s[i])) {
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

	idx := strings.IndexFunc(s, func(r rune) bool { return r == ' ' || r == '\t' })
	if idx >= 0 {
		return idx
	}
	return -1
}

// isBashWhitespace implements the is bash whitespace operation.
func isBashWhitespace(b byte) bool {
	return b == ' ' || b == '\t'
}
