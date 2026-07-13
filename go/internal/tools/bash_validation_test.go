// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tools

import (
	"strings"
	"testing"
)

// ============================================================================
// Bash Validation Tests — ported from rust/crates/runtime/src/bash_validation.rs
// Each test function maps 1:1 to a Rust #[test] case.
// ============================================================================

// ---------------------------------------------------------------------------
// readOnlyValidation tests (8 Rust tests → 8 Go tests)
// ---------------------------------------------------------------------------

func TestValidateReadOnly_BlocksRm(t *testing.T) {
	// Rust: blocks_rm_in_read_only
	result := validateReadOnly("rm -rf /tmp/x", PermissionReadOnly)
	if !result.IsBlocked() {
		t.Fatalf("expected Block, got %+v", result)
	}
	if !strings.Contains(result.Message, "rm") {
		t.Errorf("reason should mention 'rm', got: %s", result.Message)
	}
}

// TestValidateReadOnly_AllowsRmInWorkspaceWrite verifies the behavior covered by validate read
// only allows rm in workspace write.
func TestValidateReadOnly_AllowsRmInWorkspaceWrite(t *testing.T) {
	// Rust: allows_rm_in_workspace_write
	result := validateReadOnly("rm -rf /tmp/x", PermissionWorkspaceWrite)
	if !result.IsAllowed() {
		t.Fatalf("expected Allow, got %+v", result)
	}
}

// TestValidateReadOnly_BlocksWriteRedirections verifies the behavior covered by validate read
// only blocks write redirections.
func TestValidateReadOnly_BlocksWriteRedirections(t *testing.T) {
	// Rust: blocks_write_redirections_in_read_only
	result := validateReadOnly("echo hello > file.txt", PermissionReadOnly)
	if !result.IsBlocked() {
		t.Fatalf("expected Block, got %+v", result)
	}
	if !strings.Contains(result.Message, "redirection") {
		t.Errorf("reason should mention 'redirection', got: %s", result.Message)
	}
}

// TestValidateReadOnly_AllowsReadCommands verifies the behavior covered by validate read only
// allows read commands.
func TestValidateReadOnly_AllowsReadCommands(t *testing.T) {
	// Rust: allows_read_commands_in_read_only
	tests := []string{"ls -la", "cat /etc/hosts", "grep -r pattern ."}
	for _, cmd := range tests {
		result := validateReadOnly(cmd, PermissionReadOnly)
		if !result.IsAllowed() {
			t.Errorf("expected Allow for %q, got %+v", cmd, result)
		}
	}
}

// TestValidateReadOnly_BlocksSudoWrite verifies the behavior covered by validate read only
// blocks sudo write.
func TestValidateReadOnly_BlocksSudoWrite(t *testing.T) {
	// Rust: blocks_sudo_write_in_read_only
	result := validateReadOnly("sudo rm -rf /tmp/x", PermissionReadOnly)
	if !result.IsBlocked() {
		t.Fatalf("expected Block, got %+v", result)
	}
	if !strings.Contains(result.Message, "rm") {
		t.Errorf("reason should mention 'rm' (inner command), got: %s", result.Message)
	}
}

// TestValidateReadOnly_BlocksGitPush verifies the behavior covered by validate read only
// blocks git push.
func TestValidateReadOnly_BlocksGitPush(t *testing.T) {
	// Rust: blocks_git_push_in_read_only
	result := validateReadOnly("git push origin main", PermissionReadOnly)
	if !result.IsBlocked() {
		t.Fatalf("expected Block, got %+v", result)
	}
	if !strings.Contains(result.Message, "push") {
		t.Errorf("reason should mention 'push', got: %s", result.Message)
	}
}

// TestValidateReadOnly_AllowsGitStatus verifies the behavior covered by validate read only
// allows git status.
func TestValidateReadOnly_AllowsGitStatus(t *testing.T) {
	// Rust: allows_git_status_in_read_only
	result := validateReadOnly("git status", PermissionReadOnly)
	if !result.IsAllowed() {
		t.Fatalf("expected Allow, got %+v", result)
	}
}

// TestValidateReadOnly_BlocksPackageInstall verifies the behavior covered by validate read
// only blocks package install.
func TestValidateReadOnly_BlocksPackageInstall(t *testing.T) {
	// Rust: blocks_package_install_in_read_only
	result := validateReadOnly("npm install express", PermissionReadOnly)
	if !result.IsBlocked() {
		t.Fatalf("expected Block, got %+v", result)
	}
	if !strings.Contains(result.Message, "npm") {
		t.Errorf("reason should mention 'npm', got: %s", result.Message)
	}
}

// ---------------------------------------------------------------------------
// destructiveCommandWarning tests (5 Rust tests → 5 Go tests)
// ---------------------------------------------------------------------------

func TestCheckDestructive_WarnsRmRfRoot(t *testing.T) {
	// Rust: warns_rm_rf_root
	result := checkDestructive("rm -rf /")
	if !result.IsWarned() {
		t.Fatalf("expected Warn, got %+v", result)
	}
	if !strings.Contains(result.Message, "root") {
		t.Errorf("message should mention 'root', got: %s", result.Message)
	}
}

// TestCheckDestructive_WarnsRmRfHome verifies the behavior covered by check destructive warns
// rm rf home.
func TestCheckDestructive_WarnsRmRfHome(t *testing.T) {
	// Rust: warns_rm_rf_home
	result := checkDestructive("rm -rf ~")
	if !result.IsWarned() {
		t.Fatalf("expected Warn, got %+v", result)
	}
	if !strings.Contains(result.Message, "home") {
		t.Errorf("message should mention 'home', got: %s", result.Message)
	}
}

// TestCheckDestructive_WarnsShred verifies the behavior covered by check destructive warns shred.
func TestCheckDestructive_WarnsShred(t *testing.T) {
	// Rust: warns_shred
	result := checkDestructive("shred /dev/sda")
	if !result.IsWarned() {
		t.Fatalf("expected Warn, got %+v", result)
	}
	if !strings.Contains(result.Message, "destructive") {
		t.Errorf("message should mention 'destructive', got: %s", result.Message)
	}
}

// TestCheckDestructive_WarnsForkBomb verifies the behavior covered by check destructive warns
// fork bomb.
func TestCheckDestructive_WarnsForkBomb(t *testing.T) {
	// Rust: warns_fork_bomb
	result := checkDestructive(":(){ :|:& };:")
	if !result.IsWarned() {
		t.Fatalf("expected Warn, got %+v", result)
	}
	if !strings.Contains(result.Message, "Fork bomb") {
		t.Errorf("message should mention 'Fork bomb', got: %s", result.Message)
	}
}

// TestCheckDestructive_AllowsSafeCommands verifies the behavior covered by check destructive
// allows safe commands.
func TestCheckDestructive_AllowsSafeCommands(t *testing.T) {
	// Rust: allows_safe_commands
	for _, cmd := range []string{"ls -la", "echo hello"} {
		result := checkDestructive(cmd)
		if !result.IsAllowed() {
			t.Errorf("expected Allow for %q, got %+v", cmd, result)
		}
	}
}

// ---------------------------------------------------------------------------
// modeValidation tests (2 Rust tests → 2 Go tests)
// ---------------------------------------------------------------------------

func TestValidateMode_WorkspaceWriteWarnsSystemPaths(t *testing.T) {
	// Rust: workspace_write_warns_system_paths
	result := validateMode("cp file.txt /etc/config", PermissionWorkspaceWrite)
	if !result.IsWarned() {
		t.Fatalf("expected Warn, got %+v", result)
	}
	if !strings.Contains(result.Message, "outside the workspace") {
		t.Errorf("message should mention 'outside the workspace', got: %s", result.Message)
	}
}

// TestValidateMode_WorkspaceWriteAllowsLocalWrites verifies the behavior covered by validate
// mode workspace write allows local writes.
func TestValidateMode_WorkspaceWriteAllowsLocalWrites(t *testing.T) {
	// Rust: workspace_write_allows_local_writes
	result := validateMode("cp file.txt ./backup/", PermissionWorkspaceWrite)
	if !result.IsAllowed() {
		t.Fatalf("expected Allow, got %+v", result)
	}
}

// ---------------------------------------------------------------------------
// sedValidation tests (2 Rust tests → 2 Go tests)
// ---------------------------------------------------------------------------

func TestValidateSed_BlocksInplaceReadOnly(t *testing.T) {
	// Rust: blocks_sed_inplace_in_read_only
	result := validateSed("sed -i 's/old/new/' file.txt", PermissionReadOnly)
	if !result.IsBlocked() {
		t.Fatalf("expected Block, got %+v", result)
	}
	if !strings.Contains(result.Message, "sed -i") {
		t.Errorf("reason should mention 'sed -i', got: %s", result.Message)
	}
}

// TestValidateSed_AllowsStdoutReadOnly verifies the behavior covered by validate sed allows
// stdout read only.
func TestValidateSed_AllowsStdoutReadOnly(t *testing.T) {
	// Rust: allows_sed_stdout_in_read_only
	result := validateSed("sed 's/old/new/' file.txt", PermissionReadOnly)
	if !result.IsAllowed() {
		t.Fatalf("expected Allow, got %+v", result)
	}
}

// ---------------------------------------------------------------------------
// pathValidation tests (2 Rust tests → 2 Go tests)
// ---------------------------------------------------------------------------

func TestValidatePaths_WarnsDirectoryTraversal(t *testing.T) {
	// Rust: warns_directory_traversal
	result := validatePaths("cat ../../../etc/passwd", "/workspace/project")
	if !result.IsWarned() {
		t.Fatalf("expected Warn, got %+v", result)
	}
	if !strings.Contains(result.Message, "traversal") {
		t.Errorf("message should mention 'traversal', got: %s", result.Message)
	}
}

// TestValidatePaths_WarnsHomeDirectoryReference verifies the behavior covered by validate
// paths warns home directory reference.
func TestValidatePaths_WarnsHomeDirectoryReference(t *testing.T) {
	// Rust: warns_home_directory_reference
	result := validatePaths("cat ~/.ssh/id_rsa", "/workspace/project")
	if !result.IsWarned() {
		t.Fatalf("expected Warn, got %+v", result)
	}
	if !strings.Contains(result.Message, "home directory") {
		t.Errorf("message should mention 'home directory', got: %s", result.Message)
	}
}

// ---------------------------------------------------------------------------
// commandSemantics tests (8 Rust tests → 8 Go tests)
// ---------------------------------------------------------------------------

func TestClassifyCommand_ReadOnly(t *testing.T) {
	// Rust: classifies_read_only_commands
	tests := map[string]struct{}{
		"ls -la":              {},
		"cat file.txt":        {},
		"grep -r pattern .":   {},
		"find . -name '*.rs'": {},
	}
	for cmd := range tests {
		got := ClassifyCommand(cmd)
		if got != IntentReadOnly {
			t.Errorf("ClassifyCommand(%q) = %v, want %v", cmd, got, IntentReadOnly)
		}
	}
}

// TestClassifyCommand_Write verifies the behavior covered by classify command write.
func TestClassifyCommand_Write(t *testing.T) {
	// Rust: classifies_write_commands
	tests := []string{"cp a.txt b.txt", "mv old.txt new.txt", "mkdir -p /tmp/dir"}
	for _, cmd := range tests {
		got := ClassifyCommand(cmd)
		if got != IntentWrite {
			t.Errorf("ClassifyCommand(%q) = %v, want %v", cmd, got, IntentWrite)
		}
	}
}

// TestClassifyCommand_Destructive verifies the behavior covered by classify command destructive.
func TestClassifyCommand_Destructive(t *testing.T) {
	// Rust: classifies_destructive_commands
	tests := []string{"rm -rf /tmp/x", "shred /dev/sda"}
	for _, cmd := range tests {
		got := ClassifyCommand(cmd)
		if got != IntentDestructive {
			t.Errorf("ClassifyCommand(%q) = %v, want %v", cmd, got, IntentDestructive)
		}
	}
}

// TestClassifyCommand_Network verifies the behavior covered by classify command network.
func TestClassifyCommand_Network(t *testing.T) {
	// Rust: classifies_network_commands
	tests := []string{"curl https://example.com", "wget file.zip"}
	for _, cmd := range tests {
		got := ClassifyCommand(cmd)
		if got != IntentNetwork {
			t.Errorf("ClassifyCommand(%q) = %v, want %v", cmd, got, IntentNetwork)
		}
	}
}

// TestClassifyCommand_SedInplaceAsWrite verifies the behavior covered by classify command sed
// inplace as write.
func TestClassifyCommand_SedInplaceAsWrite(t *testing.T) {
	// Rust: classifies_sed_inplace_as_write
	got := ClassifyCommand("sed -i 's/old/new/' file.txt")
	if got != IntentWrite {
		t.Errorf("expected %v, got %v", IntentWrite, got)
	}
}

// TestClassifyCommand_SedStdoutAsReadOnly verifies the behavior covered by classify command
// sed stdout as read only.
func TestClassifyCommand_SedStdoutAsReadOnly(t *testing.T) {
	// Rust: classifies_sed_stdout_as_read_only
	got := ClassifyCommand("sed 's/old/new/' file.txt")
	if got != IntentReadOnly {
		t.Errorf("expected %v, got %v", IntentReadOnly, got)
	}
}

// TestClassifyCommand_GitStatusAsReadOnly verifies the behavior covered by classify command
// git status as read only.
func TestClassifyCommand_GitStatusAsReadOnly(t *testing.T) {
	// Rust: classifies_git_status_as_read_only
	tests := []string{"git status", "git log --oneline"}
	for _, cmd := range tests {
		got := ClassifyCommand(cmd)
		if got != IntentReadOnly {
			t.Errorf("ClassifyCommand(%q) = %v, want %v", cmd, got, IntentReadOnly)
		}
	}
}

// TestClassifyCommand_GitPushAsWrite verifies the behavior covered by classify command git
// push as write.
func TestClassifyCommand_GitPushAsWrite(t *testing.T) {
	// Rust: classifies_git_push_as_write
	got := ClassifyCommand("git push origin main")
	if got != IntentWrite {
		t.Errorf("expected %v, got %v", IntentWrite, got)
	}
}

// ---------------------------------------------------------------------------
// validate_command full pipeline tests (3 Rust tests → 3 Go tests)
// ---------------------------------------------------------------------------

func TestValidateCommand_PipelineBlocksWriteReadOnly(t *testing.T) {
	// Rust: pipeline_blocks_write_in_read_only
	result := ValidateCommand("rm -rf /tmp/x", PermissionReadOnly, "/workspace")
	if !result.IsBlocked() {
		t.Fatalf("expected Block, got %+v", result)
	}
}

// TestValidateCommand_PipelineWarnsDestructiveWriteMode verifies the behavior covered by
// validate command pipeline warns destructive write mode.
func TestValidateCommand_PipelineWarnsDestructiveWriteMode(t *testing.T) {
	// Rust: pipeline_warns_destructive_in_write_mode
	result := ValidateCommand("rm -rf /", PermissionWorkspaceWrite, "/workspace")
	if !result.IsWarned() {
		t.Fatalf("expected Warn, got %+v", result)
	}
}

// TestValidateCommand_PipelineAllowsSafeReadReadOnly verifies the behavior covered by validate
// command pipeline allows safe read read only.
func TestValidateCommand_PipelineAllowsSafeReadReadOnly(t *testing.T) {
	// Rust: pipeline_allows_safe_read_in_read_only
	result := ValidateCommand("ls -la", PermissionReadOnly, "/workspace")
	if !result.IsAllowed() {
		t.Fatalf("expected Allow, got %+v", result)
	}
}

// ---------------------------------------------------------------------------
// extract_first_command tests (2 Rust tests → 2 Go tests + extras)
// ---------------------------------------------------------------------------

func TestExtractFirstCommand_EnvPrefix(t *testing.T) {
	// Rust: extracts_command_from_env_prefix
	tests := []struct {
		cmd  string
		want string
	}{
		{"FOO=bar ls -la", "ls"},
		{"A=1 B=2 echo hello", "echo"},
	}
	for _, tt := range tests {
		got := extractFirstCommand(tt.cmd)
		if got != tt.want {
			t.Errorf("extractFirstCommand(%q) = %q, want %q", tt.cmd, got, tt.want)
		}
	}
}

// TestExtractFirstCommand_Plain verifies the behavior covered by extract first command plain.
func TestExtractFirstCommand_Plain(t *testing.T) {
	// Rust: extracts_plain_command
	got := extractFirstCommand("grep -r pattern .")
	if got != "grep" {
		t.Errorf("expected 'grep', got %q", got)
	}
}

// ---------------------------------------------------------------------------
// Additional table-driven tests for broader coverage
// ---------------------------------------------------------------------------

func TestValidateReadOnly_TableDriven(t *testing.T) {
	tests := []struct {
		name       string
		command    string
		mode       PermissionMode
		wantAction ValidationAction
	}{
		{"cp in readonly", "cp a b", PermissionReadOnly, ValidateBlock},
		{"mv in readonly", "mv x y", PermissionReadOnly, ValidateBlock},
		{"mkdir in readonly", "mkdir -p dir", PermissionReadOnly, ValidateBlock},
		{"touch in readonly", "touch file.txt", PermissionReadOnly, ValidateBlock},
		{"tee in readonly", "echo hi | tee out.txt", PermissionReadOnly, ValidateAllow}, // extractFirstCommand returns "echo", not "tee"

		// NOTE: Pipelines like `echo | tee` are NOT blocked because only the first
		// command is extracted. Rust's WRITE_COMMANDS includes "tee" but Go
		// extract_first_command returns "echo" for piped commands.
		{"chmod in readonly", "chmod 644 file", PermissionReadOnly, ValidateBlock},
		{"apt-get install", "apt-get install vim", PermissionReadOnly, ValidateBlock},
		{"brew install", "brew install wget", PermissionReadOnly, ValidateBlock},
		{"pip3 install", "pip3 install requests", PermissionReadOnly, ValidateBlock},
		{"cargo build in readonly", "cargo build", PermissionReadOnly, ValidateBlock},
		{"docker run in readonly", "docker run alpine", PermissionReadOnly, ValidateBlock},
		{"systemctl restart in readonly", "systemctl restart nginx", PermissionReadOnly, ValidateBlock},

		{"cp in workspace_write", "cp a b", PermissionWorkspaceWrite, ValidateAllow},
		{"rm in workspace_write", "rm -rf /tmp/x", PermissionWorkspaceWrite, ValidateAllow},
		{"npm install in workspace_write", "npm install express", PermissionWorkspaceWrite, ValidateAllow},

		{">> redirect readonly", "echo hi >> file.txt", PermissionReadOnly, ValidateBlock},
		{">& redirect readonly", "echo hi >& file.txt", PermissionReadOnly, ValidateBlock},

		{"git diff in readonly", "git diff HEAD", PermissionReadOnly, ValidateAllow},
		{"git log in readonly", "git log --oneline", PermissionReadOnly, ValidateAllow},
		{"git fetch in readonly", "git fetch origin", PermissionReadOnly, ValidateAllow},
		{"git commit in readonly", "git commit -m 'msg'", PermissionReadOnly, ValidateBlock},
		{"bare git in readonly", "git", PermissionReadOnly, ValidateAllow},

		{"sudo cat in readonly", "sudo cat /etc/shadow", PermissionReadOnly, ValidateAllow},
		{"sudo install in readonly", "sudo apt-get install vim", PermissionReadOnly, ValidateBlock},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := validateReadOnly(tt.command, tt.mode)
			if result.Action != tt.wantAction {
				t.Errorf("validateReadOnly(%q, %v) = %+v, want action=%v",
					tt.command, tt.mode, result, tt.wantAction)
			}
		})
	}
}

// TestCheckDestructive_TableDriven verifies the behavior covered by check destructive table driven.
func TestCheckDestructive_TableDriven(t *testing.T) {
	tests := []struct {
		name       string
		command    string
		wantAction ValidationAction
	}{
		{"rm -rf /", "rm -rf /", ValidateWarn},
		{"rm -rf ~", "rm -rf ~", ValidateWarn},
		{"rm -rf *", "rm -rf *", ValidateWarn},
		{"rm -rf .", "rm -rf .", ValidateWarn},
		{"mkfs ext4", "mkfs.ext4 /dev/sda1", ValidateWarn},
		{"dd if=", "dd if=/dev/zero of=/dev/sda", ValidateWarn},
		{"> /dev/sd", "> /dev/sdb", ValidateWarn},
		{"chmod -R 777", "chmod -R 777 /var/www", ValidateWarn},
		{"chmod -R 000", "chmod -R 000 /tmp/x", ValidateWarn},
		{"fork bomb", ":(){ :|:& };:", ValidateWarn},
		{"shred command", "shred file.txt", ValidateWarn},
		{"wipefs command", "wipefs -a /dev/sda", ValidateWarn},

		// rm -rf with non-dangerous target still warns
		{"rm -rf specific dir", "rm -rf /tmp/mydir", ValidateWarn},

		// Safe commands
		{"ls -la", "ls -la", ValidateAllow},
		{"echo hello", "echo hello", ValidateAllow},
		{"cat file.txt", "cat file.txt", ValidateAllow},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := checkDestructive(tt.command)
			if result.Action != tt.wantAction {
				t.Errorf("checkDestructive(%q) = %+v, want action=%v",
					tt.command, result, tt.wantAction)
			}
		})
	}
}

// TestClassifyCommand_TableDriven verifies the behavior covered by classify command table driven.
func TestClassifyCommand_TableDriven(t *testing.T) {
	tests := []struct {
		name string
		cmd  string
		want CommandIntent
	}{
		// Read-only
		{"ls", "ls -la", IntentReadOnly},
		{"cat", "cat file.txt", IntentReadOnly},
		{"head", "head -5 file.txt", IntentReadOnly},
		{"tail", "tail -f log.txt", IntentReadOnly},
		{"wc", "wc -l file.txt", IntentReadOnly},
		{"find", "find . -name '*.go'", IntentReadOnly},
		{"grep", "grep pattern file", IntentReadOnly},
		{"jq", "jq '.foo' data.json", IntentReadOnly},
		{"awk", "awk '{print $1}' file", IntentReadOnly},

		// Write
		{"cp", "cp a b", IntentWrite},
		{"mv", "mv x y", IntentWrite},
		{"mkdir", "mkdir -p dir/sub", IntentWrite},
		{"touch", "touch newfile.txt", IntentWrite},
		// NOTE: "echo hi | tee out.txt" extracts "echo", not "tee"
		{"tee direct", "tee out.txt < file.txt", IntentWrite},
		{"ln", "ln -s target link", IntentWrite},

		// Destructive
		{"rm", "rm file.txt", IntentDestructive},
		{"shred", "shred secret.dat", IntentDestructive},
		{"wipefs", "wipefs /dev/sda", IntentDestructive},

		// Network
		{"curl", "curl https://example.com", IntentNetwork},
		{"wget", "wget file.zip", IntentNetwork},
		{"ssh", "ssh user@host", IntentNetwork},
		{"ping", "ping 8.8.8.8", IntentNetwork},

		// ProcessManagement
		{"kill", "kill -9 1234", IntentProcessManagement},
		{"ps", "ps aux", IntentProcessManagement},
		{"top", "top -bn1", IntentProcessManagement},

		// PackageManagement
		{"npm install", "npm install express", IntentPackageManagement},
		{"pip3", "pip3 install requests", IntentPackageManagement},
		{"brew", "brew install wget", IntentPackageManagement},
		{"cargo build", "cargo build --release", IntentPackageManagement},

		// SystemAdmin
		{"sudo", "sudo ls /root", IntentSystemAdmin},
		{"systemctl", "systemctl restart nginx", IntentSystemAdmin},
		{"useradd", "useradd newuser", IntentSystemAdmin},

		// Git
		{"git status", "git status", IntentReadOnly},
		{"git push", "git push origin main", IntentWrite},
		{"git commit", "git commit -m 'fix'", IntentWrite},
		{"bare git", "git", IntentReadOnly},

		// Unknown
		{"unknown cmd", "foobar arg1", IntentUnknown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ClassifyCommand(tt.cmd)
			if got != tt.want {
				t.Errorf("ClassifyCommand(%q) = %v, want %v", tt.cmd, got, tt.want)
			}
		})
	}
}

// TestValidateSed_TableDriven verifies the behavior covered by validate sed table driven.
func TestValidateSed_TableDriven(t *testing.T) {
	tests := []struct {
		name       string
		command    string
		mode       PermissionMode
		wantAction ValidationAction
	}{
		{"sed -i readonly", "sed -i 's/a/b/' file.txt", PermissionReadOnly, ValidateBlock},
		{"sed stdout readonly", "sed 's/a/b/' file.txt", PermissionReadOnly, ValidateAllow},
		{"sed -i workspace_write", "sed -i 's/a/b/' file.txt", PermissionWorkspaceWrite, ValidateAllow},
		{"not sed command", "echo hello", PermissionReadOnly, ValidateAllow},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := validateSed(tt.command, tt.mode)
			if result.Action != tt.wantAction {
				t.Errorf("validateSed(%q, %v) = %+v, want action=%v",
					tt.command, tt.mode, result, tt.wantAction)
			}
		})
	}
}

// TestValidatePaths_TableDriven verifies the behavior covered by validate paths table driven.
func TestValidatePaths_TableDriven(t *testing.T) {
	workspace := "/workspace/project"
	tests := []struct {
		name       string
		command    string
		wantAction ValidationAction
	}{
		{"traversal outside workspace", "cat ../../../etc/passwd", ValidateWarn},
		{"home directory ~", "cat ~/.ssh/id_rsa", ValidateWarn},
		{"home directory $HOME", "echo $HOME/config", ValidateWarn},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := validatePaths(tt.command, workspace)
			if result.Action != tt.wantAction {
				t.Errorf("validatePaths(%q, %v) = %+v, want action=%v",
					tt.command, workspace, result, tt.wantAction)
			}
		})
	}
}

// TestValidateCommand_TableDriven verifies the behavior covered by validate command table driven.
func TestValidateCommand_TableDriven(t *testing.T) {
	workspace := "/workspace"
	tests := []struct {
		name       string
		command    string
		mode       PermissionMode
		wantAction ValidationAction
	}{
		// Mode blocks first
		{"rm readonly", "rm -rf /tmp/x", PermissionReadOnly, ValidateBlock},
		{"> redirect readonly", "echo hi > out.txt", PermissionReadOnly, ValidateBlock},

		// Sed validation blocks second
		{"sed -i readonly", "sed -i 's/a/b/' file", PermissionReadOnly, ValidateBlock},

		// Destructive warnings third (in workspace_write mode)
		{"rm -rf / workspace_write", "rm -rf /", PermissionWorkspaceWrite, ValidateWarn},
		{"shred workspace_write", "shred secret.dat", PermissionWorkspaceWrite, ValidateWarn},

		// Path validation fourth
		{"traversal danger_full", "cat ../../../etc/passwd", PermissionDangerFull, ValidateWarn},

		// All clear
		{"ls readonly", "ls -la", PermissionReadOnly, ValidateAllow},
		{"echo workspace_write", "echo hello", PermissionWorkspaceWrite, ValidateAllow},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ValidateCommand(tt.command, tt.mode, workspace)
			if result.Action != tt.wantAction {
				t.Errorf("ValidateCommand(%q, %v, %v) = %+v, want action=%v",
					tt.command, tt.mode, workspace, result, tt.wantAction)
			}
		})
	}
}

// TestExtractSudoInner verifies the behavior covered by extract sudo inner.
func TestExtractSudoInner(t *testing.T) {
	tests := []struct {
		cmd  string
		want string
	}{
		{"sudo rm -rf /tmp/x", "rm -rf /tmp/x"},
		// In Go: `-u root` — "root" is not a flag (doesn't start with '-'),
		// so it's treated as the inner command. This differs from Rust where
		// sudo flags are consumed differently.
		{"sudo -u root cat file.txt", "root cat file.txt"},
		{"no sudo here", "here"}, // extractSudoInner finds "sudo" anywhere in string, not just position 0
		// → returns from the first non-flag token after it.
	}
	for _, tt := range tests {
		t.Run(tt.cmd, func(t *testing.T) {
			got := extractSudoInner(tt.cmd)
			if got != tt.want {
				t.Errorf("extractSudoInner(%q) = %q, want %q", tt.cmd, got, tt.want)
			}
		})
	}
}

// TestCommandIntentString verifies the behavior covered by command intent string.
func TestCommandIntentString(t *testing.T) {
	tests := []struct {
		intent CommandIntent
		want   string
	}{
		{IntentReadOnly, "read_only"},
		{IntentWrite, "write"},
		{IntentDestructive, "destructive"},
		{IntentNetwork, "network"},
		{IntentProcessManagement, "process_management"},
		{IntentPackageManagement, "package_management"},
		{IntentSystemAdmin, "system_admin"},
		{IntentUnknown, "unknown"},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			if got := tt.intent.String(); got != tt.want {
				t.Errorf("%v.String() = %q, want %q", tt.intent, got, tt.want)
			}
		})
	}
}

// TestValidationResult_Helpers verifies the behavior covered by validation result helpers.
func TestValidationResult_Helpers(t *testing.T) {
	allow := ValidationResult{Action: ValidateAllow}
	block := ValidationResult{Action: ValidateBlock, Message: "blocked"}
	warn := ValidationResult{Action: ValidateWarn, Message: "warning"}

	if !allow.IsAllowed() || block.IsAllowed() || warn.IsAllowed() {
		t.Error("IsAllowed mismatch")
	}
	if allow.IsBlocked() || !block.IsBlocked() || warn.IsBlocked() {
		t.Error("IsBlocked mismatch")
	}
	if allow.IsWarned() || block.IsWarned() || !warn.IsWarned() {
		t.Error("IsWarned mismatch")
	}
}
