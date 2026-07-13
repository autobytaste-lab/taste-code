// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/tools"
)

const teamCleanupGitTimeout = 30 * time.Second

// cleanupTeamManagedWorktrees implements the cleanup team managed worktrees operation.
func cleanupTeamManagedWorktrees(team Team) []string {
	warnings := []string{}
	for _, agentID := range team.AgentIDs {
		agent, err := tools.LoadAgentManifest(agentID)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("agent %s cleanup skipped: %v", agentID, err))
			continue
		}
		warnings = append(warnings, cleanupManagedAgentWorktree(agent)...)
	}
	return warnings
}

// cleanupTeamAgentFiles implements the cleanup team agent files operation.
func cleanupTeamAgentFiles(team Team) []string {
	warnings := []string{}
	for _, agentID := range team.AgentIDs {
		agent, err := tools.LoadAgentManifest(agentID)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("agent %s file cleanup skipped: %v", agentID, err))
			continue
		}
		warnings = append(warnings, cleanupAgentFiles(agent)...)
	}
	return warnings
}

// cleanupAgentFiles implements the cleanup agent files operation.
func cleanupAgentFiles(agent *tools.AgentOutput) []string {
	if agent == nil {
		return nil
	}
	paths := []string{
		strings.TrimSpace(agent.OutputFile),
		strings.TrimSpace(agent.ManifestFile),
	}
	if manifest := strings.TrimSpace(agent.ManifestFile); manifest != "" {
		dir := filepath.Dir(manifest)
		paths = append(paths,
			filepath.Join(dir, agent.AgentID+".session.jsonl"),
			filepath.Join(dir, agent.AgentID+".conversation.json"),
		)
	}
	if badgerPath := cleanableAgentBadgerPath(agent); badgerPath != "" {
		paths = append(paths, badgerPath)
	}
	warnings := []string{}
	seen := map[string]struct{}{}
	for _, path := range paths {
		path = strings.TrimSpace(path)
		if path == "" {
			continue
		}
		if _, ok := seen[path]; ok {
			continue
		}
		seen[path] = struct{}{}
		if err := removeAgentCleanupPath(path); err != nil && !os.IsNotExist(err) {
			warnings = append(warnings, fmt.Sprintf("remove agent file %s failed: %v", path, err))
		}
	}
	return warnings
}

func removeAgentCleanupPath(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if info.IsDir() {
		return os.RemoveAll(path)
	}
	return os.Remove(path)
}

// cleanableAgentBadgerPath returns the per-agent Badger directory only when it
// appears to be owned by this agent. This avoids deleting a user-configured
// shared Badger store while still allowing team cleanup to remove generated
// .tastecode/agents/<agent>/badger-kv directories.
func cleanableAgentBadgerPath(agent *tools.AgentOutput) string {
	if agent == nil {
		return ""
	}
	path := strings.TrimSpace(agent.BadgerPath)
	if path == "" {
		return ""
	}
	clean := filepath.Clean(path)
	if filepath.Base(clean) != "badger-kv" {
		return ""
	}
	parent := filepath.Dir(clean)
	if filepath.Base(filepath.Dir(parent)) != "agents" {
		return ""
	}
	return clean
}

// cleanupManagedAgentWorktree implements the cleanup managed agent worktree operation.
func cleanupManagedAgentWorktree(agent *tools.AgentOutput) []string {
	if agent == nil || !agent.WorkspaceManaged || agent.WorkspaceMode != "git_worktree" || strings.TrimSpace(agent.WorkspaceDir) == "" {
		return nil
	}

	warnings := []string{}
	repo := strings.TrimSpace(agent.WorkspaceRepo)
	if repo == "" {
		repo = strings.TrimSpace(agent.WorkspaceDir)
	}

	if _, err := os.Stat(agent.WorkspaceDir); err == nil {
		ctx, cancel := context.WithTimeout(context.Background(), teamCleanupGitTimeout)
		cmd := exec.CommandContext(ctx, "git", "worktree", "remove", "--force", agent.WorkspaceDir)
		cmd.Dir = repo
		output, err := cmd.CombinedOutput()
		cancel()
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("remove worktree %s failed: %v: %s", agent.WorkspaceDir, err, strings.TrimSpace(string(output))))
		}
	}

	if strings.TrimSpace(agent.WorkspaceBranch) != "" {
		ctx, cancel := context.WithTimeout(context.Background(), teamCleanupGitTimeout)
		cmd := exec.CommandContext(ctx, "git", "branch", "-D", agent.WorkspaceBranch)
		cmd.Dir = repo
		output, err := cmd.CombinedOutput()
		cancel()
		if err != nil {
			text := strings.TrimSpace(string(output))
			if !strings.Contains(text, "not found") && !strings.Contains(text, "branch not found") {
				warnings = append(warnings, fmt.Sprintf("delete branch %s failed: %v: %s", agent.WorkspaceBranch, err, text))
			}
		}
	}

	return warnings
}
